package handlers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"souvenir-claim-app/internal/config"
	appsession "souvenir-claim-app/internal/session"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
)

const (
	emailSecurityModeNone     = "none"
	emailSecurityModeStartTLS = "starttls"
	emailSecurityModeSSL      = "ssl"

	deliveryRecipientSourceManual       = "manual"
	deliveryRecipientSourceImportedUser = "imported_user"
	deliveryRecipientSourceLegacyLink   = "legacy_link"

	mailSendBatchStatusQueued        = "queued"
	mailSendBatchStatusSending       = "sending"
	mailSendBatchStatusCompleted     = "completed"
	mailSendBatchStatusPartialFailed = "partial_failed"
	mailSendBatchStatusFailed        = "failed"

	mailSendItemStatusQueued  = "queued"
	mailSendItemStatusSent    = "sent"
	mailSendItemStatusFailed  = "failed"
	mailSendItemStatusSkipped = "skipped"
)

var (
	deliveryWorkerOnce     sync.Once
	htmlTagPattern         = regexp.MustCompile(`(?is)<[^>]+>`)
	htmlBlockTagPattern    = regexp.MustCompile(`(?is)</?(p|div|br|li|tr|td|th|h[1-6])[^>]*>`)
	deliveryTemplateTokens = []string{
		"{{activity_title}}",
		"{{user_name}}",
		"{{user_email}}",
		"{{department}}",
		"{{link}}",
		"{{link_hash}}",
		"{{expire_at}}",
	}
)

type activityDeliverySettingsRecord struct {
	ID                 int
	ActivityID         int
	Enabled            bool
	SubjectTemplate    string
	HTMLTemplate       string
	NotifyOnFirstClick bool
	NotifyOnSubmit     bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type activityDeliveryPayload struct {
	Enabled            bool   `json:"enabled"`
	SubjectTemplate    string `json:"subject_template"`
	HTMLTemplate       string `json:"html_template"`
	NotifyOnFirstClick bool   `json:"notify_on_first_click"`
	NotifyOnSubmit     bool   `json:"notify_on_submit"`
}

type mailSendBatchRecord struct {
	ID             int
	ActivityID     int
	CreatedByName  string
	Status         string
	RequestedTotal int
	QueuedTotal    int
	SuccessTotal   int
	FailedTotal    int
	SkippedTotal   int
	StartedAt      sql.NullTime
	FinishedAt     sql.NullTime
	LastError      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type mailSendItemRecord struct {
	ID                   int
	BatchID              int
	ActivityID           int
	GeneratedLinkID      int
	UserID               int
	DeliveryRecipientID  int
	RecipientEmail       string
	RecipientName        string
	RecipientDepartment  string
	SubjectRendered      string
	HTMLRendered         string
	TextRendered         string
	SendStatus           string
	ProviderMessageID    string
	SentAt               sql.NullTime
	ErrorMessage         string
	ClickCount           int
	FirstClickedAt       sql.NullTime
	LastClickedAt        sql.NullTime
	SubmitCount          int
	FirstSubmittedAt     sql.NullTime
	LastSubmittedAt      sql.NullTime
	FirstClickNotifiedAt sql.NullTime
	LastSubmitNotifiedAt sql.NullTime
	CreatedAt            time.Time
	UpdatedAt            time.Time
	LinkHash             string
	PageTemplate         string
	UserName             string
	Department           string
}

type activityDeliverySummary struct {
	PlannedTotal        int     `json:"planned_total"`
	SuccessTotal        int     `json:"success_total"`
	FailedTotal         int     `json:"failed_total"`
	SkippedTotal        int     `json:"skipped_total"`
	ClickedRecipients   int     `json:"clicked_recipients"`
	ClickTotal          int     `json:"click_total"`
	SubmittedRecipients int     `json:"submitted_recipients"`
	SubmitTotal         int     `json:"submit_total"`
	ClickRate           float64 `json:"click_rate"`
	SubmitRate          float64 `json:"submit_rate"`
}

type deliveryRecipientRecord struct {
	RecipientID        int
	ActivityID         int
	SourceType         string
	ImportedUserID     int
	LinkID             int
	UserID             int
	Hash               string
	Expiration         time.Time
	IsUsed             bool
	IsPaused           bool
	IsDeleted          bool
	MaxSubmissions     int
	SubmissionCount    int
	PageTemplate       string
	Username           string
	Email              string
	Department         string
	LatestItemID       sql.NullInt64
	LatestSendStatus   sql.NullString
	LatestClickCount   sql.NullInt64
	LatestSubmitCount  sql.NullInt64
	LatestSentAt       sql.NullTime
	LatestErrorMessage sql.NullString
}

func StartMailDeliveryWorker(cfg *config.Config, db *sql.DB) {
	if cfg == nil || db == nil {
		return
	}

	deliveryWorkerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()

			process := func() {
				if err := processQueuedMailBatches(context.Background(), db, cfg); err != nil {
					log.Printf("mail delivery worker error: %v", err)
				}
			}

			process()
			for range ticker.C {
				process()
			}
		}()
	})
}

func ActivityDeliveryHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activityID, err := parsePositiveIntStrict(mux.Vars(r)["id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
			return
		}

		activity, found, err := getActivityByID(r.Context(), db, activityID, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动详情加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		switch r.Method {
		case http.MethodGet:
			settings, err := ensureActivityDeliverySettings(r.Context(), db, activity)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动投放配置加载失败")
				return
			}
			summary, err := loadActivityDeliverySummary(r.Context(), db, activity.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动投放结果加载失败")
				return
			}
			recipients, err := loadDeliveryRecipientsByActivity(r.Context(), db, activity.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "投放对象统计加载失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"activity":           serializeActivitySummary(time.Now(), activity),
					"settings":           serializeActivityDeliverySettings(settings),
					"summary":            summary,
					"recipient_summary":  buildDeliveryRecipientStats(recipients),
					"template_variables": deliveryTemplateTokens,
				},
			})
		case http.MethodPut:
			var payload activityDeliveryPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}

			settings, err := saveActivityDeliverySettings(r.Context(), db, activity, payload)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			summary, err := loadActivityDeliverySummary(r.Context(), db, activity.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动投放结果加载失败")
				return
			}
			recipients, err := loadDeliveryRecipientsByActivity(r.Context(), db, activity.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "投放对象统计加载失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"activity":           serializeActivitySummary(time.Now(), activity),
					"settings":           serializeActivityDeliverySettings(settings),
					"summary":            summary,
					"recipient_summary":  buildDeliveryRecipientStats(recipients),
					"template_variables": deliveryTemplateTokens,
				},
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func ActivityDeliveryTestSendHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cfg == nil {
			writeJSONError(w, http.StatusInternalServerError, "系统配置不可用")
			return
		}
		if err := validateEmailConfig(cfg.Email); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		activityID, err := parsePositiveIntStrict(mux.Vars(r)["id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
			return
		}
		activity, found, err := getActivityByID(r.Context(), db, activityID, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动详情加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		var req struct {
			RecipientEmail string `json:"recipient_email"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}
		recipient := strings.TrimSpace(req.RecipientEmail)
		if !isValidEmailAddress(recipient) {
			writeJSONError(w, http.StatusBadRequest, "请填写有效的测试邮箱")
			return
		}

		settings, err := ensureActivityDeliverySettings(r.Context(), db, activity)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动投放配置加载失败")
			return
		}
		recipientData, err := loadActivityDeliveryTestRecipient(r.Context(), db, activity)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "测试投放数据加载失败")
			return
		}

		linkURL := claimFrontendURL(publicFrontendBaseURL(r, cfg), recipientData.PageTemplate, recipientData.Hash, false)
		if strings.TrimSpace(linkURL) == "" {
			linkURL = fmt.Sprintf("https://example.invalid/claim/%s", recipientData.Hash)
		}

		subject, htmlBody, textBody := renderActivityDeliveryMessage(activity, settings, recipientData, linkURL)
		messageID, err := sendSMTPMail(cfg.Email, recipient, subject, htmlBody, textBody)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("测试邮件发送失败：%v", err))
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"recipient_email":     recipient,
				"provider_message_id": messageID,
			},
		})
	}
}

func ActivityDeliverySendHandler(db *sql.DB, cfg *config.Config, store sessions.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cfg == nil {
			writeJSONError(w, http.StatusInternalServerError, "系统配置不可用")
			return
		}
		if err := validateEmailConfig(cfg.Email); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		activityID, err := parsePositiveIntStrict(mux.Vars(r)["id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
			return
		}
		activity, found, err := getActivityByID(r.Context(), db, activityID, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动详情加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}
		if active, code, _ := resolveActivityAvailability(time.Now(), activity); !active {
			writeJSONError(w, httpStatusForActivityState(code), activityAccessErrorMessage(code, activity))
			return
		}

		settings, err := ensureActivityDeliverySettings(r.Context(), db, activity)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动投放配置加载失败")
			return
		}
		if !settings.Enabled {
			writeJSONError(w, http.StatusBadRequest, "请先启用当前活动的邮件投放")
			return
		}
		if err := validateActivityDeliverySettings(settings); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		session, err := appsession.Get(store, r)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "会话初始化失败")
			return
		}
		createdBy := strings.TrimSpace(fmt.Sprint(session.Values["username"]))
		if createdBy == "" {
			createdBy = strings.TrimSpace(cfg.Admin.Username)
		}

		baseURL := publicFrontendBaseURL(r, cfg)
		batch, summary, err := enqueueActivityMailBatch(r.Context(), db, activity, settings, baseURL, createdBy)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"batch":   serializeMailSendBatch(batch),
				"summary": summary,
			},
		})
	}
}

func ActivityDeliveryBatchesHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activityID, err := parsePositiveIntStrict(mux.Vars(r)["id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
			return
		}

		if _, found, err := getActivityByID(r.Context(), db, activityID, false); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动详情加载失败")
			return
		} else if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		list, err := loadActivityMailSendBatches(r.Context(), db, activityID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "发送批次加载失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"list": list,
			},
		})
	}
}

func ActivityDeliveryItemsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activityID, err := parsePositiveIntStrict(mux.Vars(r)["id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
			return
		}

		if _, found, err := getActivityByID(r.Context(), db, activityID, false); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动详情加载失败")
			return
		} else if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		batchID := parsePositiveInt(r.URL.Query().Get("batch_id"), 0)
		list, err := loadActivityMailSendItems(r.Context(), db, activityID, batchID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "发送明细加载失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"list": list,
			},
		})
	}
}

func EmailConfigTestHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cfg == nil {
			writeJSONError(w, http.StatusInternalServerError, "系统配置不可用")
			return
		}
		var req struct {
			RecipientEmail string `json:"recipient_email"`
			Email          *struct {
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
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}
		recipient := strings.TrimSpace(req.RecipientEmail)
		if !isValidEmailAddress(recipient) {
			writeJSONError(w, http.StatusBadRequest, "请填写有效的测试邮箱")
			return
		}

		testConfig := cfg.Email
		if req.Email != nil {
			testConfig = config.EmailConfig{
				ProviderKey:  normalizeEmailProviderKey(req.Email.ProviderKey),
				Enabled:      req.Email.Enabled,
				Host:         strings.TrimSpace(req.Email.Host),
				Port:         req.Email.Port,
				Username:     strings.TrimSpace(req.Email.Username),
				Password:     mergeMaskedSecret(cfg.Email.Password, req.Email.Password),
				FromName:     strings.TrimSpace(req.Email.FromName),
				FromEmail:    strings.TrimSpace(req.Email.FromEmail),
				SecurityMode: strings.TrimSpace(req.Email.SecurityMode),
			}
		}
		if err := validateEmailConfig(testConfig); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		subject := "钓鱼演练系统 SMTP 测试邮件"
		htmlBody := "<p>这是一封来自钓鱼演练系统的 SMTP 测试邮件。</p><p>如果你能看到这封邮件，说明当前 SMTP 配置可用。</p>"
		textBody := "这是一封来自钓鱼演练系统的 SMTP 测试邮件。如果你能看到这封邮件，说明当前 SMTP 配置可用。"
		messageID, err := sendSMTPMail(testConfig, recipient, subject, htmlBody, textBody)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("测试邮件发送失败：%v", err))
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"recipient_email":     recipient,
				"provider_message_id": messageID,
			},
		})
	}
}

func DingTalkConfigTestHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cfg == nil {
			writeJSONError(w, http.StatusInternalServerError, "系统配置不可用")
			return
		}
		if err := validateDingTalkConfig(cfg.DingTalk); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		var req struct {
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}
		content := strings.TrimSpace(req.Message)
		if content == "" {
			content = "这是一条来自钓鱼演练系统的钉钉测试通知。"
		}

		if err := sendDingTalkMarkdown(context.Background(), cfg.DingTalk, "钉钉测试通知", content); err != nil {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("测试通知发送失败：%v", err))
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
		})
	}
}

func ensureActivityDeliverySettings(ctx context.Context, executor formQueryExecutor, activity activityRecord) (activityDeliverySettingsRecord, error) {
	defaultSettings := defaultActivityDeliverySettings(activity)
	if _, err := executor.ExecContext(
		ctx,
		`INSERT INTO activity_delivery_settings
			(activity_id, enabled, subject_template, html_template, notify_on_first_click, notify_on_submit)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE activity_id = VALUES(activity_id)`,
		activity.ID,
		defaultSettings.Enabled,
		defaultSettings.SubjectTemplate,
		defaultSettings.HTMLTemplate,
		defaultSettings.NotifyOnFirstClick,
		defaultSettings.NotifyOnSubmit,
	); err != nil {
		return activityDeliverySettingsRecord{}, err
	}
	return getActivityDeliverySettings(ctx, executor, activity.ID)
}

func getActivityDeliverySettings(ctx context.Context, queryer formQueryer, activityID int) (activityDeliverySettingsRecord, error) {
	var record activityDeliverySettingsRecord
	err := queryer.QueryRowContext(
		ctx,
		`SELECT id, activity_id, enabled, COALESCE(subject_template, ''), COALESCE(html_template, ''), notify_on_first_click, notify_on_submit, created_at, updated_at
		 FROM activity_delivery_settings
		 WHERE activity_id = ?
		 LIMIT 1`,
		activityID,
	).Scan(
		&record.ID,
		&record.ActivityID,
		&record.Enabled,
		&record.SubjectTemplate,
		&record.HTMLTemplate,
		&record.NotifyOnFirstClick,
		&record.NotifyOnSubmit,
		&record.CreatedAt,
		&record.UpdatedAt,
	)
	if err != nil {
		return activityDeliverySettingsRecord{}, err
	}
	record.SubjectTemplate = strings.TrimSpace(record.SubjectTemplate)
	record.HTMLTemplate = strings.TrimSpace(record.HTMLTemplate)
	return record, nil
}

func defaultActivityDeliverySettings(activity activityRecord) activityDeliverySettingsRecord {
	return activityDeliverySettingsRecord{
		ActivityID:         activity.ID,
		Enabled:            false,
		SubjectTemplate:    fmt.Sprintf("【安全演练】%s", "{{activity_title}}"),
		HTMLTemplate:       defaultActivityDeliveryHTMLTemplate(),
		NotifyOnFirstClick: true,
		NotifyOnSubmit:     true,
	}
}

func defaultActivityDeliveryHTMLTemplate() string {
	return strings.TrimSpace(`
<p>{{user_name}}，你好：</p>
<p>请配合完成本次 <strong>{{activity_title}}</strong> 相关确认。</p>
<p>你可以通过下面的专属入口查看详情：</p>
<p><a href="{{link}}" target="_blank" rel="noopener">{{link}}</a></p>
<p>链接标识：{{link_hash}}</p>
<p>有效期截至：{{expire_at}}</p>
<p style="color:#64748b;font-size:12px;">如无法打开，请联系管理员确认链接状态。</p>
`)
}

func validateActivityDeliverySettings(settings activityDeliverySettingsRecord) error {
	if strings.TrimSpace(settings.SubjectTemplate) == "" {
		return fmt.Errorf("请填写邮件主题模板")
	}
	if strings.TrimSpace(settings.HTMLTemplate) == "" {
		return fmt.Errorf("请填写邮件正文模板")
	}
	return nil
}

func saveActivityDeliverySettings(ctx context.Context, db *sql.DB, activity activityRecord, payload activityDeliveryPayload) (activityDeliverySettingsRecord, error) {
	settings, err := ensureActivityDeliverySettings(ctx, db, activity)
	if err != nil {
		return activityDeliverySettingsRecord{}, err
	}

	settings.Enabled = payload.Enabled
	if subject := strings.TrimSpace(payload.SubjectTemplate); subject != "" {
		settings.SubjectTemplate = subject
	}
	if htmlTemplate := strings.TrimSpace(payload.HTMLTemplate); htmlTemplate != "" {
		settings.HTMLTemplate = htmlTemplate
	}
	settings.NotifyOnFirstClick = payload.NotifyOnFirstClick
	settings.NotifyOnSubmit = payload.NotifyOnSubmit

	if err := validateActivityDeliverySettings(settings); err != nil {
		return activityDeliverySettingsRecord{}, err
	}

	if _, err := db.ExecContext(
		ctx,
		`UPDATE activity_delivery_settings
		 SET enabled = ?, subject_template = ?, html_template = ?, notify_on_first_click = ?, notify_on_submit = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE activity_id = ?`,
		settings.Enabled,
		settings.SubjectTemplate,
		settings.HTMLTemplate,
		settings.NotifyOnFirstClick,
		settings.NotifyOnSubmit,
		activity.ID,
	); err != nil {
		return activityDeliverySettingsRecord{}, err
	}
	return getActivityDeliverySettings(ctx, db, activity.ID)
}

func serializeActivityDeliverySettings(settings activityDeliverySettingsRecord) map[string]interface{} {
	return map[string]interface{}{
		"id":                    settings.ID,
		"activity_id":           settings.ActivityID,
		"enabled":               settings.Enabled,
		"subject_template":      settings.SubjectTemplate,
		"html_template":         settings.HTMLTemplate,
		"notify_on_first_click": settings.NotifyOnFirstClick,
		"notify_on_submit":      settings.NotifyOnSubmit,
		"updated_at":            settings.UpdatedAt.In(time.Local).Format(linkTimeLayout),
	}
}

func enqueueActivityMailBatch(ctx context.Context, db *sql.DB, activity activityRecord, settings activityDeliverySettingsRecord, baseURL string, createdBy string) (mailSendBatchRecord, activityDeliverySummary, error) {
	recipients, err := loadDeliveryRecipientsByActivity(ctx, db, activity.ID)
	if err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("投放对象加载失败")
	}
	if len(recipients) == 0 {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("当前活动还没有可用于投放的对象")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("投放批次初始化失败")
	}
	defer tx.Rollback()

	batchResult, err := tx.ExecContext(
		ctx,
		`INSERT INTO mail_send_batches
			(activity_id, created_by_name, status, requested_total, queued_total, success_total, failed_total, skipped_total, last_error)
		 VALUES (?, ?, ?, 0, 0, 0, 0, 0, NULL)`,
		activity.ID,
		nullIfEmpty(strings.TrimSpace(createdBy)),
		mailSendBatchStatusQueued,
	)
	if err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("投放批次创建失败")
	}
	batchID64, err := batchResult.LastInsertId()
	if err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("投放批次创建失败")
	}
	batchID := int(batchID64)

	requestedTotal := 0
	queuedTotal := 0
	skippedTotal := 0
	now := time.Now()
	for _, recipient := range recipients {
		requestedTotal++
		sendStatus := mailSendItemStatusQueued
		errorMessage := ""
		subjectRendered := ""
		htmlRendered := ""
		textRendered := ""

		if !isValidEmailAddress(recipient.Email) {
			sendStatus = mailSendItemStatusSkipped
			errorMessage = "用户邮箱无效"
		}
		if sendStatus == mailSendItemStatusQueued && recipient.IsDeleted {
			sendStatus = mailSendItemStatusSkipped
			errorMessage = "链接已删除"
		}
		if sendStatus == mailSendItemStatusQueued {
			linkActive, linkStatus, _, _, _ := resolveLinkStatus(
				now,
				recipient.Expiration,
				recipient.SubmissionCount,
				recipient.MaxSubmissions,
				recipient.IsUsed,
				recipient.IsPaused,
			)
			if !linkActive {
				sendStatus = mailSendItemStatusSkipped
				errorMessage = fmt.Sprintf("链接不可发送：%s", deliveryLinkStatusLabel(linkStatus))
			}
		}
		if sendStatus == mailSendItemStatusQueued {
			moduleEnabled, _, moduleErr := isActivityModuleEnabled(ctx, tx, activity.ID, recipient.PageTemplate)
			if moduleErr != nil {
				return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("活动模块校验失败")
			}
			if !moduleEnabled {
				sendStatus = mailSendItemStatusSkipped
				errorMessage = "对应页面模块未启用"
			}
		}

		if sendStatus == mailSendItemStatusQueued {
			linkURL := claimFrontendURL(baseURL, recipient.PageTemplate, recipient.Hash, false)
			subjectRendered, htmlRendered, textRendered = renderActivityDeliveryMessage(activity, settings, recipient, linkURL)
			queuedTotal++
		} else {
			skippedTotal++
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO mail_send_items
				(batch_id, activity_id, generated_link_id, user_id, delivery_recipient_id, recipient_email, recipient_name, recipient_department, subject_rendered, html_rendered, text_rendered, send_status, error_message)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			batchID,
			activity.ID,
			recipient.LinkID,
			nullIfZero(recipient.ImportedUserID),
			nullIfZero(recipient.RecipientID),
			nullIfEmpty(strings.TrimSpace(recipient.Email)),
			nullIfEmpty(strings.TrimSpace(recipient.Username)),
			nullIfEmpty(strings.TrimSpace(recipient.Department)),
			nullIfEmpty(subjectRendered),
			nullIfEmpty(htmlRendered),
			nullIfEmpty(textRendered),
			sendStatus,
			nullIfEmpty(errorMessage),
		); err != nil {
			return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("发送明细写入失败")
		}
	}

	if queuedTotal < 1 {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("没有可立即发送的有效对象，请检查邮箱、链接状态和活动模块配置")
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE mail_send_batches
		 SET requested_total = ?, queued_total = ?, skipped_total = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		requestedTotal,
		queuedTotal,
		skippedTotal,
		batchID,
	); err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("批次统计更新失败")
	}

	if err := tx.Commit(); err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("投放批次保存失败")
	}

	batch, err := getMailSendBatchByID(ctx, db, batchID)
	if err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("投放批次读取失败")
	}
	summary, err := loadActivityDeliverySummary(ctx, db, activity.ID)
	if err != nil {
		return mailSendBatchRecord{}, activityDeliverySummary{}, fmt.Errorf("活动投放结果加载失败")
	}
	return batch, summary, nil
}

func loadActivityDeliveryTestRecipient(ctx context.Context, db *sql.DB, activity activityRecord) (deliveryRecipientRecord, error) {
	recipients, err := loadDeliveryRecipientsByActivity(ctx, db, activity.ID)
	if err != nil {
		return deliveryRecipientRecord{}, err
	}
	for _, item := range recipients {
		if !item.IsDeleted {
			return item, nil
		}
	}
	return deliveryRecipientRecord{
		LinkID:         0,
		UserID:         0,
		Hash:           uuid.NewString(),
		Expiration:     time.Now().Add(48 * time.Hour),
		PageTemplate:   normalizePageTemplate(activity.PageTemplate),
		Username:       "测试用户",
		Email:          "",
		Department:     "安全演练",
		MaxSubmissions: activity.DefaultMaxSubmissions,
	}, nil
}

func renderActivityDeliveryMessage(activity activityRecord, settings activityDeliverySettingsRecord, recipient deliveryRecipientRecord, linkURL string) (string, string, string) {
	variables := map[string]string{
		"{{activity_title}}": strings.TrimSpace(activity.Title),
		"{{user_name}}":      strings.TrimSpace(recipient.Username),
		"{{user_email}}":     strings.TrimSpace(recipient.Email),
		"{{department}}":     strings.TrimSpace(recipient.Department),
		"{{link}}":           strings.TrimSpace(linkURL),
		"{{link_hash}}":      strings.TrimSpace(recipient.Hash),
		"{{expire_at}}":      recipient.Expiration.In(time.Local).Format(linkTimeLayout),
	}
	if variables["{{activity_title}}"] == "" {
		variables["{{activity_title}}"] = "安全演练通知"
	}
	if variables["{{user_name}}"] == "" {
		variables["{{user_name}}"] = "同事"
	}
	subject := renderDeliveryTemplate(settings.SubjectTemplate, variables)
	htmlBody := renderDeliveryTemplate(settings.HTMLTemplate, variables)
	textBody := htmlToPlainText(htmlBody)
	return subject, htmlBody, textBody
}

func renderDeliveryTemplate(source string, variables map[string]string) string {
	replacements := make([]string, 0, len(variables)*2)
	for _, token := range deliveryTemplateTokens {
		replacements = append(replacements, token, strings.TrimSpace(variables[token]))
	}
	rendered := strings.NewReplacer(replacements...).Replace(strings.TrimSpace(source))
	return strings.TrimSpace(rendered)
}

func htmlToPlainText(source string) string {
	text := strings.TrimSpace(source)
	if text == "" {
		return ""
	}
	text = htmlBlockTagPattern.ReplaceAllString(text, "\n")
	text = htmlTagPattern.ReplaceAllString(text, " ")
	text = html.UnescapeString(text)
	lines := strings.Split(text, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		normalized := strings.Join(strings.Fields(line), " ")
		if normalized != "" {
			cleaned = append(cleaned, normalized)
		}
	}
	return strings.Join(cleaned, "\n")
}

func validateEmailConfig(cfg config.EmailConfig) error {
	if !cfg.Enabled {
		return fmt.Errorf("请先启用 SMTP 配置")
	}
	if strings.TrimSpace(cfg.Host) == "" {
		return fmt.Errorf("请填写 SMTP 主机地址")
	}
	if cfg.Port < 1 {
		return fmt.Errorf("请填写有效的 SMTP 端口")
	}
	if strings.TrimSpace(cfg.Username) == "" {
		return fmt.Errorf("请填写 SMTP 用户名（多数服务商需要填写完整邮箱地址）")
	}
	if strings.TrimSpace(cfg.Password) == "" {
		return fmt.Errorf("请填写 SMTP 授权码 / 安全码 / 独立密码")
	}
	if !isValidEmailAddress(cfg.FromEmail) {
		return fmt.Errorf("请填写有效的发件人邮箱")
	}
	if _, err := normalizeEmailSecurityMode(cfg.SecurityMode); err != nil {
		return err
	}
	return nil
}

func validateDingTalkConfig(cfg config.DingTalkConfig) error {
	if !cfg.Enabled {
		return fmt.Errorf("请先启用钉钉机器人配置")
	}
	if strings.TrimSpace(cfg.WebhookURL) == "" {
		return fmt.Errorf("请填写钉钉机器人 Webhook")
	}
	return nil
}

func normalizeEmailSecurityMode(value string) (string, error) {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "", emailSecurityModeStartTLS:
		return emailSecurityModeStartTLS, nil
	case emailSecurityModeNone:
		return emailSecurityModeNone, nil
	case emailSecurityModeSSL:
		return emailSecurityModeSSL, nil
	default:
		return "", fmt.Errorf("SMTP 加密方式仅支持 none / starttls / ssl")
	}
}

func isValidEmailAddress(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	_, err := mail.ParseAddress(trimmed)
	return err == nil
}

func sendSMTPMail(cfg config.EmailConfig, recipient, subject, htmlBody, textBody string) (string, error) {
	mode, err := normalizeEmailSecurityMode(cfg.SecurityMode)
	if err != nil {
		return "", err
	}

	fromName := strings.TrimSpace(cfg.FromName)
	fromEmail := strings.TrimSpace(cfg.FromEmail)
	messageID := fmt.Sprintf("<%s@%s>", uuid.NewString(), sanitizeMailHost(cfg.Host))
	message, err := buildSMTPMessage(fromName, fromEmail, recipient, subject, htmlBody, textBody, messageID)
	if err != nil {
		return "", err
	}

	addr := fmt.Sprintf("%s:%d", strings.TrimSpace(cfg.Host), cfg.Port)
	if mode == emailSecurityModeSSL {
		if err := sendSMTPMailWithSSL(addr, cfg, recipient, message); err != nil {
			return "", err
		}
		return messageID, nil
	}
	if err := sendSMTPMailWithClient(addr, cfg, recipient, message, mode == emailSecurityModeStartTLS); err != nil {
		return "", err
	}
	return messageID, nil
}

func buildSMTPMessage(fromName, fromEmail, recipient, subject, htmlBody, textBody, messageID string) ([]byte, error) {
	var buffer bytes.Buffer
	boundary := fmt.Sprintf("mixed-%d", time.Now().UnixNano())
	if _, err := fmt.Fprintf(&buffer, "From: %s\r\n", (&mail.Address{Name: fromName, Address: fromEmail}).String()); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(&buffer, "To: %s\r\n", recipient); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(&buffer, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject)); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(&buffer, "MIME-Version: 1.0\r\n"); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(&buffer, "Message-ID: %s\r\n", messageID); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(&buffer, "Date: %s\r\n", time.Now().Format(time.RFC1123Z)); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(&buffer, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary); err != nil {
		return nil, err
	}

	parts := []struct {
		contentType string
		body        string
	}{
		{contentType: `text/plain; charset="utf-8"`, body: textBody},
		{contentType: `text/html; charset="utf-8"`, body: htmlBody},
	}
	for _, part := range parts {
		if _, err := fmt.Fprintf(&buffer, "--%s\r\n", boundary); err != nil {
			return nil, err
		}
		if _, err := fmt.Fprintf(&buffer, "Content-Type: %s\r\n", part.contentType); err != nil {
			return nil, err
		}
		if _, err := fmt.Fprintf(&buffer, "Content-Transfer-Encoding: 8bit\r\n\r\n"); err != nil {
			return nil, err
		}
		if _, err := buffer.WriteString(part.body); err != nil {
			return nil, err
		}
		if _, err := buffer.WriteString("\r\n"); err != nil {
			return nil, err
		}
	}
	if _, err := fmt.Fprintf(&buffer, "--%s--\r\n", boundary); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func sendSMTPMailWithClient(addr string, cfg config.EmailConfig, recipient string, message []byte, useStartTLS bool) error {
	client, err := smtp.Dial(addr)
	if err != nil {
		return err
	}
	defer client.Close()

	if useStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP 服务未开启 STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{
			ServerName: strings.TrimSpace(cfg.Host),
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return err
		}
	}

	if err := smtpClientAuth(client, cfg); err != nil {
		return err
	}
	return writeSMTPMessage(client, cfg.FromEmail, recipient, message)
}

func sendSMTPMailWithSSL(addr string, cfg config.EmailConfig, recipient string, message []byte) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{
		ServerName: strings.TrimSpace(cfg.Host),
		MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		return err
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, strings.TrimSpace(cfg.Host))
	if err != nil {
		return err
	}
	defer client.Close()

	if err := smtpClientAuth(client, cfg); err != nil {
		return err
	}
	return writeSMTPMessage(client, cfg.FromEmail, recipient, message)
}

func smtpClientAuth(client *smtp.Client, cfg config.EmailConfig) error {
	username := strings.TrimSpace(cfg.Username)
	password := strings.TrimSpace(cfg.Password)
	if username == "" || password == "" {
		return nil
	}
	if ok, _ := client.Extension("AUTH"); !ok {
		return fmt.Errorf("SMTP 服务未开启 AUTH")
	}
	auth := smtp.PlainAuth("", username, password, strings.TrimSpace(cfg.Host))
	return client.Auth(auth)
}

func writeSMTPMessage(client *smtp.Client, fromEmail string, recipient string, message []byte) error {
	if err := client.Mail(strings.TrimSpace(fromEmail)); err != nil {
		return err
	}
	if err := client.Rcpt(strings.TrimSpace(recipient)); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func sanitizeMailHost(host string) string {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return "local"
	}
	return strings.NewReplacer(":", "-", "/", "-", "\\", "-").Replace(trimmed)
}

func sendDingTalkMarkdown(ctx context.Context, cfg config.DingTalkConfig, title string, body string) error {
	if err := validateDingTalkConfig(cfg); err != nil {
		return err
	}

	webhookURL, err := buildDingTalkWebhookURL(cfg)
	if err != nil {
		return err
	}
	payload := map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": strings.TrimSpace(title),
			"text":  strings.TrimSpace(body),
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		content, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("钉钉接口返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(content)))
	}

	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err == nil && result.ErrCode != 0 {
		return fmt.Errorf("钉钉接口返回错误：%s", strings.TrimSpace(result.ErrMsg))
	}
	return nil
}

func buildDingTalkWebhookURL(cfg config.DingTalkConfig) (string, error) {
	return buildDingTalkWebhookURLAt(cfg, time.Now().UnixMilli())
}

func buildDingTalkWebhookURLAt(cfg config.DingTalkConfig, timestampMillis int64) (string, error) {
	webhookURL := strings.TrimSpace(cfg.WebhookURL)
	if webhookURL == "" {
		return "", fmt.Errorf("钉钉机器人 Webhook 不能为空")
	}
	if !cfg.SignEnabled || strings.TrimSpace(cfg.Secret) == "" {
		return webhookURL, nil
	}

	timestamp := strconv.FormatInt(timestampMillis, 10)
	stringToSign := timestamp + "\n" + strings.TrimSpace(cfg.Secret)
	mac := hmac.New(sha256.New, []byte(strings.TrimSpace(cfg.Secret)))
	_, _ = mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	parsed, err := url.Parse(webhookURL)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("timestamp", timestamp)
	query.Set("sign", signature)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func getMailSendBatchByID(ctx context.Context, queryer formQueryer, batchID int) (mailSendBatchRecord, error) {
	var record mailSendBatchRecord
	err := queryer.QueryRowContext(
		ctx,
		`SELECT id, activity_id, COALESCE(created_by_name, ''), status, requested_total, queued_total, success_total, failed_total, skipped_total, started_at, finished_at, COALESCE(last_error, ''), created_at, updated_at
		 FROM mail_send_batches
		 WHERE id = ?
		 LIMIT 1`,
		batchID,
	).Scan(
		&record.ID,
		&record.ActivityID,
		&record.CreatedByName,
		&record.Status,
		&record.RequestedTotal,
		&record.QueuedTotal,
		&record.SuccessTotal,
		&record.FailedTotal,
		&record.SkippedTotal,
		&record.StartedAt,
		&record.FinishedAt,
		&record.LastError,
		&record.CreatedAt,
		&record.UpdatedAt,
	)
	return record, err
}

func loadActivityMailSendBatches(ctx context.Context, db *sql.DB, activityID int) ([]map[string]interface{}, error) {
	rows, err := db.QueryContext(
		ctx,
		`SELECT id, activity_id, COALESCE(created_by_name, ''), status, requested_total, queued_total, success_total, failed_total, skipped_total, started_at, finished_at, COALESCE(last_error, ''), created_at, updated_at
		 FROM mail_send_batches
		 WHERE activity_id = ?
		 ORDER BY id DESC
		 LIMIT 20`,
		activityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]map[string]interface{}, 0)
	for rows.Next() {
		var record mailSendBatchRecord
		if err := rows.Scan(
			&record.ID,
			&record.ActivityID,
			&record.CreatedByName,
			&record.Status,
			&record.RequestedTotal,
			&record.QueuedTotal,
			&record.SuccessTotal,
			&record.FailedTotal,
			&record.SkippedTotal,
			&record.StartedAt,
			&record.FinishedAt,
			&record.LastError,
			&record.CreatedAt,
			&record.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, serializeMailSendBatch(record))
	}
	return list, rows.Err()
}

func loadActivityMailSendItems(ctx context.Context, db *sql.DB, activityID int, batchID int) ([]map[string]interface{}, error) {
	query := `
		SELECT
			i.id,
			i.batch_id,
			i.activity_id,
			i.generated_link_id,
			COALESCE(i.user_id, 0),
			COALESCE(i.delivery_recipient_id, 0),
			COALESCE(i.recipient_email, ''),
			` + mysqlPreferredTextExpr("i.recipient_name", mysqlPreferredTextExpr("r.name", "u.username")) + `,
			` + mysqlPreferredTextExpr("i.recipient_department", mysqlPreferredTextExpr("r.department", "u.department")) + `,
			COALESCE(i.subject_rendered, ''),
			COALESCE(i.html_rendered, ''),
			COALESCE(i.text_rendered, ''),
			COALESCE(i.send_status, ''),
			COALESCE(i.provider_message_id, ''),
			i.sent_at,
			COALESCE(i.error_message, ''),
			COALESCE(i.click_count, 0),
			i.first_clicked_at,
			i.last_clicked_at,
			COALESCE(i.submit_count, 0),
			i.first_submitted_at,
			i.last_submitted_at,
			i.first_click_notified_at,
			i.last_submit_notified_at,
			i.created_at,
			i.updated_at,
			COALESCE(l.link_hash, ''),
			COALESCE(l.page_template, '` + defaultLinkPageTemplate + `')
		FROM mail_send_items i
		LEFT JOIN generated_links l ON l.id = i.generated_link_id
		LEFT JOIN activity_delivery_recipients r ON r.id = i.delivery_recipient_id
		LEFT JOIN imported_users u ON u.id = i.user_id
		WHERE i.activity_id = ?
	`
	args := []interface{}{activityID}
	if batchID > 0 {
		query += " AND i.batch_id = ?"
		args = append(args, batchID)
	}
	query += " ORDER BY i.id DESC LIMIT 100"

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]map[string]interface{}, 0)
	for rows.Next() {
		var item mailSendItemRecord
		if err := rows.Scan(
			&item.ID,
			&item.BatchID,
			&item.ActivityID,
			&item.GeneratedLinkID,
			&item.UserID,
			&item.DeliveryRecipientID,
			&item.RecipientEmail,
			&item.RecipientName,
			&item.RecipientDepartment,
			&item.SubjectRendered,
			&item.HTMLRendered,
			&item.TextRendered,
			&item.SendStatus,
			&item.ProviderMessageID,
			&item.SentAt,
			&item.ErrorMessage,
			&item.ClickCount,
			&item.FirstClickedAt,
			&item.LastClickedAt,
			&item.SubmitCount,
			&item.FirstSubmittedAt,
			&item.LastSubmittedAt,
			&item.FirstClickNotifiedAt,
			&item.LastSubmitNotifiedAt,
			&item.CreatedAt,
			&item.UpdatedAt,
			&item.LinkHash,
			&item.PageTemplate,
		); err != nil {
			return nil, err
		}
		item.UserName = item.RecipientName
		item.Department = item.RecipientDepartment
		list = append(list, serializeMailSendItem(item))
	}
	return list, rows.Err()
}

func serializeMailSendBatch(record mailSendBatchRecord) map[string]interface{} {
	return map[string]interface{}{
		"id":              record.ID,
		"activity_id":     record.ActivityID,
		"created_by_name": record.CreatedByName,
		"status":          record.Status,
		"status_label":    mailSendBatchStatusLabel(record.Status),
		"requested_total": record.RequestedTotal,
		"queued_total":    record.QueuedTotal,
		"success_total":   record.SuccessTotal,
		"failed_total":    record.FailedTotal,
		"skipped_total":   record.SkippedTotal,
		"started_at":      formatNullTime(record.StartedAt),
		"finished_at":     formatNullTime(record.FinishedAt),
		"last_error":      record.LastError,
		"created_at":      record.CreatedAt.In(time.Local).Format(linkTimeLayout),
		"updated_at":      record.UpdatedAt.In(time.Local).Format(linkTimeLayout),
	}
}

func serializeMailSendItem(item mailSendItemRecord) map[string]interface{} {
	return map[string]interface{}{
		"id":                      item.ID,
		"batch_id":                item.BatchID,
		"generated_link_id":       item.GeneratedLinkID,
		"delivery_recipient_id":   item.DeliveryRecipientID,
		"user_id":                 item.UserID,
		"user_name":               item.UserName,
		"department":              item.Department,
		"recipient_email":         item.RecipientEmail,
		"subject_rendered":        item.SubjectRendered,
		"send_status":             item.SendStatus,
		"send_status_label":       mailSendItemStatusLabel(item.SendStatus),
		"provider_message_id":     item.ProviderMessageID,
		"sent_at":                 formatNullTime(item.SentAt),
		"error_message":           item.ErrorMessage,
		"click_count":             item.ClickCount,
		"first_clicked_at":        formatNullTime(item.FirstClickedAt),
		"last_clicked_at":         formatNullTime(item.LastClickedAt),
		"submit_count":            item.SubmitCount,
		"first_submitted_at":      formatNullTime(item.FirstSubmittedAt),
		"last_submitted_at":       formatNullTime(item.LastSubmittedAt),
		"first_click_notified_at": formatNullTime(item.FirstClickNotifiedAt),
		"last_submit_notified_at": formatNullTime(item.LastSubmitNotifiedAt),
		"created_at":              item.CreatedAt.In(time.Local).Format(linkTimeLayout),
		"updated_at":              item.UpdatedAt.In(time.Local).Format(linkTimeLayout),
		"link_hash":               item.LinkHash,
		"page_template":           normalizePageTemplate(item.PageTemplate),
		"page_template_label":     pageTemplateLabel(item.PageTemplate),
	}
}

func formatNullTime(value sql.NullTime) string {
	if !value.Valid {
		return ""
	}
	return value.Time.In(time.Local).Format(linkTimeLayout)
}

func mailSendBatchStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case mailSendBatchStatusQueued:
		return "待发送"
	case mailSendBatchStatusSending:
		return "发送中"
	case mailSendBatchStatusCompleted:
		return "已完成"
	case mailSendBatchStatusPartialFailed:
		return "部分失败"
	case mailSendBatchStatusFailed:
		return "发送失败"
	default:
		return "未知"
	}
}

func mailSendItemStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case mailSendItemStatusQueued:
		return "待发送"
	case mailSendItemStatusSent:
		return "已发送"
	case mailSendItemStatusFailed:
		return "发送失败"
	case mailSendItemStatusSkipped:
		return "已跳过"
	default:
		return "未知"
	}
}

func loadActivityDeliverySummary(ctx context.Context, db *sql.DB, activityID int) (activityDeliverySummary, error) {
	summary := activityDeliverySummary{}
	err := db.QueryRowContext(
		ctx,
		`SELECT
			COUNT(*) AS planned_total,
			COALESCE(SUM(CASE WHEN latest.send_status = ? THEN 1 ELSE 0 END), 0) AS success_total,
			COALESCE(SUM(CASE WHEN latest.send_status = ? THEN 1 ELSE 0 END), 0) AS failed_total,
			COALESCE(SUM(CASE WHEN latest.send_status = ? THEN 1 ELSE 0 END), 0) AS skipped_total,
			COALESCE(SUM(CASE WHEN latest.click_count > 0 THEN 1 ELSE 0 END), 0) AS clicked_recipients,
			COALESCE(SUM(latest.click_count), 0) AS click_total,
			COALESCE(SUM(CASE WHEN latest.submit_count > 0 THEN 1 ELSE 0 END), 0) AS submitted_recipients,
			COALESCE(SUM(latest.submit_count), 0) AS submit_total
		FROM activity_delivery_recipients r
		LEFT JOIN (
			SELECT i.*
			FROM mail_send_items i
			INNER JOIN (
				SELECT generated_link_id, MAX(id) AS max_id
				FROM mail_send_items
				WHERE activity_id = ?
				GROUP BY generated_link_id
			) latest_idx ON latest_idx.max_id = i.id
		) latest ON latest.generated_link_id = r.generated_link_id
		WHERE r.activity_id = ?`,
		mailSendItemStatusSent,
		mailSendItemStatusFailed,
		mailSendItemStatusSkipped,
		activityID,
		activityID,
	).Scan(
		&summary.PlannedTotal,
		&summary.SuccessTotal,
		&summary.FailedTotal,
		&summary.SkippedTotal,
		&summary.ClickedRecipients,
		&summary.ClickTotal,
		&summary.SubmittedRecipients,
		&summary.SubmitTotal,
	)
	if err == sql.ErrNoRows {
		return summary, nil
	}
	if err != nil {
		return summary, err
	}
	if summary.PlannedTotal > 0 {
		summary.ClickRate = float64(summary.ClickedRecipients) / float64(summary.PlannedTotal) * 100
		summary.SubmitRate = float64(summary.SubmittedRecipients) / float64(summary.PlannedTotal) * 100
	}
	return summary, nil
}

func processQueuedMailBatches(ctx context.Context, db *sql.DB, cfg *config.Config) error {
	for {
		batch, found, err := claimNextQueuedMailBatch(ctx, db)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		if err := processMailSendBatch(ctx, db, cfg, batch); err != nil {
			log.Printf("process mail batch %d failed: %v", batch.ID, err)
		}
	}
}

func claimNextQueuedMailBatch(ctx context.Context, db *sql.DB) (mailSendBatchRecord, bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return mailSendBatchRecord{}, false, err
	}
	defer tx.Rollback()

	row := tx.QueryRowContext(
		ctx,
		`SELECT id, activity_id, COALESCE(created_by_name, ''), status, requested_total, queued_total, success_total, failed_total, skipped_total, started_at, finished_at, COALESCE(last_error, ''), created_at, updated_at
		 FROM mail_send_batches
		 WHERE status = ?
		 ORDER BY id ASC
		 LIMIT 1
		 FOR UPDATE`,
		mailSendBatchStatusQueued,
	)
	var batch mailSendBatchRecord
	if err := row.Scan(
		&batch.ID,
		&batch.ActivityID,
		&batch.CreatedByName,
		&batch.Status,
		&batch.RequestedTotal,
		&batch.QueuedTotal,
		&batch.SuccessTotal,
		&batch.FailedTotal,
		&batch.SkippedTotal,
		&batch.StartedAt,
		&batch.FinishedAt,
		&batch.LastError,
		&batch.CreatedAt,
		&batch.UpdatedAt,
	); err != nil {
		if err == sql.ErrNoRows {
			return mailSendBatchRecord{}, false, nil
		}
		return mailSendBatchRecord{}, false, err
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE mail_send_batches
		 SET status = ?, started_at = COALESCE(started_at, CURRENT_TIMESTAMP), finished_at = NULL, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		mailSendBatchStatusSending,
		batch.ID,
	); err != nil {
		return mailSendBatchRecord{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return mailSendBatchRecord{}, false, err
	}
	batch.Status = mailSendBatchStatusSending
	if !batch.StartedAt.Valid {
		batch.StartedAt = sql.NullTime{Time: time.Now(), Valid: true}
	}
	return batch, true, nil
}

func processMailSendBatch(ctx context.Context, db *sql.DB, cfg *config.Config, batch mailSendBatchRecord) error {
	rows, err := db.QueryContext(
		ctx,
		`SELECT id, batch_id, activity_id, generated_link_id, COALESCE(user_id, 0), COALESCE(recipient_email, ''), COALESCE(subject_rendered, ''), COALESCE(html_rendered, ''), COALESCE(text_rendered, ''), COALESCE(send_status, ''), COALESCE(provider_message_id, ''), sent_at, COALESCE(error_message, ''), COALESCE(click_count, 0), first_clicked_at, last_clicked_at, COALESCE(submit_count, 0), first_submitted_at, last_submitted_at, first_click_notified_at, last_submit_notified_at, created_at, updated_at
		 FROM mail_send_items
		 WHERE batch_id = ? AND send_status = ?
		 ORDER BY id ASC`,
		batch.ID,
		mailSendItemStatusQueued,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := make([]mailSendItemRecord, 0)
	for rows.Next() {
		var item mailSendItemRecord
		if err := rows.Scan(
			&item.ID,
			&item.BatchID,
			&item.ActivityID,
			&item.GeneratedLinkID,
			&item.UserID,
			&item.RecipientEmail,
			&item.SubjectRendered,
			&item.HTMLRendered,
			&item.TextRendered,
			&item.SendStatus,
			&item.ProviderMessageID,
			&item.SentAt,
			&item.ErrorMessage,
			&item.ClickCount,
			&item.FirstClickedAt,
			&item.LastClickedAt,
			&item.SubmitCount,
			&item.FirstSubmittedAt,
			&item.LastSubmittedAt,
			&item.FirstClickNotifiedAt,
			&item.LastSubmitNotifiedAt,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	lastError := ""
	for _, item := range items {
		messageID, sendErr := sendSMTPMail(cfg.Email, item.RecipientEmail, item.SubjectRendered, item.HTMLRendered, item.TextRendered)
		status := mailSendItemStatusSent
		errorMessage := ""
		if sendErr != nil {
			status = mailSendItemStatusFailed
			errorMessage = truncateAnalyticsValue(sendErr.Error(), 1024)
			lastError = errorMessage
		}
		if _, err := db.ExecContext(
			ctx,
			`UPDATE mail_send_items
			 SET send_status = ?, provider_message_id = ?, sent_at = ?, error_message = ?, updated_at = CURRENT_TIMESTAMP
			 WHERE id = ?`,
			status,
			nullIfEmpty(messageID),
			sql.NullTime{Time: time.Now(), Valid: status == mailSendItemStatusSent},
			nullIfEmpty(errorMessage),
			item.ID,
		); err != nil {
			return err
		}
	}

	return refreshMailSendBatchStatus(ctx, db, batch.ID, lastError)
}

func refreshMailSendBatchStatus(ctx context.Context, db *sql.DB, batchID int, lastError string) error {
	var queuedTotal, successTotal, failedTotal, skippedTotal int
	if err := db.QueryRowContext(
		ctx,
		`SELECT
			COALESCE(SUM(CASE WHEN send_status = ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN send_status = ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN send_status = ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN send_status = ? THEN 1 ELSE 0 END), 0)
		FROM mail_send_items
		WHERE batch_id = ?`,
		mailSendItemStatusQueued,
		mailSendItemStatusSent,
		mailSendItemStatusFailed,
		mailSendItemStatusSkipped,
		batchID,
	).Scan(&queuedTotal, &successTotal, &failedTotal, &skippedTotal); err != nil {
		return err
	}

	status := mailSendBatchStatusSending
	finishedAt := interface{}(nil)
	if queuedTotal < 1 {
		finishedAt = time.Now()
		switch {
		case successTotal > 0 && failedTotal == 0:
			status = mailSendBatchStatusCompleted
		case successTotal > 0 && failedTotal > 0:
			status = mailSendBatchStatusPartialFailed
		default:
			status = mailSendBatchStatusFailed
		}
	}

	_, err := db.ExecContext(
		ctx,
		`UPDATE mail_send_batches
		 SET status = ?, queued_total = ?, success_total = ?, failed_total = ?, skipped_total = ?, finished_at = ?, last_error = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		status,
		queuedTotal,
		successTotal,
		failedTotal,
		skippedTotal,
		finishedAt,
		nullIfEmpty(lastError),
		batchID,
	)
	return err
}

func syncMailSendItemClick(ctx context.Context, db *sql.DB, link linkRecord, occurredAt time.Time) {
	item, found, err := loadLatestSentMailItemByLink(ctx, db, link.ID)
	if err != nil || !found {
		return
	}

	if _, err := db.ExecContext(
		ctx,
		`UPDATE mail_send_items
		 SET click_count = click_count + 1,
		     first_clicked_at = COALESCE(first_clicked_at, ?),
		     last_clicked_at = ?,
		     updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		occurredAt,
		occurredAt,
		item.ID,
	); err != nil {
		return
	}
}

func syncMailSendItemSubmit(ctx context.Context, db *sql.DB, link linkRecord, occurredAt time.Time) {
	item, found, err := loadLatestSentMailItemByLink(ctx, db, link.ID)
	if err != nil || !found {
		return
	}

	if _, err := db.ExecContext(
		ctx,
		`UPDATE mail_send_items
		 SET submit_count = submit_count + 1,
		     first_submitted_at = COALESCE(first_submitted_at, ?),
		     last_submitted_at = ?,
		     updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		occurredAt,
		occurredAt,
		item.ID,
	); err != nil {
		return
	}
}

func syncLinkDingTalkClick(ctx context.Context, db *sql.DB, cfg *config.Config, link linkRecord, occurredAt time.Time) {
	if cfg == nil || !cfg.DingTalk.Enabled || !link.DingTalkNotifyEnabled || !link.DingTalkNotifyOnFirstClick || link.DingTalkFirstClickNotifiedAt.Valid {
		return
	}
	clickCount, err := loadLinkAccessCount(ctx, db, link.ID)
	if err != nil || clickCount < 1 {
		return
	}
	content := buildDingTalkClickMessage(link, clickCount, occurredAt)
	if err := sendDingTalkMarkdown(context.Background(), cfg.DingTalk, "钓鱼演练首次点击告警", content); err != nil {
		log.Printf("dingtalk click notify failed: %v", err)
		return
	}
	_, _ = db.ExecContext(
		ctx,
		`UPDATE generated_links
		 SET dingtalk_first_click_notified_at = ?
		 WHERE id = ? AND dingtalk_first_click_notified_at IS NULL`,
		occurredAt,
		link.ID,
	)
}

func loadLatestSentMailItemByLink(ctx context.Context, queryer formQueryer, generatedLinkID int) (mailSendItemRecord, bool, error) {
	var item mailSendItemRecord
	err := queryer.QueryRowContext(
		ctx,
		`SELECT id, batch_id, activity_id, generated_link_id, COALESCE(user_id, 0), COALESCE(recipient_email, ''), COALESCE(subject_rendered, ''), COALESCE(html_rendered, ''), COALESCE(text_rendered, ''), COALESCE(send_status, ''), COALESCE(provider_message_id, ''), sent_at, COALESCE(error_message, ''), COALESCE(click_count, 0), first_clicked_at, last_clicked_at, COALESCE(submit_count, 0), first_submitted_at, last_submitted_at, first_click_notified_at, last_submit_notified_at, created_at, updated_at
		 FROM mail_send_items
		 WHERE generated_link_id = ? AND send_status = ?
		 ORDER BY id DESC
		 LIMIT 1`,
		generatedLinkID,
		mailSendItemStatusSent,
	).Scan(
		&item.ID,
		&item.BatchID,
		&item.ActivityID,
		&item.GeneratedLinkID,
		&item.UserID,
		&item.RecipientEmail,
		&item.SubjectRendered,
		&item.HTMLRendered,
		&item.TextRendered,
		&item.SendStatus,
		&item.ProviderMessageID,
		&item.SentAt,
		&item.ErrorMessage,
		&item.ClickCount,
		&item.FirstClickedAt,
		&item.LastClickedAt,
		&item.SubmitCount,
		&item.FirstSubmittedAt,
		&item.LastSubmittedAt,
		&item.FirstClickNotifiedAt,
		&item.LastSubmitNotifiedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return mailSendItemRecord{}, false, nil
	}
	if err != nil {
		return mailSendItemRecord{}, false, err
	}
	return item, true, nil
}

func syncLinkDingTalkSubmit(ctx context.Context, db *sql.DB, cfg *config.Config, link linkRecord, occurredAt time.Time) {
	if cfg == nil || !cfg.DingTalk.Enabled || !link.DingTalkNotifyEnabled || !link.DingTalkNotifyOnSubmit {
		return
	}
	submitCount, err := loadLinkSubmissionCount(ctx, db, link.ID)
	if err != nil || submitCount < 1 {
		return
	}
	content := buildDingTalkSubmitMessage(link, submitCount, occurredAt)
	if err := sendDingTalkMarkdown(context.Background(), cfg.DingTalk, "钓鱼演练提交告警", content); err != nil {
		log.Printf("dingtalk submit notify failed: %v", err)
		return
	}
	_, _ = db.ExecContext(
		ctx,
		`UPDATE generated_links
		 SET dingtalk_last_submit_notified_at = ?
		 WHERE id = ?`,
		occurredAt,
		link.ID,
	)
}

func loadLinkAccessCount(ctx context.Context, queryer formQueryer, generatedLinkID int) (int, error) {
	var count int
	if err := queryer.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM client_access_events
		 WHERE generated_link_id = ?`,
		generatedLinkID,
	).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func loadLinkSubmissionCount(ctx context.Context, queryer formQueryer, generatedLinkID int) (int, error) {
	var count int
	if err := queryer.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM souvenirs
		 WHERE generated_link_id = ?`,
		generatedLinkID,
	).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func buildDingTalkClickMessage(link linkRecord, clickCount int, occurredAt time.Time) string {
	return strings.Join([]string{
		"### 钓鱼演练首次点击",
		fmt.Sprintf("- 活动：%s", strings.TrimSpace(link.Activity.Title)),
		fmt.Sprintf("- 用户：%s", strings.TrimSpace(link.User.Username)),
		fmt.Sprintf("- 邮箱：%s", strings.TrimSpace(link.User.Email)),
		fmt.Sprintf("- 链接 Hash：%s", strings.TrimSpace(link.Hash)),
		fmt.Sprintf("- 点击时间：%s", occurredAt.In(time.Local).Format(linkTimeLayout)),
		fmt.Sprintf("- 当前累计点击：%d", clickCount),
	}, "\n")
}

func buildDingTalkSubmitMessage(link linkRecord, submitCount int, occurredAt time.Time) string {
	return strings.Join([]string{
		"### 钓鱼演练提交成功",
		fmt.Sprintf("- 活动：%s", strings.TrimSpace(link.Activity.Title)),
		fmt.Sprintf("- 用户：%s", strings.TrimSpace(link.User.Username)),
		fmt.Sprintf("- 邮箱：%s", strings.TrimSpace(link.User.Email)),
		fmt.Sprintf("- 链接 Hash：%s", strings.TrimSpace(link.Hash)),
		fmt.Sprintf("- 提交时间：%s", occurredAt.In(time.Local).Format(linkTimeLayout)),
		fmt.Sprintf("- 当前累计提交：%d", submitCount),
	}, "\n")
}

func deliveryLinkStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case linkStatusAvailable:
		return "有效"
	case linkStatusPaused:
		return "已暂停"
	case linkStatusExpired:
		return "已过期"
	case linkStatusUsedUp:
		return "次数已用完"
	case linkStatusDeleted:
		return "已删除"
	default:
		return strings.TrimSpace(status)
	}
}
