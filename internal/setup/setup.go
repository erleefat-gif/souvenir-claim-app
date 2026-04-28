package setup

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"souvenir-claim-app/internal/config"
	"souvenir-claim-app/internal/netutil"

	_ "github.com/go-sql-driver/mysql"
	"github.com/gorilla/mux"
	"golang.org/x/crypto/bcrypt"
)

type SetupRequest struct {
	DBHost               string `json:"db_host"`
	DBPort               string `json:"db_port"`
	DBUser               string `json:"db_user"`
	DBPassword           string `json:"db_password"`
	DBName               string `json:"db_name"`
	AdminUser            string `json:"admin_user"`
	AdminPass            string `json:"admin_password"`
	AdminPath            string `json:"admin_path"`
	FrontendBase         string `json:"frontend_base"`
	AllowPlaintextSubmit bool   `json:"allow_plaintext_submit"`
	RateLimitEnabled     bool   `json:"rate_limit_enabled"`
	RateLimitSubmit      int    `json:"rate_limit_submit"`
	RateLimitToken       int    `json:"rate_limit_token"`
	RateLimitLogin       int    `json:"rate_limit_login"`
}

func generateRandomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func generateRandomBase64(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func executeSQLFile(host, port, user, pass, dbName string, sqlContent []byte, conn *sql.DB) error {
	sqlStr := string(sqlContent)
	sqlStr = strings.ReplaceAll(sqlStr, "utf8mb4_0900_ai_ci", "utf8mb4_unicode_ci")
	sqlStr = strings.ReplaceAll(sqlStr, "utf8mb4_zh_0900_as_cs", "utf8mb4_unicode_ci")
	reCreate := regexp.MustCompile(`(?i)CREATE\s+DATABASE\s+[^;]+;`)
	sqlStr = reCreate.ReplaceAllString(sqlStr, "")
	reUse := regexp.MustCompile(`(?i)USE\s+[^;]+;`)
	sqlStr = reUse.ReplaceAllString(sqlStr, "")

	if _, err := exec.LookPath("mysql"); err == nil {
		tmpFile, err := os.CreateTemp("", "restore-*.sql")
		if err != nil {
			return fmt.Errorf("create temp file failed: %v", err)
		}
		defer os.Remove(tmpFile.Name())
		tmpFile.WriteString(sqlStr)
		tmpFile.Close()

		cmd := exec.Command("mysql", "-h", host, "-P", port, "-u", user, fmt.Sprintf("-p%s", pass), dbName)
		cmd.Stdin, _ = os.Open(tmpFile.Name())
		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("mysql CLI 导入失败: %v, output: %s", err, string(output))
		}
		return nil
	}

	_, err := conn.Exec(sqlStr)
	return err
}

func ensureDatabase(host, port, user, password, dbName string) (*sql.DB, error) {
	dsnNoDB := fmt.Sprintf("%s:%s@tcp(%s:%s)/?parseTime=true&loc=Local", user, password, host, port)
	connNoDB, err := sql.Open("mysql", dsnNoDB)
	if err != nil {
		return nil, fmt.Errorf("无法连接到 MySQL 服务器: %w", err)
	}
	defer connNoDB.Close()
	if err := connNoDB.Ping(); err != nil {
		return nil, fmt.Errorf("MySQL 服务器认证或连接失败: %w", err)
	}

	createDBQuery := fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", strings.ReplaceAll(dbName, "`", ""))
	if _, err := connNoDB.Exec(createDBQuery); err != nil {
		return nil, fmt.Errorf("无法自动创建数据库 %s: %w", dbName, err)
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&loc=Local&multiStatements=true", user, password, host, port, dbName)
	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开目标数据库失败: %w", err)
	}
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("连接目标数据库失败: %w", err)
	}
	return conn, nil
}

func RunSetupMode(configPath string) {
	host := os.Getenv("HOST")
	port := os.Getenv("PORT")
	if port == "" {
		port = "5002"
	}

	r := mux.NewRouter()

	r.HandleFunc("/api/setup/test-db", func(w http.ResponseWriter, req *http.Request) {
		var body SetupRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		conn, err := ensureDatabase(body.DBHost, body.DBPort, body.DBUser, body.DBPassword, body.DBName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		conn.Close()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	}).Methods("POST")

	r.HandleFunc("/api/setup/install", func(w http.ResponseWriter, req *http.Request) {
		req.Body = http.MaxBytesReader(w, req.Body, 100<<20)

		var body SetupRequest
		var backupSQL []byte

		contentType := req.Header.Get("Content-Type")
		if strings.HasPrefix(contentType, "multipart/form-data") {
			if err := req.ParseMultipartForm(100 << 20); err != nil {
				http.Error(w, fmt.Sprintf("解析表单失败: %v", err), http.StatusBadRequest)
				return
			}
			configData := req.FormValue("config")
			if err := json.Unmarshal([]byte(configData), &body); err != nil {
				http.Error(w, fmt.Sprintf("解析配置失败: %v", err), http.StatusBadRequest)
				return
			}
			file, _, err := req.FormFile("backup_file")
			if err == nil {
				defer file.Close()
				backupSQL, _ = io.ReadAll(file)
			}
		} else {
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		conn, err := ensureDatabase(body.DBHost, body.DBPort, body.DBUser, body.DBPassword, body.DBName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer conn.Close()

		if len(backupSQL) > 0 {
			if err := executeSQLFile(body.DBHost, body.DBPort, body.DBUser, body.DBPassword, body.DBName, backupSQL, conn); err != nil {
				http.Error(w, fmt.Sprintf("备份导入失败: %v", err), http.StatusBadRequest)
				return
			}
		} else {
			schemaFile := "deployments/mysql/init.sql"
			if _, err := os.Stat(schemaFile); os.IsNotExist(err) {
				schemaFile = "deploy/mysql/init.sql"
			}
			if sqlBytes, err := os.ReadFile(schemaFile); err == nil {
				if _, err := conn.Exec(string(sqlBytes)); err != nil {
					log.Printf("WARN: init.sql 执行可能存在错误: %v", err)
				}
			}
		}

		hash, _ := bcrypt.GenerateFromPassword([]byte(body.AdminPass), 10)
		cfg := config.Config{
			Mysql: config.MysqlConfig{
				Host:     body.DBHost,
				User:     body.DBUser,
				Password: body.DBPassword,
				Database: body.DBName,
			},
			Redis: config.RedisConfig{
				Addr:     "127.0.0.1:6379",
				Password: "",
			},
			Session: config.SessionConfig{
				Secret: generateRandomBase64(32),
			},
			Admin: config.AdminConfig{
				Username: body.AdminUser,
				Password: string(hash),
			},
			Logging: config.Logging{
				EnableRequestBody:  true,
				EnableResponseBody: false,
				MaxBodySize:        1024,
			},
			BasicAuth: config.BasicAuth{
				Username: body.AdminUser,
				Password: string(hash),
			},
			Security: config.Security{
				SubmissionEncryptionKey: generateRandomHex(32),
				FrontendBaseURL:         body.FrontendBase,
				AdminFrontendBaseURL:    body.FrontendBase,
				AdminBasePath:           body.AdminPath,
				CORSAllowedOrigins:      []string{body.FrontendBase},
				CookieSecure:            false,
				CookieDomain:            "",
				CookieSameSite:          "lax",
				AdminAllowedCIDRs:       []string{"0.0.0.0/0", "::/0"},
				TrustedProxyCIDRs:       []string{"127.0.0.1/32", "::1/128"},
				ForceHTTPS:              false,
				HSTSMaxAge:              0,
				AllowPlaintextSubmit:    body.AllowPlaintextSubmit,
			},
			RateLimit: config.RateLimitConfig{
				Enabled:     body.RateLimitEnabled,
				SubmitLimit: body.RateLimitSubmit,
				TokenLimit:  body.RateLimitToken,
				LoginLimit:  body.RateLimitLogin,
			},
			Version: time.Now().Unix(),
		}

		cfgBytes, _ := json.MarshalIndent(cfg, "", "  ")
		os.MkdirAll(filepath.Dir(configPath), 0755)
		if err := os.WriteFile(configPath, cfgBytes, 0600); err != nil {
			http.Error(w, fmt.Sprintf("保存配置失败: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))

		go func() {
			time.Sleep(1 * time.Second)
			log.Println("安装完成，重启服务进入常规模式...")
			os.Exit(0)
		}()
	}).Methods("POST")

	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/", http.FileServer(http.Dir("web/public/static"))))
	r.PathPrefix("/setup/").Handler(http.StripPrefix("/setup/", http.FileServer(http.Dir("web/public/setup"))))

	r.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == "GET" && !strings.HasPrefix(req.URL.Path, "/api/") {
			http.Redirect(w, req, "/setup/", http.StatusFound)
			return
		}
		http.Error(w, "Not Found in Setup Mode", http.StatusNotFound)
	})

	listener, actualAddr, err := netutil.ListenWithFallback(host, port)
	if err != nil {
		log.Fatalf("向导服务无法绑定任何端口: %v", err)
	}

	srv := &http.Server{
		Handler: r,
	}

	go func() {
		displayAddr := actualAddr
		if host == "" || host == "0.0.0.0" {
			displayAddr = "0.0.0.0:" + actualAddr[strings.LastIndex(actualAddr, ":")+1:]
		}
		log.Printf("进入安装向导模式，请在浏览器访问: http://%s", displayAddr)
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("向导服务启动失败: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}
