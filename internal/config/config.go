package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
)

type Config struct {
	Mysql     MysqlConfig     `json:"mysql"`
	Redis     RedisConfig     `json:"redis"`
	Session   SessionConfig   `json:"session"`
	Admin     AdminConfig     `json:"admin"`
	Logging   Logging         `json:"logging"`
	BasicAuth BasicAuth       `json:"basic_auth"`
	Security  Security        `json:"security"`
	RateLimit RateLimitConfig `json:"rate_limit"`
	Email     EmailConfig     `json:"email"`
	DingTalk  DingTalkConfig  `json:"dingtalk"`
	Version   int64           `json:"version"`
}

type RateLimitConfig struct {
	Enabled     bool `json:"enabled"`
	SubmitLimit int  `json:"submitLimit"` // per minute
	TokenLimit  int  `json:"tokenLimit"`  // per minute
	LoginLimit  int  `json:"loginLimit"`  // per minute
}

type MysqlConfig struct {
	Host     string `json:"host"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
}
type Logging struct {
	EnableRequestBody  bool `json:"enableRequestBody"`
	EnableResponseBody bool `json:"enableResponseBody"`
	MaxBodySize        int  `json:"maxBodySize"` // 单位：KB
}

type RedisConfig struct {
	Addr     string `json:"addr"`
	Password string `json:"password"`
}

type SessionConfig struct {
	Secret string `json:"secret"`
}

type AdminConfig struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type BasicAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type Security struct {
	SubmissionEncryptionKey string   `json:"-"`
	TransportPrivateKeyPEM  string   `json:"-"`
	FrontendBaseURL         string   `json:"frontendBaseUrl,omitempty"`
	AdminFrontendBaseURL    string   `json:"adminFrontendBaseUrl,omitempty"`
	AdminBasePath           string   `json:"adminBasePath,omitempty"`
	CORSAllowedOrigins      []string `json:"corsAllowedOrigins,omitempty"`
	AdminAllowedCIDRs       []string `json:"adminAllowedCIDRs,omitempty"`
	TrustedProxyCIDRs       []string `json:"trustedProxyCIDRs,omitempty"`
	CookieSecure            bool     `json:"cookieSecure,omitempty"`
	CookieDomain            string   `json:"cookieDomain,omitempty"`
	CookieSameSite          string   `json:"cookieSameSite,omitempty"`
	ForceHTTPS              bool     `json:"forceHttps,omitempty"`
	HSTSMaxAge              int      `json:"hstsMaxAge,omitempty"`
	AllowPlaintextSubmit    bool     `json:"allowPlaintextSubmit,omitempty"`
}

type EmailConfig struct {
	ProviderKey  string `json:"provider_key"`
	Enabled      bool   `json:"enabled"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	FromName     string `json:"from_name"`
	FromEmail    string `json:"from_email"`
	SecurityMode string `json:"security_mode"`
}

type DingTalkConfig struct {
	Enabled     bool   `json:"enabled"`
	WebhookURL  string `json:"webhook_url"`
	Secret      string `json:"secret"`
	SignEnabled bool   `json:"sign_enabled"`
}

const DefaultAdminBasePath = "/admin"
const DefaultEmailProviderKey = "custom"

func LoadConfig(filePath string) (*Config, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("config load failed: %v", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config parse failed: %v", err)
	}

	if value := strings.TrimSpace(os.Getenv("SUBMISSION_ENCRYPTION_KEY")); value != "" {
		cfg.Security.SubmissionEncryptionKey = value
	}
	if value := strings.TrimSpace(os.Getenv("TRANSPORT_PRIVATE_KEY_PEM")); value != "" {
		cfg.Security.TransportPrivateKeyPEM = strings.ReplaceAll(value, `\n`, "\n")
	}
	if value := strings.TrimSpace(os.Getenv("FRONTEND_BASE_URL")); value != "" {
		cfg.Security.FrontendBaseURL = value
	}
	if value := strings.TrimSpace(os.Getenv("ADMIN_FRONTEND_BASE_URL")); value != "" {
		cfg.Security.AdminFrontendBaseURL = value
	}
	if value := strings.TrimSpace(os.Getenv("ADMIN_BASE_PATH")); value != "" {
		cfg.Security.AdminBasePath = value
	}
	if value := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); value != "" {
		cfg.Security.CORSAllowedOrigins = splitCommaList(value)
	}
	if value := strings.TrimSpace(os.Getenv("ADMIN_ALLOWED_CIDRS")); value != "" {
		cfg.Security.AdminAllowedCIDRs = splitCommaList(value)
	}
	if value := strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")); value != "" {
		cfg.Security.TrustedProxyCIDRs = splitCommaList(value)
	}
	if value := strings.TrimSpace(os.Getenv("COOKIE_SECURE")); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.Security.CookieSecure = parsed
		}
	}
	if value := strings.TrimSpace(os.Getenv("COOKIE_DOMAIN")); value != "" {
		cfg.Security.CookieDomain = value
	}
	if value := strings.TrimSpace(os.Getenv("COOKIE_SAME_SITE")); value != "" {
		cfg.Security.CookieSameSite = value
	}
	if value := strings.TrimSpace(os.Getenv("FORCE_HTTPS")); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.Security.ForceHTTPS = parsed
		}
	}
	if value := strings.TrimSpace(os.Getenv("HSTS_MAX_AGE")); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed >= 0 {
			cfg.Security.HSTSMaxAge = parsed
		}
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_ENABLED")); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.Email.Enabled = parsed
		}
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_PROVIDER_KEY")); value != "" {
		cfg.Email.ProviderKey = normalizeEmailProviderKey(value)
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_HOST")); value != "" {
		cfg.Email.Host = value
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_PORT")); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			cfg.Email.Port = parsed
		}
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_USERNAME")); value != "" {
		cfg.Email.Username = value
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_PASSWORD")); value != "" {
		cfg.Email.Password = value
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_FROM_NAME")); value != "" {
		cfg.Email.FromName = value
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_FROM_EMAIL")); value != "" {
		cfg.Email.FromEmail = value
	}
	if value := strings.TrimSpace(os.Getenv("EMAIL_SECURITY_MODE")); value != "" {
		cfg.Email.SecurityMode = value
	}
	if value := strings.TrimSpace(os.Getenv("DINGTALK_ENABLED")); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.DingTalk.Enabled = parsed
		}
	}
	if value := strings.TrimSpace(os.Getenv("DINGTALK_WEBHOOK_URL")); value != "" {
		cfg.DingTalk.WebhookURL = value
	}
	if value := strings.TrimSpace(os.Getenv("DINGTALK_SECRET")); value != "" {
		cfg.DingTalk.Secret = value
	}
	if value := strings.TrimSpace(os.Getenv("DINGTALK_SIGN_ENABLED")); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.DingTalk.SignEnabled = parsed
		}
	}

	if cfg.Email.Port < 1 {
		cfg.Email.Port = 25
	}
	if strings.TrimSpace(cfg.Email.SecurityMode) == "" {
		cfg.Email.SecurityMode = "starttls"
	}
	cfg.Email.ProviderKey = normalizeEmailProviderKey(cfg.Email.ProviderKey)

	return &cfg, nil
}

func (c *Config) SafeCopy() *Config {
	safe := *c
	safe.Mysql.Password = "******"
	safe.Redis.Password = "******"
	safe.Session.Secret = "******"
	safe.Admin.Password = "******"
	safe.BasicAuth.Password = "******"
	safe.Security.SubmissionEncryptionKey = ""
	safe.Security.TransportPrivateKeyPEM = ""
	safe.Email.Password = "******"
	if strings.TrimSpace(safe.DingTalk.WebhookURL) != "" {
		safe.DingTalk.WebhookURL = "******"
	}
	if strings.TrimSpace(safe.DingTalk.Secret) != "" {
		safe.DingTalk.Secret = "******"
	}
	return &safe
}

func NormalizeAdminBasePath(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return DefaultAdminBasePath
	}

	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}

	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == "/" {
		return DefaultAdminBasePath
	}

	return strings.TrimRight(cleaned, "/")
}

func splitCommaList(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func normalizeEmailProviderKey(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return DefaultEmailProviderKey
	}
	return trimmed
}
