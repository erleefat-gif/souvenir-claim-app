package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"souvenir-claim-app/internal/config"

	"github.com/gorilla/mux"
)

type deliveryRecipientStats struct {
	Total         int `json:"total"`
	ManualTotal   int `json:"manual_total"`
	ImportedTotal int `json:"imported_total"`
	LegacyTotal   int `json:"legacy_total"`
}

type deliveryRecipientMutationResult struct {
	CreatedCount int                 `json:"created_count"`
	ReusedCount  int                 `json:"reused_count"`
	ErrorCount   int                 `json:"error_count"`
	Errors       []map[string]string `json:"errors"`
}

func ActivityDeliveryRecipientsHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activityID, err := parsePositiveIntStrict(mux.Vars(r)["id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
			return
		}

		if _, found, err := getActivityByID(r.Context(), db, activityID, false); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
			return
		} else if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		list, err := loadDeliveryRecipientsByActivity(r.Context(), db, activityID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象加载失败")
			return
		}

		baseURL := publicFrontendBaseURL(r, cfg)
		adminBaseURL := adminFrontendBaseURL(r, cfg)
		useStaticFrontendLinks := cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != ""
		now := time.Now()
		payload := make([]map[string]interface{}, 0, len(list))
		for _, item := range list {
			payload = append(payload, serializeActivityDeliveryRecipient(baseURL, adminBaseURL, resolvedAdminBasePath(cfg), now, item, useStaticFrontendLinks))
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"list":    payload,
				"summary": buildDeliveryRecipientStats(list),
			},
		})
	}
}

func ActivityDeliveryManualRecipientHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activity, ok := loadMutableActivityForDelivery(w, r, db)
		if !ok {
			return
		}

		var payload struct {
			Email      string `json:"email"`
			Name       string `json:"name"`
			Department string `json:"department"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		lockedActivity, found, err := getActivityByID(r.Context(), tx, activity.ID, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		recipientID, created, err := ensureManualDeliveryRecipient(r.Context(), tx, lockedActivity, payload.Email, payload.Name, payload.Department)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象保存失败")
			return
		}

		recipient, found, err := getDeliveryRecipientByID(r.Context(), db, activity.ID, recipientID, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象读取失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "投放对象不存在")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":  "success",
			"created": created,
			"data": map[string]interface{}{
				"recipient": serializeActivityDeliveryRecipient(
					publicFrontendBaseURL(r, cfg),
					adminFrontendBaseURL(r, cfg),
					resolvedAdminBasePath(cfg),
					time.Now(),
					recipient,
					cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != "",
				),
			},
		})
	}
}

func ActivityDeliveryBulkRecipientsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activity, ok := loadMutableActivityForDelivery(w, r, db)
		if !ok {
			return
		}

		var payload struct {
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		lines := splitBulkRecipientLines(payload.Content)
		if len(lines) == 0 {
			writeJSONError(w, http.StatusBadRequest, "请至少粘贴一条投放对象")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		lockedActivity, found, err := getActivityByID(r.Context(), tx, activity.ID, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		result := deliveryRecipientMutationResult{Errors: make([]map[string]string, 0)}
		for index, line := range lines {
			email, name, department, parseErr := parseBulkRecipientLine(line)
			if parseErr != nil {
				result.ErrorCount++
				result.Errors = append(result.Errors, map[string]string{
					"line":    fmt.Sprintf("%d", index+1),
					"content": line,
					"message": parseErr.Error(),
				})
				continue
			}

			_, created, err := ensureManualDeliveryRecipient(r.Context(), tx, lockedActivity, email, name, department)
			if err != nil {
				result.ErrorCount++
				result.Errors = append(result.Errors, map[string]string{
					"line":    fmt.Sprintf("%d", index+1),
					"content": line,
					"message": err.Error(),
				})
				continue
			}
			if created {
				result.CreatedCount++
			} else {
				result.ReusedCount++
			}
		}

		if result.CreatedCount < 1 && result.ReusedCount < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error": "没有可保存的投放对象，请检查粘贴内容格式",
				"data":  result,
			})
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "批量导入失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   result,
		})
	}
}

func ActivityDeliveryImportedUsersHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activity, ok := loadMutableActivityForDelivery(w, r, db)
		if !ok {
			return
		}

		var payload struct {
			UserIDs []int `json:"user_ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}
		userIDs := uniquePositiveInts(payload.UserIDs)
		if len(userIDs) == 0 {
			writeJSONError(w, http.StatusBadRequest, "请至少选择一位全局用户")
			return
		}

		userMap, err := loadImportedUsersByIDs(db, userIDs)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "用户信息加载失败")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		lockedActivity, found, err := getActivityByID(r.Context(), tx, activity.ID, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		result := deliveryRecipientMutationResult{Errors: make([]map[string]string, 0)}
		for _, userID := range userIDs {
			user, exists := userMap[userID]
			if !exists {
				result.ErrorCount++
				result.Errors = append(result.Errors, map[string]string{
					"line":    fmt.Sprintf("%d", userID),
					"content": fmt.Sprintf("用户ID %d", userID),
					"message": "用户不存在",
				})
				continue
			}
			if !isValidEmailAddress(user.Email) {
				result.ErrorCount++
				result.Errors = append(result.Errors, map[string]string{
					"line":    fmt.Sprintf("%d", userID),
					"content": strings.TrimSpace(user.Email),
					"message": "邮箱格式无效",
				})
				continue
			}

			_, created, err := ensureImportedUserDeliveryRecipient(r.Context(), tx, lockedActivity, user)
			if err != nil {
				result.ErrorCount++
				result.Errors = append(result.Errors, map[string]string{
					"line":    fmt.Sprintf("%d", userID),
					"content": strings.TrimSpace(user.Email),
					"message": err.Error(),
				})
				continue
			}
			if created {
				result.CreatedCount++
			} else {
				result.ReusedCount++
			}
		}

		if result.CreatedCount < 1 && result.ReusedCount < 1 {
			writeJSONError(w, http.StatusBadRequest, "没有可加入的投放对象")
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象加入失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   result,
		})
	}
}

func ActivityDeliveryRecipientRegenerateLinkHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activity, ok := loadMutableActivityForDelivery(w, r, db)
		if !ok {
			return
		}
		recipientID, err := parsePositiveIntStrict(mux.Vars(r)["recipient_id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的投放对象ID")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		lockedActivity, found, err := getActivityByID(r.Context(), tx, activity.ID, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "活动不存在")
			return
		}

		recipient, found, err := getDeliveryRecipientByID(r.Context(), tx, activity.ID, recipientID, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象读取失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "投放对象不存在")
			return
		}

		newLink, err := createActivityGeneratedLink(r.Context(), tx, lockedActivity, recipient.ImportedUserID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "新链接生成失败")
			return
		}
		if _, err := tx.ExecContext(
			r.Context(),
			`UPDATE activity_delivery_recipients
			 SET generated_link_id = ?, updated_at = CURRENT_TIMESTAMP
			 WHERE id = ?`,
			newLink.LinkID,
			recipient.RecipientID,
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象更新失败")
			return
		}
		if err := softDeleteLinkByID(r.Context(), tx, recipient.LinkID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "旧链接失效失败")
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "链接重建失败")
			return
		}

		refreshed, found, err := getDeliveryRecipientByID(r.Context(), db, activity.ID, recipientID, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象读取失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "投放对象不存在")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"recipient": serializeActivityDeliveryRecipient(
					publicFrontendBaseURL(r, cfg),
					adminFrontendBaseURL(r, cfg),
					resolvedAdminBasePath(cfg),
					time.Now(),
					refreshed,
					cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != "",
				),
			},
		})
	}
}

func ActivityDeliveryRecipientDeleteHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activity, ok := loadMutableActivityForDelivery(w, r, db)
		if !ok {
			return
		}
		recipientID, err := parsePositiveIntStrict(mux.Vars(r)["recipient_id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的投放对象ID")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		recipient, found, err := getDeliveryRecipientByID(r.Context(), tx, activity.ID, recipientID, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象读取失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "投放对象不存在")
			return
		}

		if _, err := tx.ExecContext(r.Context(), `DELETE FROM activity_delivery_recipients WHERE id = ?`, recipientID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象移除失败")
			return
		}
		if err := softDeleteLinkByID(r.Context(), tx, recipient.LinkID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "链接失效失败")
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "投放对象移除失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"recipient_id": recipientID,
			},
		})
	}
}

func loadMutableActivityForDelivery(w http.ResponseWriter, r *http.Request, db *sql.DB) (activityRecord, bool) {
	activityID, err := parsePositiveIntStrict(mux.Vars(r)["id"])
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
		return activityRecord{}, false
	}
	activity, found, err := getActivityByID(r.Context(), db, activityID, false)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "活动信息加载失败")
		return activityRecord{}, false
	}
	if !found {
		writeJSONError(w, http.StatusNotFound, "活动不存在")
		return activityRecord{}, false
	}
	if !activityAllowsLinkManagement(activity) {
		writeJSONError(w, http.StatusBadRequest, "当前活动已归档，不能继续维护投放对象")
		return activityRecord{}, false
	}
	return activity, true
}

func splitBulkRecipientLines(content string) []string {
	replacer := strings.NewReplacer(
		"\r\n", "\n",
		"\r", "\n",
		"\u2028", "\n",
		"\u2029", "\n",
	)
	raw := strings.Split(replacer.Replace(content), "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		trimmed := sanitizeRecipientText(line)
		if trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines
}

func parseBulkRecipientLine(line string) (string, string, string, error) {
	normalized := strings.NewReplacer(
		"，", ",",
		"；", ",",
		";", ",",
	).Replace(sanitizeRecipientText(line))
	var parts []string
	if strings.Contains(normalized, "\t") {
		parts = strings.Split(normalized, "\t")
	} else {
		parts = strings.Split(normalized, ",")
	}
	if len(parts) != 3 {
		return "", "", "", fmt.Errorf("格式应为 邮箱,姓名,部门")
	}
	email := sanitizeRecipientText(parts[0])
	name := sanitizeRecipientText(parts[1])
	department := sanitizeRecipientText(parts[2])
	if email == "" || name == "" || department == "" {
		return "", "", "", fmt.Errorf("邮箱、姓名、部门都不能为空")
	}
	return email, name, department, nil
}

func normalizeDeliveryRecipientEmail(email string) string {
	return strings.ToLower(sanitizeRecipientText(email))
}

func sanitizeRecipientText(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '\uFEFF', '\u200B', '\u200C', '\u200D', '\u2060':
			return -1
		case '\u00A0':
			return ' '
		default:
			return r
		}
	}, trimmed)
	return strings.TrimSpace(cleaned)
}

func normalizeDeliveryRecipientSource(source string) string {
	switch strings.TrimSpace(source) {
	case deliveryRecipientSourceImportedUser:
		return deliveryRecipientSourceImportedUser
	case deliveryRecipientSourceLegacyLink:
		return deliveryRecipientSourceLegacyLink
	default:
		return deliveryRecipientSourceManual
	}
}

func deliveryRecipientSourceLabel(source string) string {
	switch normalizeDeliveryRecipientSource(source) {
	case deliveryRecipientSourceImportedUser:
		return "全局用户"
	case deliveryRecipientSourceLegacyLink:
		return "历史链接"
	default:
		return "手动新增"
	}
}

func buildDeliveryRecipientStats(list []deliveryRecipientRecord) deliveryRecipientStats {
	stats := deliveryRecipientStats{Total: len(list)}
	for _, item := range list {
		switch normalizeDeliveryRecipientSource(item.SourceType) {
		case deliveryRecipientSourceImportedUser:
			stats.ImportedTotal++
		case deliveryRecipientSourceLegacyLink:
			stats.LegacyTotal++
		default:
			stats.ManualTotal++
		}
	}
	return stats
}

func serializeActivityDeliveryRecipient(baseURL, adminBaseURL, adminBasePath string, now time.Time, item deliveryRecipientRecord, useStaticFrontendLinks bool) map[string]interface{} {
	active, statusCode, statusLabel, effectiveCount, remaining := resolveLinkStatus(
		now,
		item.Expiration,
		item.SubmissionCount,
		item.MaxSubmissions,
		item.IsUsed,
		item.IsPaused,
	)
	if item.IsDeleted || item.LinkID < 1 {
		active = false
		statusCode = linkStatusDeleted
		statusLabel = "已失效"
	}

	linkURL := ""
	adminURL := ""
	if strings.TrimSpace(item.Hash) != "" {
		linkURL = claimFrontendURL(baseURL, item.PageTemplate, item.Hash, useStaticFrontendLinks)
		adminURL = adminHashURL(adminBaseURL, adminBasePath, item.Hash)
	}

	payload := map[string]interface{}{
		"id":                    item.RecipientID,
		"activity_id":           item.ActivityID,
		"source_type":           normalizeDeliveryRecipientSource(item.SourceType),
		"source_label":          deliveryRecipientSourceLabel(item.SourceType),
		"imported_user_id":      item.ImportedUserID,
		"user_id":               item.UserID,
		"name":                  item.Username,
		"email":                 item.Email,
		"department":            item.Department,
		"generated_link_id":     item.LinkID,
		"hash":                  item.Hash,
		"link":                  linkURL,
		"admin_link":            adminURL,
		"page_template":         item.PageTemplate,
		"page_template_label":   pageTemplateLabel(item.PageTemplate),
		"is_active":             active,
		"is_deleted":            item.IsDeleted,
		"status":                statusLabel,
		"status_code":           statusCode,
		"max_submissions":       item.MaxSubmissions,
		"submission_count":      effectiveCount,
		"remaining_submissions": remaining,
		"expires":               item.Expiration.In(time.Local).Format(linkTimeLayout),
		"expires_raw":           item.Expiration.Format(time.RFC3339),
		"latest_item_id":        nullableInt64(item.LatestItemID),
		"latest_send_status":    nullableString(item.LatestSendStatus),
		"latest_click_count":    nullableInt64(item.LatestClickCount),
		"latest_submit_count":   nullableInt64(item.LatestSubmitCount),
		"latest_sent_at":        formatNullTime(item.LatestSentAt),
		"latest_error_message":  nullableString(item.LatestErrorMessage),
	}
	return payload
}

func nullableInt64(value sql.NullInt64) interface{} {
	if !value.Valid {
		return nil
	}
	return value.Int64
}

func nullableString(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return strings.TrimSpace(value.String)
}

func deliveryRecipientSelectQuery(whereClause string) string {
	query := `
		SELECT
			r.id,
			r.activity_id,
			COALESCE(r.source_type, '` + deliveryRecipientSourceManual + `'),
			COALESCE(r.imported_user_id, 0),
			COALESCE(l.id, 0),
			COALESCE(l.user_id, 0),
			COALESCE(l.link_hash, ''),
			COALESCE(l.expiration, CURRENT_TIMESTAMP),
			COALESCE(l.is_used, 0),
			COALESCE(l.is_paused, 0),
			COALESCE(l.is_deleted, 0),
			COALESCE(l.max_submissions, 1),
			COALESCE(l.submission_count, 0),
			COALESCE(l.page_template, '` + defaultLinkPageTemplate + `'),
			` + mysqlPreferredTextExpr("r.name", "u.username") + `,
			` + mysqlPreferredTextExpr("r.email", "u.email") + `,
			` + mysqlPreferredTextExpr("r.department", "u.department") + `,
			latest.id,
			latest.send_status,
			latest.click_count,
			latest.submit_count,
			latest.sent_at,
			latest.error_message
		FROM activity_delivery_recipients r
		LEFT JOIN generated_links l ON l.id = r.generated_link_id
		LEFT JOIN imported_users u ON u.id = r.imported_user_id
		LEFT JOIN (
			SELECT
				i.id,
				i.generated_link_id,
				i.send_status,
				i.click_count,
				i.submit_count,
				i.sent_at,
				i.error_message
			FROM mail_send_items i
			INNER JOIN (
				SELECT generated_link_id, MAX(id) AS max_id
				FROM mail_send_items
				WHERE activity_id = ?
				GROUP BY generated_link_id
			) latest_idx ON latest_idx.max_id = i.id
		) latest ON latest.generated_link_id = r.generated_link_id
	`
	if strings.TrimSpace(whereClause) != "" {
		query += " WHERE " + whereClause
	}
	query += " ORDER BY r.id DESC"
	return query
}

func scanDeliveryRecipientRecord(scan func(dest ...interface{}) error) (deliveryRecipientRecord, error) {
	var item deliveryRecipientRecord
	if err := scan(
		&item.RecipientID,
		&item.ActivityID,
		&item.SourceType,
		&item.ImportedUserID,
		&item.LinkID,
		&item.UserID,
		&item.Hash,
		&item.Expiration,
		&item.IsUsed,
		&item.IsPaused,
		&item.IsDeleted,
		&item.MaxSubmissions,
		&item.SubmissionCount,
		&item.PageTemplate,
		&item.Username,
		&item.Email,
		&item.Department,
		&item.LatestItemID,
		&item.LatestSendStatus,
		&item.LatestClickCount,
		&item.LatestSubmitCount,
		&item.LatestSentAt,
		&item.LatestErrorMessage,
	); err != nil {
		return deliveryRecipientRecord{}, err
	}
	item.SourceType = normalizeDeliveryRecipientSource(item.SourceType)
	item.PageTemplate = normalizePageTemplate(item.PageTemplate)
	item.MaxSubmissions = normalizePositiveLimit(item.MaxSubmissions)
	item.SubmissionCount = effectiveSubmissionCount(item.SubmissionCount, item.MaxSubmissions, item.IsUsed)
	item.Email = strings.TrimSpace(item.Email)
	item.Username = strings.TrimSpace(item.Username)
	item.Department = strings.TrimSpace(item.Department)
	return item, nil
}

func getDeliveryRecipientByID(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}, activityID, recipientID int, lock bool) (deliveryRecipientRecord, bool, error) {
	query := deliveryRecipientSelectQuery("r.activity_id = ? AND r.id = ?") + " LIMIT 1"
	if lock {
		query += " FOR UPDATE"
	}
	row := queryer.QueryRowContext(ctx, query, activityID, activityID, recipientID)
	item, err := scanDeliveryRecipientRecord(row.Scan)
	if err == sql.ErrNoRows {
		return deliveryRecipientRecord{}, false, nil
	}
	if err != nil {
		return deliveryRecipientRecord{}, false, err
	}
	return item, true, nil
}

func getDeliveryRecipientByEmail(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}, activityID int, normalizedEmail string, lock bool) (deliveryRecipientRecord, bool, error) {
	query := deliveryRecipientSelectQuery("r.activity_id = ? AND (r.normalized_email COLLATE "+mysqlUnicodeCICollation+") = "+mysqlUnicodeParamExpr()) + " LIMIT 1"
	if lock {
		query += " FOR UPDATE"
	}
	row := queryer.QueryRowContext(ctx, query, activityID, activityID, normalizedEmail)
	item, err := scanDeliveryRecipientRecord(row.Scan)
	if err == sql.ErrNoRows {
		return deliveryRecipientRecord{}, false, nil
	}
	if err != nil {
		return deliveryRecipientRecord{}, false, err
	}
	return item, true, nil
}

func loadDeliveryRecipientsByActivity(ctx context.Context, db *sql.DB, activityID int) ([]deliveryRecipientRecord, error) {
	rows, err := db.QueryContext(
		ctx,
		deliveryRecipientSelectQuery("r.activity_id = ?"),
		activityID,
		activityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]deliveryRecipientRecord, 0)
	for rows.Next() {
		item, scanErr := scanDeliveryRecipientRecord(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func createActivityGeneratedLink(ctx context.Context, tx *sql.Tx, activity activityRecord, userID int) (deliveryRecipientRecord, error) {
	pageTemplate := normalizePageTemplate(activity.PageTemplate)
	expireDays := normalizePositiveInt(activity.DefaultExpireDays, 7)
	maxSubmissions := normalizePositiveInt(activity.DefaultMaxSubmissions, 1)
	expiration := time.Now().AddDate(0, 0, expireDays)
	hash := generateLinkHash(userID)

	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO generated_links
			(activity_id, user_id, link_hash, expiration, is_used, is_paused, max_submissions, submission_count, last_submitted_at, page_template, template_version_id)
		 VALUES (?, ?, ?, ?, 0, 0, ?, 0, NULL, ?, ?)`,
		activity.ID,
		nullIfZero(userID),
		hash,
		expiration,
		maxSubmissions,
		pageTemplate,
		nullIfZero(activity.DefaultTemplateVersionID),
	)
	if err != nil {
		return deliveryRecipientRecord{}, err
	}
	linkID64, err := result.LastInsertId()
	if err != nil {
		return deliveryRecipientRecord{}, err
	}
	return deliveryRecipientRecord{
		ActivityID:      activity.ID,
		ImportedUserID:  userID,
		UserID:          userID,
		LinkID:          int(linkID64),
		Hash:            hash,
		Expiration:      expiration,
		MaxSubmissions:  maxSubmissions,
		SubmissionCount: 0,
		PageTemplate:    pageTemplate,
	}, nil
}

func softDeleteLinkByID(ctx context.Context, tx *sql.Tx, linkID int) error {
	if linkID < 1 {
		return nil
	}
	_, err := tx.ExecContext(
		ctx,
		`UPDATE generated_links
		 SET is_deleted = 1, deleted_at = COALESCE(deleted_at, CURRENT_TIMESTAMP), is_paused = 1
		 WHERE id = ?`,
		linkID,
	)
	return err
}

func ensureManualDeliveryRecipient(ctx context.Context, tx *sql.Tx, activity activityRecord, email, name, department string) (int, bool, error) {
	normalizedEmail := normalizeDeliveryRecipientEmail(email)
	if !isValidEmailAddress(normalizedEmail) {
		return 0, false, fmt.Errorf("请填写有效的邮箱地址")
	}
	name = strings.TrimSpace(name)
	department = strings.TrimSpace(department)
	if name == "" {
		return 0, false, fmt.Errorf("请填写姓名")
	}
	if department == "" {
		return 0, false, fmt.Errorf("请填写部门")
	}

	existing, found, err := getDeliveryRecipientByEmail(ctx, tx, activity.ID, normalizedEmail, true)
	if err != nil {
		return 0, false, err
	}
	if found {
		return existing.RecipientID, false, nil
	}

	reusable, found, err := findReusableGeneratedLinkByEmail(ctx, tx, activity.ID, normalizedEmail)
	if err != nil {
		return 0, false, err
	}
	if !found {
		reusable, err = createActivityGeneratedLink(ctx, tx, activity, 0)
		if err != nil {
			return 0, false, err
		}
	}

	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO activity_delivery_recipients
			(activity_id, source_type, imported_user_id, email, normalized_email, name, department, generated_link_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		activity.ID,
		chooseRecipientSourceForManual(reusable.ImportedUserID),
		nullIfZero(reusable.ImportedUserID),
		normalizedEmail,
		normalizedEmail,
		name,
		department,
		reusable.LinkID,
	)
	if err != nil {
		return 0, false, err
	}
	id64, err := result.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	return int(id64), true, nil
}

func chooseRecipientSourceForManual(importedUserID int) string {
	if importedUserID > 0 {
		return deliveryRecipientSourceLegacyLink
	}
	return deliveryRecipientSourceManual
}

func ensureImportedUserDeliveryRecipient(ctx context.Context, tx *sql.Tx, activity activityRecord, user linkUserSummary) (int, bool, error) {
	normalizedEmail := normalizeDeliveryRecipientEmail(user.Email)
	if !isValidEmailAddress(normalizedEmail) {
		return 0, false, fmt.Errorf("邮箱格式无效")
	}

	existing, found, err := getDeliveryRecipientByEmail(ctx, tx, activity.ID, normalizedEmail, true)
	if err != nil {
		return 0, false, err
	}
	if found {
		if existing.ImportedUserID != user.ID || existing.SourceType != deliveryRecipientSourceImportedUser {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE activity_delivery_recipients
				 SET imported_user_id = ?, source_type = ?, email = ?, normalized_email = ?, name = ?, department = ?, updated_at = CURRENT_TIMESTAMP
				 WHERE id = ?`,
				user.ID,
				deliveryRecipientSourceImportedUser,
				normalizedEmail,
				normalizedEmail,
				strings.TrimSpace(user.Username),
				strings.TrimSpace(user.Department),
				existing.RecipientID,
			); err != nil {
				return 0, false, err
			}
			if existing.LinkID > 0 {
				if _, err := tx.ExecContext(ctx, `UPDATE generated_links SET user_id = ? WHERE id = ?`, user.ID, existing.LinkID); err != nil {
					return 0, false, err
				}
			}
		}
		return existing.RecipientID, false, nil
	}

	reusable, found, err := findReusableGeneratedLinkByEmail(ctx, tx, activity.ID, normalizedEmail)
	if err != nil {
		return 0, false, err
	}
	if !found {
		reusable, err = createActivityGeneratedLink(ctx, tx, activity, user.ID)
		if err != nil {
			return 0, false, err
		}
	} else if reusable.LinkID > 0 && reusable.ImportedUserID != user.ID {
		if _, err := tx.ExecContext(ctx, `UPDATE generated_links SET user_id = ? WHERE id = ?`, user.ID, reusable.LinkID); err != nil {
			return 0, false, err
		}
	}

	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO activity_delivery_recipients
			(activity_id, source_type, imported_user_id, email, normalized_email, name, department, generated_link_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		activity.ID,
		deliveryRecipientSourceImportedUser,
		user.ID,
		normalizedEmail,
		normalizedEmail,
		strings.TrimSpace(user.Username),
		strings.TrimSpace(user.Department),
		reusable.LinkID,
	)
	if err != nil {
		return 0, false, err
	}
	id64, err := result.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	return int(id64), true, nil
}

func syncImportedUserDeliveryRecipientLink(ctx context.Context, tx *sql.Tx, activityID int, user linkUserSummary, linkID int) error {
	normalizedEmail := normalizeDeliveryRecipientEmail(user.Email)
	if linkID < 1 || !isValidEmailAddress(normalizedEmail) {
		return nil
	}

	existing, found, err := getDeliveryRecipientByEmail(ctx, tx, activityID, normalizedEmail, true)
	if err != nil {
		return err
	}
	if found {
		_, err := tx.ExecContext(
			ctx,
			`UPDATE activity_delivery_recipients
			 SET source_type = ?, imported_user_id = ?, email = ?, normalized_email = ?, name = ?, department = ?, generated_link_id = ?, updated_at = CURRENT_TIMESTAMP
			 WHERE id = ?`,
			deliveryRecipientSourceImportedUser,
			user.ID,
			normalizedEmail,
			normalizedEmail,
			strings.TrimSpace(user.Username),
			strings.TrimSpace(user.Department),
			linkID,
			existing.RecipientID,
		)
		if err == nil && existing.LinkID > 0 {
			_, err = tx.ExecContext(ctx, `UPDATE generated_links SET user_id = ? WHERE id = ?`, user.ID, existing.LinkID)
		}
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO activity_delivery_recipients
			(activity_id, source_type, imported_user_id, email, normalized_email, name, department, generated_link_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		activityID,
		deliveryRecipientSourceImportedUser,
		user.ID,
		normalizedEmail,
		normalizedEmail,
		strings.TrimSpace(user.Username),
		strings.TrimSpace(user.Department),
		linkID,
	)
	return err
}

func findReusableGeneratedLinkByEmail(ctx context.Context, tx *sql.Tx, activityID int, normalizedEmail string) (deliveryRecipientRecord, bool, error) {
	normalizedEmailExpr := "LOWER(TRIM(" + mysqlPreferredTextExpr("adr.email", "u.email") + ")) COLLATE " + mysqlUnicodeCICollation
	row := tx.QueryRowContext(
		ctx,
		`SELECT
			COALESCE(gl.id, 0),
			COALESCE(gl.user_id, 0),
			COALESCE(gl.link_hash, ''),
			gl.expiration,
			COALESCE(gl.is_used, 0),
			COALESCE(gl.is_paused, 0),
			COALESCE(gl.is_deleted, 0),
			COALESCE(gl.max_submissions, 1),
			COALESCE(gl.submission_count, 0),
			COALESCE(gl.page_template, '`+defaultLinkPageTemplate+`'),
			`+mysqlPreferredTextExpr("adr.name", "u.username")+`,
			`+mysqlPreferredTextExpr("adr.email", "u.email")+`,
			`+mysqlPreferredTextExpr("adr.department", "u.department")+`
		 FROM generated_links gl
		 LEFT JOIN imported_users u ON u.id = gl.user_id
		 LEFT JOIN activity_delivery_recipients adr ON adr.generated_link_id = gl.id
		 WHERE gl.activity_id = ?
		   AND COALESCE(gl.is_deleted, 0) = 0
		   AND `+normalizedEmailExpr+` = `+mysqlUnicodeParamExpr()+`
		 ORDER BY gl.id DESC
		 LIMIT 1
		 FOR UPDATE`,
		activityID,
		normalizedEmail,
	)

	var item deliveryRecipientRecord
	if err := row.Scan(
		&item.LinkID,
		&item.ImportedUserID,
		&item.Hash,
		&item.Expiration,
		&item.IsUsed,
		&item.IsPaused,
		&item.IsDeleted,
		&item.MaxSubmissions,
		&item.SubmissionCount,
		&item.PageTemplate,
		&item.Username,
		&item.Email,
		&item.Department,
	); err != nil {
		if err == sql.ErrNoRows {
			return deliveryRecipientRecord{}, false, nil
		}
		return deliveryRecipientRecord{}, false, err
	}
	item.UserID = item.ImportedUserID
	item.PageTemplate = normalizePageTemplate(item.PageTemplate)
	item.MaxSubmissions = normalizePositiveLimit(item.MaxSubmissions)
	item.SubmissionCount = effectiveSubmissionCount(item.SubmissionCount, item.MaxSubmissions, item.IsUsed)
	return item, true, nil
}
