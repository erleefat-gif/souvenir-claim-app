package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"souvenir-claim-app/internal/config"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
)

func GetConfigHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		safe := cfg.SafeCopy()
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"logging": safe.Logging,
				"business": map[string]interface{}{
					"frontend_base_url":       safe.Security.FrontendBaseURL,
					"admin_frontend_base_url": safe.Security.AdminFrontendBaseURL,
					"admin_base_path":         config.NormalizeAdminBasePath(safe.Security.AdminBasePath),
				},
				"email":    safe.Email,
				"dingtalk": safe.DingTalk,
			},
		})
	}
}

func UpdateConfigHandler(cfg *config.Config, db *sql.DB, redisClient *redis.Client) http.HandlerFunc {
	_ = db
	_ = redisClient
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Logging *struct {
				EnableRequestBody  bool `json:"enableRequestBody"`
				EnableResponseBody bool `json:"enableResponseBody"`
				MaxBodySize        int  `json:"maxBodySize"`
			} `json:"logging,omitempty"`
			Email *struct {
				ProviderKey  string `json:"provider_key"`
				Enabled      bool   `json:"enabled"`
				Host         string `json:"host"`
				Port         int    `json:"port"`
				Username     string `json:"username"`
				Password     string `json:"password"`
				FromName     string `json:"from_name"`
				FromEmail    string `json:"from_email"`
				SecurityMode string `json:"security_mode"`
			} `json:"email,omitempty"`
			DingTalk *struct {
				Enabled     bool   `json:"enabled"`
				WebhookURL  string `json:"webhook_url"`
				Secret      string `json:"secret"`
				SignEnabled bool   `json:"sign_enabled"`
			} `json:"dingtalk,omitempty"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		if req.Logging != nil {
			cfg.Logging.EnableRequestBody = req.Logging.EnableRequestBody
			cfg.Logging.EnableResponseBody = req.Logging.EnableResponseBody
			if req.Logging.MaxBodySize > 0 {
				cfg.Logging.MaxBodySize = req.Logging.MaxBodySize
			}
		}
		if req.Email != nil {
			cfg.Email.ProviderKey = normalizeEmailProviderKey(req.Email.ProviderKey)
			cfg.Email.Enabled = req.Email.Enabled
			cfg.Email.Host = req.Email.Host
			if req.Email.Port > 0 {
				cfg.Email.Port = req.Email.Port
			}
			cfg.Email.Username = req.Email.Username
			cfg.Email.Password = mergeMaskedSecret(cfg.Email.Password, req.Email.Password)
			cfg.Email.FromName = req.Email.FromName
			cfg.Email.FromEmail = req.Email.FromEmail
			cfg.Email.SecurityMode = req.Email.SecurityMode
		}
		if req.DingTalk != nil {
			cfg.DingTalk.Enabled = req.DingTalk.Enabled
			cfg.DingTalk.WebhookURL = mergeMaskedSecret(cfg.DingTalk.WebhookURL, req.DingTalk.WebhookURL)
			cfg.DingTalk.Secret = mergeMaskedSecret(cfg.DingTalk.Secret, req.DingTalk.Secret)
			cfg.DingTalk.SignEnabled = req.DingTalk.SignEnabled
		}

		if err := SaveConfig("config.json", cfg); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "配置保存失败")
			return
		}

		safe := cfg.SafeCopy()
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"logging":  safe.Logging,
				"email":    safe.Email,
				"dingtalk": safe.DingTalk,
			},
		})
	}
}

func mergeMaskedSecret(existing string, incoming string) string {
	trimmed := strings.TrimSpace(incoming)
	if trimmed == "" || trimmed == "******" {
		return existing
	}
	return trimmed
}

func normalizeEmailProviderKey(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return config.DefaultEmailProviderKey
	}
	return trimmed
}

// 修复5：安全保存配置
func SaveConfig(filePath string, cfg *config.Config) error {
	// 创建副本避免修改原始配置
	saveCfg := *cfg
	saveCfg.Version = time.Now().Unix()
	// 保留已有加密密码（如果未修改）
	// if saveCfg.BasicAuth.Password == "" {
	// 	saveCfg.BasicAuth.Password = cfg.BasicAuth.Password
	// }
	data, err := json.MarshalIndent(saveCfg, "", "  ")
	if err != nil {
		return fmt.Errorf("配置序列化失败: %v", err)
	}
	return os.WriteFile(filePath, data, 0644)
}
