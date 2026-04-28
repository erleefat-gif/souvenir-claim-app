package middleware

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
)

// RateLimit 简单的令牌桶或固定窗口限流（此处使用固定窗口实现）
func RateLimit(redisClient *redis.Client, limit int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if redisClient == nil {
				next.ServeHTTP(w, r)
				return
			}

			// 获取 IP 地址
			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			if ip == "" {
				ip = r.RemoteAddr
			}

			// 生成 Redis Key
			key := fmt.Sprintf("ratelimit:%s:%s", r.URL.Path, ip)
			ctx := context.Background()

			// 检查当前计数值
			countStr, err := redisClient.Get(ctx, key).Result()
			if err != nil && err != redis.Nil {
				// Redis 故障时，为保证高可用，默认放行
				next.ServeHTTP(w, r)
				return
			}

			count := 0
			if countStr != "" {
				count, _ = strconv.Atoi(countStr)
			}

			if count >= limit {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"请求过于频繁，请稍后再试"}`))
				return
			}

			// 增加计数值
			pipe := redisClient.TxPipeline()
			pipe.Incr(ctx, key)
			pipe.Expire(ctx, key, window)
			_, _ = pipe.Exec(ctx)

			next.ServeHTTP(w, r)
		})
	}
}
