package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

const (
	formFieldTypeText         = "text"
	formFieldTypeTextarea     = "textarea"
	formFieldTypeMobile       = "mobile"
	formFieldTypeSingleSelect = "single_select"
	formFieldTypeMultiSelect  = "multi_select"
	formFieldTypeSelect       = "select"
	formFieldTypeDate         = "date"
	formFieldTypeRegion       = "region"
	formFieldTypeAgreement    = "agreement"
	formFieldTypeStaticText   = "static_text"

	formConditionOperatorEqual    = "eq"
	formConditionOperatorNotEqual = "neq"
	formConditionOperatorIn       = "in"
	formConditionOperatorNotIn    = "not_in"
	formConditionOperatorContains = "contains"
)

var (
	formFieldKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	formFieldTypes      = map[string]struct{}{
		formFieldTypeText:         {},
		formFieldTypeTextarea:     {},
		formFieldTypeMobile:       {},
		formFieldTypeSingleSelect: {},
		formFieldTypeMultiSelect:  {},
		formFieldTypeSelect:       {},
		formFieldTypeDate:         {},
		formFieldTypeRegion:       {},
		formFieldTypeAgreement:    {},
		formFieldTypeStaticText:   {},
	}
	formConditionOperators = map[string]struct{}{
		formConditionOperatorEqual:    {},
		formConditionOperatorNotEqual: {},
		formConditionOperatorIn:       {},
		formConditionOperatorNotIn:    {},
		formConditionOperatorContains: {},
	}
	formCoreFieldKeys = map[string]struct{}{
		"name":        {},
		"employee_id": {},
		"phone":       {},
		"address":     {},
		"id_card":     {},
		"model":       {},
	}
)

type formQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
}

type formExecutor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

type formQueryExecutor interface {
	formQueryer
	formExecutor
}

type formFieldOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type formFieldValidation struct {
	MinLength     int    `json:"min_length"`
	MaxLength     int    `json:"max_length"`
	Pattern       string `json:"pattern"`
	MinSelections int    `json:"min_selections"`
	MaxSelections int    `json:"max_selections"`
}

type formFieldCondition struct {
	FieldKey string   `json:"field_key"`
	Operator string   `json:"operator"`
	Value    string   `json:"value"`
	Values   []string `json:"values"`
}

type formFieldRecord struct {
	ID              int
	FormID          int
	FieldKey        string
	FieldType       string
	Label           string
	HelpText        string
	Placeholder     string
	DefaultValue    string
	Required        bool
	Options         []formFieldOption
	ValidationRules formFieldValidation
	Conditions      []formFieldCondition
	SortOrder       int
	IsEnabled       bool
}

type activityFormRecord struct {
	ID          int
	ActivityID  int
	Title       string
	Description string
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Fields      []formFieldRecord
}

type activityFormPayload struct {
	Title       string                     `json:"title"`
	Description string                     `json:"description"`
	Fields      []activityFormFieldPayload `json:"fields"`
}

type activityFormFieldPayload struct {
	FieldKey        string               `json:"field_key"`
	FieldType       string               `json:"field_type"`
	Label           string               `json:"label"`
	HelpText        string               `json:"help_text"`
	Placeholder     string               `json:"placeholder"`
	DefaultValue    string               `json:"default_value"`
	Required        bool                 `json:"required"`
	Options         []formFieldOption    `json:"options"`
	ValidationRules formFieldValidation  `json:"validation_rules"`
	Conditions      []formFieldCondition `json:"conditions"`
	SortOrder       int                  `json:"sort_order"`
	Enabled         bool                 `json:"enabled"`
}

type activityRuntimeFormPayload struct {
	Link     map[string]interface{} `json:"link"`
	Activity map[string]interface{} `json:"activity"`
	Form     map[string]interface{} `json:"form"`
	Submit   map[string]interface{} `json:"submit"`
}

func ActivityFormHandler(db *sql.DB) http.HandlerFunc {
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
			form, err := ensureActivityForm(r.Context(), db, activity)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动表单加载失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"activity": serializeActivitySummary(time.Now(), activity),
					"form":     serializeActivityForm(form),
				},
			})
		case http.MethodPut:
			var payload activityFormPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}

			form, err := saveActivityForm(r.Context(), db, activity, payload)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"activity": serializeActivitySummary(time.Now(), activity),
					"form":     serializeActivityForm(form),
				},
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func FormRuntimeHandler(db *sql.DB, cfg interface{}) http.HandlerFunc {
	_ = cfg
	return func(w http.ResponseWriter, r *http.Request) {
		hash := strings.TrimSpace(r.URL.Query().Get("link_hash"))
		if hash == "" {
			hash = strings.TrimSpace(r.URL.Query().Get("linkHash"))
		}
		if hash == "" {
			writeJSONError(w, http.StatusBadRequest, "请提供 link_hash")
			return
		}

		link, found, err := getLinkByHash(r.Context(), db, hash, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "链接校验失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "链接不存在")
			return
		}

		active, statusCode, statusLabel, effectiveCount, remaining := resolveLinkStatus(
			time.Now(),
			link.Expiration,
			link.SubmissionCount,
			link.MaxSubmissions,
			link.IsUsed,
			link.IsPaused,
		)
		if !active {
			writeJSONError(w, httpStatusForLinkState(statusCode), linkSubmitErrorMessage(statusCode, link))
			return
		}

		activityActive, activityStatusCode, activityStatusLabel := resolveActivityAvailability(time.Now(), link.Activity)
		if !activityActive {
			writeJSONError(w, httpStatusForActivityState(activityStatusCode), activityAccessErrorMessage(activityStatusCode, link.Activity))
			return
		}

		moduleEnabled, moduleKey, err := isActivityModuleEnabled(r.Context(), db, link.Activity.ID, link.PageTemplate)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "活动模块校验失败")
			return
		}
		if !moduleEnabled {
			writeJSONError(w, http.StatusForbidden, activityModuleAccessMessage(moduleKey))
			return
		}

		form, err := ensureActivityForm(r.Context(), db, link.Activity)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "运行时表单加载失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": activityRuntimeFormPayload{
				Link:     serializeLinkRecord("", "", "", time.Now(), link, nil, false),
				Activity: serializeActivitySummary(time.Now(), link.Activity),
				Form:     serializeActivityForm(form),
				Submit: map[string]interface{}{
					"available":              true,
					"status_code":            statusCode,
					"status_label":           statusLabel,
					"activity_status_code":   activityStatusCode,
					"activity_status_label":  activityStatusLabel,
					"max_submissions":        link.MaxSubmissions,
					"submission_count":       effectiveCount,
					"remaining_submissions":  remaining,
					"page_template":          link.PageTemplate,
					"page_template_label":    pageTemplateLabel(link.PageTemplate),
					"is_activity_accessible": true,
				},
			},
		})
	}
}

func ensureActivityForm(ctx context.Context, db *sql.DB, activity activityRecord) (activityFormRecord, error) {
	existing, found, err := loadActivityFormByActivityID(ctx, db, activity.ID, false)
	if err != nil {
		return activityFormRecord{}, err
	}
	if found {
		return existing, nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return activityFormRecord{}, err
	}
	defer tx.Rollback()

	existing, found, err = loadActivityFormByActivityID(ctx, tx, activity.ID, true)
	if err != nil {
		return activityFormRecord{}, err
	}
	if !found {
		result, err := tx.ExecContext(
			ctx,
			`INSERT INTO forms (activity_id, title, description, is_active) VALUES (?, ?, ?, 1)`,
			activity.ID,
			defaultActivityFormTitle(activity),
			defaultActivityFormDescription(activity),
		)
		if err != nil {
			return activityFormRecord{}, err
		}

		formID, err := result.LastInsertId()
		if err != nil {
			return activityFormRecord{}, err
		}

		fields := defaultFormFieldsForTemplate(activity.PageTemplate)
		if err := replaceFormFields(ctx, tx, int(formID), fields); err != nil {
			return activityFormRecord{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return activityFormRecord{}, err
	}

	form, found, err := loadActivityFormByActivityID(ctx, db, activity.ID, false)
	if err != nil {
		return activityFormRecord{}, err
	}
	if !found {
		return activityFormRecord{}, fmt.Errorf("活动表单创建结果读取失败")
	}
	return form, nil
}

func saveActivityForm(ctx context.Context, db *sql.DB, activity activityRecord, payload activityFormPayload) (activityFormRecord, error) {
	normalizedFields, err := normalizeFormFieldsPayload(payload.Fields)
	if err != nil {
		return activityFormRecord{}, err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return activityFormRecord{}, fmt.Errorf("活动表单保存失败")
	}
	defer tx.Rollback()

	form, found, err := loadActivityFormByActivityID(ctx, tx, activity.ID, true)
	if err != nil {
		return activityFormRecord{}, fmt.Errorf("活动表单保存失败")
	}

	title := strings.TrimSpace(payload.Title)
	if title == "" {
		title = defaultActivityFormTitle(activity)
	}
	description := strings.TrimSpace(payload.Description)
	if description == "" {
		description = defaultActivityFormDescription(activity)
	}

	if !found {
		result, execErr := tx.ExecContext(
			ctx,
			`INSERT INTO forms (activity_id, title, description, is_active) VALUES (?, ?, ?, 1)`,
			activity.ID,
			title,
			description,
		)
		if execErr != nil {
			return activityFormRecord{}, fmt.Errorf("活动表单保存失败")
		}
		formID, lastErr := result.LastInsertId()
		if lastErr != nil {
			return activityFormRecord{}, fmt.Errorf("活动表单保存失败")
		}
		form.ID = int(formID)
		form.ActivityID = activity.ID
	} else {
		if _, execErr := tx.ExecContext(
			ctx,
			`UPDATE forms SET title = ?, description = ?, is_active = 1 WHERE id = ?`,
			title,
			description,
			form.ID,
		); execErr != nil {
			return activityFormRecord{}, fmt.Errorf("活动表单保存失败")
		}
	}

	if err := replaceFormFields(ctx, tx, form.ID, normalizedFields); err != nil {
		return activityFormRecord{}, err
	}

	if err := tx.Commit(); err != nil {
		return activityFormRecord{}, fmt.Errorf("活动表单保存失败")
	}

	updated, found, err := loadActivityFormByActivityID(ctx, db, activity.ID, false)
	if err != nil || !found {
		return activityFormRecord{}, fmt.Errorf("活动表单保存结果读取失败")
	}
	return updated, nil
}

func loadActivityFormByActivityID(ctx context.Context, queryer formQueryer, activityID int, lock bool) (activityFormRecord, bool, error) {
	query := `
		SELECT id, activity_id, title, COALESCE(description, ''), COALESCE(is_active, 1), created_at, updated_at
		FROM forms
		WHERE activity_id = ?
		LIMIT 1
	`
	if lock {
		query += " FOR UPDATE"
	}

	var form activityFormRecord
	err := queryer.QueryRowContext(ctx, query, activityID).Scan(
		&form.ID,
		&form.ActivityID,
		&form.Title,
		&form.Description,
		&form.IsActive,
		&form.CreatedAt,
		&form.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return activityFormRecord{}, false, nil
	}
	if err != nil {
		return activityFormRecord{}, false, err
	}

	fields, err := loadFormFields(ctx, queryer, form.ID)
	if err != nil {
		return activityFormRecord{}, false, err
	}
	form.Title = strings.TrimSpace(form.Title)
	form.Description = strings.TrimSpace(form.Description)
	form.Fields = fields
	return form, true, nil
}

func loadFormFields(ctx context.Context, queryer formQueryer, formID int) ([]formFieldRecord, error) {
	rows, err := queryer.QueryContext(
		ctx,
		`SELECT
			id,
			form_id,
			field_key,
			field_type,
			label,
			COALESCE(help_text, ''),
			COALESCE(placeholder, ''),
			COALESCE(default_value, ''),
			COALESCE(required, 0),
			COALESCE(options_json, ''),
			COALESCE(validation_rules_json, ''),
			COALESCE(conditions_json, ''),
			COALESCE(sort_order, 0),
			COALESCE(is_enabled, 1)
		FROM form_fields
		WHERE form_id = ?
		ORDER BY sort_order ASC, id ASC`,
		formID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	fields := make([]formFieldRecord, 0)
	for rows.Next() {
		var (
			field          formFieldRecord
			optionsJSON    string
			validationJSON string
			conditionsJSON string
		)
		if err := rows.Scan(
			&field.ID,
			&field.FormID,
			&field.FieldKey,
			&field.FieldType,
			&field.Label,
			&field.HelpText,
			&field.Placeholder,
			&field.DefaultValue,
			&field.Required,
			&optionsJSON,
			&validationJSON,
			&conditionsJSON,
			&field.SortOrder,
			&field.IsEnabled,
		); err != nil {
			return nil, err
		}

		field.FieldKey = strings.TrimSpace(field.FieldKey)
		field.FieldType = normalizeFormFieldType(field.FieldType)
		field.Label = strings.TrimSpace(field.Label)
		field.HelpText = strings.TrimSpace(field.HelpText)
		field.Placeholder = strings.TrimSpace(field.Placeholder)
		field.DefaultValue = strings.TrimSpace(field.DefaultValue)
		field.Options = decodeFormFieldOptions(optionsJSON)
		field.ValidationRules = decodeFormFieldValidation(field.FieldType, validationJSON)
		field.Conditions = decodeFormFieldConditions(conditionsJSON)
		fields = append(fields, field)
	}

	return fields, rows.Err()
}

func replaceFormFields(ctx context.Context, executor formQueryExecutor, formID int, fields []formFieldRecord) error {
	if _, err := executor.ExecContext(ctx, `DELETE FROM form_fields WHERE form_id = ?`, formID); err != nil {
		return fmt.Errorf("活动表单字段保存失败")
	}

	for index, field := range fields {
		sortOrder := index + 1
		if _, err := executor.ExecContext(
			ctx,
			`INSERT INTO form_fields
				(form_id, field_key, field_type, label, help_text, placeholder, default_value, required, options_json, validation_rules_json, conditions_json, sort_order, is_enabled)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			formID,
			field.FieldKey,
			field.FieldType,
			field.Label,
			nullIfEmpty(field.HelpText),
			nullIfEmpty(field.Placeholder),
			nullIfEmpty(field.DefaultValue),
			field.Required,
			nullIfEmpty(mustJSONString(field.Options)),
			nullIfEmpty(mustJSONString(field.ValidationRules)),
			nullIfEmpty(mustJSONString(field.Conditions)),
			sortOrder,
			field.IsEnabled,
		); err != nil {
			return fmt.Errorf("活动表单字段保存失败")
		}
	}

	return nil
}

func normalizeFormFieldsPayload(fields []activityFormFieldPayload) ([]formFieldRecord, error) {
	normalized := make([]formFieldRecord, 0, len(fields))
	seenKeys := make(map[string]struct{}, len(fields))

	for index, field := range fields {
		fieldKey := strings.TrimSpace(strings.ToLower(field.FieldKey))
		if fieldKey == "" {
			continue
		}
		if !formFieldKeyPattern.MatchString(fieldKey) {
			return nil, fmt.Errorf("字段标识仅支持小写字母、数字和下划线，且必须以字母开头")
		}
		if _, exists := seenKeys[fieldKey]; exists {
			return nil, fmt.Errorf("字段标识不能重复：%s", fieldKey)
		}
		seenKeys[fieldKey] = struct{}{}

		fieldType := normalizeFormFieldType(field.FieldType)
		if _, ok := formFieldTypes[fieldType]; !ok {
			return nil, fmt.Errorf("字段类型无效：%s", field.FieldType)
		}

		label := strings.TrimSpace(field.Label)
		if label == "" && fieldType != formFieldTypeStaticText {
			return nil, fmt.Errorf("字段标签不能为空：%s", fieldKey)
		}
		if label == "" {
			label = fmt.Sprintf("说明 %d", index+1)
		}

		options := normalizeFormFieldOptions(field.Options)
		if needsOptions(fieldType) && len(options) == 0 {
			return nil, fmt.Errorf("字段 %s 需要至少配置一个选项", label)
		}

		validationRules, err := normalizeFormFieldValidation(fieldType, field.ValidationRules)
		if err != nil {
			return nil, err
		}
		conditions, err := normalizeFormFieldConditions(field.Conditions)
		if err != nil {
			return nil, err
		}

		normalized = append(normalized, formFieldRecord{
			FieldKey:        fieldKey,
			FieldType:       fieldType,
			Label:           label,
			HelpText:        strings.TrimSpace(field.HelpText),
			Placeholder:     strings.TrimSpace(field.Placeholder),
			DefaultValue:    strings.TrimSpace(field.DefaultValue),
			Required:        field.Required && fieldType != formFieldTypeStaticText,
			Options:         options,
			ValidationRules: validationRules,
			Conditions:      conditions,
			SortOrder:       index + 1,
			IsEnabled:       field.Enabled,
		})
	}

	sort.SliceStable(normalized, func(i, j int) bool {
		if normalized[i].SortOrder == normalized[j].SortOrder {
			return normalized[i].FieldKey < normalized[j].FieldKey
		}
		return normalized[i].SortOrder < normalized[j].SortOrder
	})

	for index := range normalized {
		normalized[index].SortOrder = index + 1
		if !normalized[index].IsEnabled {
			normalized[index].IsEnabled = false
		}
	}

	return normalized, nil
}

func defaultActivityFormTitle(activity activityRecord) string {
	title := strings.TrimSpace(activity.Title)
	if title == "" {
		return "活动登记表"
	}
	return title + "登记表"
}

func defaultActivityFormDescription(activity activityRecord) string {
	switch normalizePageTemplate(activity.PageTemplate) {
	case pageTemplateLottery:
		return "抽奖完成后填写领奖信息。"
	case pageTemplateBenefits:
		return "选择福利项目后填写联系信息。"
	case pageTemplateWeakCheck:
		return "完成安全确认后填写个人信息。"
	default:
		return "请填写收集所需的基础信息。"
	}
}

func defaultFormFieldsForTemplate(template string) []formFieldRecord {
	switch normalizePageTemplate(template) {
	case pageTemplateLottery:
		return []formFieldRecord{
			{
				FieldKey:    "name",
				FieldType:   formFieldTypeText,
				Label:       "姓名",
				Placeholder: "请输入真实姓名",
				Required:    true,
				SortOrder:   1,
				IsEnabled:   true,
			},
			{
				FieldKey:        "phone",
				FieldType:       formFieldTypeMobile,
				Label:           "手机号",
				Placeholder:     "请输入 11 位手机号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^1[3-9]\d{9}$`},
				SortOrder:       2,
				IsEnabled:       true,
			},
			{
				FieldKey:        "id_card",
				FieldType:       formFieldTypeText,
				Label:           "身份证号",
				Placeholder:     "请输入本人身份证号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^(?:\d{15}|\d{17}[\dXx])$`},
				SortOrder:       3,
				IsEnabled:       true,
			},
		}
	case pageTemplateBenefits:
		return []formFieldRecord{
			{
				FieldKey:    "name",
				FieldType:   formFieldTypeText,
				Label:       "姓名",
				Placeholder: "请输入真实姓名",
				Required:    true,
				SortOrder:   1,
				IsEnabled:   true,
			},
			{
				FieldKey:        "phone",
				FieldType:       formFieldTypeMobile,
				Label:           "手机号",
				Placeholder:     "请输入 11 位手机号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^1[3-9]\d{9}$`},
				SortOrder:       2,
				IsEnabled:       true,
			},
			{
				FieldKey:        "id_card",
				FieldType:       formFieldTypeText,
				Label:           "身份证号",
				Placeholder:     "请输入本人身份证号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^(?:\d{15}|\d{17}[\dXx])$`},
				SortOrder:       3,
				IsEnabled:       true,
			},
		}
	case pageTemplateWeakCheck:
		return []formFieldRecord{
			{
				FieldKey:    "name",
				FieldType:   formFieldTypeText,
				Label:       "姓名",
				Placeholder: "请输入真实姓名",
				Required:    true,
				SortOrder:   1,
				IsEnabled:   true,
			},
			{
				FieldKey:        "phone",
				FieldType:       formFieldTypeMobile,
				Label:           "手机号",
				Placeholder:     "请输入 11 位手机号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^1[3-9]\d{9}$`},
				SortOrder:       2,
				IsEnabled:       true,
			},
			{
				FieldKey:        "id_card",
				FieldType:       formFieldTypeText,
				Label:           "身份证号",
				Placeholder:     "请输入本人身份证号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^(?:\d{15}|\d{17}[\dXx])$`},
				SortOrder:       3,
				IsEnabled:       true,
			},
		}
	default:
		return []formFieldRecord{
			{
				FieldKey:    "name",
				FieldType:   formFieldTypeText,
				Label:       "姓名",
				Placeholder: "请输入真实姓名",
				Required:    true,
				SortOrder:   1,
				IsEnabled:   true,
			},
			{
				FieldKey:        "employee_id",
				FieldType:       formFieldTypeText,
				Label:           "工号",
				Placeholder:     "请输入工号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^\d+$`},
				SortOrder:       2,
				IsEnabled:       true,
			},
			{
				FieldKey:        "phone",
				FieldType:       formFieldTypeMobile,
				Label:           "手机号",
				Placeholder:     "请输入 11 位手机号",
				Required:        true,
				ValidationRules: formFieldValidation{Pattern: `^1[3-9]\d{9}$`},
				SortOrder:       3,
				IsEnabled:       true,
			},
			{
				FieldKey:    "address",
				FieldType:   formFieldTypeTextarea,
				Label:       "收货地址",
				Placeholder: "请输入完整收货地址",
				Required:    true,
				SortOrder:   4,
				IsEnabled:   true,
			},
		}
	}
}

func serializeActivityForm(form activityFormRecord) map[string]interface{} {
	fields := make([]map[string]interface{}, 0, len(form.Fields))
	for _, field := range form.Fields {
		fields = append(fields, serializeActivityFormField(field))
	}

	return map[string]interface{}{
		"id":          form.ID,
		"activity_id": form.ActivityID,
		"title":       form.Title,
		"description": form.Description,
		"is_active":   form.IsActive,
		"created_at":  formatOptionalTime(form.CreatedAt),
		"updated_at":  formatOptionalTime(form.UpdatedAt),
		"field_count": len(fields),
		"fields":      fields,
	}
}

func serializeActivityFormField(field formFieldRecord) map[string]interface{} {
	_, isCore := formCoreFieldKeys[field.FieldKey]
	return map[string]interface{}{
		"id":               field.ID,
		"form_id":          field.FormID,
		"field_key":        field.FieldKey,
		"field_type":       field.FieldType,
		"field_type_label": formFieldTypeLabel(field.FieldType),
		"label":            field.Label,
		"help_text":        field.HelpText,
		"placeholder":      field.Placeholder,
		"default_value":    field.DefaultValue,
		"required":         field.Required,
		"options":          field.Options,
		"validation_rules": field.ValidationRules,
		"conditions":       field.Conditions,
		"sort_order":       field.SortOrder,
		"is_enabled":       field.IsEnabled,
		"is_core":          isCore,
	}
}

func normalizeFormFieldType(value string) string {
	fieldType := strings.TrimSpace(strings.ToLower(value))
	if _, ok := formFieldTypes[fieldType]; !ok {
		return formFieldTypeText
	}
	return fieldType
}

func formFieldTypeLabel(fieldType string) string {
	switch normalizeFormFieldType(fieldType) {
	case formFieldTypeTextarea:
		return "多行文本"
	case formFieldTypeMobile:
		return "手机号"
	case formFieldTypeSingleSelect:
		return "单选"
	case formFieldTypeMultiSelect:
		return "多选"
	case formFieldTypeSelect:
		return "下拉选择"
	case formFieldTypeDate:
		return "日期"
	case formFieldTypeRegion:
		return "地区"
	case formFieldTypeAgreement:
		return "确认勾选"
	case formFieldTypeStaticText:
		return "说明文案"
	default:
		return "单行文本"
	}
}

func normalizeFormFieldOptions(options []formFieldOption) []formFieldOption {
	normalized := make([]formFieldOption, 0, len(options))
	for _, option := range options {
		label := strings.TrimSpace(option.Label)
		value := strings.TrimSpace(option.Value)
		if label == "" && value == "" {
			continue
		}
		if label == "" {
			label = value
		}
		if value == "" {
			value = label
		}
		normalized = append(normalized, formFieldOption{
			Label: label,
			Value: value,
		})
	}
	return normalized
}

func normalizeFormFieldValidation(fieldType string, validation formFieldValidation) (formFieldValidation, error) {
	fieldType = normalizeFormFieldType(fieldType)
	if validation.MinLength < 0 || validation.MaxLength < 0 || validation.MinSelections < 0 || validation.MaxSelections < 0 {
		return formFieldValidation{}, fmt.Errorf("字段校验配置不能为负数")
	}
	if validation.MaxLength > 0 && validation.MinLength > validation.MaxLength {
		return formFieldValidation{}, fmt.Errorf("最小长度不能大于最大长度")
	}
	if validation.MaxSelections > 0 && validation.MinSelections > validation.MaxSelections {
		return formFieldValidation{}, fmt.Errorf("最少选择数不能大于最多选择数")
	}
	if fieldType != formFieldTypeMultiSelect {
		validation.MinSelections = 0
		validation.MaxSelections = 0
	}
	if fieldType == formFieldTypeAgreement || fieldType == formFieldTypeStaticText {
		validation.MinLength = 0
		validation.MaxLength = 0
		validation.Pattern = ""
	}
	return validation, nil
}

func normalizeFormFieldConditions(conditions []formFieldCondition) ([]formFieldCondition, error) {
	normalized := make([]formFieldCondition, 0, len(conditions))
	for _, condition := range conditions {
		fieldKey := strings.TrimSpace(strings.ToLower(condition.FieldKey))
		if fieldKey == "" {
			continue
		}
		if !formFieldKeyPattern.MatchString(fieldKey) {
			return nil, fmt.Errorf("条件依赖字段标识无效：%s", condition.FieldKey)
		}
		operator := strings.TrimSpace(strings.ToLower(condition.Operator))
		if _, ok := formConditionOperators[operator]; !ok {
			return nil, fmt.Errorf("条件操作符无效：%s", condition.Operator)
		}
		value := strings.TrimSpace(condition.Value)
		values := make([]string, 0, len(condition.Values))
		for _, item := range condition.Values {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			values = append(values, item)
		}
		if (operator == formConditionOperatorIn || operator == formConditionOperatorNotIn) && len(values) == 0 && value != "" {
			values = append(values, value)
		}
		if operator != formConditionOperatorIn && operator != formConditionOperatorNotIn {
			values = nil
		}
		normalized = append(normalized, formFieldCondition{
			FieldKey: fieldKey,
			Operator: operator,
			Value:    value,
			Values:   values,
		})
	}
	return normalized, nil
}

func decodeFormFieldOptions(raw string) []formFieldOption {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []formFieldOption{}
	}
	var options []formFieldOption
	if err := json.Unmarshal([]byte(raw), &options); err != nil {
		return []formFieldOption{}
	}
	return normalizeFormFieldOptions(options)
}

func decodeFormFieldValidation(fieldType string, raw string) formFieldValidation {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return formFieldValidation{}
	}
	var validation formFieldValidation
	if err := json.Unmarshal([]byte(raw), &validation); err != nil {
		return formFieldValidation{}
	}
	normalized, err := normalizeFormFieldValidation(fieldType, validation)
	if err != nil {
		return formFieldValidation{}
	}
	return normalized
}

func decodeFormFieldConditions(raw string) []formFieldCondition {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []formFieldCondition{}
	}
	var conditions []formFieldCondition
	if err := json.Unmarshal([]byte(raw), &conditions); err != nil {
		return []formFieldCondition{}
	}
	normalized, err := normalizeFormFieldConditions(conditions)
	if err != nil {
		return []formFieldCondition{}
	}
	return normalized
}

func needsOptions(fieldType string) bool {
	switch normalizeFormFieldType(fieldType) {
	case formFieldTypeSingleSelect, formFieldTypeMultiSelect, formFieldTypeSelect:
		return true
	default:
		return false
	}
}

func formatOptionalTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.In(time.Local).Format(linkTimeLayout)
}

func mustJSONString(value interface{}) string {
	payload, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	text := strings.TrimSpace(string(payload))
	if text == "" || text == "null" || text == "{}" || text == "[]" {
		return ""
	}
	return text
}
