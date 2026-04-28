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

	"souvenir-claim-app/internal/securedata"

	"github.com/gorilla/mux"
)

const (
	activityModuleLottery   = pageTemplateLottery
	activityModuleBenefits  = pageTemplateBenefits
	activityModuleWeakCheck = pageTemplateWeakCheck
)

var activityModuleKeys = []string{
	activityModuleLottery,
	activityModuleBenefits,
	activityModuleWeakCheck,
}

type activityModuleRecord struct {
	ID         int
	ActivityID int
	ModuleKey  string
	Enabled    bool
	ConfigJSON string
	UpdatedAt  time.Time
}

type activityModulePayload struct {
	Enabled    bool            `json:"enabled"`
	ConfigJSON json.RawMessage `json:"config_json"`
}

type activityWorkflowInsights struct {
	Total            int     `json:"total"`
	NewCount         int     `json:"new_count"`
	ProcessingCount  int     `json:"processing_count"`
	CompletedCount   int     `json:"completed_count"`
	RejectedCount    int     `json:"rejected_count"`
	ArchivedCount    int     `json:"archived_count"`
	AvgProcessHours  float64 `json:"avg_process_hours"`
	CompletionRate   float64 `json:"completion_rate"`
	FollowUpDueCount int     `json:"follow_up_due_count"`
}

type activityInsightFieldValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type activityInsightField struct {
	FieldKey        string                   `json:"field_key"`
	Label           string                   `json:"label"`
	FieldType       string                   `json:"field_type"`
	CompletedCount  int                      `json:"completed_count"`
	TotalSubmissions int                     `json:"total_submissions"`
	CompletionRate  float64                  `json:"completion_rate"`
	ValueBreakdown  []activityInsightFieldValue `json:"value_breakdown"`
}

type activityInsightsPayload struct {
	Workflow       activityWorkflowInsights `json:"workflow"`
	FieldCompletion []activityInsightField  `json:"field_completion"`
}

type activityInsightSubmissionRow struct {
	CreatedAt      time.Time
	WorkflowStatus string
	ProcessedAt    sql.NullTime
	FollowUpAt     sql.NullTime
	Name           string
	EmployeeID     string
	Phone          string
	Address        string
	Model          string
	AnswersJSON    string
}

type activityInsightAnswer struct {
	FieldKey string      `json:"field_key"`
	Value    interface{} `json:"value"`
}

func ActivityModulesHandler(db *sql.DB) http.HandlerFunc {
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

		if err := ensureActivityModules(r.Context(), db, activity.ID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动模块初始化失败")
			return
		}

		switch r.Method {
		case http.MethodGet:
			modules, err := loadActivityModules(r.Context(), db, activity.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动模块加载失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"activity": serializeActivitySummary(time.Now(), activity),
					"modules":  serializeActivityModules(modules),
				},
			})
		case http.MethodPut:
			moduleKey, ok := normalizeActivityModuleKey(mux.Vars(r)["module_key"])
			if !ok {
				writeJSONError(w, http.StatusBadRequest, "活动模块无效")
				return
			}

			var payload activityModulePayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}

			configText := "{}"
			if len(payload.ConfigJSON) > 0 && string(payload.ConfigJSON) != "null" {
				configText = string(payload.ConfigJSON)
			}

			if _, err := db.ExecContext(
				r.Context(),
				`INSERT INTO activity_modules (activity_id, module_key, enabled, config_json)
				 VALUES (?, ?, ?, ?)
				 ON DUPLICATE KEY UPDATE enabled = VALUES(enabled), config_json = VALUES(config_json), updated_at = CURRENT_TIMESTAMP`,
				activity.ID,
				moduleKey,
				payload.Enabled,
				configText,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动模块更新失败")
				return
			}

			modules, err := loadActivityModules(r.Context(), db, activity.ID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动模块加载失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"activity": serializeActivitySummary(time.Now(), activity),
					"modules":  serializeActivityModules(modules),
				},
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func ActivityInsightsHandler(db *sql.DB) http.HandlerFunc {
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

		insights, err := loadActivityInsights(r.Context(), db, activity)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动洞察加载失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"activity": serializeActivitySummary(time.Now(), activity),
				"insights": insights,
			},
		})
	}
}

func ensureActivityModules(ctx context.Context, executor formExecutor, activityID int) error {
	if activityID < 1 {
		return nil
	}
	for _, moduleKey := range activityModuleKeys {
		if _, err := executor.ExecContext(
			ctx,
			`INSERT INTO activity_modules (activity_id, module_key, enabled, config_json)
			 VALUES (?, ?, 1, '{}')
			 ON DUPLICATE KEY UPDATE module_key = VALUES(module_key)`,
			activityID,
			moduleKey,
		); err != nil {
			return err
		}
	}
	return nil
}

func loadActivityModules(ctx context.Context, queryer formQueryer, activityID int) ([]activityModuleRecord, error) {
	rows, err := queryer.QueryContext(
		ctx,
		`SELECT id, activity_id, module_key, enabled, COALESCE(config_json, '{}'), updated_at
		 FROM activity_modules
		 WHERE activity_id = ?
		 ORDER BY module_key ASC`,
		activityID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	modules := make([]activityModuleRecord, 0, len(activityModuleKeys))
	for rows.Next() {
		var item activityModuleRecord
		if err := rows.Scan(
			&item.ID,
			&item.ActivityID,
			&item.ModuleKey,
			&item.Enabled,
			&item.ConfigJSON,
			&item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		item.ModuleKey, _ = normalizeActivityModuleKey(item.ModuleKey)
		modules = append(modules, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.Slice(modules, func(i, j int) bool {
		return modules[i].ModuleKey < modules[j].ModuleKey
	})
	return modules, nil
}

func serializeActivityModules(modules []activityModuleRecord) []map[string]interface{} {
	payload := make([]map[string]interface{}, 0, len(modules))
	for _, module := range modules {
		payload = append(payload, map[string]interface{}{
			"id":           module.ID,
			"activity_id":  module.ActivityID,
			"module_key":   module.ModuleKey,
			"module_label": activityModuleLabel(module.ModuleKey),
			"enabled":      module.Enabled,
			"config_json":  json.RawMessage(module.ConfigJSON),
			"updated_at":   module.UpdatedAt.In(time.Local).Format(linkTimeLayout),
		})
	}
	return payload
}

func normalizeActivityModuleKey(value string) (string, bool) {
	normalized := strings.TrimSpace(strings.ToLower(value))
	switch normalized {
	case activityModuleLottery, activityModuleBenefits, activityModuleWeakCheck:
		return normalized, true
	default:
		return "", false
	}
}

func activityModuleLabel(moduleKey string) string {
	switch moduleKey {
	case activityModuleLottery:
		return "抽奖模块"
	case activityModuleBenefits:
		return "福利模块"
	case activityModuleWeakCheck:
		return "弱口令确认模块"
	default:
		return moduleKey
	}
}

func moduleKeyForPageTemplate(pageTemplate string) (string, bool) {
	switch normalizePageTemplate(pageTemplate) {
	case pageTemplateLottery:
		return activityModuleLottery, true
	case pageTemplateBenefits:
		return activityModuleBenefits, true
	case pageTemplateWeakCheck:
		return activityModuleWeakCheck, true
	default:
		return "", false
	}
}

func isActivityModuleEnabled(ctx context.Context, queryer formQueryer, activityID int, pageTemplate string) (bool, string, error) {
	moduleKey, required := moduleKeyForPageTemplate(pageTemplate)
	if !required || activityID < 1 {
		return true, "", nil
	}

	var enabled bool
	err := queryer.QueryRowContext(
		ctx,
		`SELECT enabled FROM activity_modules WHERE activity_id = ? AND module_key = ? LIMIT 1`,
		activityID,
		moduleKey,
	).Scan(&enabled)
	if err == sql.ErrNoRows {
		return true, moduleKey, nil
	}
	if err != nil {
		return false, moduleKey, err
	}
	return enabled, moduleKey, nil
}

func activityModuleAccessMessage(moduleKey string) string {
	switch moduleKey {
	case activityModuleLottery:
		return "当前活动未启用抽奖模块，暂时无法访问抽奖流程"
	case activityModuleBenefits:
		return "当前活动未启用福利模块，暂时无法访问福利选择流程"
	case activityModuleWeakCheck:
		return "当前活动未启用弱口令确认模块，暂时无法访问该流程"
	default:
		return "当前活动未启用对应模块，暂时无法访问"
	}
}

func buildClaimModuleStatusPageData(moduleKey string) claimStatusPageData {
	return claimStatusPageData{
		Title:           "模块未启用",
		Subtitle:        "当前活动没有开启这个页面对应的业务模块。",
		Message:         activityModuleAccessMessage(moduleKey),
		Badge:           "未启用",
		BadgeClass:      "badge-paused",
		DetailLabel:     "模块类型",
		DetailValue:     activityModuleLabel(moduleKey),
		SupportText:     "如需启用对应流程，请联系后台管理员在活动插件设置中开启。",
		BackHref:        "/",
		BackLabel:       "返回领取首页",
		AllowAdminRetry: true,
	}
}

func loadActivityInsights(ctx context.Context, db *sql.DB, activity activityRecord) (activityInsightsPayload, error) {
	form, err := ensureActivityForm(ctx, db, activity)
	if err != nil {
		return activityInsightsPayload{}, err
	}

	rows, err := db.QueryContext(
		ctx,
		`SELECT
			s.created_at,
			COALESCE(s.workflow_status, '`+submissionWorkflowNew+`'),
			s.processed_at,
			s.follow_up_at,
			s.name,
			s.employee_id,
			s.phone,
			s.address,
			s.model,
			COALESCE(s.answers_json, '')
		FROM souvenirs s
		INNER JOIN generated_links gl ON gl.id = s.generated_link_id
		WHERE gl.activity_id = ?
		ORDER BY s.created_at DESC, s.id DESC`,
		activity.ID,
	)
	if err != nil {
		return activityInsightsPayload{}, err
	}
	defer rows.Close()

	records := make([]activityInsightSubmissionRow, 0)
	for rows.Next() {
		var row activityInsightSubmissionRow
		if err := rows.Scan(
			&row.CreatedAt,
			&row.WorkflowStatus,
			&row.ProcessedAt,
			&row.FollowUpAt,
			&row.Name,
			&row.EmployeeID,
			&row.Phone,
			&row.Address,
			&row.Model,
			&row.AnswersJSON,
		); err != nil {
			return activityInsightsPayload{}, err
		}
		records = append(records, row)
	}
	if err := rows.Err(); err != nil {
		return activityInsightsPayload{}, err
	}

	workflow := activityWorkflowInsights{}
	fieldMetrics := make(map[string]*activityInsightField, len(form.Fields))
	fieldValueCounts := make(map[string]map[string]int, len(form.Fields))
	fieldOrder := make([]string, 0, len(form.Fields))
	totalSubmissions := len(records)

	for _, field := range form.Fields {
		if !field.IsEnabled || field.FieldType == formFieldTypeStaticText {
			continue
		}
		fieldOrder = append(fieldOrder, field.FieldKey)
		fieldMetrics[field.FieldKey] = &activityInsightField{
			FieldKey:         field.FieldKey,
			Label:            field.Label,
			FieldType:        field.FieldType,
			TotalSubmissions: totalSubmissions,
			ValueBreakdown:   make([]activityInsightFieldValue, 0, 5),
		}
		fieldValueCounts[field.FieldKey] = make(map[string]int)
	}

	for _, row := range records {
		workflow.Total++
		workflowStatus := normalizeSubmissionWorkflowStatus(row.WorkflowStatus)
		switch workflowStatus {
		case submissionWorkflowProcessing:
			workflow.ProcessingCount++
		case submissionWorkflowCompleted:
			workflow.CompletedCount++
		case submissionWorkflowRejected:
			workflow.RejectedCount++
		case submissionWorkflowArchived:
			workflow.ArchivedCount++
		default:
			workflow.NewCount++
		}
		if row.FollowUpAt.Valid && row.FollowUpAt.Time.Before(time.Now()) && workflowStatus != submissionWorkflowCompleted {
			workflow.FollowUpDueCount++
		}
		if row.ProcessedAt.Valid {
			if workflowStatus == submissionWorkflowCompleted || workflowStatus == submissionWorkflowRejected || workflowStatus == submissionWorkflowArchived {
				workflow.AvgProcessHours += row.ProcessedAt.Time.Sub(row.CreatedAt).Hours()
			}
		}

		coreValues := map[string]interface{}{}
		for _, field := range fieldOrder {
			coreValues[field] = nil
		}

		if name, err := securedata.DecryptString(row.Name); err == nil {
			coreValues["name"] = strings.TrimSpace(name)
		}
		if employeeID, err := securedata.DecryptString(row.EmployeeID); err == nil {
			employeeID = strings.TrimSpace(employeeID)
			coreValues["employee_id"] = employeeID
			coreValues["id_card"] = employeeID
		}
		if phone, err := securedata.DecryptString(row.Phone); err == nil {
			coreValues["phone"] = strings.TrimSpace(phone)
		}
		if address, err := securedata.DecryptString(row.Address); err == nil {
			coreValues["address"] = strings.TrimSpace(address)
		}
		if model, err := securedata.DecryptString(row.Model); err == nil {
			coreValues["model"] = strings.TrimSpace(model)
		}

		answerValues := decodeInsightAnswers(row.AnswersJSON)
		for _, fieldKey := range fieldOrder {
			metric := fieldMetrics[fieldKey]
			if metric == nil {
				continue
			}
			value, hasAnswer := answerValues[fieldKey]
			if !hasAnswer {
				value = coreValues[fieldKey]
			}
			normalizedValues := flattenInsightValue(value)
			if len(normalizedValues) == 0 {
				continue
			}
			metric.CompletedCount++
			for _, item := range normalizedValues {
				fieldValueCounts[fieldKey][item]++
			}
		}
	}

	processedCount := workflow.CompletedCount + workflow.RejectedCount + workflow.ArchivedCount
	if processedCount > 0 && workflow.AvgProcessHours != 0 {
		workflow.AvgProcessHours = workflow.AvgProcessHours / float64(processedCount)
	}
	if workflow.Total > 0 {
		workflow.CompletionRate = (float64(workflow.CompletedCount) / float64(workflow.Total)) * 100
	}

	fieldCompletion := make([]activityInsightField, 0, len(fieldOrder))
	for _, fieldKey := range fieldOrder {
		metric := fieldMetrics[fieldKey]
		if metric == nil {
			continue
		}
		if metric.TotalSubmissions > 0 {
			metric.CompletionRate = (float64(metric.CompletedCount) / float64(metric.TotalSubmissions)) * 100
		}

		type valueCounter struct {
			Value string
			Count int
		}
		valueCounters := make([]valueCounter, 0, len(fieldValueCounts[fieldKey]))
		for value, count := range fieldValueCounts[fieldKey] {
			if strings.TrimSpace(value) == "" {
				continue
			}
			valueCounters = append(valueCounters, valueCounter{Value: value, Count: count})
		}
		sort.Slice(valueCounters, func(i, j int) bool {
			if valueCounters[i].Count == valueCounters[j].Count {
				return valueCounters[i].Value < valueCounters[j].Value
			}
			return valueCounters[i].Count > valueCounters[j].Count
		})
		for _, item := range valueCounters {
			metric.ValueBreakdown = append(metric.ValueBreakdown, activityInsightFieldValue{
				Value: item.Value,
				Count: item.Count,
			})
			if len(metric.ValueBreakdown) == 5 {
				break
			}
		}
		fieldCompletion = append(fieldCompletion, *metric)
	}

	return activityInsightsPayload{
		Workflow:       workflow,
		FieldCompletion: fieldCompletion,
	}, nil
}

func decodeInsightAnswers(encrypted string) map[string]interface{} {
	encrypted = strings.TrimSpace(encrypted)
	if encrypted == "" {
		return map[string]interface{}{}
	}

	decrypted, err := securedata.DecryptString(encrypted)
	if err != nil || strings.TrimSpace(decrypted) == "" {
		return map[string]interface{}{}
	}

	var answers []activityInsightAnswer
	if err := json.Unmarshal([]byte(decrypted), &answers); err != nil {
		return map[string]interface{}{}
	}

	values := make(map[string]interface{}, len(answers))
	for _, answer := range answers {
		fieldKey := strings.TrimSpace(strings.ToLower(answer.FieldKey))
		if fieldKey == "" {
			continue
		}
		values[fieldKey] = answer.Value
	}
	return values
}

func flattenInsightValue(value interface{}) []string {
	switch typed := value.(type) {
	case nil:
		return nil
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return nil
		}
		return []string{trimmed}
	case bool:
		if !typed {
			return nil
		}
		return []string{"已确认"}
	case []interface{}:
		values := make([]string, 0, len(typed))
		for _, item := range typed {
			values = append(values, flattenInsightValue(item)...)
		}
		return uniqueNonEmptyStrings(values)
	case []string:
		return uniqueNonEmptyStrings(typed)
	default:
		text := strings.TrimSpace(fmt.Sprintf("%v", typed))
		if text == "" || text == "<nil>" {
			return nil
		}
		return []string{text}
	}
}
