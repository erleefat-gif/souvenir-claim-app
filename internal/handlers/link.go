package handlers

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"souvenir-claim-app/internal/config"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

const (
	linkTimeLayout          = "2006-01-02 15:04:05"
	linkStatusAvailable     = "available"
	linkStatusExpired       = "expired"
	linkStatusPaused        = "paused"
	linkStatusUsedUp        = "used_up"
	linkStatusDeleted       = "deleted"
	pageTemplateManual      = "manual"
	pageTemplateLottery     = "lottery"
	pageTemplateBenefits    = "benefits"
	pageTemplateWeakCheck   = "weak-password-check"
	defaultLinkPageTemplate = pageTemplateLottery
)

type linkQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

type linkUserSummary struct {
	ID         int    `json:"id"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	Department string `json:"department"`
}

type linkRecord struct {
	ID                           int
	ActivityID                   int
	UserID                       int
	Hash                         string
	Expiration                   time.Time
	IsUsed                       bool
	IsPaused                     bool
	IsDeleted                    bool
	MaxSubmissions               int
	SubmissionCount              int
	LastSubmittedAt              sql.NullTime
	DeletedAt                    sql.NullTime
	PageTemplate                 string
	TemplateVersionID            int
	TemplateVersion              claimTemplateVersionRecord
	DingTalkNotifyEnabled        bool
	DingTalkNotifyOnFirstClick   bool
	DingTalkNotifyOnSubmit       bool
	DingTalkFirstClickNotifiedAt sql.NullTime
	DingTalkLastSubmitNotifiedAt sql.NullTime
	Activity                     activityRecord
	User                         linkUserSummary
}

type claimStatusPageData struct {
	Title            string
	Subtitle         string
	Message          string
	Badge            string
	BadgeClass       string
	DetailLabel      string
	DetailValue      string
	SecondaryLabel   string
	SecondaryValue   string
	ShowSecondary    bool
	SupportText      string
	BackHref         string
	BackLabel        string
	AllowAdminRetry  bool
	RemainingLabel   string
	RemainingValue   string
	ShowRemaining    bool
	SubmittedAtLabel string
	SubmittedAtValue string
	ShowSubmittedAt  bool
}

func GenerateLinkHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ActivityID     int    `json:"activity_id"`
			UserIDs        []int  `json:"user_ids"`
			ExpiresIn      int    `json:"expires_in"`
			MaxSubmissions int    `json:"max_submissions"`
			PageTemplate   string `json:"page_template"`
			TemplateVersionID int `json:"template_version_id"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		userIDs := uniquePositiveInts(req.UserIDs)
		if len(userIDs) == 0 {
			writeJSONError(w, http.StatusBadRequest, "请选择至少一位用户")
			return
		}

		if req.ActivityID < 1 {
			writeJSONError(w, http.StatusBadRequest, "请选择归属活动")
			return
		}

		activity, found, err := getActivityByID(r.Context(), db, req.ActivityID, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusBadRequest, "活动不存在")
			return
		}
		if !activityAllowsLinkManagement(activity) {
			writeJSONError(w, http.StatusBadRequest, "当前活动已归档，不能继续生成链接")
			return
		}

		expiresIn := normalizePositiveInt(req.ExpiresIn, activity.DefaultExpireDays)
		if expiresIn < 1 {
			writeJSONError(w, http.StatusBadRequest, "有效期必须大于 0 天")
			return
		}

		maxSubmissions := normalizePositiveInt(req.MaxSubmissions, activity.DefaultMaxSubmissions)
		if maxSubmissions < 1 {
			writeJSONError(w, http.StatusBadRequest, "提交次数上限必须大于 0")
			return
		}

		pageTemplateInput := strings.TrimSpace(req.PageTemplate)
		if pageTemplateInput == "" {
			pageTemplateInput = activity.PageTemplate
		}
		selectedTemplate, err := resolvePublishedTemplateSelection(r.Context(), db, req.TemplateVersionID, pageTemplateInput)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		pageTemplate := selectedTemplate.Type

		userMap, err := loadImportedUsersByIDs(db, userIDs)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "用户信息加载失败")
			return
		}

		missingIDs := make([]int, 0)
		for _, userID := range userIDs {
			if _, ok := userMap[userID]; !ok {
				missingIDs = append(missingIDs, userID)
			}
		}
		if len(missingIDs) > 0 {
			sort.Ints(missingIDs)
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("以下用户不存在：%s", joinIntIDs(missingIDs)))
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		baseURL := publicFrontendBaseURL(r, cfg)
		useStaticFrontendLinks := cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != ""
		expiration := time.Now().AddDate(0, 0, expiresIn)
		items := make([]map[string]interface{}, 0, len(userIDs))

		for _, userID := range userIDs {
			hash := generateLinkHash(userID)
			result, err := tx.ExecContext(
				r.Context(),
				`INSERT INTO generated_links
					(activity_id, user_id, link_hash, expiration, is_used, is_paused, max_submissions, submission_count, last_submitted_at, page_template, template_version_id)
				 VALUES (?, ?, ?, ?, 0, 0, ?, 0, NULL, ?, ?)`,
				activity.ID,
				userID,
				hash,
				expiration,
				maxSubmissions,
				pageTemplate,
				nullIfZero(selectedTemplate.VersionID),
			)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接写入失败")
				return
			}
			linkID64, err := result.LastInsertId()
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接写入失败")
				return
			}

			user := userMap[userID]
			if err := syncImportedUserDeliveryRecipientLink(r.Context(), tx, activity.ID, user, int(linkID64)); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "投放对象同步失败")
				return
			}
			items = append(items, map[string]interface{}{
				"user_id":               user.ID,
				"user":                  user,
				"activity":              serializeActivitySummary(time.Now(), activity),
				"hash":                  hash,
				"link":                  claimFrontendURL(baseURL, pageTemplate, hash, useStaticFrontendLinks),
				"expires":               expiration.In(time.Local).Format(linkTimeLayout),
				"expires_raw":           expiration.Format(time.RFC3339),
				"max_submissions":       maxSubmissions,
				"submission_count":      0,
				"remaining_submissions": maxSubmissions,
				"status":                "有效",
				"status_code":           linkStatusAvailable,
				"page_template":         pageTemplate,
				"page_template_label":   pageTemplateLabel(pageTemplate),
				"template_id":           selectedTemplate.ID,
				"template_version_id":   selectedTemplate.VersionID,
				"template_key":          selectedTemplate.TemplateKey,
				"template_name":         selectedTemplate.Name,
				"template_type":         selectedTemplate.Type,
				"template_source_type":  selectedTemplate.SourceType,
			})
		}

		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "链接保存失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"count":  len(items),
			"links":  items,
		})
	}
}

func GetLinksHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		includeDeleted := strings.TrimSpace(r.URL.Query().Get("include_deleted")) == "1"
		activityID := parsePositiveInt(r.URL.Query().Get("activity_id"), 0)
		query := `
			SELECT
				l.id,
				COALESCE(l.activity_id, 0),
				COALESCE(l.user_id, 0),
				l.link_hash,
				l.expiration,
				l.is_used,
				COALESCE(l.is_paused, 0),
				COALESCE(l.is_deleted, 0),
				l.max_submissions,
				l.submission_count,
				l.last_submitted_at,
				l.deleted_at,
				COALESCE(l.page_template, 'manual'),
				COALESCE(l.template_version_id, 0),
				COALESCE(tv.id, 0),
				COALESCE(tv.version_no, 0),
				COALESCE(tv.entry_html, ''),
				COALESCE(tv.preview_image_path, ''),
				COALESCE(tv.status, ''),
				COALESCE(tt.template_key, ''),
				COALESCE(tt.name, ''),
				COALESCE(tt.description, ''),
				COALESCE(tt.template_type, COALESCE(l.page_template, 'manual')),
				COALESCE(tt.source_type, '` + templateSourceBuiltin + `'),
				COALESCE(l.dingtalk_notify_enabled, 0),
				COALESCE(l.dingtalk_notify_on_first_click, 1),
				COALESCE(l.dingtalk_notify_on_submit, 1),
				l.dingtalk_first_click_notified_at,
				l.dingtalk_last_submit_notified_at,
				COALESCE(a.id, 0),
				COALESCE(a.activity_key, ''),
				COALESCE(a.title, ''),
				COALESCE(a.description, ''),
				COALESCE(a.status, '` + activityStatusDraft + `'),
				COALESCE(a.page_template, '` + defaultLinkPageTemplate + `'),
				COALESCE(a.default_expire_days, 7),
				COALESCE(a.default_max_submissions, 1),
				a.start_at,
				a.end_at,
				` + mysqlPreferredTextExpr("adr.name", "u.username") + `,
				` + mysqlPreferredTextExpr("adr.email", "u.email") + `,
				` + mysqlPreferredTextExpr("adr.department", "u.department") + `
			FROM generated_links l
			LEFT JOIN activities a ON a.id = l.activity_id
			LEFT JOIN claim_template_versions tv ON tv.id = l.template_version_id
			LEFT JOIN claim_templates tt ON tt.id = tv.template_id
			LEFT JOIN activity_delivery_recipients adr ON adr.generated_link_id = l.id
			LEFT JOIN imported_users u ON u.id = l.user_id
		`
		conditions := make([]string, 0, 2)
		if !includeDeleted {
			conditions = append(conditions, "COALESCE(l.is_deleted, 0) = 0")
		}
		if activityID > 0 {
			conditions = append(conditions, "COALESCE(l.activity_id, 0) = ?")
		}
		if len(conditions) > 0 {
			query += " WHERE " + strings.Join(conditions, " AND ")
		}
		query += " ORDER BY l.id DESC"

		args := make([]interface{}, 0, 1)
		if activityID > 0 {
			args = append(args, activityID)
		}
		rows, err := db.Query(query, args...)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "数据库查询失败")
			return
		}
		defer rows.Close()

		now := time.Now()
		baseURL := publicFrontendBaseURL(r, cfg)
		adminBaseURL := adminFrontendBaseURL(r, cfg)
		useStaticFrontendLinks := cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != ""
		results := make([]map[string]interface{}, 0)
		for rows.Next() {
			record, scanErr := scanLinkRecord(rows.Scan)
			if scanErr != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接数据解析失败")
				return
			}

			results = append(results, serializeLinkRecord(
				baseURL,
				adminBaseURL,
				resolvedAdminBasePath(cfg),
				now,
				record,
				nil,
				useStaticFrontendLinks,
			))
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   results,
		})
	}
}

func LinkDetailHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash := mux.Vars(r)["hash"]
		switch r.Method {
		case http.MethodGet:
			record, found, err := getLinkByHash(r.Context(), db, hash, false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接详情查询失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "链接不存在")
				return
			}

			submissions, err := loadSubmissionsByLinkID(db, record.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接提交记录查询失败")
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": serializeLinkRecord(
					publicFrontendBaseURL(r, cfg),
					adminFrontendBaseURL(r, cfg),
					resolvedAdminBasePath(cfg),
					time.Now(),
					record,
					submissions,
					cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != "",
				),
			})
		case http.MethodPut:
			var req struct {
				ActivityID                 int    `json:"activity_id"`
				IsPaused                   bool   `json:"is_paused"`
				MaxSubmissions             int    `json:"max_submissions"`
				PageTemplate               string `json:"page_template"`
				TemplateVersionID          int    `json:"template_version_id"`
				ExpiresAt                  string `json:"expires_at"`
				DingTalkNotifyEnabled      *bool  `json:"dingtalk_notify_enabled,omitempty"`
				DingTalkNotifyOnFirstClick *bool  `json:"dingtalk_notify_on_first_click,omitempty"`
				DingTalkNotifyOnSubmit     *bool  `json:"dingtalk_notify_on_submit,omitempty"`
			}

			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}

			if req.MaxSubmissions < 1 {
				writeJSONError(w, http.StatusBadRequest, "提交次数上限必须大于 0")
				return
			}

			expiration, err := parseLinkExpirationInput(req.ExpiresAt)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}

			tx, err := db.BeginTx(r.Context(), nil)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
				return
			}
			defer tx.Rollback()

			record, found, err := getLinkByHash(r.Context(), tx, hash, true)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接详情查询失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "链接不存在")
				return
			}

			nextActivityID := req.ActivityID
			if nextActivityID < 1 {
				nextActivityID = record.Activity.ID
			}
			activity, found, err := getActivityByID(r.Context(), tx, nextActivityID, false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusBadRequest, "活动不存在")
				return
			}
			if !activityAllowsLinkManagement(activity) {
				writeJSONError(w, http.StatusBadRequest, "当前活动已归档，不能继续绑定链接")
				return
			}

			selectedTemplate, err := resolvePublishedTemplateSelection(r.Context(), db, req.TemplateVersionID, req.PageTemplate)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			pageTemplate := selectedTemplate.Type

			effectiveCount := effectiveSubmissionCount(record.SubmissionCount, record.MaxSubmissions, record.IsUsed)
			if req.MaxSubmissions < effectiveCount {
				writeJSONError(
					w,
					http.StatusBadRequest,
					fmt.Sprintf("提交次数上限不能小于当前已提交次数（%d）", effectiveCount),
				)
				return
			}

			nextMaxSubmissions := normalizePositiveLimit(req.MaxSubmissions)
			nextIsUsed := effectiveCount >= nextMaxSubmissions
			nextNotifyEnabled := record.DingTalkNotifyEnabled
			nextNotifyOnFirstClick := record.DingTalkNotifyOnFirstClick
			nextNotifyOnSubmit := record.DingTalkNotifyOnSubmit
			if req.DingTalkNotifyEnabled != nil {
				nextNotifyEnabled = *req.DingTalkNotifyEnabled
			}
			if req.DingTalkNotifyOnFirstClick != nil {
				nextNotifyOnFirstClick = *req.DingTalkNotifyOnFirstClick
			}
			if req.DingTalkNotifyOnSubmit != nil {
				nextNotifyOnSubmit = *req.DingTalkNotifyOnSubmit
			}

			if _, err := tx.ExecContext(
				r.Context(),
				`UPDATE generated_links
				 SET activity_id = ?, expiration = ?, is_used = ?, is_paused = ?, max_submissions = ?, page_template = ?, template_version_id = ?, dingtalk_notify_enabled = ?, dingtalk_notify_on_first_click = ?, dingtalk_notify_on_submit = ?
				 WHERE id = ?`,
				activity.ID,
				expiration,
				nextIsUsed,
				req.IsPaused,
				nextMaxSubmissions,
				pageTemplate,
				nullIfZero(selectedTemplate.VersionID),
				nextNotifyEnabled,
				nextNotifyOnFirstClick,
				nextNotifyOnSubmit,
				record.ID,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接更新失败")
				return
			}

			if err := tx.Commit(); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接保存失败")
				return
			}

			record.Expiration = expiration
			record.IsUsed = nextIsUsed
			record.IsPaused = req.IsPaused
			record.MaxSubmissions = nextMaxSubmissions
			record.SubmissionCount = effectiveCount
			record.PageTemplate = pageTemplate
			record.TemplateVersionID = selectedTemplate.VersionID
			record.TemplateVersion = claimTemplateVersionRecord{
				ID:                 selectedTemplate.VersionID,
				TemplateID:         selectedTemplate.ID,
				TemplateKey:        selectedTemplate.TemplateKey,
				TemplateName:       selectedTemplate.Name,
				TemplateType:       selectedTemplate.Type,
				TemplateSourceType: selectedTemplate.SourceType,
				VersionNo:          selectedTemplate.VersionNo,
				Status:             selectedTemplate.Status,
				EntryHTML:          selectedTemplate.EntryHTML,
				PreviewImagePath:   selectedTemplate.PreviewImage,
			}
			record.ActivityID = activity.ID
			record.Activity = activity
			record.DingTalkNotifyEnabled = nextNotifyEnabled
			record.DingTalkNotifyOnFirstClick = nextNotifyOnFirstClick
			record.DingTalkNotifyOnSubmit = nextNotifyOnSubmit

			submissions, err := loadSubmissionsByLinkID(db, record.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接提交记录查询失败")
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": serializeLinkRecord(
					publicFrontendBaseURL(r, cfg),
					adminFrontendBaseURL(r, cfg),
					resolvedAdminBasePath(cfg),
					time.Now(),
					record,
					submissions,
					cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != "",
				),
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "当前方法不受支持")
		}
	}
}

func DeleteLinkHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash := mux.Vars(r)["hash"]

		record, found, err := getLinkByHash(r.Context(), db, hash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "链接查询失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "链接不存在")
			return
		}

		now := time.Now()
		result, err := db.ExecContext(
			r.Context(),
			`UPDATE generated_links
			 SET is_deleted = 1, deleted_at = ?
			 WHERE id = ? AND COALESCE(is_deleted, 0) = 0`,
			now,
			record.ID,
		)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "删除失败")
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			writeJSONError(w, http.StatusNotFound, "链接不存在")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":     "success",
			"deleted":    hash,
			"deleted_at": now.Format(time.RFC3339),
		})
	}
}

func ClaimPageHandler(db *sql.DB) http.HandlerFunc {
	return claimStagePageHandler(db, "draw")
}

func ClaimFormPageHandler(db *sql.DB) http.HandlerFunc {
	return claimStagePageHandler(db, "form")
}

func claimStagePageHandler(db *sql.DB, stage string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash := mux.Vars(r)["hash"]

		record, found, err := getLinkByHash(r.Context(), db, hash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "链接校验失败")
			return
		}
		if !found {
			renderClaimStatusPage(w, r, buildClaimStatusPageData("", linkStatusMissingRecord(hash)), http.StatusNotFound)
			return
		}

		active, statusCode, _, effectiveCount, _ := resolveLinkStatus(
			time.Now(),
			record.Expiration,
			record.SubmissionCount,
			record.MaxSubmissions,
			record.IsUsed,
			record.IsPaused,
		)
		if !active {
			record.SubmissionCount = effectiveCount
			renderClaimStatusPage(w, r, buildClaimStatusPageData(statusCode, record), httpStatusForLinkState(statusCode))
			return
		}

		if activityActive, activityStatusCode, _ := resolveActivityAvailability(time.Now(), record.Activity); !activityActive {
			renderClaimStatusPage(
				w,
				r,
				buildClaimActivityStatusPageData(activityStatusCode, record.Activity),
				httpStatusForActivityState(activityStatusCode),
			)
			return
		}

		moduleEnabled, moduleKey, err := isActivityModuleEnabled(r.Context(), db, record.Activity.ID, record.PageTemplate)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动模块校验失败")
			return
		}
		if !moduleEnabled {
			renderClaimStatusPage(w, r, buildClaimModuleStatusPageData(moduleKey), http.StatusForbidden)
			return
		}

		if record.TemplateVersion.ID > 0 && record.TemplateVersion.TemplateSourceType == templateSourceUploaded {
			bootstrap := map[string]interface{}{
				"templateType": record.TemplateVersion.TemplateType,
				"pageStage":    stage,
				"linkHash":     record.Hash,
				"runtimeUrl":   fmt.Sprintf("/api/templates/runtime?link_hash=%s", url.QueryEscape(record.Hash)),
			}
			htmlText, renderErr := renderStoredTemplateHTML(record.TemplateVersion, fmt.Sprintf("%s/%d", templateAssetPathPublicPrefix, record.TemplateVersion.ID), bootstrap)
			if renderErr == nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write([]byte(htmlText))
				return
			}
		}

		http.ServeFile(w, r, claimTemplateFile(record.PageTemplate, stage))
	}
}

func generateLinkHash(userID int) string {
	data := fmt.Sprintf("%d-%s", userID, uuid.New().String())
	hasher := sha256.New()
	hasher.Write([]byte(data))
	return hex.EncodeToString(hasher.Sum(nil))[:16]
}

func resolveLinkStatus(now, expiration time.Time, submissionCount, maxSubmissions int, isUsed bool, isPaused bool) (bool, string, string, int, int) {
	effectiveCount := effectiveSubmissionCount(submissionCount, maxSubmissions, isUsed)
	maxSubmissions = normalizePositiveLimit(maxSubmissions)
	if now.After(expiration) {
		return false, linkStatusExpired, "已过期", effectiveCount, maxRemainingSubmissions(maxSubmissions, effectiveCount)
	}
	if effectiveCount >= maxSubmissions {
		return false, linkStatusUsedUp, "已用完", effectiveCount, 0
	}
	if isPaused {
		return false, linkStatusPaused, "已暂停", effectiveCount, maxRemainingSubmissions(maxSubmissions, effectiveCount)
	}
	return true, linkStatusAvailable, "有效", effectiveCount, maxRemainingSubmissions(maxSubmissions, effectiveCount)
}

func effectiveSubmissionCount(submissionCount, maxSubmissions int, isUsed bool) int {
	if submissionCount < 0 {
		submissionCount = 0
	}
	maxSubmissions = normalizePositiveLimit(maxSubmissions)
	if isUsed && submissionCount < maxSubmissions {
		return maxSubmissions
	}
	return submissionCount
}

func normalizePositiveLimit(value int) int {
	if value < 1 {
		return 1
	}
	return value
}

func maxRemainingSubmissions(maxSubmissions, submissionCount int) int {
	maxSubmissions = normalizePositiveLimit(maxSubmissions)
	remaining := maxSubmissions - submissionCount
	if remaining < 0 {
		return 0
	}
	return remaining
}

func scanLinkRecord(scan func(dest ...interface{}) error) (linkRecord, error) {
	var record linkRecord
	if err := scan(
		&record.ID,
		&record.ActivityID,
		&record.UserID,
		&record.Hash,
		&record.Expiration,
		&record.IsUsed,
		&record.IsPaused,
		&record.IsDeleted,
		&record.MaxSubmissions,
		&record.SubmissionCount,
		&record.LastSubmittedAt,
		&record.DeletedAt,
		&record.PageTemplate,
		&record.TemplateVersionID,
		&record.TemplateVersion.ID,
		&record.TemplateVersion.VersionNo,
		&record.TemplateVersion.EntryHTML,
		&record.TemplateVersion.PreviewImagePath,
		&record.TemplateVersion.Status,
		&record.TemplateVersion.TemplateKey,
		&record.TemplateVersion.TemplateName,
		&record.TemplateVersion.TemplateDescription,
		&record.TemplateVersion.TemplateType,
		&record.TemplateVersion.TemplateSourceType,
		&record.DingTalkNotifyEnabled,
		&record.DingTalkNotifyOnFirstClick,
		&record.DingTalkNotifyOnSubmit,
		&record.DingTalkFirstClickNotifiedAt,
		&record.DingTalkLastSubmitNotifiedAt,
		&record.Activity.ID,
		&record.Activity.ActivityKey,
		&record.Activity.Title,
		&record.Activity.Description,
		&record.Activity.Status,
		&record.Activity.PageTemplate,
		&record.Activity.DefaultExpireDays,
		&record.Activity.DefaultMaxSubmissions,
		&record.Activity.StartAt,
		&record.Activity.EndAt,
		&record.User.Username,
		&record.User.Email,
		&record.User.Department,
	); err != nil {
		return linkRecord{}, err
	}
	record.User.ID = record.UserID
	record.MaxSubmissions = normalizePositiveLimit(record.MaxSubmissions)
	record.SubmissionCount = effectiveSubmissionCount(record.SubmissionCount, record.MaxSubmissions, record.IsUsed)
	record.PageTemplate = normalizePageTemplate(record.PageTemplate)
	record.TemplateVersion.TemplateType = normalizePageTemplate(record.TemplateVersion.TemplateType)
	record.TemplateVersion.TemplateSourceType = normalizeClaimTemplateSourceType(record.TemplateVersion.TemplateSourceType)
	record.TemplateVersion.Status = normalizeClaimTemplateVersionStatus(record.TemplateVersion.Status)
	record.Activity.Status = normalizeActivityStatus(record.Activity.Status)
	record.Activity.PageTemplate = normalizePageTemplate(record.Activity.PageTemplate)
	record.Activity.DefaultExpireDays = normalizePositiveInt(record.Activity.DefaultExpireDays, 7)
	record.Activity.DefaultMaxSubmissions = normalizePositiveInt(record.Activity.DefaultMaxSubmissions, 1)
	return record, nil
}

func getLinkByHash(ctx context.Context, queryer linkQueryer, hash string, lock bool) (linkRecord, bool, error) {
	query := `
		SELECT
			l.id,
			COALESCE(l.activity_id, 0),
			COALESCE(l.user_id, 0),
			l.link_hash,
			l.expiration,
			l.is_used,
			COALESCE(l.is_paused, 0),
			COALESCE(l.is_deleted, 0),
			l.max_submissions,
			l.submission_count,
			l.last_submitted_at,
			l.deleted_at,
			COALESCE(l.page_template, 'manual'),
			COALESCE(l.template_version_id, 0),
			COALESCE(tv.id, 0),
			COALESCE(tv.version_no, 0),
			COALESCE(tv.entry_html, ''),
			COALESCE(tv.preview_image_path, ''),
			COALESCE(tv.status, ''),
			COALESCE(tt.template_key, ''),
			COALESCE(tt.name, ''),
			COALESCE(tt.description, ''),
			COALESCE(tt.template_type, COALESCE(l.page_template, 'manual')),
			COALESCE(tt.source_type, '` + templateSourceBuiltin + `'),
			COALESCE(l.dingtalk_notify_enabled, 0),
			COALESCE(l.dingtalk_notify_on_first_click, 1),
			COALESCE(l.dingtalk_notify_on_submit, 1),
			l.dingtalk_first_click_notified_at,
			l.dingtalk_last_submit_notified_at,
			COALESCE(a.id, 0),
			COALESCE(a.activity_key, ''),
			COALESCE(a.title, ''),
			COALESCE(a.description, ''),
			COALESCE(a.status, '` + activityStatusDraft + `'),
			COALESCE(a.page_template, '` + defaultLinkPageTemplate + `'),
			COALESCE(a.default_expire_days, 7),
			COALESCE(a.default_max_submissions, 1),
			a.start_at,
			a.end_at,
			` + mysqlPreferredTextExpr("adr.name", "u.username") + `,
			` + mysqlPreferredTextExpr("adr.email", "u.email") + `,
			` + mysqlPreferredTextExpr("adr.department", "u.department") + `
		FROM generated_links l
		LEFT JOIN activities a ON a.id = l.activity_id
		LEFT JOIN claim_template_versions tv ON tv.id = l.template_version_id
		LEFT JOIN claim_templates tt ON tt.id = tv.template_id
		LEFT JOIN activity_delivery_recipients adr ON adr.generated_link_id = l.id
		LEFT JOIN imported_users u ON u.id = l.user_id
		WHERE l.link_hash = ? AND COALESCE(l.is_deleted, 0) = 0
		LIMIT 1
	`
	if lock {
		query += " FOR UPDATE"
	}

	record, err := scanLinkRecord(queryer.QueryRowContext(ctx, query, hash).Scan)
	if err == sql.ErrNoRows {
		return linkRecord{}, false, nil
	}
	if err != nil {
		return linkRecord{}, false, err
	}
	return record, true, nil
}

func loadImportedUsersByIDs(db *sql.DB, ids []int) (map[int]linkUserSummary, error) {
	userMap := make(map[int]linkUserSummary, len(ids))
	if len(ids) == 0 {
		return userMap, nil
	}

	args := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}

	rows, err := db.Query(
		`SELECT id, username, email, COALESCE(department, '')
		 FROM imported_users
		 WHERE id IN (`+placeholders(len(ids))+`)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var user linkUserSummary
		if err := rows.Scan(&user.ID, &user.Username, &user.Email, &user.Department); err != nil {
			return nil, err
		}
		userMap[user.ID] = user
	}

	return userMap, nil
}

func loadSubmissionsByLinkID(db *sql.DB, linkID int) ([]submissionRecord, error) {
	rows, err := db.Query(
		`SELECT id, model, name, employee_id, phone, address, COALESCE(ip_address, ''), created_at
		 FROM souvenirs
		 WHERE generated_link_id = ?
		 ORDER BY created_at DESC, id DESC`,
		linkID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	submissions := make([]submissionRecord, 0)
	for rows.Next() {
		record, scanErr := scanSubmission(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		submissions = append(submissions, record)
	}

	return submissions, nil
}

func serializeLinkRecord(
	baseURL string,
	adminBaseURL string,
	adminBasePath string,
	now time.Time,
	record linkRecord,
	submissions []submissionRecord,
	useStaticFrontendLinks bool,
) map[string]interface{} {
	active, statusCode, statusLabel, effectiveCount, remaining := resolveLinkStatus(
		now,
		record.Expiration,
		record.SubmissionCount,
		record.MaxSubmissions,
		record.IsUsed,
		record.IsPaused,
	)

	if record.IsDeleted {
		active = false
		statusCode = linkStatusDeleted
		statusLabel = "已删除"
	}

	if activityActive, activityStatusCode, activityStatusLabel := resolveActivityAvailability(now, record.Activity); !activityActive {
		active = false
		statusCode = activityStatusCode
		statusLabel = activityStatusLabel
	}

	pageTemplate := normalizePageTemplate(record.PageTemplate)
	payload := map[string]interface{}{
		"id":                               record.ID,
		"user_id":                          record.UserID,
		"user":                             record.User,
		"hash":                             record.Hash,
		"link":                             claimFrontendURL(baseURL, pageTemplate, record.Hash, useStaticFrontendLinks),
		"admin_link":                       adminHashURL(adminBaseURL, adminBasePath, record.Hash),
		"expires":                          record.Expiration.In(time.Local).Format(linkTimeLayout),
		"expires_raw":                      record.Expiration.Format(time.RFC3339),
		"is_active":                        active,
		"is_used":                          effectiveCount >= record.MaxSubmissions,
		"is_paused":                        record.IsPaused,
		"is_deleted":                       record.IsDeleted,
		"dingtalk_notify_enabled":          record.DingTalkNotifyEnabled,
		"dingtalk_notify_on_first_click":   record.DingTalkNotifyOnFirstClick,
		"dingtalk_notify_on_submit":        record.DingTalkNotifyOnSubmit,
		"dingtalk_first_click_notified_at": formatNullTime(record.DingTalkFirstClickNotifiedAt),
		"dingtalk_last_submit_notified_at": formatNullTime(record.DingTalkLastSubmitNotifiedAt),
		"status":                           statusLabel,
		"status_code":                      statusCode,
		"max_submissions":                  record.MaxSubmissions,
		"submission_count":                 effectiveCount,
		"remaining_submissions":            remaining,
		"can_delete":                       !record.IsDeleted,
		"page_template":                    pageTemplate,
		"page_template_label":              pageTemplateLabel(pageTemplate),
		"template_id":                      0,
		"template_version_id":              record.TemplateVersionID,
		"template_key":                     "",
		"template_name":                    "",
		"template_type":                    pageTemplate,
		"template_source_type":             "",
		"activity":                         serializeActivitySummary(now, record.Activity),
	}

	if record.LastSubmittedAt.Valid {
		payload["last_submitted_at"] = record.LastSubmittedAt.Time.In(time.Local).Format(linkTimeLayout)
		payload["last_submitted_at_raw"] = record.LastSubmittedAt.Time.Format(time.RFC3339)
	} else {
		payload["last_submitted_at"] = ""
		payload["last_submitted_at_raw"] = ""
	}

	if record.DeletedAt.Valid {
		payload["deleted_at"] = record.DeletedAt.Time.In(time.Local).Format(linkTimeLayout)
		payload["deleted_at_raw"] = record.DeletedAt.Time.Format(time.RFC3339)
	} else {
		payload["deleted_at"] = ""
		payload["deleted_at_raw"] = ""
	}

	if submissions != nil {
		payload["submissions"] = submissions
		payload["submission_total"] = len(submissions)
	}

	if record.TemplateVersion.ID > 0 {
		summary := buildTemplateSummary(record.TemplateVersion)
		payload["template_id"] = summary.ID
		payload["template_version_id"] = summary.VersionID
		payload["template_key"] = summary.TemplateKey
		payload["template_name"] = summary.Name
		payload["template_type"] = summary.Type
		payload["template_source_type"] = summary.SourceType
		payload["page_template"] = summary.Type
		payload["page_template_label"] = pageTemplateLabel(summary.Type)
	}

	return payload
}

func publicFrontendBaseURL(r *http.Request, cfg *config.Config) string {
	if cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(cfg.Security.FrontendBaseURL), "/")
	}
	return resolveRequestBaseURL(r)
}

func adminFrontendBaseURL(r *http.Request, cfg *config.Config) string {
	if cfg != nil && strings.TrimSpace(cfg.Security.AdminFrontendBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(cfg.Security.AdminFrontendBaseURL), "/")
	}
	return publicFrontendBaseURL(r, cfg)
}

func resolvedAdminBasePath(cfg *config.Config) string {
	if cfg == nil {
		return config.DefaultAdminBasePath
	}
	return config.NormalizeAdminBasePath(cfg.Security.AdminBasePath)
}

func claimFrontendURL(baseURL, templateName, hash string, useStaticFrontendLinks bool) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	hash = strings.TrimSpace(hash)
	if baseURL == "" || hash == "" {
		return ""
	}

	_ = templateName
	_ = useStaticFrontendLinks
	return fmt.Sprintf("%s/claim/%s", baseURL, url.PathEscape(hash))
}

func adminHashURL(baseURL string, adminBasePath string, hash string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || strings.TrimSpace(hash) == "" {
		return ""
	}
	return fmt.Sprintf("%s%s#/links/%s", baseURL, config.NormalizeAdminBasePath(adminBasePath), hash)
}

func renderClaimStatusPage(w http.ResponseWriter, r *http.Request, data claimStatusPageData, statusCode int) {
	tmpl, err := template.ParseFiles("web/public/user/link-status.html")
	if err != nil {
		http.Error(w, "状态页加载失败", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = tmpl.Execute(w, data)
}

func buildClaimStatusPageData(statusCode string, record linkRecord) claimStatusPageData {
	expirationText := record.Expiration.In(time.Local).Format(linkTimeLayout)
	base := claimStatusPageData{
		BackHref:    "/",
		BackLabel:   "返回领取首页",
		SupportText: "如需补发链接或修改提交信息，请联系后台管理员处理。",
	}

	switch statusCode {
	case linkStatusExpired:
		return claimStatusPageData{
			Title:           "该链接已过期",
			Subtitle:        "当前专属链接已超过有效期，不能继续提交。",
			Message:         "请联系管理员重新生成新的专属链接后再进行填写。",
			Badge:           "已过期",
			BadgeClass:      "badge-expired",
			DetailLabel:     "过期时间",
			DetailValue:     expirationText,
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	case linkStatusPaused:
		return claimStatusPageData{
			Title:           "该链接已暂停提交",
			Subtitle:        "当前专属链接已被管理员临时暂停，暂时不能继续填写或提交。",
			Message:         "请联系管理员确认是否恢复该链接，或等待新的专属链接通知。",
			Badge:           "已暂停",
			BadgeClass:      "badge-paused",
			DetailLabel:     "当前状态",
			DetailValue:     "管理员已暂停该链接提交",
			RemainingLabel:  "剩余次数",
			RemainingValue:  fmt.Sprintf("%d 次", maxRemainingSubmissions(record.MaxSubmissions, record.SubmissionCount)),
			ShowRemaining:   true,
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	case linkStatusUsedUp:
		data := claimStatusPageData{
			Title:           "该链接提交次数已用完",
			Subtitle:        "这个专属链接已经达到最大提交次数限制。",
			Message:         fmt.Sprintf("当前链接最多可提交 %d 次，目前已全部使用。", record.MaxSubmissions),
			Badge:           "已用完",
			BadgeClass:      "badge-used-up",
			DetailLabel:     "可提交次数",
			DetailValue:     fmt.Sprintf("%d 次", record.MaxSubmissions),
			RemainingLabel:  "剩余次数",
			RemainingValue:  "0 次",
			ShowRemaining:   true,
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
		if record.MaxSubmissions == 1 {
			data.Title = "该链接已完成提交"
			data.Subtitle = "这个一次性专属链接已经完成登记。"
			data.Message = "您已经通过这个链接提交过信息，若需要修改内容，请联系管理员。"
			data.DetailLabel = "提交状态"
			data.DetailValue = "已完成 1 次登记"
		}
		if record.LastSubmittedAt.Valid {
			data.SubmittedAtLabel = "最后提交时间"
			data.SubmittedAtValue = record.LastSubmittedAt.Time.In(time.Local).Format(linkTimeLayout)
			data.ShowSubmittedAt = true
		}
		return data
	default:
		return claimStatusPageData{
			Title:           "链接不存在",
			Subtitle:        "当前访问的链接无法识别。",
			Message:         "请确认链接地址是否完整，或联系管理员重新获取专属链接。",
			Badge:           "未找到",
			BadgeClass:      "badge-missing",
			DetailLabel:     "说明",
			DetailValue:     "未查询到对应的专属链接记录",
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	}
}

func linkStatusMissingRecord(hash string) linkRecord {
	return linkRecord{
		Hash:           hash,
		MaxSubmissions: 1,
		PageTemplate:   pageTemplateManual,
	}
}

func httpStatusForLinkState(statusCode string) int {
	switch statusCode {
	case linkStatusExpired, linkStatusUsedUp:
		return http.StatusGone
	case linkStatusPaused:
		return http.StatusForbidden
	default:
		return http.StatusNotFound
	}
}

func parseLinkExpirationInput(value string) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, fmt.Errorf("请填写截止时间")
	}

	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", linkTimeLayout} {
		var (
			parsed time.Time
			err    error
		)
		if layout == time.RFC3339 {
			parsed, err = time.Parse(layout, trimmed)
		} else {
			parsed, err = time.ParseInLocation(layout, trimmed, time.Local)
		}
		if err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf("截止时间格式无效")
}

func validateRequestedPageTemplate(value string) (string, bool) {
	template := strings.TrimSpace(strings.ToLower(value))
	if template == "" {
		return defaultLinkPageTemplate, true
	}

	switch template {
	case pageTemplateManual, pageTemplateLottery, pageTemplateBenefits, pageTemplateWeakCheck:
		return template, true
	default:
		return "", false
	}
}

func normalizePageTemplate(value string) string {
	template, ok := validateRequestedPageTemplate(value)
	if !ok {
		return pageTemplateManual
	}
	return template
}

func pageTemplateLabel(template string) string {
	switch normalizePageTemplate(template) {
	case pageTemplateLottery:
		return "抽奖页"
	case pageTemplateBenefits:
		return "福利选择页"
	case pageTemplateWeakCheck:
		return "弱口令自查页"
	default:
		return "手动选择页"
	}
}

func claimTemplateFile(template, stage string) string {
	switch normalizePageTemplate(template) {
	case pageTemplateLottery:
		return "web/public/user/lottery.html"
		case pageTemplateBenefits:
		return "web/public/user/benefits.html"
	case pageTemplateWeakCheck:
		return "web/public/user/weak-password-check.html"
		default:
		return "web/public/user/7.html"
	}
}

func placeholders(count int) string {
	if count < 1 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", count), ",")
}

func joinIntIDs(values []int) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, fmt.Sprintf("%d", value))
	}
	return strings.Join(parts, ", ")
}
