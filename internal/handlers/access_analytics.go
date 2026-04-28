package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"souvenir-claim-app/internal/config"

	"github.com/gorilla/mux"
	"github.com/mileusna/useragent"
)

const (
	analyticsUnknownValue     = "unknown"
	analyticsDefaultPageSize  = 12
	analyticsMaxPageSize      = 100
	analyticsDetailListLimit  = 200
	clientAnalyticsStorageKey = "souvenir_claim_device_id"
)

type submitClientContext struct {
	DeviceID string `json:"device_id"`
}

type clientFingerprint struct {
	IP         string
	DeviceID   string
	DeviceType string
	Browser    string
	OS         string
	UserAgent  string
}

type accessEventRequest struct {
	DeviceID     string `json:"device_id"`
	LinkHash     string `json:"link_hash"`
	PageTemplate string `json:"page_template"`
	PagePath     string `json:"page_path"`
}

type accessAnalyticsFilters struct {
	Page          int
	PageSize      int
	LinkHash      string
	PageTemplate  string
	ActivityID    int
	DeliveryScope string
	DateFrom      string
	DateTo        string
}

type accessAnalyticsLinkSummary struct {
	ID                int                    `json:"id"`
	Hash              string                 `json:"hash"`
	PageTemplate      string                 `json:"page_template"`
	PageTemplateLabel string                 `json:"page_template_label"`
	Activity          map[string]interface{} `json:"activity"`
	User              linkUserSummary        `json:"user"`
	AccessCount       int                    `json:"access_count"`
	SubmissionCount   int                    `json:"submission_count"`
	UniqueIPCount     int                    `json:"unique_ip_count"`
	UniqueDeviceCount int                    `json:"unique_device_count"`
	LastAccessedAt    string                 `json:"last_accessed_at"`
}

type accessAnalyticsIPStat struct {
	ClientIP          string `json:"client_ip"`
	AccessCount       int    `json:"access_count"`
	UniqueDeviceCount int    `json:"unique_device_count"`
	LastAccessedAt    string `json:"last_accessed_at"`
}

type accessAnalyticsDeviceStat struct {
	DeviceID        string `json:"device_id"`
	DeviceCode      string `json:"device_code"`
	DeviceType      string `json:"device_type"`
	Browser         string `json:"browser"`
	OS              string `json:"os"`
	AccessCount     int    `json:"access_count"`
	SubmissionCount int    `json:"submission_count"`
	UniqueIPCount   int    `json:"unique_ip_count"`
	LastAccessedAt  string `json:"last_accessed_at"`
}

type accessAnalyticsSummary struct {
	AccessCount       int
	SubmissionCount   int
	UniqueIPCount     int
	UniqueDeviceCount int
	LastAccessedAt    string
}

func AccessEventHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req accessEventRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		req.LinkHash = strings.TrimSpace(req.LinkHash)
		if req.LinkHash == "" {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"stored": false,
			})
			return
		}

		link, found, err := getLinkByHash(r.Context(), db, req.LinkHash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "访问事件记录失败")
			return
		}
		if !found {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"stored": false,
			})
			return
		}
		if activityActive, _, _ := resolveActivityAvailability(time.Now(), link.Activity); !activityActive {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"stored": false,
			})
			return
		}
		moduleEnabled, _, err := isActivityModuleEnabled(r.Context(), db, link.Activity.ID, link.PageTemplate)
		if err != nil || !moduleEnabled {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"stored": false,
			})
			return
		}

		pageTemplate := normalizePageTemplate(link.PageTemplate)
		if requestedTemplate, ok := validateRequestedPageTemplate(req.PageTemplate); ok {
			pageTemplate = requestedTemplate
		}

		fingerprint := buildClientFingerprint(r, req.DeviceID)
		pagePath := normalizeAnalyticsPagePath(req.PagePath)

		if _, err := db.ExecContext(
			r.Context(),
			`INSERT INTO client_access_events
				(generated_link_id, link_hash, page_template, page_path, client_ip, client_device_id, client_device_type, client_browser, client_os, client_user_agent)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			link.ID,
			link.Hash,
			pageTemplate,
			pagePath,
			fingerprint.IP,
			fingerprint.DeviceID,
			fingerprint.DeviceType,
			fingerprint.Browser,
			fingerprint.OS,
			nullIfEmpty(fingerprint.UserAgent),
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "访问事件记录失败")
			return
		}

		if err := recordActivityEvent(
			r.Context(),
			db,
			buildActivityEventPayload(link, fingerprint, pageTemplate, pagePath, activityEventTypePageView),
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "访问事件记录失败")
			return
		}
		occurredAt := time.Now()
		syncMailSendItemClick(r.Context(), db, link, occurredAt)
		syncLinkDingTalkClick(r.Context(), db, cfg, link, occurredAt)

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"stored": true,
		})
	}
}

func AccessAnalyticsLinksHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filters, err := parseAccessAnalyticsFilters(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		total, list, err := loadAccessAnalyticsLinks(r.Context(), db, filters)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "访问分析链接列表加载失败")
			return
		}

		overview, err := loadActivityAnalyticsOverview(r.Context(), db, filters)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "访问分析概览加载失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"list":     list,
				"overview": overview,
				"pagination": map[string]int{
					"page":      filters.Page,
					"page_size": filters.PageSize,
					"total":     total,
				},
			},
		})
	}
}

func AccessAnalyticsLinkDetailHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filters, err := parseAccessAnalyticsFilters(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		hash := strings.TrimSpace(mux.Vars(r)["hash"])
		link, found, err := getLinkByHash(r.Context(), db, hash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "访问分析详情加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "链接不存在")
			return
		}

		summary, err := loadAccessAnalyticsSummaryByLinkID(r.Context(), db, link.ID, filters)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "访问分析详情加载失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"link": accessAnalyticsLinkSummary{
					ID:                link.ID,
					Hash:              link.Hash,
					PageTemplate:      normalizePageTemplate(link.PageTemplate),
					PageTemplateLabel: pageTemplateLabel(link.PageTemplate),
					Activity:          serializeActivitySummary(time.Now(), link.Activity),
					User:              link.User,
					AccessCount:       summary.AccessCount,
					SubmissionCount:   summary.SubmissionCount,
					UniqueIPCount:     summary.UniqueIPCount,
					UniqueDeviceCount: summary.UniqueDeviceCount,
					LastAccessedAt:    summary.LastAccessedAt,
				},
			},
		})
	}
}

func AccessAnalyticsLinkByIPHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filters, err := parseAccessAnalyticsFilters(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		hash := strings.TrimSpace(mux.Vars(r)["hash"])
		link, found, err := getLinkByHash(r.Context(), db, hash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "IP 访问明细加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "链接不存在")
			return
		}

		rows, err := loadAccessAnalyticsByIP(r.Context(), db, link.ID, filters)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "IP 访问明细加载失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"list": rows,
			},
		})
	}
}

func AccessAnalyticsLinkByDeviceHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filters, err := parseAccessAnalyticsFilters(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		hash := strings.TrimSpace(mux.Vars(r)["hash"])
		link, found, err := getLinkByHash(r.Context(), db, hash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "设备访问明细加载失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "链接不存在")
			return
		}

		rows, err := loadAccessAnalyticsByDevice(r.Context(), db, link.ID, filters)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "设备访问明细加载失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"list": rows,
			},
		})
	}
}

func buildClientFingerprint(r *http.Request, deviceID string) clientFingerprint {
	ua := useragent.Parse(strings.TrimSpace(r.UserAgent()))
	return clientFingerprint{
		IP:         truncateAnalyticsValue(resolveRequestIP(r), 64),
		DeviceID:   truncateAnalyticsValue(strings.TrimSpace(deviceID), 64),
		DeviceType: normalizeClientDeviceType(ua),
		Browser:    normalizeAnalyticsDimension(ua.Name),
		OS:         normalizeAnalyticsDimension(ua.OS),
		UserAgent:  truncateAnalyticsValue(strings.TrimSpace(r.UserAgent()), 1024),
	}
}

func resolveRequestIP(r *http.Request) string {
	if r == nil {
		return ""
	}

	if ip := firstForwardedIP(r.Header.Get("X-Forwarded-For")); ip != "" {
		return strings.TrimSpace(ip)
	}

	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return strings.TrimSpace(host)
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func normalizeClientDeviceType(ua useragent.UserAgent) string {
	switch {
	case ua.Bot:
		return "bot"
	case ua.Tablet:
		return "tablet"
	case ua.Mobile:
		return "mobile"
	case ua.Desktop:
		return "desktop"
	default:
		return analyticsUnknownValue
	}
}

func normalizeAnalyticsDimension(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return analyticsUnknownValue
	}
	return truncateAnalyticsValue(trimmed, 64)
}

func normalizeAnalyticsPagePath(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	return truncateAnalyticsValue(trimmed, 255)
}

func truncateAnalyticsValue(value string, limit int) string {
	if limit < 1 {
		return ""
	}
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func parseAccessAnalyticsFilters(r *http.Request) (accessAnalyticsFilters, error) {
	query := r.URL.Query()
	filters := accessAnalyticsFilters{
		Page:          parsePositiveInt(query.Get("page"), 1),
		PageSize:      parsePositiveInt(query.Get("pageSize"), analyticsDefaultPageSize),
		LinkHash:      strings.TrimSpace(query.Get("linkHash")),
		ActivityID:    parsePositiveInt(query.Get("activity_id"), 0),
		DeliveryScope: normalizeAccessAnalyticsDeliveryScope(query.Get("delivery_scope")),
		DateFrom:      strings.TrimSpace(query.Get("dateFrom")),
		DateTo:        strings.TrimSpace(query.Get("dateTo")),
	}
	if filters.PageSize > analyticsMaxPageSize {
		filters.PageSize = analyticsMaxPageSize
	}

	pageTemplate := strings.TrimSpace(query.Get("pageTemplate"))
	if pageTemplate != "" {
		normalizedTemplate, ok := validateRequestedPageTemplate(pageTemplate)
		if !ok {
			return accessAnalyticsFilters{}, fmt.Errorf("页面模板无效")
		}
		filters.PageTemplate = normalizedTemplate
	}

	if _, _, err := analyticsDateRange(filters.DateFrom, filters.DateTo); err != nil {
		return accessAnalyticsFilters{}, err
	}

	return filters, nil
}

func normalizeAccessAnalyticsDeliveryScope(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "delivery_only":
		return "delivery_only"
	default:
		return "all"
	}
}

func analyticsDateRange(dateFrom, dateTo string) (time.Time, time.Time, error) {
	var (
		from time.Time
		to   time.Time
	)

	if strings.TrimSpace(dateFrom) != "" {
		parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateFrom), time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("开始日期格式无效")
		}
		from = parsed
	}

	if strings.TrimSpace(dateTo) != "" {
		parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateTo), time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("结束日期格式无效")
		}
		to = parsed.AddDate(0, 0, 1)
	}

	return from, to, nil
}

func appendAnalyticsDateRange(conditions []string, args []interface{}, column string, filters accessAnalyticsFilters) ([]string, []interface{}, error) {
	from, to, err := analyticsDateRange(filters.DateFrom, filters.DateTo)
	if err != nil {
		return nil, nil, err
	}

	if !from.IsZero() {
		conditions = append(conditions, fmt.Sprintf("%s >= ?", column))
		args = append(args, from.Format("2006-01-02 15:04:05"))
	}
	if !to.IsZero() {
		conditions = append(conditions, fmt.Sprintf("%s < ?", column))
		args = append(args, to.Format("2006-01-02 15:04:05"))
	}

	return conditions, args, nil
}

func loadAccessAnalyticsLinks(ctx context.Context, db *sql.DB, filters accessAnalyticsFilters) (int, []accessAnalyticsLinkSummary, error) {
	baseConditions := []string{"COALESCE(l.is_deleted, 0) = 0"}
	baseArgs := make([]interface{}, 0, 4)
	if filters.LinkHash != "" {
		baseConditions = append(baseConditions, "l.link_hash LIKE ?")
		baseArgs = append(baseArgs, "%"+filters.LinkHash+"%")
	}
	if filters.PageTemplate != "" {
		baseConditions = append(baseConditions, "COALESCE(l.page_template, 'manual') = ?")
		baseArgs = append(baseArgs, filters.PageTemplate)
	}
	if filters.ActivityID > 0 {
		baseConditions = append(baseConditions, "COALESCE(l.activity_id, 0) = ?")
		baseArgs = append(baseArgs, filters.ActivityID)
	}
	if filters.DeliveryScope == "delivery_only" {
		baseConditions = append(baseConditions, "EXISTS (SELECT 1 FROM mail_send_items mdi WHERE mdi.generated_link_id = l.id AND mdi.send_status = 'sent')")
	}

	var total int
	countQuery := fmt.Sprintf(
		`SELECT COUNT(*) FROM generated_links l WHERE %s`,
		strings.Join(baseConditions, " AND "),
	)
	if err := db.QueryRowContext(ctx, countQuery, baseArgs...).Scan(&total); err != nil {
		return 0, nil, err
	}

	accessConditions := []string{"1 = 1"}
	accessArgs := make([]interface{}, 0, 4)
	var err error
	accessConditions, accessArgs, err = appendAnalyticsDateRange(accessConditions, accessArgs, "created_at", filters)
	if err != nil {
		return 0, nil, err
	}

	submissionConditions := []string{"1 = 1"}
	submissionArgs := make([]interface{}, 0, 4)
	submissionConditions, submissionArgs, err = appendAnalyticsDateRange(submissionConditions, submissionArgs, "created_at", filters)
	if err != nil {
		return 0, nil, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	query := fmt.Sprintf(`
		SELECT
			l.id,
			l.link_hash,
			COALESCE(l.page_template, 'manual'),
			COALESCE(act.id, 0),
			COALESCE(act.activity_key, ''),
			COALESCE(act.title, ''),
			COALESCE(act.description, ''),
			COALESCE(act.status, '`+activityStatusDraft+`'),
			COALESCE(act.page_template, '`+defaultLinkPageTemplate+`'),
			COALESCE(act.default_expire_days, 7),
			COALESCE(act.default_max_submissions, 1),
			act.start_at,
			act.end_at,
			COALESCE(l.user_id, 0),
			`+mysqlPreferredTextExpr("adr.name", "u.username")+`,
			`+mysqlPreferredTextExpr("adr.email", "u.email")+`,
			`+mysqlPreferredTextExpr("adr.department", "u.department")+`,
			COALESCE(a.access_count, 0),
			COALESCE(s.submission_count, 0),
			COALESCE(a.unique_ip_count, 0),
			COALESCE(a.unique_device_count, 0),
			a.last_accessed_at
		FROM generated_links l
		LEFT JOIN activities act ON act.id = l.activity_id
		LEFT JOIN activity_delivery_recipients adr ON adr.generated_link_id = l.id
		LEFT JOIN imported_users u ON u.id = l.user_id
		LEFT JOIN (
			SELECT
				generated_link_id,
				COUNT(*) AS access_count,
				COUNT(DISTINCT CASE WHEN COALESCE(client_ip, '') <> '' THEN client_ip END) AS unique_ip_count,
				COUNT(DISTINCT CASE WHEN COALESCE(client_device_id, '') <> '' THEN client_device_id END) AS unique_device_count,
				MAX(created_at) AS last_accessed_at
			FROM client_access_events
			WHERE %s
			GROUP BY generated_link_id
		) a ON a.generated_link_id = l.id
		LEFT JOIN (
			SELECT
				generated_link_id,
				COUNT(*) AS submission_count
			FROM souvenirs
			WHERE %s
			GROUP BY generated_link_id
		) s ON s.generated_link_id = l.id
		WHERE %s
		ORDER BY COALESCE(a.last_accessed_at, l.last_submitted_at, l.expiration) DESC, l.id DESC
		LIMIT ? OFFSET ?
	`,
		strings.Join(accessConditions, " AND "),
		strings.Join(submissionConditions, " AND "),
		strings.Join(baseConditions, " AND "),
	)

	queryArgs := make([]interface{}, 0, len(accessArgs)+len(submissionArgs)+len(baseArgs)+2)
	queryArgs = append(queryArgs, accessArgs...)
	queryArgs = append(queryArgs, submissionArgs...)
	queryArgs = append(queryArgs, baseArgs...)
	queryArgs = append(queryArgs, filters.PageSize, offset)

	rows, err := db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()

	list := make([]accessAnalyticsLinkSummary, 0, filters.PageSize)
	for rows.Next() {
		var (
			item           accessAnalyticsLinkSummary
			activity       activityRecord
			lastAccessedAt sql.NullTime
		)
		if err := rows.Scan(
			&item.ID,
			&item.Hash,
			&item.PageTemplate,
			&activity.ID,
			&activity.ActivityKey,
			&activity.Title,
			&activity.Description,
			&activity.Status,
			&activity.PageTemplate,
			&activity.DefaultExpireDays,
			&activity.DefaultMaxSubmissions,
			&activity.StartAt,
			&activity.EndAt,
			&item.User.ID,
			&item.User.Username,
			&item.User.Email,
			&item.User.Department,
			&item.AccessCount,
			&item.SubmissionCount,
			&item.UniqueIPCount,
			&item.UniqueDeviceCount,
			&lastAccessedAt,
		); err != nil {
			return 0, nil, err
		}
		item.PageTemplate = normalizePageTemplate(item.PageTemplate)
		item.PageTemplateLabel = pageTemplateLabel(item.PageTemplate)
		activity.Status = normalizeActivityStatus(activity.Status)
		activity.PageTemplate = normalizePageTemplate(activity.PageTemplate)
		activity.DefaultExpireDays = normalizePositiveInt(activity.DefaultExpireDays, 7)
		activity.DefaultMaxSubmissions = normalizePositiveInt(activity.DefaultMaxSubmissions, 1)
		item.Activity = serializeActivitySummary(time.Now(), activity)
		if lastAccessedAt.Valid {
			item.LastAccessedAt = lastAccessedAt.Time.In(time.Local).Format(linkTimeLayout)
		}
		list = append(list, item)
	}

	return total, list, rows.Err()
}

func loadAccessAnalyticsSummaryByLinkID(ctx context.Context, db *sql.DB, linkID int, filters accessAnalyticsFilters) (accessAnalyticsSummary, error) {
	accessConditions := []string{"generated_link_id = ?"}
	accessArgs := []interface{}{linkID}
	var err error
	accessConditions, accessArgs, err = appendAnalyticsDateRange(accessConditions, accessArgs, "created_at", filters)
	if err != nil {
		return accessAnalyticsSummary{}, err
	}

	var (
		summary        accessAnalyticsSummary
		lastAccessedAt sql.NullTime
	)
	if err := db.QueryRowContext(
		ctx,
		fmt.Sprintf(
			`SELECT
				COUNT(*),
				COUNT(DISTINCT CASE WHEN COALESCE(client_ip, '') <> '' THEN client_ip END),
				COUNT(DISTINCT CASE WHEN COALESCE(client_device_id, '') <> '' THEN client_device_id END),
				MAX(created_at)
			FROM client_access_events
			WHERE %s`,
			strings.Join(accessConditions, " AND "),
		),
		accessArgs...,
	).Scan(
		&summary.AccessCount,
		&summary.UniqueIPCount,
		&summary.UniqueDeviceCount,
		&lastAccessedAt,
	); err != nil {
		return accessAnalyticsSummary{}, err
	}

	submissionConditions := []string{"generated_link_id = ?"}
	submissionArgs := []interface{}{linkID}
	submissionConditions, submissionArgs, err = appendAnalyticsDateRange(submissionConditions, submissionArgs, "created_at", filters)
	if err != nil {
		return accessAnalyticsSummary{}, err
	}

	if err := db.QueryRowContext(
		ctx,
		fmt.Sprintf(
			`SELECT COUNT(*) FROM souvenirs WHERE %s`,
			strings.Join(submissionConditions, " AND "),
		),
		submissionArgs...,
	).Scan(&summary.SubmissionCount); err != nil {
		return accessAnalyticsSummary{}, err
	}

	if lastAccessedAt.Valid {
		summary.LastAccessedAt = lastAccessedAt.Time.In(time.Local).Format(linkTimeLayout)
	}

	return summary, nil
}

func loadAccessAnalyticsByIP(ctx context.Context, db *sql.DB, linkID int, filters accessAnalyticsFilters) ([]accessAnalyticsIPStat, error) {
	conditions := []string{"generated_link_id = ?", "COALESCE(client_ip, '') <> ''"}
	args := []interface{}{linkID}
	var err error
	conditions, args, err = appendAnalyticsDateRange(conditions, args, "created_at", filters)
	if err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(
		ctx,
		fmt.Sprintf(
			`SELECT
				client_ip,
				COUNT(*) AS access_count,
				COUNT(DISTINCT CASE WHEN COALESCE(client_device_id, '') <> '' THEN client_device_id END) AS unique_device_count,
				MAX(created_at) AS last_accessed_at
			FROM client_access_events
			WHERE %s
			GROUP BY client_ip
			ORDER BY access_count DESC, last_accessed_at DESC, client_ip ASC
			LIMIT %d`,
			strings.Join(conditions, " AND "),
			analyticsDetailListLimit,
		),
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]accessAnalyticsIPStat, 0)
	for rows.Next() {
		var (
			item           accessAnalyticsIPStat
			lastAccessedAt sql.NullTime
		)
		if err := rows.Scan(
			&item.ClientIP,
			&item.AccessCount,
			&item.UniqueDeviceCount,
			&lastAccessedAt,
		); err != nil {
			return nil, err
		}
		if lastAccessedAt.Valid {
			item.LastAccessedAt = lastAccessedAt.Time.In(time.Local).Format(linkTimeLayout)
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

func loadAccessAnalyticsByDevice(ctx context.Context, db *sql.DB, linkID int, filters accessAnalyticsFilters) ([]accessAnalyticsDeviceStat, error) {
	accessConditions := []string{"ae.generated_link_id = ?", "COALESCE(ae.client_device_id, '') <> ''"}
	accessArgs := []interface{}{linkID}
	var err error
	accessConditions, accessArgs, err = appendAnalyticsDateRange(accessConditions, accessArgs, "ae.created_at", filters)
	if err != nil {
		return nil, err
	}

	submissionConditions := []string{"generated_link_id = ?", "COALESCE(client_device_id, '') <> ''"}
	submissionArgs := []interface{}{linkID}
	submissionConditions, submissionArgs, err = appendAnalyticsDateRange(submissionConditions, submissionArgs, "created_at", filters)
	if err != nil {
		return nil, err
	}

	query := fmt.Sprintf(`
		SELECT
			ae.client_device_id,
			COALESCE(MAX(ae.client_device_type), '%s'),
			COALESCE(MAX(ae.client_browser), '%s'),
			COALESCE(MAX(ae.client_os), '%s'),
			COUNT(*) AS access_count,
			COUNT(DISTINCT CASE WHEN COALESCE(ae.client_ip, '') <> '' THEN ae.client_ip END) AS unique_ip_count,
			MAX(ae.created_at) AS last_accessed_at,
			COALESCE(MAX(sd.submission_count), 0) AS submission_count
		FROM client_access_events ae
		LEFT JOIN (
			SELECT
				client_device_id,
				COUNT(*) AS submission_count
			FROM souvenirs
			WHERE %s
			GROUP BY client_device_id
		) sd ON BINARY sd.client_device_id = BINARY ae.client_device_id
		WHERE %s
		GROUP BY ae.client_device_id
		ORDER BY access_count DESC, last_accessed_at DESC, ae.client_device_id ASC
		LIMIT %d
	`,
		analyticsUnknownValue,
		analyticsUnknownValue,
		analyticsUnknownValue,
		strings.Join(submissionConditions, " AND "),
		strings.Join(accessConditions, " AND "),
		analyticsDetailListLimit,
	)

	queryArgs := make([]interface{}, 0, len(submissionArgs)+len(accessArgs))
	queryArgs = append(queryArgs, submissionArgs...)
	queryArgs = append(queryArgs, accessArgs...)

	rows, err := db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]accessAnalyticsDeviceStat, 0)
	for rows.Next() {
		var (
			item           accessAnalyticsDeviceStat
			lastAccessedAt sql.NullTime
		)
		if err := rows.Scan(
			&item.DeviceID,
			&item.DeviceType,
			&item.Browser,
			&item.OS,
			&item.AccessCount,
			&item.UniqueIPCount,
			&lastAccessedAt,
			&item.SubmissionCount,
		); err != nil {
			return nil, err
		}
		item.DeviceCode = analyticsDeviceCode(item.DeviceID)
		if lastAccessedAt.Valid {
			item.LastAccessedAt = lastAccessedAt.Time.In(time.Local).Format(linkTimeLayout)
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

func analyticsDeviceCode(deviceID string) string {
	trimmed := strings.TrimSpace(deviceID)
	if trimmed == "" {
		return "-"
	}
	if len(trimmed) <= 8 {
		return trimmed
	}
	return trimmed[:8]
}
