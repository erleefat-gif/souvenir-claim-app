package routes

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"souvenir-claim-app/internal/config"
	"souvenir-claim-app/internal/handlers"
	"souvenir-claim-app/internal/middleware"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/gorilla/csrf"
	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
)

func SetupRouter(
	cfg *config.Config,
	db *sql.DB,
	redisClient *redis.Client,
	store sessions.Store,
) *mux.Router {
	r := mux.NewRouter()
	adminBasePath := config.NormalizeAdminBasePath(cfg.Security.AdminBasePath)
	adminAccessGuard := middleware.AdminAccessGuard(cfg.Security.AdminAllowedCIDRs, cfg.Security.TrustedProxyCIDRs)

	// CSRF 中间件配置
	csrfOptions := []csrf.Option{
		csrf.Secure(cfg.Security.CookieSecure),
		csrf.Path("/"),
		csrf.HttpOnly(true), // 内部 Cookie 保持 HttpOnly 提高安全性
		csrf.SameSite(csrf.SameSiteLaxMode),
		csrf.RequestHeader("X-CSRF-Token"),
		csrf.ErrorHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			csrfErr := csrf.FailureReason(r)
			// 在控制台打印详细诊断信息
			fmt.Printf("[CSRF DEBUG] Failure: %v | Origin: %s | Referer: %s | X-CSRF-Token: %s | Remote: %s\n",
				csrfErr, r.Header.Get("Origin"), r.Header.Get("Referer"), r.Header.Get("X-CSRF-Token"), r.RemoteAddr)

			w.WriteHeader(http.StatusForbidden)
			fmt.Fprintf(w, "Forbidden - %v", csrfErr)
		})),
	}

	// 添加信任的域名，解决 "origin invalid" 报错
	trustedOrigins := make([]string, 0)
	rawOrigins := make([]string, 0)
	if len(cfg.Security.CORSAllowedOrigins) > 0 {
		rawOrigins = append(rawOrigins, cfg.Security.CORSAllowedOrigins...)
	}
	if cfg.Security.FrontendBaseURL != "" {
		rawOrigins = append(rawOrigins, cfg.Security.FrontendBaseURL)
	}
	if cfg.Security.AdminFrontendBaseURL != "" {
		rawOrigins = append(rawOrigins, cfg.Security.AdminFrontendBaseURL)
	}

	for _, raw := range rawOrigins {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if raw == "*" {
			continue
		}

		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			trustedOrigins = append(trustedOrigins, u.Host)
		} else {
			trustedOrigins = append(trustedOrigins, raw)
		}
	}

	if len(trustedOrigins) > 0 {
		csrfOptions = append(csrfOptions, csrf.TrustedOrigins(trustedOrigins))
	}

	csrfMiddleware := csrf.Protect([]byte(cfg.Session.Secret), csrfOptions...)

	// 下发可读 CSRF Cookie 的中间件
	csrfTokenExposer := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 将加密后的 Token 写入一个非 HttpOnly 的 Cookie，供前端 JS 读取
			http.SetCookie(w, &http.Cookie{
				Name:     "XSRF-TOKEN",
				Value:    csrf.Token(r),
				Path:     "/",
				HttpOnly: false,
				Secure:   cfg.Security.CookieSecure,
				SameSite: http.SameSiteLaxMode,
			})
			next.ServeHTTP(w, r)
		})
	}

	r.Use(middleware.CORS(cfg.Security.CORSAllowedOrigins))
	r.Use(middleware.TransportSecurity(middleware.TransportSecurityConfig{
		ForceHTTPS:        cfg.Security.ForceHTTPS,
		HSTSMaxAge:        cfg.Security.HSTSMaxAge,
		TrustedProxyCIDRs: cfg.Security.TrustedProxyCIDRs,
	}))
	r.Use(middleware.LoggingMiddleware(middleware.LogConfig{
		EnableRequestBody:  cfg.Logging.EnableRequestBody,
		EnableResponseBody: cfg.Logging.EnableResponseBody,
		MaxBodySize:        cfg.Logging.MaxBodySize,
	}))

	// 公共路由
	r.HandleFunc("/", handlers.RootHandler).Methods("GET")
	r.HandleFunc("/7.html", handlers.UserPageHandler("7.html")).Methods("GET")
	r.HandleFunc("/manual-form.html", handlers.LegacyUserEntryHandler("form")).Methods("GET")
	r.HandleFunc("/lottery.html", handlers.UserPageHandler("lottery.html")).Methods("GET")
	r.HandleFunc("/lottery-form.html", handlers.LegacyUserEntryHandler("draw")).Methods("GET")
	r.HandleFunc("/benefits.html", handlers.UserPageHandler("benefits.html")).Methods("GET")
	r.HandleFunc("/benefits-form.html", handlers.LegacyUserEntryHandler("form")).Methods("GET")
	r.HandleFunc("/weak-password-check.html", handlers.UserPageHandler("weak-password-check.html")).Methods("GET")
	r.HandleFunc("/weak-password-check2.html", handlers.LegacyUserEntryHandler("form")).Methods("GET")
	r.HandleFunc("/claim/{hash}", handlers.ClaimPageHandler(db)).Methods("GET")
	r.HandleFunc("/claim/{hash}/form", handlers.ClaimFormPageHandler(db)).Methods("GET")

	// 辅助函数：根据配置决定是否启用限流
	applyRateLimit := func(limit int, handler http.Handler) http.Handler {
		if !cfg.RateLimit.Enabled || limit <= 0 {
			return handler
		}
		return middleware.RateLimit(redisClient, limit, time.Minute)(handler)
	}

	// 数据操作接口 - 增加速率限制
	r.Handle("/api/token", applyRateLimit(cfg.RateLimit.TokenLimit, http.HandlerFunc(handlers.GenerateToken(redisClient)))).Methods("GET")
	r.Handle("/api/submit", applyRateLimit(cfg.RateLimit.SubmitLimit, http.HandlerFunc(handlers.SubmitHandler(db, redisClient, cfg)))).Methods("POST")

	r.HandleFunc("/api/secure/config", handlers.SecureTransportConfigHandler(cfg)).Methods("GET")
	r.HandleFunc("/api/lottery/config", handlers.LotteryConfigHandler(db)).Methods("GET")
	r.HandleFunc("/api/lottery/draw", handlers.LotteryDrawHandler(db)).Methods("POST")
	r.HandleFunc("/api/forms/runtime", handlers.FormRuntimeHandler(db, cfg)).Methods("GET")
	r.HandleFunc("/api/templates/runtime", handlers.TemplateRuntimeHandler(db, cfg)).Methods("GET")
	r.HandleFunc("/api/access-events", handlers.AccessEventHandler(db, cfg)).Methods("POST")
	r.HandleFunc("/api/activity-events", handlers.ActivityEventHandler(db)).Methods("POST")
	r.HandleFunc("/template-assets/{version_id:[0-9]+}/{asset:.*}", handlers.TemplatePublicAssetHandler(db)).Methods("GET")

	// 登录接口增加限流
	r.Handle(adminBasePath+"/login", adminAccessGuard(applyRateLimit(cfg.RateLimit.LoginLimit, csrfMiddleware(csrfTokenExposer(http.HandlerFunc(handlers.LoginPageHandler)))))).Methods("GET")
	r.Handle(adminBasePath+"/login", adminAccessGuard(applyRateLimit(cfg.RateLimit.LoginLimit, http.HandlerFunc(handlers.LoginHandler(cfg, store, db))))).Methods("POST")

	protected := r.PathPrefix(adminBasePath).Subrouter()
	protected.Use(adminAccessGuard)
	protected.Use(middleware.AuthRequired(store))
	protected.Use(csrfMiddleware)   // 校验 CSRF
	protected.Use(csrfTokenExposer) // 下发 Token 给前端 JS

	{
		protected.HandleFunc("", handlers.AdminDashboard).Methods("GET")
		protected.HandleFunc("/", handlers.AdminDashboard).Methods("GET")
		protected.HandleFunc("/logout", handlers.LogoutHandler(store)).Methods("POST")
		protected.HandleFunc("/templates", handlers.TemplateManagementHandler(db)).Methods("GET")
		protected.HandleFunc("/templates/upload", handlers.TemplateUploadHandler(db)).Methods("POST")
		protected.HandleFunc("/templates/{id:[0-9]+}", handlers.TemplateDetailHandler(db)).Methods("GET", "PUT", "DELETE")
		protected.HandleFunc("/templates/{id:[0-9]+}/versions", handlers.TemplateVersionsHandler(db)).Methods("GET")
		protected.HandleFunc("/templates/{id:[0-9]+}/versions/{version_id:[0-9]+}/publish", handlers.TemplateVersionPublishHandler(db)).Methods("POST")
		protected.HandleFunc("/templates/{id:[0-9]+}/versions/{version_id:[0-9]+}/archive", handlers.TemplateVersionArchiveHandler(db)).Methods("POST")
		protected.HandleFunc("/templates/{id:[0-9]+}/versions/{version_id:[0-9]+}/preview", handlers.TemplateVersionPreviewHandler(db)).Methods("GET")
		protected.HandleFunc("/templates/{id:[0-9]+}/versions/{version_id:[0-9]+}/download", handlers.TemplateVersionDownloadHandler(db)).Methods("GET")
		protected.HandleFunc("/templates/assets/{version_id:[0-9]+}/{asset:.*}", handlers.TemplateAdminAssetHandler(db)).Methods("GET")
		protected.HandleFunc("/submissions", handlers.SubmissionListHandler(db)).Methods("GET")
		protected.HandleFunc("/submissions/stats", handlers.SubmissionStatsHandler(db)).Methods("GET")
		protected.HandleFunc("/submissions/export", handlers.SubmissionExportHandler(db)).Methods("GET")
		protected.HandleFunc("/submissions/batch-update", handlers.SubmissionBatchUpdateHandler(db)).Methods("POST")
		protected.HandleFunc("/submissions/batch-delete", handlers.SubmissionBatchDeleteHandler(db)).Methods("POST")
		protected.HandleFunc("/submissions/{id}", handlers.SubmissionDetailHandler(db)).Methods("GET", "PUT", "DELETE")
		protected.HandleFunc("/submissions/{id}/workflow", handlers.SubmissionWorkflowHandler(db)).Methods("PUT")
		protected.HandleFunc("/submissions/{id}/notes", handlers.SubmissionNotesHandler(db)).Methods("POST")
		protected.HandleFunc("/submissions/{id}/tags", handlers.SubmissionTagsHandler(db)).Methods("POST")
		protected.HandleFunc("/activities", handlers.ActivityManagementHandler(db)).Methods("GET", "POST")
		protected.HandleFunc("/activities/{id}", handlers.ActivityDetailHandler(db)).Methods("GET", "PUT")
		protected.HandleFunc("/activities/{id}/form", handlers.ActivityFormHandler(db)).Methods("GET", "PUT")
		protected.HandleFunc("/activities/{id}/delivery", handlers.ActivityDeliveryHandler(db)).Methods("GET", "PUT")
		protected.HandleFunc("/activities/{id}/delivery/recipients", handlers.ActivityDeliveryRecipientsHandler(db, cfg)).Methods("GET")
		protected.HandleFunc("/activities/{id}/delivery/recipients/manual", handlers.ActivityDeliveryManualRecipientHandler(db, cfg)).Methods("POST")
		protected.HandleFunc("/activities/{id}/delivery/recipients/bulk", handlers.ActivityDeliveryBulkRecipientsHandler(db)).Methods("POST")
		protected.HandleFunc("/activities/{id}/delivery/recipients/imported-users", handlers.ActivityDeliveryImportedUsersHandler(db)).Methods("POST")
		protected.HandleFunc("/activities/{id}/delivery/recipients/{recipient_id}/regenerate-link", handlers.ActivityDeliveryRecipientRegenerateLinkHandler(db, cfg)).Methods("POST")
		protected.HandleFunc("/activities/{id}/delivery/recipients/{recipient_id}", handlers.ActivityDeliveryRecipientDeleteHandler(db)).Methods("DELETE")
		protected.HandleFunc("/activities/{id}/delivery/test-send", handlers.ActivityDeliveryTestSendHandler(db, cfg)).Methods("POST")
		protected.HandleFunc("/activities/{id}/delivery/send", handlers.ActivityDeliverySendHandler(db, cfg, store)).Methods("POST")
		protected.HandleFunc("/activities/{id}/delivery/batches", handlers.ActivityDeliveryBatchesHandler(db)).Methods("GET")
		protected.HandleFunc("/activities/{id}/delivery/items", handlers.ActivityDeliveryItemsHandler(db)).Methods("GET")
		protected.HandleFunc("/activities/{id}/modules", handlers.ActivityModulesHandler(db)).Methods("GET")
		protected.HandleFunc("/activities/{id}/modules/{module_key}", handlers.ActivityModulesHandler(db)).Methods("PUT")
		protected.HandleFunc("/activities/{id}/insights", handlers.ActivityInsightsHandler(db)).Methods("GET")
		protected.HandleFunc("/access-analytics/links", handlers.AccessAnalyticsLinksHandler(db)).Methods("GET")
		protected.HandleFunc("/access-analytics/links/{hash}", handlers.AccessAnalyticsLinkDetailHandler(db)).Methods("GET")
		protected.HandleFunc("/access-analytics/links/{hash}/by-ip", handlers.AccessAnalyticsLinkByIPHandler(db)).Methods("GET")
		protected.HandleFunc("/access-analytics/links/{hash}/by-device", handlers.AccessAnalyticsLinkByDeviceHandler(db)).Methods("GET")
		protected.HandleFunc("/config", handlers.GetConfigHandler(cfg)).Methods("GET")
		protected.HandleFunc("/config", handlers.UpdateConfigHandler(cfg, db, redisClient)).Methods("POST")
		protected.HandleFunc("/config/delivery/test", handlers.EmailConfigTestHandler(cfg)).Methods("POST")
		protected.HandleFunc("/config/notifications/test", handlers.DingTalkConfigTestHandler(cfg)).Methods("POST")
		protected.HandleFunc("/health", handlers.HealthCheck(db, redisClient)).Methods("GET")
		protected.HandleFunc("/resource", handlers.GetResourceMetrics).Methods("GET")
		protected.HandleFunc("/import", handlers.ImportHandler(db, store)).Methods("POST")
		protected.HandleFunc("/links", handlers.GenerateLinkHandler(db, cfg)).Methods("POST")
		protected.HandleFunc("/links", handlers.GetLinksHandler(db, cfg)).Methods("GET")
		protected.HandleFunc("/links/{hash}", handlers.LinkDetailHandler(db, cfg)).Methods("GET", "PUT")
		protected.HandleFunc("/lottery/prizes", handlers.LotteryPrizeListHandler(db)).Methods("GET")
		protected.HandleFunc("/lottery/prizes", handlers.LotteryPrizeCreateHandler(db)).Methods("POST")
		protected.HandleFunc("/lottery/prizes/{id}", handlers.LotteryPrizeDetailHandler(db)).Methods("GET", "PUT")
		protected.HandleFunc("/links/{hash}", handlers.DeleteLinkHandler(db)).Methods("DELETE")
		protected.HandleFunc("/users", handlers.UserManagementHandler(db, store)).Methods("GET", "POST", "PUT")
		protected.HandleFunc("/users/{id}", handlers.UserManagementHandler(db, store)).Methods("DELETE")
	}

	// 静态文件服务（保持开放访问）
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/",
		http.FileServer(http.Dir("web/public/static"))))

	return r
}
