package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"sort"
	"souvenir-claim-app/internal/config"
	"souvenir-claim-app/internal/securedata"
	"souvenir-claim-app/internal/securetransport"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
)

type submitFormData struct {
	Model      string `json:"model"`
	PrizeID    string `json:"prize_id"`
	PrizeName  string `json:"prize_name"`
	DrawToken  string `json:"draw_token"`
	Name       string `json:"name"`
	IDCard     string `json:"id_card"`
	EmployeeID string `json:"employee_id"`
	Phone      string `json:"phone"`
	Address    string `json:"address"`
}

type submitRequest struct {
	Token           string                           `json:"token"`
	LinkHash        string                           `json:"link_hash"`
	FormData        submitFormData                   `json:"formData"`
	EncryptedData   submitFormData                   `json:"encryptedData"`
	Answers         []submitAnswerInput              `json:"answers"`
	ClientContext   submitClientContext              `json:"client_context"`
	PacketVersion   string                           `json:"packet_version"`
	EncryptedPacket *securetransport.EncryptedPacket `json:"encrypted_packet,omitempty"`
}

type submitAnswerInput struct {
	FieldKey string          `json:"field_key"`
	Value    json.RawMessage `json:"value"`
}

type normalizedSubmitAnswer struct {
	FieldKey  string      `json:"field_key"`
	FieldType string      `json:"field_type"`
	Label     string      `json:"label"`
	Value     interface{} `json:"value"`
}

func SubmitHandler(db *sql.DB, redisClient *redis.Client, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var data submitRequest

		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		if data.EncryptedPacket == nil {
			if !cfg.Security.AllowPlaintextSubmit {
				writeJSONError(w, http.StatusBadRequest, "当前接口仅支持加密数据包提交")
				return
			}
			// Allow plaintext: data is already populated in data.FormData, data.Token, etc.
		} else {
			var decrypted submitRequest
			if err := securetransport.DecryptJSON(*data.EncryptedPacket, &decrypted); err != nil {
				writeJSONError(w, http.StatusBadRequest, "加密数据包解析失败")
				return
			}
			data.Token = decrypted.Token
			data.LinkHash = decrypted.LinkHash
			data.FormData = decrypted.FormData
			data.EncryptedData = decrypted.EncryptedData
			data.Answers = decrypted.Answers
			data.ClientContext = decrypted.ClientContext
		}

		payload := normalizeSubmitData(data)
		selectionName := payload.Model

		clientFingerprint := buildClientFingerprint(r, data.ClientContext.DeviceID)
		log.Printf("Received request from IP: %s", clientFingerprint.IP)

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		var (
			link            linkRecord
			linkFound       bool
			linkActive      bool
			linkStatus      string
			maxLimit        int
			nextCount       int
			remaining       int
			submissionRef   interface{}
			lotteryDrawRef  interface{}
			lotteryDraw     lotteryDrawRecord
			lotteryDrawUsed bool
			form            activityFormRecord
			formAnswers     []normalizedSubmitAnswer
		)

		if data.LinkHash != "" {
			link, linkFound, err = getLinkByHash(r.Context(), tx, data.LinkHash, true)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接校验失败")
				return
			}
			if !linkFound {
				writeJSONError(w, http.StatusNotFound, "链接不存在")
				return
			}

			activityActive, activityStatusCode, _ := resolveActivityAvailability(time.Now(), link.Activity)
			if !activityActive {
				writeJSONError(w, httpStatusForActivityState(activityStatusCode), activityAccessErrorMessage(activityStatusCode, link.Activity))
				return
			}
			moduleEnabled, moduleKey, err := isActivityModuleEnabled(r.Context(), tx, link.Activity.ID, link.PageTemplate)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动模块校验失败")
				return
			}
			if !moduleEnabled {
				writeJSONError(w, http.StatusForbidden, activityModuleAccessMessage(moduleKey))
				return
			}

			linkActive, linkStatus, _, link.SubmissionCount, remaining = resolveLinkStatus(
				time.Now(),
				link.Expiration,
				link.SubmissionCount,
				link.MaxSubmissions,
				link.IsUsed,
				link.IsPaused,
			)
			if !linkActive {
				writeJSONError(w, httpStatusForLinkState(linkStatus), linkSubmitErrorMessage(linkStatus, link))
				return
			}

			submissionRef = link.ID
			maxLimit = normalizePositiveLimit(link.MaxSubmissions)
			form, err = ensureActivityForm(r.Context(), db, link.Activity)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动表单加载失败")
				return
			}

			if normalizePageTemplate(link.PageTemplate) == pageTemplateLottery {
				drawToken := strings.TrimSpace(payload.DrawToken)
				if drawToken == "" {
					writeJSONError(w, http.StatusBadRequest, "请先完成抽奖后再提交")
					return
				}

				lotteryDraw, lotteryDrawUsed, err = getPendingLotteryDrawByToken(r.Context(), tx, link.ID, drawToken, true)
				if err != nil {
					writeJSONError(w, http.StatusInternalServerError, "抽奖结果校验失败")
					return
				}
				if !lotteryDrawUsed {
					writeJSONError(w, http.StatusConflict, "当前抽奖结果无效，请重新抽奖")
					return
				}

				selectionName = lotteryDraw.Prize.Title
				payload.PrizeID = lotteryDraw.Prize.PrizeKey
				payload.PrizeName = lotteryDraw.Prize.Title
				payload.Address = strings.TrimSpace(payload.Address)
				lotteryDrawRef = lotteryDraw.ID
			}
		}

		if form.ID > 0 {
			formAnswers, payload, err = normalizeFormSubmission(form, data.Answers, payload)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
		}

		if strings.TrimSpace(payload.EmployeeID) == "" && strings.TrimSpace(payload.IDCard) != "" {
			payload.EmployeeID = strings.TrimSpace(payload.IDCard)
		}

		if selectionName == "" {
			selectionName = payload.PrizeName
		}
		addressRequired := !linkFound || (linkFound && normalizePageTemplate(link.PageTemplate) == pageTemplateManual)
		if selectionName == "" || payload.Name == "" || payload.EmployeeID == "" || payload.Phone == "" || (addressRequired && payload.Address == "") {
			writeJSONError(w, http.StatusBadRequest, "所有字段均为必填")
			return
		}

		tokenVal, err := redisClient.GetDel(context.Background(), data.Token).Result()
		if err != nil || tokenVal != "valid" {
			writeJSONError(w, http.StatusUnauthorized, "无效或已使用的Token")
			return
		}

		encryptedModel, err := securedata.EncryptString(selectionName)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交数据加密失败")
			return
		}
		encryptedName, err := securedata.EncryptString(payload.Name)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交数据加密失败")
			return
		}
		encryptedEmployeeID, err := securedata.EncryptString(payload.EmployeeID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交数据加密失败")
			return
		}
		encryptedPhone, err := securedata.EncryptString(payload.Phone)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交数据加密失败")
			return
		}
		encryptedAddress, err := securedata.EncryptString(payload.Address)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交数据加密失败")
			return
		}
		encryptedPrizeName, err := securedata.EncryptString(payload.PrizeName)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交数据加密失败")
			return
		}
		encryptedAnswersJSON, err := encryptJSONString(formAnswers)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "表单答案加密失败")
			return
		}
		encryptedFormSnapshotJSON, err := encryptJSONString(buildSubmissionFormSnapshot(form))
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "表单快照加密失败")
			return
		}

		result, err := tx.ExecContext(
			r.Context(),
			`INSERT INTO souvenirs
				(model, name, employee_id, phone, address, ip_address, generated_link_id, form_id, answers_json, form_snapshot_json, prize_id, prize_name, lottery_draw_id, client_device_id, client_device_type, client_browser, client_os, client_user_agent)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			encryptedModel,
			encryptedName,
			encryptedEmployeeID,
			encryptedPhone,
			encryptedAddress,
			clientFingerprint.IP,
			submissionRef,
			nullIfZero(form.ID),
			nullIfEmpty(encryptedAnswersJSON),
			nullIfEmpty(encryptedFormSnapshotJSON),
			nullIfEmpty(payload.PrizeID),
			nullIfEmpty(encryptedPrizeName),
			lotteryDrawRef,
			nullIfEmpty(clientFingerprint.DeviceID),
			nullIfEmpty(clientFingerprint.DeviceType),
			nullIfEmpty(clientFingerprint.Browser),
			nullIfEmpty(clientFingerprint.OS),
			nullIfEmpty(clientFingerprint.UserAgent),
		)
		if err != nil {
			log.Printf("数据库插入失败: %v, 参数: %+v", err, payload)
			writeJSONError(w, http.StatusInternalServerError, "数据提交失败")
			return
		}

		if linkFound {
			if err := recordActivityEvent(
				r.Context(),
				tx,
				buildActivityEventPayload(link, clientFingerprint, link.PageTemplate, "", activityEventTypeSubmitSuccess),
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "活动提交事件写入失败")
				return
			}
		}

		if linkFound {
			nextCount = link.SubmissionCount + 1
			remaining = maxRemainingSubmissions(maxLimit, nextCount)
			linkExhausted := nextCount >= maxLimit
			now := time.Now()
			if _, err := tx.ExecContext(
				r.Context(),
				`UPDATE generated_links
				 SET submission_count = ?, last_submitted_at = ?, is_used = ?
				 WHERE id = ?`,
				nextCount,
				now,
				linkExhausted,
				link.ID,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接状态更新失败")
				return
			}
		}

		id, _ := result.LastInsertId()

		if lotteryDrawUsed {
			now := time.Now()
			if _, err := tx.ExecContext(
				r.Context(),
				`UPDATE lottery_draw_records
				 SET status = ?, submission_id = ?, submitted_at = ?
				 WHERE id = ?`,
				lotteryDrawStatusSubmitted,
				id,
				now,
				lotteryDraw.ID,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "抽奖记录更新失败")
				return
			}
		}

		var totalRecords int
		if err := tx.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM souvenirs`).Scan(&totalRecords); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "数据统计失败")
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "数据保存失败")
			return
		}
		if linkFound {
			occurredAt := time.Now()
			syncMailSendItemSubmit(context.Background(), db, link, occurredAt)
			syncLinkDingTalkSubmit(context.Background(), db, cfg, link, occurredAt)
		}

		nextToken, err := issueOneTimeToken(r.Context(), redisClient)
		if err != nil {
			log.Printf("token刷新失败: %v", err)
			nextToken = ""
		}

		response := map[string]interface{}{
			"status":       "success",
			"record_id":    id,
			"token":        nextToken,
			"totalRecords": totalRecords,
		}
		if linkFound {
			linkStatusLabel := "有效"
			if remaining == 0 {
				linkStatusLabel = "已用完"
			}
			response["link"] = map[string]interface{}{
				"hash":                  link.Hash,
				"max_submissions":       maxLimit,
				"submission_count":      nextCount,
				"remaining_submissions": remaining,
				"status":                linkStatusLabel,
			}
		}

		writeJSON(w, http.StatusOK, response)
	}
}

func normalizeSubmitData(data submitRequest) submitFormData {
	payload := data.FormData
	if payload.Model != "" || payload.PrizeID != "" || payload.PrizeName != "" || payload.DrawToken != "" || payload.Name != "" || payload.IDCard != "" || payload.EmployeeID != "" || payload.Phone != "" || payload.Address != "" {
		return payload
	}

	return data.EncryptedData
}

func nullIfEmpty(value string) interface{} {
	if value == "" {
		return nil
	}
	return value
}

func nullIfZero(value int) interface{} {
	if value < 1 {
		return nil
	}
	return value
}

func normalizeFormSubmission(form activityFormRecord, inputs []submitAnswerInput, payload submitFormData) ([]normalizedSubmitAnswer, submitFormData, error) {
	rawValues := make(map[string]json.RawMessage, len(inputs))
	for _, input := range inputs {
		fieldKey := strings.TrimSpace(strings.ToLower(input.FieldKey))
		if fieldKey == "" {
			continue
		}
		rawValues[fieldKey] = input.Value
	}

	fields := make([]formFieldRecord, 0, len(form.Fields))
	for _, field := range form.Fields {
		if field.IsEnabled {
			fields = append(fields, field)
		}
	}
	sort.SliceStable(fields, func(i, j int) bool {
		if fields[i].SortOrder == fields[j].SortOrder {
			return fields[i].FieldKey < fields[j].FieldKey
		}
		return fields[i].SortOrder < fields[j].SortOrder
	})

	normalizedAnswers := make([]normalizedSubmitAnswer, 0, len(fields))
	conditionValues := make(map[string]interface{}, len(fields))

	for _, field := range fields {
		if !isFormFieldVisible(field, conditionValues) {
			continue
		}
		if field.FieldType == formFieldTypeStaticText {
			continue
		}

		value, displayValue, err := normalizeSubmitFieldValue(field, rawValues[field.FieldKey], legacyPayloadValueForField(field.FieldKey, payload))
		if err != nil {
			return nil, payload, fmt.Errorf("%s填写无效", field.Label)
		}
		if field.Required && isEmptyFormFieldValue(value) {
			return nil, payload, fmt.Errorf("%s不能为空", field.Label)
		}

		if err := validateNormalizedSubmitFieldValue(field, value, displayValue); err != nil {
			return nil, payload, err
		}

		conditionValues[field.FieldKey] = value
		payload = applyNormalizedFormValueToPayload(payload, field.FieldKey, value, displayValue)
		if !isEmptyFormFieldValue(value) {
			normalizedAnswers = append(normalizedAnswers, normalizedSubmitAnswer{
				FieldKey:  field.FieldKey,
				FieldType: field.FieldType,
				Label:     field.Label,
				Value:     value,
			})
		}
	}

	return normalizedAnswers, payload, nil
}

func normalizeSubmitFieldValue(field formFieldRecord, raw json.RawMessage, legacy string) (interface{}, string, error) {
	fieldType := normalizeFormFieldType(field.FieldType)
	switch fieldType {
	case formFieldTypeMultiSelect:
		values, err := jsonRawStringSlice(raw)
		if err != nil {
			return nil, "", err
		}
		if len(values) == 0 && legacy != "" {
			values = []string{legacy}
		}
		values = uniqueNonEmptyStrings(values)
		return values, strings.Join(values, "、"), nil
	case formFieldTypeAgreement:
		value, err := jsonRawBool(raw)
		if err != nil {
			return nil, "", err
		}
		return value, boolLabel(value), nil
	case formFieldTypeRegion:
		value, err := jsonRawRegionText(raw)
		if err != nil {
			return nil, "", err
		}
		if value == "" {
			value = strings.TrimSpace(legacy)
		}
		return value, value, nil
	default:
		value, err := jsonRawString(raw)
		if err != nil {
			return nil, "", err
		}
		if value == "" {
			value = strings.TrimSpace(legacy)
		}
		return value, value, nil
	}
}

func validateNormalizedSubmitFieldValue(field formFieldRecord, value interface{}, displayValue string) error {
	switch field.FieldType {
	case formFieldTypeSingleSelect, formFieldTypeSelect:
		if displayValue != "" && !formOptionValueAllowed(field.Options, displayValue) {
			return fmt.Errorf("%s选项无效", field.Label)
		}
	case formFieldTypeMultiSelect:
		values, _ := value.([]string)
		if len(values) > 0 {
			for _, item := range values {
				if !formOptionValueAllowed(field.Options, item) {
					return fmt.Errorf("%s选项无效", field.Label)
				}
			}
		}
		if field.ValidationRules.MinSelections > 0 && len(values) < field.ValidationRules.MinSelections {
			return fmt.Errorf("%s至少选择 %d 项", field.Label, field.ValidationRules.MinSelections)
		}
		if field.ValidationRules.MaxSelections > 0 && len(values) > field.ValidationRules.MaxSelections {
			return fmt.Errorf("%s最多选择 %d 项", field.Label, field.ValidationRules.MaxSelections)
		}
	case formFieldTypeAgreement:
		checked, _ := value.(bool)
		if field.Required && !checked {
			return fmt.Errorf("%s需要确认勾选", field.Label)
		}
	default:
		text := strings.TrimSpace(displayValue)
		if field.ValidationRules.MinLength > 0 && len([]rune(text)) < field.ValidationRules.MinLength {
			return fmt.Errorf("%s至少填写 %d 个字符", field.Label, field.ValidationRules.MinLength)
		}
		if field.ValidationRules.MaxLength > 0 && len([]rune(text)) > field.ValidationRules.MaxLength {
			return fmt.Errorf("%s不能超过 %d 个字符", field.Label, field.ValidationRules.MaxLength)
		}
		if pattern := strings.TrimSpace(field.ValidationRules.Pattern); pattern != "" && text != "" {
			matched, err := regexp.MatchString(pattern, text)
			if err != nil || !matched {
				return fmt.Errorf("%s格式无效", field.Label)
			}
		}
	}

	return nil
}

func isFormFieldVisible(field formFieldRecord, values map[string]interface{}) bool {
	if len(field.Conditions) == 0 {
		return true
	}
	for _, condition := range field.Conditions {
		currentValue, exists := values[condition.FieldKey]
		if !exists || !matchesFormCondition(currentValue, condition) {
			return false
		}
	}
	return true
}

func matchesFormCondition(currentValue interface{}, condition formFieldCondition) bool {
	switch value := currentValue.(type) {
	case []string:
		switch condition.Operator {
		case formConditionOperatorContains:
			return stringSliceContains(value, condition.Value)
		case formConditionOperatorIn:
			for _, item := range condition.Values {
				if stringSliceContains(value, item) {
					return true
				}
			}
			return false
		case formConditionOperatorNotIn:
			for _, item := range condition.Values {
				if stringSliceContains(value, item) {
					return false
				}
			}
			return true
		case formConditionOperatorEqual:
			return len(value) == 1 && value[0] == condition.Value
		case formConditionOperatorNotEqual:
			return len(value) != 1 || value[0] != condition.Value
		default:
			return false
		}
	case bool:
		expected := strings.EqualFold(condition.Value, "true") || condition.Value == "1"
		if condition.Operator == formConditionOperatorNotEqual {
			return value != expected
		}
		return value == expected
	default:
		text := strings.TrimSpace(fmt.Sprintf("%v", currentValue))
		switch condition.Operator {
		case formConditionOperatorEqual:
			return text == condition.Value
		case formConditionOperatorNotEqual:
			return text != condition.Value
		case formConditionOperatorIn:
			return stringSliceContains(condition.Values, text)
		case formConditionOperatorNotIn:
			return !stringSliceContains(condition.Values, text)
		case formConditionOperatorContains:
			return strings.Contains(text, condition.Value)
		default:
			return false
		}
	}
}

func legacyPayloadValueForField(fieldKey string, payload submitFormData) string {
	switch fieldKey {
	case "name":
		return payload.Name
	case "employee_id":
		return payload.EmployeeID
	case "phone":
		return payload.Phone
	case "address":
		return payload.Address
	case "id_card":
		return payload.IDCard
	case "model":
		return payload.Model
	default:
		return ""
	}
}

func applyNormalizedFormValueToPayload(payload submitFormData, fieldKey string, value interface{}, displayValue string) submitFormData {
	switch fieldKey {
	case "name":
		payload.Name = strings.TrimSpace(displayValue)
	case "employee_id":
		payload.EmployeeID = strings.TrimSpace(displayValue)
	case "phone":
		payload.Phone = strings.TrimSpace(displayValue)
	case "address":
		payload.Address = strings.TrimSpace(displayValue)
	case "id_card":
		payload.IDCard = strings.TrimSpace(displayValue)
	case "model":
		payload.Model = strings.TrimSpace(displayValue)
	}
	return payload
}

func isEmptyFormFieldValue(value interface{}) bool {
	switch current := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(current) == ""
	case []string:
		return len(current) == 0
	case bool:
		return !current
	default:
		return false
	}
}

func jsonRawString(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.TrimSpace(text), nil
	}
	var generic interface{}
	if err := json.Unmarshal(raw, &generic); err != nil {
		return "", err
	}
	return strings.TrimSpace(fmt.Sprintf("%v", generic)), nil
}

func jsonRawStringSlice(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	var texts []string
	if err := json.Unmarshal(raw, &texts); err == nil {
		return uniqueNonEmptyStrings(texts), nil
	}
	text, err := jsonRawString(raw)
	if err != nil {
		return nil, err
	}
	if text == "" {
		return []string{}, nil
	}
	return []string{text}, nil
}

func jsonRawBool(raw json.RawMessage) (bool, error) {
	if len(raw) == 0 {
		return false, nil
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, nil
	}
	text, err := jsonRawString(raw)
	if err != nil {
		return false, err
	}
	text = strings.ToLower(strings.TrimSpace(text))
	return text == "true" || text == "1" || text == "yes" || text == "on", nil
}

func jsonRawRegionText(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	text, err := jsonRawString(raw)
	if err == nil && text != "" && text != "map[]" {
		return text, nil
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	parts := make([]string, 0, 4)
	for _, key := range []string{"province", "city", "district", "detail"} {
		if value := strings.TrimSpace(fmt.Sprintf("%v", payload[key])); value != "" && value != "<nil>" {
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, " "), nil
}

func stringSliceContains(values []string, target string) bool {
	target = strings.TrimSpace(target)
	for _, item := range values {
		if strings.TrimSpace(item) == target {
			return true
		}
	}
	return false
}

func uniqueNonEmptyStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func formOptionValueAllowed(options []formFieldOption, value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return true
	}
	for _, option := range options {
		if strings.TrimSpace(option.Value) == value || strings.TrimSpace(option.Label) == value {
			return true
		}
	}
	return false
}

func encryptJSONString(value interface{}) (string, error) {
	text := mustJSONString(value)
	if text == "" {
		return "", nil
	}
	return securedata.EncryptString(text)
}

func buildSubmissionFormSnapshot(form activityFormRecord) map[string]interface{} {
	if form.ID < 1 {
		return map[string]interface{}{}
	}
	return serializeActivityForm(form)
}

func linkSubmitErrorMessage(statusCode string, record linkRecord) string {
	switch statusCode {
	case linkStatusExpired:
		return "该链接已过期，请联系管理员重新获取"
	case linkStatusPaused:
		return "该链接当前已被暂停提交，请联系管理员处理"
	case linkStatusUsedUp:
		if normalizePositiveLimit(record.MaxSubmissions) == 1 {
			return "该链接已完成提交"
		}
		return "该链接提交次数已用完"
	default:
		return "链接不可用"
	}
}
