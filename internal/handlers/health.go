package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
)

type ResourceMetrics struct {
	CPU         float64 `json:"cpu"`
	MemoryUsed  uint64  `json:"memory_used"`
	MemoryTotal uint64  `json:"memory_total"`
	DiskUsed    uint64  `json:"disk_used"`
	DiskTotal   uint64  `json:"disk_total"`
}

func HealthCheck(db *sql.DB, redisClient *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		health := map[string]interface{}{
			"status":        "OK",
			"mysql":         false,
			"mysql_version": "未知",
			"redis":         false,
			"redis_version": "未知",
		}

		if err := db.Ping(); err == nil {
			health["mysql"] = true
			health["mysql_version"] = getMySQLVersion(db)
		}

		if info, err := redisClient.Info(context.Background(), "server").Result(); err == nil {
			health["redis"] = true
			if lines := strings.Split(info, "\r\n"); len(lines) > 1 {
				health["redis_version"] = strings.TrimPrefix(lines[1], "redis_version:")
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(health)
	}
}

func getMySQLVersion(db *sql.DB) string {
	var version string
	row := db.QueryRow("SELECT VERSION()")
	if err := row.Scan(&version); err != nil {
		return "未知版本"
	}
	return version
}
func GetResourceMetrics(w http.ResponseWriter, r *http.Request) {
	// 获取系统资源信息
	percent, _ := cpu.Percent(time.Second, false)
	memStat, _ := mem.VirtualMemory()
	diskStat, _ := disk.Usage("/")

	metrics := ResourceMetrics{
		CPU:         math.Round(percent[0]*100) / 100,
		MemoryUsed:  memStat.Used / 1024 / 1024, // MB
		MemoryTotal: memStat.Total / 1024 / 1024,
		DiskUsed:    diskStat.Used / 1024 / 1024 / 1024, // GB
		DiskTotal:   diskStat.Total / 1024 / 1024 / 1024,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(gin.H{
		"status": "success",
		"data":   metrics,
	})
}
