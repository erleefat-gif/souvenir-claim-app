package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type contextKey string

const (
	OperationKey contextKey = "operation"
)

type LogConfig struct {
	EnableRequestBody  bool
	EnableResponseBody bool
	MaxBodySize        int
}

type middleware struct{}

var (
	logPool = sync.Pool{
		New: func() interface{} {
			return bytes.NewBuffer(make([]byte, 0, 2048))
		},
	}
	currentLogFile struct {
		sync.RWMutex
		file *os.File
		day  string
	}
)

// 在 flushLogs 方法前添加文件检查逻辑
func (m *middleware) flushLogs(msgs []string) {
	// buf := logPool.Get().(*bytes.Buffer)
	// defer logPool.Put(buf)
	now := time.Now()
	today := now.Format("2006-01-02")

	// 检查日期变化
	currentLogFile.RLock()
	currentDay := currentLogFile.day
	currentLogFile.RUnlock()

	if currentDay != today {
		currentLogFile.Lock()
		defer currentLogFile.Unlock()

		// 关闭旧文件
		if currentLogFile.file != nil {
			currentLogFile.file.Close()
		}

		// 创建新日志文件
		logDir := filepath.Join("logs", now.Format("2006-01"))
		logFile := filepath.Join(logDir, today+".log")

		if err := os.MkdirAll(logDir, 0755); err != nil {
			log.Printf("目录创建失败: %v", err)
			return
		}

		file, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			log.Printf("文件打开失败: %v", err)
			return
		}

		currentLogFile.file = file
		currentLogFile.day = today
	}

	buf := logPool.Get().(*bytes.Buffer)
	defer logPool.Put(buf)
	defer buf.Reset()

	for _, msg := range msgs {
		buf.WriteString(msg)
		buf.WriteByte('\n')
	}

	if _, err := currentLogFile.file.Write(buf.Bytes()); err != nil {
		log.Printf("批量写入失败: %v", err)
	}
}

func LoggingMiddleware(cfg LogConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		logChan := make(chan string, 1000)
		m := new(middleware)

		go func() {
			batch := make([]string, 0, 200)
			ticker := time.NewTicker(50 * time.Millisecond)
			defer ticker.Stop()

			for {
				select {
				case msg := <-logChan:
					batch = append(batch, msg)
					if len(batch) >= 100 {
						m.flushLogs(batch)
						batch = batch[:0]
					}
				case <-ticker.C:
					if len(batch) > 0 {
						m.flushLogs(batch)
						batch = batch[:0]
					}
				}
			}
		}()

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			var requestBody []byte

			if cfg.EnableRequestBody {
				body, _ := io.ReadAll(r.Body)
				r.Body = io.NopCloser(bytes.NewBuffer(body))
				maxBodySize := cfg.MaxBodySize
				if maxBodySize > 0 {
					maxBodySize *= 1024
				}
				if maxBodySize > 0 && len(body) > maxBodySize {
					requestBody = body[:maxBodySize]
				} else {
					requestBody = body
				}
			}

			lw := &responseLogger{
				w:          w,
				body:       bytes.NewBuffer(nil),
				statusCode: http.StatusOK,
				cfg:        cfg,
			}

			defer func() {
				ip, _, _ := net.SplitHostPort(r.RemoteAddr)
				logMsg := buildLogMessage(r, ip, lw, start, requestBody, cfg)

				select {
				case logChan <- logMsg:
				default:
				}
			}()

			next.ServeHTTP(lw, r)
		})
	}
}

// Helper functions
func buildLogMessage(r *http.Request, ip string, lw *responseLogger, start time.Time, requestBody []byte, cfg LogConfig) string {
	logMsg := fmt.Sprintf(
		"%s,%s ,%s ,%d ,%s ,%d,[%s]",
		ip,
		r.Method,
		r.URL.Path,
		lw.statusCode,
		time.Since(start),
		lw.body.Len(),
		time.Now().Format("2006-01-02 15:04:05"),
	)

	if cfg.EnableRequestBody {
		truncated := truncate(sanitizeRequestBody(r, string(requestBody)), 200)
		logMsg += fmt.Sprintf(",%s", truncated)
	}

	if cfg.EnableResponseBody && lw.body.Len() > 0 {
		respBody := truncate(sanitizeResponseBody(r, lw.body.String()), 100)
		logMsg += fmt.Sprintf("%s", respBody)
	}

	return logMsg
}

func truncate(s string, max int) string {
	if max < 0 || len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func sanitizeRequestBody(r *http.Request, raw string) string {
	if raw == "" {
		return raw
	}
	if shouldRedactRequestBody(r) {
		return "[REDACTED]"
	}

	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return raw
	}

	for _, key := range []string{"password", "token", "secret", "authorization"} {
		if _, ok := payload[key]; ok {
			payload[key] = "[REDACTED]"
		}
	}

	if encryptedData, ok := payload["encryptedData"].(map[string]interface{}); ok {
		for key := range encryptedData {
			encryptedData[key] = "[REDACTED]"
		}
	}
	if formData, ok := payload["formData"].(map[string]interface{}); ok {
		for _, key := range []string{"name", "employee_id", "phone", "address"} {
			if _, exists := formData[key]; exists {
				formData[key] = "[REDACTED]"
			}
		}
	}

	sanitized, err := json.Marshal(payload)
	if err != nil {
		return raw
	}

	return string(sanitized)
}

func shouldRedactRequestBody(r *http.Request) bool {
	switch {
	case r.URL.Path == "/admin/login" && r.Method == "POST":
		return true
	case r.URL.Path == "/admin/config" && r.Method == "POST":
		return true
	case r.URL.Path == "/api/submit" && r.Method == "POST":
		return true
	case strings.HasPrefix(r.URL.Path, "/admin/submissions") && (r.Method == "POST" || r.Method == "PUT"):
		return true
	default:
		return strings.HasPrefix(r.URL.Path, "/admin/test-") && r.Method == "POST"
	}
}

func sanitizeResponseBody(r *http.Request, raw string) string {
	if raw == "" {
		return raw
	}
	if shouldRedactResponseBody(r) {
		return "[REDACTED]"
	}
	return raw
}

func shouldRedactResponseBody(r *http.Request) bool {
	switch {
	case strings.HasPrefix(r.URL.Path, "/admin/submissions"):
		return true
	case strings.HasPrefix(r.URL.Path, "/admin/users") && r.Method == "GET":
		return true
	default:
		return false
	}
}

type responseLogger struct {
	w          http.ResponseWriter
	body       *bytes.Buffer
	statusCode int
	cfg        LogConfig
}

func (l *responseLogger) Header() http.Header {
	return l.w.Header()
}

func (l *responseLogger) Write(b []byte) (int, error) {
	if l.cfg.EnableResponseBody {
		l.body.Write(b)
	}
	return l.w.Write(b)
}

func (l *responseLogger) WriteHeader(statusCode int) {
	l.statusCode = statusCode
	l.w.WriteHeader(statusCode)
}

// // 辅助函数：截断长字符串
// func truncate(s string, max int) string {
// 	if max < 0 || len(s) <= max {
// 		return s
// 	}
// 	return s[:max] + "..."
// }

// 操作类型映射
func getOperationType(r *http.Request) string {
	switch {
	case r.URL.Path == "/api/config" && r.Method == "POST":
		return "配置更新"
	case r.URL.Path == "/api/submit" && r.Method == "POST":
		return "数据提交"
	case r.URL.Path == "/api/token" && r.Method == "GET":
		return "令牌生成"
	case r.URL.Path == "/admin/login" && r.Method == "POST":
		return "管理员登录"
	default:
		return "常规操作"
	}
}
