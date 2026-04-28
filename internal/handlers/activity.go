package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

const (
	activityStatusDraft     = "draft"
	activityStatusPublished = "published"
	activityStatusOffline   = "offline"
	activityStatusArchived  = "archived"

	activityAvailabilityDraft    = "activity_draft"
	activityAvailabilityOffline  = "activity_offline"
	activityAvailabilityArchived = "activity_archived"
	activityAvailabilitySchedule = "activity_scheduled"
	activityAvailabilityEnded    = "activity_ended"
)

var activityKeyPattern = regexp.MustCompile(`[^a-z0-9-]+`)

type activityQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

type activityRecord struct {
	ID                    int
	ActivityKey           string
	Title                 string
	Description           string
	Status                string
	PageTemplate          string
	DefaultTemplateVersionID int
	DefaultTemplateVersion claimTemplateVersionRecord
	DefaultExpireDays     int
	DefaultMaxSubmissions int
	StartAt               sql.NullTime
	EndAt                 sql.NullTime
	CreatedAt             time.Time
	UpdatedAt             time.Time
	LinkCount             int
	AvailableLinkCount    int
	SubmissionCount       int
	AccessCount           int
}

type activityPayload struct {
	Title                 string `json:"title"`
	Description           string `json:"description"`
	Status                string `json:"status"`
	PageTemplate          string `json:"page_template"`
	DefaultTemplateVersionID int `json:"default_template_version_id"`
	DefaultExpireDays     int    `json:"default_expire_days"`
	DefaultMaxSubmissions int    `json:"default_max_submissions"`
	StartAt               string `json:"start_at"`
	EndAt                 string `json:"end_at"`
}

func ActivityManagementHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			activities, err := loadActivities(r.Context(), db)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动列表加载失败")
				return
			}

			stats := map[string]int{
				"total":       len(activities),
				"draft":       0,
				"published":   0,
				"offline":     0,
				"archived":    0,
				"links":       0,
				"submissions": 0,
				"accesses":    0,
			}
			items := make([]map[string]interface{}, 0, len(activities))
			for _, activity := range activities {
				switch normalizeActivityStatus(activity.Status) {
				case activityStatusDraft:
					stats["draft"]++
				case activityStatusPublished:
					stats["published"]++
				case activityStatusOffline:
					stats["offline"]++
				case activityStatusArchived:
					stats["archived"]++
				}
				stats["links"] += activity.LinkCount
				stats["submissions"] += activity.SubmissionCount
				stats["accesses"] += activity.AccessCount
				items = append(items, serializeActivityRecord(time.Now(), activity))
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"stats": stats,
					"list":  items,
				},
			})
		case http.MethodPost:
			var payload activityPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}

			selectedTemplate, err := resolvePublishedTemplateSelection(r.Context(), db, payload.DefaultTemplateVersionID, payload.PageTemplate)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			payload.PageTemplate = selectedTemplate.Type
			record, startAtValue, endAtValue, err := normalizeActivityPayload(payload)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			record.ActivityKey = buildActivityKey(record.Title)
			record.DefaultTemplateVersionID = selectedTemplate.VersionID

			result, err := db.ExecContext(
				r.Context(),
				`INSERT INTO activities
					(activity_key, title, description, status, page_template, default_template_version_id, default_expire_days, default_max_submissions, start_at, end_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				record.ActivityKey,
				record.Title,
				record.Description,
				record.Status,
				record.PageTemplate,
				nullIfZero(record.DefaultTemplateVersionID),
				record.DefaultExpireDays,
				record.DefaultMaxSubmissions,
				startAtValue,
				endAtValue,
			)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动创建失败")
				return
			}

			activityID, err := result.LastInsertId()
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动创建结果读取失败")
				return
			}

			created, found, err := getActivityByID(r.Context(), db, int(activityID), false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动创建结果读取失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusInternalServerError, "活动创建结果读取失败")
				return
			}
			if _, err := ensureActivityForm(r.Context(), db, created); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动默认表单初始化失败")
				return
			}
			if err := ensureActivityModules(r.Context(), db, created.ID); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动插件初始化失败")
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data":   serializeActivityRecord(time.Now(), created),
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func ActivityDetailHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parsePositiveIntStrict(mux.Vars(r)["id"])
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的活动ID")
			return
		}

		switch r.Method {
		case http.MethodGet:
			record, found, err := getActivityByID(r.Context(), db, id, false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动详情加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "活动不存在")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data":   serializeActivityRecord(time.Now(), record),
			})
		case http.MethodPut:
			var payload activityPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}

			existing, found, err := getActivityByID(r.Context(), db, id, false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动详情加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "活动不存在")
				return
			}

			record, startAtValue, endAtValue, err := normalizeActivityPayload(payload)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			selectedTemplate, err := resolvePublishedTemplateSelection(r.Context(), db, payload.DefaultTemplateVersionID, payload.PageTemplate)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			record.ID = existing.ID
			record.ActivityKey = existing.ActivityKey
			record.PageTemplate = selectedTemplate.Type
			record.DefaultTemplateVersionID = selectedTemplate.VersionID

			if _, err := db.ExecContext(
				r.Context(),
				`UPDATE activities
				 SET title = ?, description = ?, status = ?, page_template = ?, default_template_version_id = ?, default_expire_days = ?, default_max_submissions = ?, start_at = ?, end_at = ?
				 WHERE id = ?`,
				record.Title,
				record.Description,
				record.Status,
				record.PageTemplate,
				nullIfZero(record.DefaultTemplateVersionID),
				record.DefaultExpireDays,
				record.DefaultMaxSubmissions,
				startAtValue,
				endAtValue,
				id,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动更新失败")
				return
			}

			updated, found, err := getActivityByID(r.Context(), db, id, false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动更新结果读取失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusInternalServerError, "活动更新结果读取失败")
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data":   serializeActivityRecord(time.Now(), updated),
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func loadActivities(ctx context.Context, db *sql.DB) ([]activityRecord, error) {
	rows, err := db.QueryContext(ctx, activityAdminSelectQuery("", false))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]activityRecord, 0)
	for rows.Next() {
		record, err := scanActivityRecord(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, record)
	}

	return list, rows.Err()
}

func getActivityByID(ctx context.Context, queryer activityQueryer, id int, lock bool) (activityRecord, bool, error) {
	query := `
		SELECT
			a.id,
			COALESCE(a.activity_key, ''),
			COALESCE(a.title, ''),
			COALESCE(a.description, ''),
			COALESCE(a.status, '` + activityStatusDraft + `'),
			COALESCE(a.page_template, '` + defaultLinkPageTemplate + `'),
			COALESCE(a.default_template_version_id, 0),
			COALESCE(tv.id, 0),
			COALESCE(tv.version_no, 0),
			COALESCE(tv.entry_html, ''),
			COALESCE(tv.preview_image_path, ''),
			COALESCE(tv.status, ''),
			COALESCE(tt.template_key, ''),
			COALESCE(tt.name, ''),
			COALESCE(tt.description, ''),
			COALESCE(tt.template_type, COALESCE(a.page_template, '` + defaultLinkPageTemplate + `')),
			COALESCE(tt.source_type, '` + templateSourceBuiltin + `'),
			COALESCE(a.default_expire_days, 7),
			COALESCE(a.default_max_submissions, 1),
			a.start_at,
			a.end_at,
			a.created_at,
			a.updated_at,
			COALESCE(ls.link_count, 0),
			COALESCE(ls.available_link_count, 0),
			COALESCE(ss.submission_count, 0),
			COALESCE(es.access_count, 0)
		FROM activities a
		LEFT JOIN (
			SELECT
				gl.activity_id,
				COUNT(*) AS link_count,
				SUM(
					CASE
						WHEN COALESCE(gl.is_deleted, 0) = 0
						 AND COALESCE(gl.is_paused, 0) = 0
						 AND gl.expiration > NOW()
						 AND COALESCE(gl.submission_count, 0) < CASE WHEN COALESCE(gl.max_submissions, 0) < 1 THEN 1 ELSE gl.max_submissions END
						THEN 1 ELSE 0
					END
				) AS available_link_count
			FROM generated_links gl
			WHERE gl.activity_id IS NOT NULL
			GROUP BY gl.activity_id
		) ls ON ls.activity_id = a.id
		LEFT JOIN (
			SELECT
				gl.activity_id,
				COUNT(*) AS submission_count
			FROM souvenirs s
			INNER JOIN generated_links gl ON gl.id = s.generated_link_id
			WHERE gl.activity_id IS NOT NULL
			GROUP BY gl.activity_id
		) ss ON ss.activity_id = a.id
		LEFT JOIN (
			SELECT
				gl.activity_id,
				COUNT(*) AS access_count
			FROM client_access_events ae
			INNER JOIN generated_links gl ON gl.id = ae.generated_link_id
			WHERE gl.activity_id IS NOT NULL
			GROUP BY gl.activity_id
		) es ON es.activity_id = a.id
		LEFT JOIN claim_template_versions tv ON tv.id = a.default_template_version_id
		LEFT JOIN claim_templates tt ON tt.id = tv.template_id
		WHERE a.id = ?
		LIMIT 1
	`
	if lock {
		query += " FOR UPDATE"
	}

	record, err := scanActivityRecord(queryer.QueryRowContext(ctx, query, id).Scan)
	if err == sql.ErrNoRows {
		return activityRecord{}, false, nil
	}
	if err != nil {
		return activityRecord{}, false, err
	}
	return record, true, nil
}

func activityAdminSelectQuery(whereClause string, lock bool) string {
	query := `
		SELECT
			a.id,
			COALESCE(a.activity_key, ''),
			COALESCE(a.title, ''),
			COALESCE(a.description, ''),
			COALESCE(a.status, '` + activityStatusDraft + `'),
			COALESCE(a.page_template, '` + defaultLinkPageTemplate + `'),
			COALESCE(a.default_template_version_id, 0),
			COALESCE(tv.id, 0),
			COALESCE(tv.version_no, 0),
			COALESCE(tv.entry_html, ''),
			COALESCE(tv.preview_image_path, ''),
			COALESCE(tv.status, ''),
			COALESCE(tt.template_key, ''),
			COALESCE(tt.name, ''),
			COALESCE(tt.description, ''),
			COALESCE(tt.template_type, COALESCE(a.page_template, '` + defaultLinkPageTemplate + `')),
			COALESCE(tt.source_type, '` + templateSourceBuiltin + `'),
			COALESCE(a.default_expire_days, 7),
			COALESCE(a.default_max_submissions, 1),
			a.start_at,
			a.end_at,
			a.created_at,
			a.updated_at,
			COALESCE(ls.link_count, 0),
			COALESCE(ls.available_link_count, 0),
			COALESCE(ss.submission_count, 0),
			COALESCE(es.access_count, 0)
		FROM activities a
		LEFT JOIN (
			SELECT
				gl.activity_id,
				COUNT(*) AS link_count,
				SUM(
					CASE
						WHEN COALESCE(gl.is_deleted, 0) = 0
						 AND COALESCE(gl.is_paused, 0) = 0
						 AND gl.expiration > NOW()
						 AND COALESCE(gl.submission_count, 0) < CASE WHEN COALESCE(gl.max_submissions, 0) < 1 THEN 1 ELSE gl.max_submissions END
						THEN 1 ELSE 0
					END
				) AS available_link_count
			FROM generated_links gl
			WHERE gl.activity_id IS NOT NULL
			GROUP BY gl.activity_id
		) ls ON ls.activity_id = a.id
		LEFT JOIN (
			SELECT
				gl.activity_id,
				COUNT(*) AS submission_count
			FROM souvenirs s
			INNER JOIN generated_links gl ON gl.id = s.generated_link_id
			WHERE gl.activity_id IS NOT NULL
			GROUP BY gl.activity_id
		) ss ON ss.activity_id = a.id
		LEFT JOIN (
			SELECT
				gl.activity_id,
				COUNT(*) AS access_count
			FROM client_access_events ae
			INNER JOIN generated_links gl ON gl.id = ae.generated_link_id
			WHERE gl.activity_id IS NOT NULL
			GROUP BY gl.activity_id
		) es ON es.activity_id = a.id
		LEFT JOIN claim_template_versions tv ON tv.id = a.default_template_version_id
		LEFT JOIN claim_templates tt ON tt.id = tv.template_id
	`
	if trimmed := strings.TrimSpace(whereClause); trimmed != "" {
		query += " " + trimmed
	}
	query += `
		ORDER BY
			CASE COALESCE(a.status, '` + activityStatusDraft + `')
				WHEN '` + activityStatusPublished + `' THEN 0
				WHEN '` + activityStatusDraft + `' THEN 1
				WHEN '` + activityStatusOffline + `' THEN 2
				ELSE 3
			END,
			a.updated_at DESC,
			a.id DESC
	`
	if lock {
		query += " FOR UPDATE"
	}
	return query
}

func scanActivityRecord(scan func(dest ...interface{}) error) (activityRecord, error) {
	var record activityRecord
	if err := scan(
		&record.ID,
		&record.ActivityKey,
		&record.Title,
		&record.Description,
		&record.Status,
		&record.PageTemplate,
		&record.DefaultTemplateVersionID,
		&record.DefaultTemplateVersion.ID,
		&record.DefaultTemplateVersion.VersionNo,
		&record.DefaultTemplateVersion.EntryHTML,
		&record.DefaultTemplateVersion.PreviewImagePath,
		&record.DefaultTemplateVersion.Status,
		&record.DefaultTemplateVersion.TemplateKey,
		&record.DefaultTemplateVersion.TemplateName,
		&record.DefaultTemplateVersion.TemplateDescription,
		&record.DefaultTemplateVersion.TemplateType,
		&record.DefaultTemplateVersion.TemplateSourceType,
		&record.DefaultExpireDays,
		&record.DefaultMaxSubmissions,
		&record.StartAt,
		&record.EndAt,
		&record.CreatedAt,
		&record.UpdatedAt,
		&record.LinkCount,
		&record.AvailableLinkCount,
		&record.SubmissionCount,
		&record.AccessCount,
	); err != nil {
		return activityRecord{}, err
	}
	record.Status = normalizeActivityStatus(record.Status)
	record.PageTemplate = normalizePageTemplate(record.PageTemplate)
	record.DefaultTemplateVersion.TemplateType = normalizePageTemplate(record.DefaultTemplateVersion.TemplateType)
	record.DefaultTemplateVersion.TemplateSourceType = normalizeClaimTemplateSourceType(record.DefaultTemplateVersion.TemplateSourceType)
	record.DefaultTemplateVersion.Status = normalizeClaimTemplateVersionStatus(record.DefaultTemplateVersion.Status)
	record.DefaultTemplateVersion.TemplateID = record.ID
	record.DefaultExpireDays = normalizePositiveInt(record.DefaultExpireDays, 7)
	record.DefaultMaxSubmissions = normalizePositiveInt(record.DefaultMaxSubmissions, 1)
	record.Title = strings.TrimSpace(record.Title)
	record.Description = strings.TrimSpace(record.Description)
	return record, nil
}

func serializeActivityRecord(now time.Time, record activityRecord) map[string]interface{} {
	if record.ID < 1 {
		return map[string]interface{}{
			"id":                      0,
			"activity_key":            "",
			"title":                   "",
			"description":             "",
			"status":                  "",
			"status_label":            "",
			"page_template":           "",
			"page_template_label":     "",
			"default_template_version_id": 0,
			"template_id":             0,
			"template_version_id":     0,
			"template_key":            "",
			"template_name":           "",
			"template_type":           "",
			"template_source_type":    "",
			"default_expire_days":     0,
			"default_max_submissions": 0,
			"link_count":              0,
			"available_link_count":    0,
			"submission_count":        0,
			"access_count":            0,
			"is_accessible":           true,
			"availability_code":       "",
			"availability_label":      "",
			"created_at":              "",
			"updated_at":              "",
			"start_at":                "",
			"start_at_raw":            "",
			"end_at":                  "",
			"end_at_raw":              "",
		}
	}

	active, availabilityCode, availabilityLabel := resolveActivityAvailability(now, record)
	payload := map[string]interface{}{
		"id":                      record.ID,
		"activity_key":            record.ActivityKey,
		"title":                   record.Title,
		"description":             record.Description,
		"status":                  record.Status,
		"status_label":            activityStatusLabel(record.Status),
		"page_template":           record.PageTemplate,
		"page_template_label":     pageTemplateLabel(record.PageTemplate),
		"default_template_version_id": record.DefaultTemplateVersionID,
		"template_id":             0,
		"template_version_id":     0,
		"template_key":            "",
		"template_name":           "",
		"template_type":           record.PageTemplate,
		"template_source_type":    "",
		"default_expire_days":     record.DefaultExpireDays,
		"default_max_submissions": record.DefaultMaxSubmissions,
		"link_count":              record.LinkCount,
		"available_link_count":    record.AvailableLinkCount,
		"submission_count":        record.SubmissionCount,
		"access_count":            record.AccessCount,
		"is_accessible":           active,
		"availability_code":       availabilityCode,
		"availability_label":      availabilityLabel,
		"created_at":              record.CreatedAt.In(time.Local).Format(linkTimeLayout),
		"updated_at":              record.UpdatedAt.In(time.Local).Format(linkTimeLayout),
		"start_at":                "",
		"start_at_raw":            "",
		"end_at":                  "",
		"end_at_raw":              "",
	}
	if record.StartAt.Valid {
		payload["start_at"] = record.StartAt.Time.In(time.Local).Format(linkTimeLayout)
		payload["start_at_raw"] = record.StartAt.Time.Format(time.RFC3339)
	}
	if record.EndAt.Valid {
		payload["end_at"] = record.EndAt.Time.In(time.Local).Format(linkTimeLayout)
		payload["end_at_raw"] = record.EndAt.Time.Format(time.RFC3339)
	}
	if record.DefaultTemplateVersion.ID > 0 {
		summary := buildTemplateSummary(record.DefaultTemplateVersion)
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

func serializeActivitySummary(now time.Time, record activityRecord) map[string]interface{} {
	return serializeActivityRecord(now, record)
}

func normalizeActivityPayload(payload activityPayload) (activityRecord, interface{}, interface{}, error) {
	title := strings.TrimSpace(payload.Title)
	if title == "" {
		return activityRecord{}, nil, nil, fmt.Errorf("活动名称不能为空")
	}

	status, ok := validateRequestedActivityStatus(payload.Status)
	if !ok {
		return activityRecord{}, nil, nil, fmt.Errorf("活动状态无效")
	}

	pageTemplate, ok := validateRequestedPageTemplate(payload.PageTemplate)
	if !ok {
		return activityRecord{}, nil, nil, fmt.Errorf("活动模板无效")
	}

	defaultExpireDays := normalizePositiveInt(payload.DefaultExpireDays, 7)
	if defaultExpireDays < 1 {
		return activityRecord{}, nil, nil, fmt.Errorf("默认有效期必须大于 0")
	}

	defaultMaxSubmissions := normalizePositiveInt(payload.DefaultMaxSubmissions, 1)
	if defaultMaxSubmissions < 1 {
		return activityRecord{}, nil, nil, fmt.Errorf("默认提交次数上限必须大于 0")
	}

	startAt, err := parseOptionalDateTimeInput(payload.StartAt, "开始时间")
	if err != nil {
		return activityRecord{}, nil, nil, err
	}
	endAt, err := parseOptionalDateTimeInput(payload.EndAt, "结束时间")
	if err != nil {
		return activityRecord{}, nil, nil, err
	}
	if startAt.Valid && endAt.Valid && !endAt.Time.After(startAt.Time) {
		return activityRecord{}, nil, nil, fmt.Errorf("结束时间必须晚于开始时间")
	}

	record := activityRecord{
		Title:                 title,
		Description:           strings.TrimSpace(payload.Description),
		Status:                status,
		PageTemplate:          pageTemplate,
		DefaultExpireDays:     defaultExpireDays,
		DefaultMaxSubmissions: defaultMaxSubmissions,
		StartAt:               startAt,
		EndAt:                 endAt,
	}

	return record, nullableTime(startAt), nullableTime(endAt), nil
}

func parseOptionalDateTimeInput(value string, label string) (sql.NullTime, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return sql.NullTime{}, nil
	}

	parsed, err := parseLinkExpirationInput(trimmed)
	if err != nil {
		return sql.NullTime{}, fmt.Errorf("%s格式无效", label)
	}
	return sql.NullTime{Time: parsed, Valid: true}, nil
}

func validateRequestedActivityStatus(value string) (string, bool) {
	status := normalizeActivityStatus(value)
	switch status {
	case activityStatusDraft, activityStatusPublished, activityStatusOffline, activityStatusArchived:
		return status, true
	default:
		return "", false
	}
}

func normalizeActivityStatus(value string) string {
	status := strings.TrimSpace(strings.ToLower(value))
	if status == "" {
		return activityStatusDraft
	}
	return status
}

func activityStatusLabel(status string) string {
	switch normalizeActivityStatus(status) {
	case activityStatusPublished:
		return "已发布"
	case activityStatusOffline:
		return "已下线"
	case activityStatusArchived:
		return "已归档"
	default:
		return "草稿"
	}
}

func resolveActivityAvailability(now time.Time, activity activityRecord) (bool, string, string) {
	if activity.ID < 1 {
		return true, "", "可访问"
	}

	switch normalizeActivityStatus(activity.Status) {
	case activityStatusDraft:
		return false, activityAvailabilityDraft, "活动未发布"
	case activityStatusOffline:
		return false, activityAvailabilityOffline, "活动已下线"
	case activityStatusArchived:
		return false, activityAvailabilityArchived, "活动已归档"
	}

	if activity.StartAt.Valid && now.Before(activity.StartAt.Time) {
		return false, activityAvailabilitySchedule, "活动未开始"
	}
	if activity.EndAt.Valid && !now.Before(activity.EndAt.Time) {
		return false, activityAvailabilityEnded, "活动已结束"
	}

	return true, "", "可访问"
}

func activityAccessErrorMessage(code string, activity activityRecord) string {
	switch code {
	case activityAvailabilityDraft:
		return "当前活动尚未发布，请联系管理员确认开放时间"
	case activityAvailabilityOffline:
		return "当前活动已下线，暂时无法继续访问"
	case activityAvailabilityArchived:
		return "当前活动已归档，无法继续访问"
	case activityAvailabilitySchedule:
		if activity.StartAt.Valid {
			return fmt.Sprintf("当前活动尚未开始，请在 %s 后再访问", activity.StartAt.Time.In(time.Local).Format(linkTimeLayout))
		}
		return "当前活动尚未开始，请稍后再访问"
	case activityAvailabilityEnded:
		if activity.EndAt.Valid {
			return fmt.Sprintf("当前活动已于 %s 结束", activity.EndAt.Time.In(time.Local).Format(linkTimeLayout))
		}
		return "当前活动已结束"
	default:
		return "当前活动暂不可访问"
	}
}

func httpStatusForActivityState(code string) int {
	switch code {
	case activityAvailabilityEnded, activityAvailabilityArchived:
		return http.StatusGone
	default:
		return http.StatusForbidden
	}
}

func buildClaimActivityStatusPageData(code string, activity activityRecord) claimStatusPageData {
	base := claimStatusPageData{
		BackHref:    "/",
		BackLabel:   "返回领取首页",
		SupportText: "如需获取新的活动链接或确认开放时间，请联系后台管理员处理。",
	}

	switch code {
	case activityAvailabilitySchedule:
		detailValue := "请稍后再试"
		if activity.StartAt.Valid {
			detailValue = activity.StartAt.Time.In(time.Local).Format(linkTimeLayout)
		}
		return claimStatusPageData{
			Title:           "活动尚未开始",
			Subtitle:        "当前活动还没有到开放时间。",
			Message:         "请在活动正式开始后重新访问当前链接。",
			Badge:           "未开始",
			BadgeClass:      "badge-paused",
			DetailLabel:     "开始时间",
			DetailValue:     detailValue,
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	case activityAvailabilityEnded:
		detailValue := "活动已结束"
		if activity.EndAt.Valid {
			detailValue = activity.EndAt.Time.In(time.Local).Format(linkTimeLayout)
		}
		return claimStatusPageData{
			Title:           "活动已结束",
			Subtitle:        "当前活动已经结束，不能继续填写或提交。",
			Message:         "如需继续收集，请联系管理员重新开放活动或发放新的活动链接。",
			Badge:           "已结束",
			BadgeClass:      "badge-expired",
			DetailLabel:     "结束时间",
			DetailValue:     detailValue,
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	case activityAvailabilityArchived:
		return claimStatusPageData{
			Title:           "活动已归档",
			Subtitle:        "当前活动已经归档，不能继续访问。",
			Message:         "请联系管理员确认是否有新的活动入口。",
			Badge:           "已归档",
			BadgeClass:      "badge-missing",
			DetailLabel:     "当前状态",
			DetailValue:     "活动已归档",
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	case activityAvailabilityOffline:
		return claimStatusPageData{
			Title:           "活动暂未开放",
			Subtitle:        "当前活动已被管理员下线。",
			Message:         "请联系管理员确认是否恢复活动开放。",
			Badge:           "已下线",
			BadgeClass:      "badge-paused",
			DetailLabel:     "当前状态",
			DetailValue:     "活动已下线",
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	default:
		return claimStatusPageData{
			Title:           "活动暂未开放",
			Subtitle:        "当前活动尚未发布。",
			Message:         "请联系管理员确认活动开放状态或重新获取有效入口。",
			Badge:           "未发布",
			BadgeClass:      "badge-paused",
			DetailLabel:     "当前状态",
			DetailValue:     "活动未发布",
			SupportText:     base.SupportText,
			BackHref:        base.BackHref,
			BackLabel:       base.BackLabel,
			AllowAdminRetry: true,
		}
	}
}

func activityAllowsLinkManagement(activity activityRecord) bool {
	return normalizeActivityStatus(activity.Status) != activityStatusArchived
}

func buildActivityKey(title string) string {
	normalized := strings.Trim(strings.ToLower(title), " ")
	normalized = strings.ReplaceAll(normalized, " ", "-")
	normalized = activityKeyPattern.ReplaceAllString(normalized, "-")
	normalized = strings.Trim(normalized, "-")
	if normalized == "" {
		normalized = "activity"
	}
	return fmt.Sprintf("%s-%s", normalized, strings.ToLower(uuid.NewString()[:8]))
}

func nullableTime(value sql.NullTime) interface{} {
	if !value.Valid {
		return nil
	}
	return value.Time
}

func normalizePositiveInt(value int, fallback int) int {
	if value < 1 {
		return fallback
	}
	return value
}

func parsePositiveIntStrict(raw string) (int, error) {
	value := parsePositiveInt(raw, 0)
	if value < 1 {
		return 0, fmt.Errorf("invalid positive integer")
	}
	return value, nil
}
