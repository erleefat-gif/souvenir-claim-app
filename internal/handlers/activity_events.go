package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	activityEventTypePageView      = "page_view"
	activityEventTypeFormStart     = "form_start"
	activityEventTypeSubmitSuccess = "submit_success"
)

var activityEventTypes = map[string]struct{}{
	activityEventTypePageView:      {},
	activityEventTypeFormStart:     {},
	activityEventTypeSubmitSuccess: {},
}

type activityEventRequest struct {
	DeviceID     string `json:"device_id"`
	LinkHash     string `json:"link_hash"`
	PageTemplate string `json:"page_template"`
	PagePath     string `json:"page_path"`
	EventType    string `json:"event_type"`
}

type activityEventWrite struct {
	ActivityID       int
	GeneratedLinkID  int
	LinkHash         string
	PageTemplate     string
	EventType        string
	PagePath         string
	ClientIP         string
	ClientDeviceID   string
	ClientDeviceType string
	ClientBrowser    string
	ClientOS         string
	ClientUserAgent  string
}

type accessAnalyticsFunnelSummary struct {
	PageViewDevices      int `json:"page_view_devices"`
	FormStartDevices     int `json:"form_start_devices"`
	SubmitSuccessDevices int `json:"submit_success_devices"`
	PageViewEvents       int `json:"page_view_events"`
	FormStartEvents      int `json:"form_start_events"`
	SubmitSuccessEvents  int `json:"submit_success_events"`
}

type accessAnalyticsTrendPoint struct {
	Date               string `json:"date"`
	PageViewCount      int    `json:"page_view_count"`
	FormStartCount     int    `json:"form_start_count"`
	SubmitSuccessCount int    `json:"submit_success_count"`
}

type accessAnalyticsTemplateBreakdownItem struct {
	PageTemplate        string `json:"page_template"`
	PageTemplateLabel   string `json:"page_template_label"`
	PageViewDevices     int    `json:"page_view_devices"`
	FormStartDevices    int    `json:"form_start_devices"`
	SubmitSuccessDevices int   `json:"submit_success_devices"`
}

type accessAnalyticsLinkBreakdownItem struct {
	LinkHash            string `json:"link_hash"`
	PageTemplate        string `json:"page_template"`
	PageTemplateLabel   string `json:"page_template_label"`
	ActivityID          int    `json:"activity_id"`
	ActivityTitle       string `json:"activity_title"`
	PageViewDevices     int    `json:"page_view_devices"`
	FormStartDevices    int    `json:"form_start_devices"`
	SubmitSuccessDevices int   `json:"submit_success_devices"`
}

type accessAnalyticsOverview struct {
	Funnel            accessAnalyticsFunnelSummary            `json:"funnel"`
	DailyTrend        []accessAnalyticsTrendPoint             `json:"daily_trend"`
	TemplateBreakdown []accessAnalyticsTemplateBreakdownItem  `json:"template_breakdown"`
	LinkBreakdown     []accessAnalyticsLinkBreakdownItem      `json:"link_breakdown"`
}

func ActivityEventHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req activityEventRequest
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

		eventType, ok := normalizeActivityEventType(req.EventType)
		if !ok || eventType == activityEventTypeSubmitSuccess {
			writeJSONError(w, http.StatusBadRequest, "事件类型无效")
			return
		}

		link, found, err := getLinkByHash(r.Context(), db, req.LinkHash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动事件记录失败")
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
		payload := buildActivityEventPayload(
			link,
			fingerprint,
			pageTemplate,
			normalizeAnalyticsPagePath(req.PagePath),
			eventType,
		)
		if err := recordActivityEvent(r.Context(), db, payload); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动事件记录失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"stored": true,
		})
	}
}

func normalizeActivityEventType(value string) (string, bool) {
	normalized := strings.TrimSpace(strings.ToLower(value))
	if normalized == "" {
		return activityEventTypePageView, true
	}
	_, ok := activityEventTypes[normalized]
	return normalized, ok
}

func buildActivityEventPayload(
	link linkRecord,
	fingerprint clientFingerprint,
	pageTemplate string,
	pagePath string,
	eventType string,
) activityEventWrite {
	normalizedType, _ := normalizeActivityEventType(eventType)
	return activityEventWrite{
		ActivityID:       link.Activity.ID,
		GeneratedLinkID:  link.ID,
		LinkHash:         strings.TrimSpace(link.Hash),
		PageTemplate:     normalizePageTemplate(pageTemplate),
		EventType:        normalizedType,
		PagePath:         normalizeAnalyticsPagePath(pagePath),
		ClientIP:         truncateAnalyticsValue(strings.TrimSpace(fingerprint.IP), 64),
		ClientDeviceID:   truncateAnalyticsValue(strings.TrimSpace(fingerprint.DeviceID), 64),
		ClientDeviceType: normalizeAnalyticsDimension(fingerprint.DeviceType),
		ClientBrowser:    normalizeAnalyticsDimension(fingerprint.Browser),
		ClientOS:         normalizeAnalyticsDimension(fingerprint.OS),
		ClientUserAgent:  truncateAnalyticsValue(strings.TrimSpace(fingerprint.UserAgent), 1024),
	}
}

func recordActivityEvent(ctx context.Context, executor formExecutor, payload activityEventWrite) error {
	if executor == nil {
		return fmt.Errorf("activity event executor is nil")
	}
	if payload.GeneratedLinkID < 1 {
		return nil
	}
	eventType, ok := normalizeActivityEventType(payload.EventType)
	if !ok {
		return fmt.Errorf("invalid activity event type")
	}

	_, err := executor.ExecContext(
		ctx,
		`INSERT INTO activity_events
			(activity_id, generated_link_id, link_hash, page_template, event_type, page_path, client_ip, client_device_id, client_device_type, client_browser, client_os, client_user_agent)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nullIfZero(payload.ActivityID),
		payload.GeneratedLinkID,
		strings.TrimSpace(payload.LinkHash),
		normalizePageTemplate(payload.PageTemplate),
		eventType,
		normalizeAnalyticsPagePath(payload.PagePath),
		nullIfEmpty(truncateAnalyticsValue(strings.TrimSpace(payload.ClientIP), 64)),
		nullIfEmpty(truncateAnalyticsValue(strings.TrimSpace(payload.ClientDeviceID), 64)),
		nullIfEmpty(normalizeAnalyticsDimension(payload.ClientDeviceType)),
		nullIfEmpty(normalizeAnalyticsDimension(payload.ClientBrowser)),
		nullIfEmpty(normalizeAnalyticsDimension(payload.ClientOS)),
		nullIfEmpty(truncateAnalyticsValue(strings.TrimSpace(payload.ClientUserAgent), 1024)),
	)
	return err
}

func loadActivityAnalyticsOverview(ctx context.Context, db *sql.DB, filters accessAnalyticsFilters) (accessAnalyticsOverview, error) {
	overview := accessAnalyticsOverview{
		DailyTrend:        make([]accessAnalyticsTrendPoint, 0),
		TemplateBreakdown: make([]accessAnalyticsTemplateBreakdownItem, 0),
		LinkBreakdown:     make([]accessAnalyticsLinkBreakdownItem, 0),
	}

	funnel, err := loadActivityAnalyticsFunnel(ctx, db, filters)
	if err != nil {
		return overview, err
	}
	overview.Funnel = funnel

	if overview.DailyTrend, err = loadActivityAnalyticsDailyTrend(ctx, db, filters); err != nil {
		return overview, err
	}
	if overview.TemplateBreakdown, err = loadActivityAnalyticsTemplateBreakdown(ctx, db, filters); err != nil {
		return overview, err
	}
	if overview.LinkBreakdown, err = loadActivityAnalyticsLinkBreakdown(ctx, db, filters); err != nil {
		return overview, err
	}

	return overview, nil
}

func activityEventConditions(filters accessAnalyticsFilters, alias string) ([]string, []interface{}, error) {
	trimmedAlias := strings.TrimSpace(alias)
	column := "created_at"
	hashColumn := "link_hash"
	templateColumn := "page_template"
	activityColumn := "activity_id"
	if trimmedAlias != "" {
		column = trimmedAlias + ".created_at"
		hashColumn = trimmedAlias + ".link_hash"
		templateColumn = trimmedAlias + ".page_template"
		activityColumn = trimmedAlias + ".activity_id"
	}

	conditions := []string{"1 = 1"}
	args := make([]interface{}, 0, 4)
	if filters.LinkHash != "" {
		conditions = append(conditions, hashColumn+" LIKE ?")
		args = append(args, "%"+filters.LinkHash+"%")
	}
	if filters.PageTemplate != "" {
		conditions = append(conditions, templateColumn+" = ?")
		args = append(args, filters.PageTemplate)
	}
	if filters.ActivityID > 0 {
		conditions = append(conditions, "COALESCE("+activityColumn+", 0) = ?")
		args = append(args, filters.ActivityID)
	}
	if filters.DeliveryScope == "delivery_only" {
		linkIDColumn := "generated_link_id"
		if trimmedAlias != "" {
			linkIDColumn = trimmedAlias + ".generated_link_id"
		}
		conditions = append(conditions, "EXISTS (SELECT 1 FROM mail_send_items mdi WHERE mdi.generated_link_id = "+linkIDColumn+" AND mdi.send_status = 'sent')")
	}

	return appendAnalyticsDateRange(conditions, args, column, filters)
}

func loadActivityAnalyticsFunnel(ctx context.Context, db *sql.DB, filters accessAnalyticsFilters) (accessAnalyticsFunnelSummary, error) {
	conditions, args, err := activityEventConditions(filters, "ae")
	if err != nil {
		return accessAnalyticsFunnelSummary{}, err
	}

	var summary accessAnalyticsFunnelSummary
	err = db.QueryRowContext(
		ctx,
		fmt.Sprintf(
			`SELECT
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END),
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END),
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END),
				COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0)
			FROM activity_events ae
			WHERE %s`,
			strings.Join(conditions, " AND "),
		),
		append([]interface{}{
			activityEventTypePageView,
			activityEventTypeFormStart,
			activityEventTypeSubmitSuccess,
			activityEventTypePageView,
			activityEventTypeFormStart,
			activityEventTypeSubmitSuccess,
		}, args...)...,
	).Scan(
		&summary.PageViewDevices,
		&summary.FormStartDevices,
		&summary.SubmitSuccessDevices,
		&summary.PageViewEvents,
		&summary.FormStartEvents,
		&summary.SubmitSuccessEvents,
	)
	return summary, err
}

func loadActivityAnalyticsDailyTrend(ctx context.Context, db *sql.DB, filters accessAnalyticsFilters) ([]accessAnalyticsTrendPoint, error) {
	conditions, args, err := activityEventConditions(filters, "ae")
	if err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(
		ctx,
		fmt.Sprintf(
			`SELECT
				DATE_FORMAT(ae.created_at, '%%Y-%%m-%%d') AS event_date,
				COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0) AS page_view_count,
				COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0) AS form_start_count,
				COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0) AS submit_success_count
			FROM activity_events ae
			WHERE %s
			GROUP BY DATE_FORMAT(ae.created_at, '%%Y-%%m-%%d')
			ORDER BY event_date DESC
			LIMIT 30`,
			strings.Join(conditions, " AND "),
		),
		append([]interface{}{
			activityEventTypePageView,
			activityEventTypeFormStart,
			activityEventTypeSubmitSuccess,
		}, args...)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	points := make([]accessAnalyticsTrendPoint, 0)
	for rows.Next() {
		var (
			point    accessAnalyticsTrendPoint
			dateText sql.NullString
		)
		if err := rows.Scan(
			&dateText,
			&point.PageViewCount,
			&point.FormStartCount,
			&point.SubmitSuccessCount,
		); err != nil {
			return nil, err
		}
		point.Date = strings.TrimSpace(dateText.String)
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.Slice(points, func(i, j int) bool {
		return points[i].Date < points[j].Date
	})
	return points, nil
}

func loadActivityAnalyticsTemplateBreakdown(ctx context.Context, db *sql.DB, filters accessAnalyticsFilters) ([]accessAnalyticsTemplateBreakdownItem, error) {
	conditions, args, err := activityEventConditions(filters, "ae")
	if err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(
		ctx,
		fmt.Sprintf(
			`SELECT
				COALESCE(ae.page_template, '%s') AS page_template,
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END) AS page_view_devices,
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END) AS form_start_devices,
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END) AS submit_success_devices
			FROM activity_events ae
			WHERE %s
			GROUP BY COALESCE(ae.page_template, '%s')
			ORDER BY page_view_devices DESC, submit_success_devices DESC, page_template ASC`,
			defaultLinkPageTemplate,
			strings.Join(conditions, " AND "),
			defaultLinkPageTemplate,
		),
		append([]interface{}{
			activityEventTypePageView,
			activityEventTypeFormStart,
			activityEventTypeSubmitSuccess,
		}, args...)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]accessAnalyticsTemplateBreakdownItem, 0)
	for rows.Next() {
		var item accessAnalyticsTemplateBreakdownItem
		if err := rows.Scan(
			&item.PageTemplate,
			&item.PageViewDevices,
			&item.FormStartDevices,
			&item.SubmitSuccessDevices,
		); err != nil {
			return nil, err
		}
		item.PageTemplate = normalizePageTemplate(item.PageTemplate)
		item.PageTemplateLabel = pageTemplateLabel(item.PageTemplate)
		list = append(list, item)
	}

	return list, rows.Err()
}

func loadActivityAnalyticsLinkBreakdown(ctx context.Context, db *sql.DB, filters accessAnalyticsFilters) ([]accessAnalyticsLinkBreakdownItem, error) {
	conditions, args, err := activityEventConditions(filters, "ae")
	if err != nil {
		return nil, err
	}
	conditions = append(conditions, "COALESCE(ae.link_hash, '') <> ''")

	rows, err := db.QueryContext(
		ctx,
		fmt.Sprintf(
			`SELECT
				ae.link_hash,
				COALESCE(MAX(ae.page_template), '%s') AS page_template,
				COALESCE(MAX(a.id), 0) AS activity_id,
				COALESCE(MAX(a.title), '') AS activity_title,
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END) AS page_view_devices,
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END) AS form_start_devices,
				COUNT(DISTINCT CASE WHEN ae.event_type = ? AND COALESCE(ae.client_device_id, '') <> '' THEN ae.client_device_id END) AS submit_success_devices
			FROM activity_events ae
			LEFT JOIN activities a ON a.id = ae.activity_id
			WHERE %s
			GROUP BY ae.link_hash
			ORDER BY page_view_devices DESC, submit_success_devices DESC, ae.link_hash ASC
			LIMIT 12`,
			defaultLinkPageTemplate,
			strings.Join(conditions, " AND "),
		),
		append([]interface{}{
			activityEventTypePageView,
			activityEventTypeFormStart,
			activityEventTypeSubmitSuccess,
		}, args...)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]accessAnalyticsLinkBreakdownItem, 0)
	for rows.Next() {
		var item accessAnalyticsLinkBreakdownItem
		if err := rows.Scan(
			&item.LinkHash,
			&item.PageTemplate,
			&item.ActivityID,
			&item.ActivityTitle,
			&item.PageViewDevices,
			&item.FormStartDevices,
			&item.SubmitSuccessDevices,
		); err != nil {
			return nil, err
		}
		item.PageTemplate = normalizePageTemplate(item.PageTemplate)
		item.PageTemplateLabel = pageTemplateLabel(item.PageTemplate)
		list = append(list, item)
	}

	return list, rows.Err()
}
