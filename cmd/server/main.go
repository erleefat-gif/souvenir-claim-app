package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"souvenir-claim-app/internal/config"
	db "souvenir-claim-app/internal/db"
	"souvenir-claim-app/internal/handlers"
	"souvenir-claim-app/internal/routes"
	"souvenir-claim-app/internal/securedata"
	"souvenir-claim-app/internal/securetransport"
	"souvenir-claim-app/internal/session"
	"souvenir-claim-app/internal/setup"
	"souvenir-claim-app/internal/netutil"
	"strings"
	"syscall"
	"time"
	"errors"
)

func main() {
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/config.json"
	}

	// 初始化配置
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			setup.RunSetupMode(configPath)
			return
		}
		log.Fatalf("配置加载失败: %v", err)
	}

	// 初始化数据库连接
	dbConn, err := db.InitMySQL(cfg.Mysql)
	if err != nil {
		log.Fatalf("MySQL连接失败: %v", err)
	}
	defer dbConn.Close()

	if err := db.EnsureSchema(dbConn, cfg.Mysql.Database); err != nil {
		log.Fatalf("数据库结构升级失败: %v", err)
	}

	if err := securedata.Init(cfg.Security.SubmissionEncryptionKey, cfg.Session.Secret); err != nil {
		log.Fatalf("提交数据加密初始化失败: %v", err)
	}
	if err := securetransport.Init(cfg.Security.TransportPrivateKeyPEM); err != nil {
		log.Fatalf("提交传输加密初始化失败: %v", err)
	}
	if err := securedata.EncryptExistingSubmissions(dbConn); err != nil {
		log.Fatalf("历史提交数据加密迁移失败: %v", err)
	}

	redisClient, err := db.InitRedis(cfg.Redis)
	if err != nil {
		log.Fatalf("Redis初始化失败: %v", err)
	}
	defer redisClient.Close()

	// 初始化路由
	sessionStore := session.NewCookieStore(cfg.Session.Secret, session.CookieOptions{
		Secure:   cfg.Security.CookieSecure,
		Domain:   cfg.Security.CookieDomain,
		SameSite: cfg.Security.CookieSameSite,
	})

	router := routes.SetupRouter(cfg, dbConn, redisClient, sessionStore)
	handlers.StartMailDeliveryWorker(cfg, dbConn)

	host := os.Getenv("HOST")
	port := os.Getenv("PORT")
	if port == "" {
		port = "5004"
	}
	
	listener, actualAddr, err := netutil.ListenWithFallback(host, port)
	if err != nil {
		log.Fatalf("无法绑定任何端口: %v", err)
	}

	srv := &http.Server{
		Handler:           router,
		ReadTimeout:       2 * time.Second,
		ReadHeaderTimeout: 1 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	// 启动服务 (goroutine运行)
	go func() {
		displayAddr := actualAddr
		if host == "" || host == "0.0.0.0" {
			displayAddr = "0.0.0.0:" + actualAddr[strings.LastIndex(actualAddr, ":")+1:]
		}
		log.Printf("服务器正在运行: http://%s", displayAddr)
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务器启动失败: %v", err)
		}
	}()

	// 等待停机信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("接收到停机信号，正在关闭服务...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("服务关闭失败: %v", err)
	}

	log.Println("服务已平滑退出")
}
