package handlers

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"souvenir-claim-app/internal/securedata"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

const (
	submissionWorkflowNew        = "new"
	submissionWorkflowProcessing = "processing"
	submissionWorkflowCompleted  = "completed"
	submissionWorkflowRejected   = "rejected"
	submissionWorkflowArchived   = "archived"
)

type submissionNoteRecord struct {
	ID         int    `json:"id"`
	NoteText   string `json:"note_text"`
	AuthorName string `json:"author_name"`
	CreatedAt  string `json:"created_at"`
}

type submissionTimelineRecord struct {
	ID           int             `json:"id"`
	EventType    string          `json:"event_type"`
	EventSummary string          `json:"event_summary"`
	Payload      json.RawMessage `json:"payload"`
	ActorName    string          `json:"actor_name"`
	CreatedAt    string          `json:"created_at"`
}

type submissionRecord struct {
	ID                        int                        `json:"id"`
	Model                     string                     `json:"model"`
	Name                      string                     `json:"name"`
	EmployeeID                string                     `json:"employee_id"`
	Phone                     string                     `json:"phone"`
	Address                   string                     `json:"address"`
	IPAddress                 string                     `json:"ip_address"`
	CreatedAt                 string                     `json:"created_at"`
	IsLegacyEncrypted         bool                       `json:"is_legacy_encrypted"`
	SourcePageTemplate        string                     `json:"source_page_template"`
	SourcePageTemplateLabel   string                     `json:"source_page_template_label"`
	ActivityID                int                        `json:"activity_id"`
	ActivityTitle             string                     `json:"activity_title"`
	ActivityStatus            string                     `json:"activity_status"`
	ActivityStatusLabel       string                     `json:"activity_status_label"`
	LinkedUserID              int                        `json:"linked_user_id"`
	LinkedUsername            string                     `json:"linked_username"`
	ClientDeviceID            string                     `json:"client_device_id"`
	ClientDeviceType          string                     `json:"client_device_type"`
	ClientBrowser             string                     `json:"client_browser"`
	ClientOS                  string                     `json:"client_os"`
	ClientUserAgent           string                     `json:"client_user_agent"`
	SameDeviceSubmissionCount int                        `json:"same_device_submission_count"`
	SameIPAccessCount         int                        `json:"same_ip_access_count"`
	SameDeviceAccessCount     int                        `json:"same_device_access_count"`
	WorkflowStatus            string                     `json:"workflow_status"`
	WorkflowStatusLabel       string                     `json:"workflow_status_label"`
	AssigneeAdminID           int                        `json:"assignee_admin_id"`
	AssigneeName              string                     `json:"assignee_name"`
	FollowUpAt                string                     `json:"follow_up_at"`
	ProcessedAt               string                     `json:"processed_at"`
	Tags                      []string                   `json:"tags"`
	Notes                     []submissionNoteRecord     `json:"notes"`
	Timeline                  []submissionTimelineRecord `json:"timeline"`
}

type submissionFilters struct {
	Page           int
	PageSize       int
	Keyword        string
	Model          string
	ActivityID     int
	WorkflowStatus string
	AssigneeName   string
	Tag            string
	DateFrom       string
	DateTo         string
}

type submissionStats struct {
	Total              int                      `json:"total"`
	Today              int                      `json:"today"`
	Last7Days          int                      `json:"last_7_days"`
	UniqueEmployeeIDs  int                      `json:"unique_employee_ids"`
	LegacyEncrypted    int                      `json:"legacy_encrypted"`
	LatestSubmissionAt string                   `json:"latest_submission_at"`
	NewCount           int                      `json:"new_count"`
	ProcessingCount    int                      `json:"processing_count"`
	CompletedCount     int                      `json:"completed_count"`
	RejectedCount      int                      `json:"rejected_count"`
	ArchivedCount      int                      `json:"archived_count"`
	AvgProcessHours    float64                  `json:"avg_process_hours"`
	ModelBreakdown     []map[string]interface{} `json:"model_breakdown"`
}

type submissionPayload struct {
	Model          string `json:"model"`
	Name           string `json:"name"`
	EmployeeID     string `json:"employee_id"`
	Phone          string `json:"phone"`
	Address        string `json:"address"`
	WorkflowStatus string `json:"workflow_status"`
	AssigneeName   string `json:"assignee_name"`
	FollowUpAt     string `json:"follow_up_at"`
}

func SubmissionListHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filters, err := parseSubmissionFilters(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		records, err := loadAllSubmissions(db)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交记录查询失败")
			return
		}

		filtered := filterSubmissionRecords(records, filters)
		total := len(filtered)
		list := paginateSubmissionRecords(filtered, filters.Page, filters.PageSize)

		models, err := loadSubmissionModels(db)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交款式筛选项加载失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"list":   list,
			"pagination": map[string]int{
				"page":      filters.Page,
				"page_size": filters.PageSize,
				"total":     total,
			},
			"filters": map[string]interface{}{
				"models": models,
			},
		})
	}
}

func SubmissionStatsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filters, err := parseSubmissionFilters(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		stats := submissionStats{
			ModelBreakdown: make([]map[string]interface{}, 0, 5),
		}

		records, err := loadAllSubmissions(db)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "提交记录统计失败")
			return
		}
		filtered := filterSubmissionRecords(records, filters)
		now := time.Now()
		todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
		last7DaysStart := now.AddDate(0, 0, -7)
		uniqueEmployeeIDs := make(map[string]struct{})
		modelCounts := make(map[string]int)
		var latestAt time.Time
		var processHourTotal float64
		var processedCount int

		for _, record := range filtered {
			stats.Total++
			var createdAtValue time.Time
			createdAtValue, err := time.ParseInLocation("2006-01-02 15:04:05", record.CreatedAt, time.Local)
			if err == nil {
				if createdAtValue.After(latestAt) {
					latestAt = createdAtValue
				}
				if !createdAtValue.Before(todayStart) {
					stats.Today++
				}
				if !createdAtValue.Before(last7DaysStart) {
					stats.Last7Days++
				}
			}

			if employeeID := strings.TrimSpace(record.EmployeeID); employeeID != "" {
				uniqueEmployeeIDs[employeeID] = struct{}{}
			}

			if model := strings.TrimSpace(record.Model); model != "" {
				modelCounts[model]++
			}

			switch normalizeSubmissionWorkflowStatus(record.WorkflowStatus) {
			case submissionWorkflowProcessing:
				stats.ProcessingCount++
			case submissionWorkflowCompleted:
				stats.CompletedCount++
			case submissionWorkflowRejected:
				stats.RejectedCount++
			case submissionWorkflowArchived:
				stats.ArchivedCount++
			default:
				stats.NewCount++
			}

			if !createdAtValue.IsZero() && strings.TrimSpace(record.ProcessedAt) != "" {
				processedAt, err := time.ParseInLocation("2006-01-02 15:04:05", record.ProcessedAt, time.Local)
				if err == nil && processedAt.After(createdAtValue) {
					processHourTotal += processedAt.Sub(createdAtValue).Hours()
					processedCount++
				}
			}
		}

		stats.UniqueEmployeeIDs = len(uniqueEmployeeIDs)
		stats.LegacyEncrypted = 0
		if !latestAt.IsZero() {
			stats.LatestSubmissionAt = latestAt.Format("2006-01-02 15:04:05")
		}
		if processedCount > 0 {
			stats.AvgProcessHours = processHourTotal / float64(processedCount)
		}

		type modelCounter struct {
			Model string
			Count int
		}
		counters := make([]modelCounter, 0, len(modelCounts))
		for model, count := range modelCounts {
			counters = append(counters, modelCounter{Model: model, Count: count})
		}
		sort.Slice(counters, func(i, j int) bool {
			if counters[i].Count == counters[j].Count {
				return counters[i].Model < counters[j].Model
			}
			return counters[i].Count > counters[j].Count
		})
		for _, item := range counters {
			stats.ModelBreakdown = append(stats.ModelBreakdown, map[string]interface{}{
				"model": item.Model,
				"count": item.Count,
			})
			if len(stats.ModelBreakdown) == 5 {
				break
			}
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   stats,
		})
	}
}

func SubmissionDetailHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(mux.Vars(r)["id"])
		if err != nil || id < 1 {
			writeJSONError(w, http.StatusBadRequest, "无效的记录ID")
			return
		}

		switch r.Method {
		case http.MethodGet:
			record, found, getErr := getSubmissionByID(db, id)
			if getErr != nil {
				writeJSONError(w, http.StatusInternalServerError, "提交记录查询失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "提交记录不存在")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data":   record,
			})
		case http.MethodPut:
			var payload submissionPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}
			payload = normalizeSubmissionPayload(payload)
			if err := validateSubmissionPayload(payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}

			existing, found, err := getSubmissionByID(db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "提交记录查询失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "提交记录不存在")
				return
			}

			encryptedModel, err := securedata.EncryptString(payload.Model)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "提交记录加密失败")
				return
			}
			encryptedName, err := securedata.EncryptString(payload.Name)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "提交记录加密失败")
				return
			}
			encryptedEmployeeID, err := securedata.EncryptString(payload.EmployeeID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "提交记录加密失败")
				return
			}
			encryptedPhone, err := securedata.EncryptString(payload.Phone)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "提交记录加密失败")
				return
			}
			encryptedAddress, err := securedata.EncryptString(payload.Address)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "提交记录加密失败")
				return
			}

			workflowStatus := payload.WorkflowStatus
			if workflowStatus == "" {
				workflowStatus = normalizeSubmissionWorkflowStatus(existing.WorkflowStatus)
			}
			followUpValue, err := parseOptionalSubmissionTime(payload.FollowUpAt)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			processedValue := resolveSubmissionProcessedAtValue(existing.ProcessedAt, workflowStatus)

			result, err := db.Exec(
				`UPDATE souvenirs
				SET model = ?, name = ?, employee_id = ?, phone = ?, address = ?,
				    workflow_status = ?, assignee_name = ?, follow_up_at = ?, processed_at = ?
				WHERE id = ?`,
				encryptedModel,
				encryptedName,
				encryptedEmployeeID,
				encryptedPhone,
				encryptedAddress,
				workflowStatus,
				nullIfEmpty(payload.AssigneeName),
				followUpValue,
				processedValue,
				id,
			)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "更新提交记录失败")
				return
			}
			rowsAffected, _ := result.RowsAffected()
			if rowsAffected == 0 {
				writeJSONError(w, http.StatusNotFound, "提交记录不存在")
				return
			}

			if workflowStatus != normalizeSubmissionWorkflowStatus(existing.WorkflowStatus) ||
				strings.TrimSpace(payload.AssigneeName) != strings.TrimSpace(existing.AssigneeName) ||
				strings.TrimSpace(payload.FollowUpAt) != normalizeSubmissionTimeString(existing.FollowUpAt) {
				_ = recordSubmissionTimeline(
					r.Context(),
					db,
					id,
					"submission_update",
					buildSubmissionWorkflowSummary(workflowStatus, payload.AssigneeName, normalizeSubmissionTimeString(payload.FollowUpAt)),
					map[string]interface{}{
						"workflow_status": workflowStatus,
						"assignee_name":   payload.AssigneeName,
						"follow_up_at":    normalizeSubmissionTimeString(payload.FollowUpAt),
					},
					"管理员",
				)
			}

			record, _, err := getSubmissionByID(db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "更新后的记录读取失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data":   record,
			})
		case http.MethodDelete:
			result, err := db.Exec("DELETE FROM souvenirs WHERE id = ?", id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "删除提交记录失败")
				return
			}
			rowsAffected, _ := result.RowsAffected()
			if rowsAffected == 0 {
				writeJSONError(w, http.StatusNotFound, "提交记录不存在")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status":  "success",
				"deleted": id,
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func SubmissionBatchDeleteHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []int `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		ids := uniquePositiveInts(req.IDs)
		if len(ids) == 0 {
			writeJSONError(w, http.StatusBadRequest, "请选择需要删除的记录")
			return
		}

		placeholders := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
		args := make([]interface{}, 0, len(ids))
		for _, id := range ids {
			args = append(args, id)
		}

		result, err := db.Exec("DELETE FROM souvenirs WHERE id IN ("+placeholders+")", args...)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "批量删除失败")
			return
		}
		rowsAffected, _ := result.RowsAffected()

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":  "success",
			"deleted": rowsAffected,
		})
	}
}

func SubmissionBatchUpdateHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs            []int  `json:"ids"`
			WorkflowStatus string `json:"workflow_status"`
			AssigneeName   string `json:"assignee_name"`
			FollowUpAt     string `json:"follow_up_at"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		ids := uniquePositiveInts(req.IDs)
		if len(ids) == 0 {
			writeJSONError(w, http.StatusBadRequest, "请选择需要更新的记录")
			return
		}

		workflowStatus := normalizeSubmissionWorkflowInput(req.WorkflowStatus)
		assigneeName := strings.TrimSpace(req.AssigneeName)
		followUpAt := strings.TrimSpace(req.FollowUpAt)
		if workflowStatus == "" && assigneeName == "" && followUpAt == "" {
			writeJSONError(w, http.StatusBadRequest, "请至少提供一个需要更新的流程字段")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "批量更新初始化失败")
			return
		}
		defer tx.Rollback()

		updated := 0
		for _, id := range ids {
			changed, err := applySubmissionWorkflowUpdate(r.Context(), tx, id, workflowStatus, assigneeName, followUpAt, "管理员", true)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "批量更新失败")
				return
			}
			if changed {
				updated++
			}
		}

		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "批量更新保存失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":  "success",
			"updated": updated,
		})
	}
}

func SubmissionWorkflowHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(mux.Vars(r)["id"])
		if err != nil || id < 1 {
			writeJSONError(w, http.StatusBadRequest, "无效的记录ID")
			return
		}

		var req struct {
			WorkflowStatus string `json:"workflow_status"`
			AssigneeName   string `json:"assignee_name"`
			FollowUpAt     string `json:"follow_up_at"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		workflowStatus := normalizeSubmissionWorkflowInput(req.WorkflowStatus)
		if workflowStatus == "" && strings.TrimSpace(req.AssigneeName) == "" && strings.TrimSpace(req.FollowUpAt) == "" {
			writeJSONError(w, http.StatusBadRequest, "请至少提供一个需要更新的流程字段")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "流程更新初始化失败")
			return
		}
		defer tx.Rollback()

		changed, err := applySubmissionWorkflowUpdate(
			r.Context(),
			tx,
			id,
			workflowStatus,
			strings.TrimSpace(req.AssigneeName),
			strings.TrimSpace(req.FollowUpAt),
			"管理员",
			false,
		)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "流程更新失败")
			return
		}
		if !changed {
			writeJSONError(w, http.StatusNotFound, "提交记录不存在")
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "流程更新保存失败")
			return
		}

		record, found, err := getSubmissionByID(db, id)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "更新后的记录读取失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "提交记录不存在")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   record,
		})
	}
}

func SubmissionNotesHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(mux.Vars(r)["id"])
		if err != nil || id < 1 {
			writeJSONError(w, http.StatusBadRequest, "无效的记录ID")
			return
		}

		var req struct {
			NoteText   string `json:"note_text"`
			AuthorName string `json:"author_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		noteText := strings.TrimSpace(req.NoteText)
		if noteText == "" {
			writeJSONError(w, http.StatusBadRequest, "请填写备注内容")
			return
		}
		authorName := strings.TrimSpace(req.AuthorName)
		if authorName == "" {
			authorName = "管理员"
		}

		if err := addSubmissionNote(r.Context(), db, id, noteText, authorName); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "备注保存失败")
			return
		}

		record, found, err := getSubmissionByID(db, id)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "备注结果读取失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "提交记录不存在")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   record,
		})
	}
}

func SubmissionTagsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(mux.Vars(r)["id"])
		if err != nil || id < 1 {
			writeJSONError(w, http.StatusBadRequest, "无效的记录ID")
			return
		}

		var req struct {
			Tags       []string `json:"tags"`
			AuthorName string   `json:"author_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		authorName := strings.TrimSpace(req.AuthorName)
		if authorName == "" {
			authorName = "管理员"
		}

		if err := replaceSubmissionTags(r.Context(), db, id, req.Tags, authorName); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "标签更新失败")
			return
		}

		record, found, err := getSubmissionByID(db, id)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "标签结果读取失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "提交记录不存在")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   record,
		})
	}
}

func SubmissionExportHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filters, err := parseSubmissionFilters(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		records, err := loadAllSubmissions(db)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "导出数据查询失败")
			return
		}
		filtered := filterSubmissionRecords(records, filters)

		filename := fmt.Sprintf("souvenir-submissions-%s.csv", time.Now().Format("20060102-150405"))
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		_, _ = w.Write([]byte("\xEF\xBB\xBF"))

		writer := csv.NewWriter(w)
		defer writer.Flush()

		_ = writer.Write([]string{
			"ID", "所属活动", "流程状态", "负责人", "标签", "纪念品款式", "姓名", "工号", "电话", "来源模板", "链接用户", "地址", "IP地址", "提交时间", "疑似历史加密数据",
		})

		for _, record := range filtered {
			_ = writer.Write([]string{
				strconv.Itoa(record.ID),
				record.ActivityTitle,
				record.WorkflowStatusLabel,
				record.AssigneeName,
				strings.Join(record.Tags, " / "),
				record.Model,
				record.Name,
				record.EmployeeID,
				record.Phone,
				record.SourcePageTemplateLabel,
				submissionLinkedUserDisplay(record),
				record.Address,
				record.IPAddress,
				record.CreatedAt,
				boolLabel(record.IsLegacyEncrypted),
			})
		}
	}
}

func parseSubmissionFilters(r *http.Request) (submissionFilters, error) {
	query := r.URL.Query()
	page := parsePositiveInt(query.Get("page"), 1)
	pageSize := parsePositiveInt(query.Get("pageSize"), 10)
	if pageSize > 100 {
		pageSize = 100
	}

	filters := submissionFilters{
		Page:           page,
		PageSize:       pageSize,
		Keyword:        strings.TrimSpace(query.Get("keyword")),
		Model:          strings.TrimSpace(query.Get("model")),
		ActivityID:     parsePositiveInt(query.Get("activity_id"), 0),
		WorkflowStatus: normalizeSubmissionWorkflowInput(query.Get("workflow_status")),
		AssigneeName:   strings.TrimSpace(query.Get("assignee_name")),
		Tag:            strings.TrimSpace(query.Get("tag")),
		DateFrom:       strings.TrimSpace(query.Get("dateFrom")),
		DateTo:         strings.TrimSpace(query.Get("dateTo")),
	}

	return filters, nil
}

func buildSubmissionWhere(filters submissionFilters) (string, []interface{}, error) {
	clauses := []string{"1 = 1"}
	args := make([]interface{}, 0, 8)

	if filters.Keyword != "" {
		like := "%" + filters.Keyword + "%"
		clauses = append(clauses, `(CAST(id AS CHAR) LIKE ?
			OR model LIKE ?
			OR name LIKE ?
			OR employee_id LIKE ?
			OR phone LIKE ?
			OR address LIKE ?
			OR COALESCE(ip_address, '') LIKE ?)`)
		args = append(args, like, like, like, like, like, like, like)
	}

	if filters.Model != "" {
		clauses = append(clauses, "model = ?")
		args = append(args, filters.Model)
	}

	if filters.DateFrom != "" {
		parsed, err := time.ParseInLocation("2006-01-02", filters.DateFrom, time.Local)
		if err != nil {
			return "", nil, fmt.Errorf("开始日期格式无效")
		}
		clauses = append(clauses, "created_at >= ?")
		args = append(args, parsed.Format("2006-01-02 15:04:05"))
	}

	if filters.DateTo != "" {
		parsed, err := time.ParseInLocation("2006-01-02", filters.DateTo, time.Local)
		if err != nil {
			return "", nil, fmt.Errorf("结束日期格式无效")
		}
		clauses = append(clauses, "created_at < ?")
		args = append(args, parsed.AddDate(0, 0, 1).Format("2006-01-02 15:04:05"))
	}

	return strings.Join(clauses, " AND "), args, nil
}

func scanSubmission(scan func(dest ...interface{}) error) (submissionRecord, error) {
	var record submissionRecord
	var createdAt time.Time
	if err := scan(
		&record.ID,
		&record.Model,
		&record.Name,
		&record.EmployeeID,
		&record.Phone,
		&record.Address,
		&record.IPAddress,
		&createdAt,
	); err != nil {
		return submissionRecord{}, err
	}

	if err := hydrateSubmissionRecord(&record, createdAt); err != nil {
		return submissionRecord{}, err
	}
	return record, nil
}

func scanSubmissionWithSource(scan func(dest ...interface{}) error) (submissionRecord, error) {
	var record submissionRecord
	var (
		createdAt       time.Time
		pageTemplate    sql.NullString
		activityID      sql.NullInt64
		activityTitle   sql.NullString
		activityStatus  sql.NullString
		linkedUserID    sql.NullInt64
		linkedUsername  sql.NullString
		clientUserAgent sql.NullString
		workflowStatus  sql.NullString
		assigneeAdminID sql.NullInt64
		assigneeName    sql.NullString
		followUpAt      sql.NullTime
		processedAt     sql.NullTime
	)

	if err := scan(
		&record.ID,
		&record.Model,
		&record.Name,
		&record.EmployeeID,
		&record.Phone,
		&record.Address,
		&record.IPAddress,
		&createdAt,
		&pageTemplate,
		&activityID,
		&activityTitle,
		&activityStatus,
		&linkedUserID,
		&linkedUsername,
		&record.ClientDeviceID,
		&record.ClientDeviceType,
		&record.ClientBrowser,
		&record.ClientOS,
		&clientUserAgent,
		&record.SameDeviceSubmissionCount,
		&record.SameIPAccessCount,
		&record.SameDeviceAccessCount,
		&workflowStatus,
		&assigneeAdminID,
		&assigneeName,
		&followUpAt,
		&processedAt,
	); err != nil {
		return submissionRecord{}, err
	}

	record.SourcePageTemplate = normalizeSubmissionSourceTemplate(pageTemplate.String)
	record.SourcePageTemplateLabel = submissionSourceTemplateLabel(record.SourcePageTemplate)
	if activityID.Valid && activityID.Int64 > 0 {
		record.ActivityID = int(activityID.Int64)
	}
	if activityTitle.Valid {
		record.ActivityTitle = strings.TrimSpace(activityTitle.String)
	}
	record.ActivityStatus = normalizeActivityStatus(activityStatus.String)
	record.ActivityStatusLabel = activityStatusLabel(record.ActivityStatus)
	if linkedUserID.Valid && linkedUserID.Int64 > 0 {
		record.LinkedUserID = int(linkedUserID.Int64)
	}
	if linkedUsername.Valid {
		record.LinkedUsername = strings.TrimSpace(linkedUsername.String)
	}
	if clientUserAgent.Valid {
		record.ClientUserAgent = strings.TrimSpace(clientUserAgent.String)
	}
	record.WorkflowStatus = normalizeSubmissionWorkflowStatus(workflowStatus.String)
	record.WorkflowStatusLabel = submissionWorkflowStatusLabel(record.WorkflowStatus)
	if assigneeAdminID.Valid && assigneeAdminID.Int64 > 0 {
		record.AssigneeAdminID = int(assigneeAdminID.Int64)
	}
	if assigneeName.Valid {
		record.AssigneeName = strings.TrimSpace(assigneeName.String)
	}
	if followUpAt.Valid {
		record.FollowUpAt = followUpAt.Time.In(time.Local).Format("2006-01-02 15:04:05")
	}
	if processedAt.Valid {
		record.ProcessedAt = processedAt.Time.In(time.Local).Format("2006-01-02 15:04:05")
	}

	if err := hydrateSubmissionRecord(&record, createdAt); err != nil {
		return submissionRecord{}, err
	}

	return record, nil
}

func submissionSelectWithAnalytics(whereClause string) string {
	query := `
		SELECT
			s.id,
			s.model,
			s.name,
			s.employee_id,
			s.phone,
			s.address,
			COALESCE(s.ip_address, ''),
			s.created_at,
			COALESCE(gl.page_template, ''),
			COALESCE(a.id, 0),
			COALESCE(a.title, ''),
			COALESCE(a.status, ''),
			COALESCE(gl.user_id, 0),
			` + mysqlPreferredTextExpr("adr.name", "u.username") + `,
			COALESCE(s.client_device_id, ''),
			COALESCE(s.client_device_type, ''),
			COALESCE(s.client_browser, ''),
			COALESCE(s.client_os, ''),
			COALESCE(s.client_user_agent, ''),
			COALESCE(sdc.same_device_submission_count, 0),
			COALESCE(aic.same_ip_access_count, 0),
			COALESCE(adc.same_device_access_count, 0),
			COALESCE(s.workflow_status, '` + submissionWorkflowNew + `'),
			COALESCE(s.assignee_admin_id, 0),
			COALESCE(s.assignee_name, ''),
			s.follow_up_at,
			s.processed_at
		FROM souvenirs s
		LEFT JOIN generated_links gl ON gl.id = s.generated_link_id
		LEFT JOIN activities a ON a.id = gl.activity_id
		LEFT JOIN activity_delivery_recipients adr ON adr.generated_link_id = gl.id
		LEFT JOIN imported_users u ON u.id = gl.user_id
		LEFT JOIN (
			SELECT
				generated_link_id,
				client_device_id,
				COUNT(*) AS same_device_submission_count
			FROM souvenirs
			WHERE generated_link_id IS NOT NULL
			  AND COALESCE(client_device_id, '') <> ''
			GROUP BY generated_link_id, client_device_id
		) sdc ON sdc.generated_link_id = s.generated_link_id
		    AND BINARY sdc.client_device_id = BINARY COALESCE(s.client_device_id, '')
		LEFT JOIN (
			SELECT
				generated_link_id,
				client_ip,
				COUNT(*) AS same_ip_access_count
			FROM client_access_events
			WHERE generated_link_id IS NOT NULL
			  AND COALESCE(client_ip, '') <> ''
			GROUP BY generated_link_id, client_ip
		) aic ON aic.generated_link_id = s.generated_link_id
		    AND BINARY aic.client_ip = BINARY COALESCE(s.ip_address, '')
		LEFT JOIN (
			SELECT
				generated_link_id,
				client_device_id,
				COUNT(*) AS same_device_access_count
			FROM client_access_events
			WHERE generated_link_id IS NOT NULL
			  AND COALESCE(client_device_id, '') <> ''
			GROUP BY generated_link_id, client_device_id
		) adc ON adc.generated_link_id = s.generated_link_id
		    AND BINARY adc.client_device_id = BINARY COALESCE(s.client_device_id, '')
	`
	if strings.TrimSpace(whereClause) != "" {
		query += " WHERE " + whereClause
	}
	return query
}

func getSubmissionByID(db *sql.DB, id int) (submissionRecord, bool, error) {
	row := db.QueryRow(
		submissionSelectWithAnalytics("s.id = ?")+" LIMIT 1",
		id,
	)
	record, err := scanSubmissionWithSource(row.Scan)
	if err == sql.ErrNoRows {
		return submissionRecord{}, false, nil
	}
	if err != nil {
		return submissionRecord{}, false, err
	}
	record.Tags, err = loadSubmissionTagNames(context.Background(), db, id)
	if err != nil {
		return submissionRecord{}, false, err
	}
	record.Notes, err = loadSubmissionNotes(context.Background(), db, id)
	if err != nil {
		return submissionRecord{}, false, err
	}
	record.Timeline, err = loadSubmissionTimeline(context.Background(), db, id)
	if err != nil {
		return submissionRecord{}, false, err
	}
	return record, true, nil
}

func loadSubmissionModels(db *sql.DB) ([]string, error) {
	records, err := loadAllSubmissions(db)
	if err != nil {
		return nil, err
	}

	modelSet := make(map[string]struct{})
	models := make([]string, 0, len(records))
	for _, record := range records {
		model := strings.TrimSpace(record.Model)
		if model == "" {
			continue
		}
		if _, exists := modelSet[model]; exists {
			continue
		}
		modelSet[model] = struct{}{}
		models = append(models, model)
	}
	sort.Strings(models)

	return models, nil
}

func normalizeSubmissionPayload(payload submissionPayload) submissionPayload {
	payload.Model = strings.TrimSpace(payload.Model)
	payload.Name = strings.TrimSpace(payload.Name)
	payload.EmployeeID = strings.TrimSpace(payload.EmployeeID)
	payload.Phone = strings.TrimSpace(payload.Phone)
	payload.Address = strings.TrimSpace(payload.Address)
	payload.WorkflowStatus = normalizeSubmissionWorkflowInput(payload.WorkflowStatus)
	payload.AssigneeName = strings.TrimSpace(payload.AssigneeName)
	payload.FollowUpAt = strings.TrimSpace(payload.FollowUpAt)
	return payload
}

func validateSubmissionPayload(payload submissionPayload) error {
	switch {
	case payload.Model == "":
		return fmt.Errorf("纪念品款式不能为空")
	case payload.Name == "":
		return fmt.Errorf("姓名不能为空")
	case payload.EmployeeID == "":
		return fmt.Errorf("工号不能为空")
	case payload.Phone == "":
		return fmt.Errorf("手机号不能为空")
	case payload.Address == "":
		return fmt.Errorf("地址不能为空")
	default:
		return nil
	}
}

func loadAllSubmissions(db *sql.DB) ([]submissionRecord, error) {
	rows, err := db.Query(
		submissionSelectWithAnalytics("") + ` ORDER BY s.created_at DESC, s.id DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]submissionRecord, 0)
	for rows.Next() {
		record, scanErr := scanSubmissionWithSource(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		records = append(records, record)
	}
	if err := enrichSubmissionTags(context.Background(), db, records); err != nil {
		return nil, err
	}
	return records, nil
}

func filterSubmissionRecords(records []submissionRecord, filters submissionFilters) []submissionRecord {
	filtered := make([]submissionRecord, 0, len(records))
	for _, record := range records {
		if matchesSubmissionFilters(record, filters) {
			filtered = append(filtered, record)
		}
	}
	return filtered
}

func matchesSubmissionFilters(record submissionRecord, filters submissionFilters) bool {
	if filters.Model != "" && record.Model != filters.Model {
		return false
	}
	if filters.ActivityID > 0 && record.ActivityID != filters.ActivityID {
		return false
	}
	if filters.WorkflowStatus != "" && normalizeSubmissionWorkflowStatus(record.WorkflowStatus) != filters.WorkflowStatus {
		return false
	}
	if filters.AssigneeName != "" && !strings.Contains(strings.ToLower(record.AssigneeName), strings.ToLower(filters.AssigneeName)) {
		return false
	}
	if filters.Tag != "" {
		tagMatched := false
		needle := strings.ToLower(filters.Tag)
		for _, tag := range record.Tags {
			if strings.Contains(strings.ToLower(tag), needle) {
				tagMatched = true
				break
			}
		}
		if !tagMatched {
			return false
		}
	}

	if filters.Keyword != "" {
		keyword := strings.ToLower(filters.Keyword)
		searchText := strings.ToLower(strings.Join([]string{
			strconv.Itoa(record.ID),
			record.Model,
			record.Name,
			record.EmployeeID,
			record.Phone,
			record.Address,
			record.IPAddress,
			record.SourcePageTemplate,
			record.SourcePageTemplateLabel,
			record.ActivityTitle,
			record.ActivityStatusLabel,
			record.LinkedUsername,
			record.ClientDeviceType,
			record.ClientBrowser,
			record.ClientOS,
			strconv.Itoa(record.LinkedUserID),
			record.WorkflowStatusLabel,
			record.AssigneeName,
			strings.Join(record.Tags, " "),
		}, " "))
		if !strings.Contains(searchText, keyword) {
			return false
		}
	}

	if filters.DateFrom != "" || filters.DateTo != "" {
		createdAt, err := time.ParseInLocation("2006-01-02 15:04:05", record.CreatedAt, time.Local)
		if err != nil {
			return false
		}
		if filters.DateFrom != "" {
			start, err := time.ParseInLocation("2006-01-02", filters.DateFrom, time.Local)
			if err != nil || createdAt.Before(start) {
				return false
			}
		}
		if filters.DateTo != "" {
			end, err := time.ParseInLocation("2006-01-02", filters.DateTo, time.Local)
			if err != nil || !createdAt.Before(end.AddDate(0, 0, 1)) {
				return false
			}
		}
	}

	return true
}

func paginateSubmissionRecords(records []submissionRecord, page, pageSize int) []submissionRecord {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	start := (page - 1) * pageSize
	if start >= len(records) {
		return []submissionRecord{}
	}
	end := start + pageSize
	if end > len(records) {
		end = len(records)
	}
	return records[start:end]
}

func uniquePositiveInts(values []int) []int {
	seen := make(map[int]struct{}, len(values))
	result := make([]int, 0, len(values))
	for _, value := range values {
		if value < 1 {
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

func parsePositiveInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

func boolLabel(value bool) string {
	if value {
		return "是"
	}
	return "否"
}

func hydrateSubmissionRecord(record *submissionRecord, createdAt time.Time) error {
	var err error
	record.Model, err = securedata.DecryptString(record.Model)
	if err != nil {
		return err
	}
	record.Name, err = securedata.DecryptString(record.Name)
	if err != nil {
		return err
	}
	record.EmployeeID, err = securedata.DecryptString(record.EmployeeID)
	if err != nil {
		return err
	}
	record.Phone, err = securedata.DecryptString(record.Phone)
	if err != nil {
		return err
	}
	record.Address, err = securedata.DecryptString(record.Address)
	if err != nil {
		return err
	}

	record.CreatedAt = createdAt.Format("2006-01-02 15:04:05")
	record.IsLegacyEncrypted = false
	record.SourcePageTemplate = normalizeSubmissionSourceTemplate(record.SourcePageTemplate)
	if record.SourcePageTemplateLabel == "" {
		record.SourcePageTemplateLabel = submissionSourceTemplateLabel(record.SourcePageTemplate)
	}
	record.ClientDeviceID = strings.TrimSpace(record.ClientDeviceID)
	record.ClientDeviceType = strings.TrimSpace(record.ClientDeviceType)
	record.ClientBrowser = strings.TrimSpace(record.ClientBrowser)
	record.ClientOS = strings.TrimSpace(record.ClientOS)
	record.ClientUserAgent = strings.TrimSpace(record.ClientUserAgent)
	record.LinkedUsername = strings.TrimSpace(record.LinkedUsername)
	record.ActivityTitle = strings.TrimSpace(record.ActivityTitle)
	record.ActivityStatus = normalizeActivityStatus(record.ActivityStatus)
	if record.ActivityStatusLabel == "" {
		record.ActivityStatusLabel = activityStatusLabel(record.ActivityStatus)
	}
	return nil
}

func normalizeSubmissionSourceTemplate(value string) string {
	return strings.TrimSpace(strings.ToLower(value))
}

func submissionSourceTemplateLabel(template string) string {
	switch normalizeSubmissionSourceTemplate(template) {
	case "manual":
		return "手动选择页"
	case "lottery":
		return "抽奖页"
	case "benefits":
		return "福利选择页"
	case "weak-password-check":
		return "弱口令自查页"
	case "":
		return "未关联链接"
	default:
		return template
	}
}

func submissionLinkedUserDisplay(record submissionRecord) string {
	username := strings.TrimSpace(record.LinkedUsername)
	if record.LinkedUserID > 0 && username != "" {
		return fmt.Sprintf("#%d %s", record.LinkedUserID, username)
	}
	if username != "" {
		return username
	}
	if record.LinkedUserID > 0 {
		return fmt.Sprintf("#%d", record.LinkedUserID)
	}
	return "-"
}

func normalizeSubmissionWorkflowStatus(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case submissionWorkflowProcessing:
		return submissionWorkflowProcessing
	case submissionWorkflowCompleted:
		return submissionWorkflowCompleted
	case submissionWorkflowRejected:
		return submissionWorkflowRejected
	case submissionWorkflowArchived:
		return submissionWorkflowArchived
	default:
		return submissionWorkflowNew
	}
}

func normalizeSubmissionWorkflowInput(value string) string {
	trimmed := strings.TrimSpace(strings.ToLower(value))
	if trimmed == "" {
		return ""
	}
	return normalizeSubmissionWorkflowStatus(trimmed)
}

func submissionWorkflowStatusLabel(status string) string {
	switch normalizeSubmissionWorkflowStatus(status) {
	case submissionWorkflowProcessing:
		return "处理中"
	case submissionWorkflowCompleted:
		return "已完成"
	case submissionWorkflowRejected:
		return "已驳回"
	case submissionWorkflowArchived:
		return "已归档"
	default:
		return "待处理"
	}
}

func isTerminalSubmissionWorkflow(status string) bool {
	switch normalizeSubmissionWorkflowStatus(status) {
	case submissionWorkflowCompleted, submissionWorkflowRejected, submissionWorkflowArchived:
		return true
	default:
		return false
	}
}

func parseOptionalSubmissionTime(value string) (interface{}, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := parseLinkExpirationInput(trimmed)
	if err != nil {
		return nil, fmt.Errorf("跟进时间格式无效")
	}
	return parsed, nil
}

func normalizeSubmissionTimeString(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	parsed, err := parseLinkExpirationInput(trimmed)
	if err != nil {
		return ""
	}
	return parsed.In(time.Local).Format("2006-01-02 15:04:05")
}

func resolveSubmissionProcessedAtValue(existingProcessedAt string, workflowStatus string) interface{} {
	if !isTerminalSubmissionWorkflow(workflowStatus) {
		return nil
	}
	if normalized := normalizeSubmissionTimeString(existingProcessedAt); normalized != "" {
		if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", normalized, time.Local); err == nil {
			return parsed
		}
	}
	return time.Now()
}

func buildSubmissionWorkflowSummary(workflowStatus, assigneeName, followUpAt string) string {
	parts := []string{fmt.Sprintf("状态：%s", submissionWorkflowStatusLabel(workflowStatus))}
	if assigneeName = strings.TrimSpace(assigneeName); assigneeName != "" {
		parts = append(parts, fmt.Sprintf("负责人：%s", assigneeName))
	}
	if followUpAt = normalizeSubmissionTimeString(followUpAt); followUpAt != "" {
		parts = append(parts, fmt.Sprintf("跟进时间：%s", followUpAt))
	}
	return strings.Join(parts, "，")
}

func loadSubmissionTagNames(ctx context.Context, queryer formQueryer, submissionID int) ([]string, error) {
	rows, err := queryer.QueryContext(
		ctx,
		`SELECT st.tag_name
		 FROM submission_tag_relations str
		 INNER JOIN submission_tags st ON st.id = str.tag_id
		 WHERE str.submission_id = ?
		 ORDER BY st.tag_name ASC`,
		submissionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tags := make([]string, 0)
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tag = strings.TrimSpace(tag)
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags, rows.Err()
}

func enrichSubmissionTags(ctx context.Context, queryer formQueryer, records []submissionRecord) error {
	if len(records) == 0 {
		return nil
	}

	ids := make([]int, 0, len(records))
	for _, record := range records {
		if record.ID > 0 {
			ids = append(ids, record.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	args := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}

	rows, err := queryer.QueryContext(
		ctx,
		`SELECT str.submission_id, st.tag_name
		 FROM submission_tag_relations str
		 INNER JOIN submission_tags st ON st.id = str.tag_id
		 WHERE str.submission_id IN (`+placeholders(len(ids))+`)
		 ORDER BY st.tag_name ASC`,
		args...,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	tagMap := make(map[int][]string, len(ids))
	for rows.Next() {
		var (
			submissionID int
			tagName      string
		)
		if err := rows.Scan(&submissionID, &tagName); err != nil {
			return err
		}
		tagName = strings.TrimSpace(tagName)
		if tagName != "" {
			tagMap[submissionID] = append(tagMap[submissionID], tagName)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for i := range records {
		records[i].Tags = tagMap[records[i].ID]
	}
	return nil
}

func loadSubmissionNotes(ctx context.Context, queryer formQueryer, submissionID int) ([]submissionNoteRecord, error) {
	rows, err := queryer.QueryContext(
		ctx,
		`SELECT id, note_text, author_name, created_at
		 FROM submission_notes
		 WHERE submission_id = ?
		 ORDER BY created_at DESC, id DESC`,
		submissionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := make([]submissionNoteRecord, 0)
	for rows.Next() {
		var (
			item      submissionNoteRecord
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.NoteText, &item.AuthorName, &createdAt); err != nil {
			return nil, err
		}
		item.AuthorName = strings.TrimSpace(item.AuthorName)
		item.CreatedAt = createdAt.In(time.Local).Format("2006-01-02 15:04:05")
		notes = append(notes, item)
	}
	return notes, rows.Err()
}

func loadSubmissionTimeline(ctx context.Context, queryer formQueryer, submissionID int) ([]submissionTimelineRecord, error) {
	rows, err := queryer.QueryContext(
		ctx,
		`SELECT id, event_type, event_summary, COALESCE(payload_json, ''), actor_name, created_at
		 FROM submission_timeline
		 WHERE submission_id = ?
		 ORDER BY created_at DESC, id DESC`,
		submissionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]submissionTimelineRecord, 0)
	for rows.Next() {
		var (
			item      submissionTimelineRecord
			payload   string
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.EventType, &item.EventSummary, &payload, &item.ActorName, &createdAt); err != nil {
			return nil, err
		}
		item.ActorName = strings.TrimSpace(item.ActorName)
		item.Payload = json.RawMessage(payload)
		item.CreatedAt = createdAt.In(time.Local).Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func addSubmissionNote(ctx context.Context, db *sql.DB, submissionID int, noteText string, authorName string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO submission_notes (submission_id, note_text, author_name) VALUES (?, ?, ?)`,
		submissionID,
		noteText,
		authorName,
	); err != nil {
		return err
	}

	if err := recordSubmissionTimeline(ctx, tx, submissionID, "note_added", "新增备注", map[string]interface{}{
		"note_text": noteText,
	}, authorName); err != nil {
		return err
	}

	return tx.Commit()
}

func replaceSubmissionTags(ctx context.Context, db *sql.DB, submissionID int, tags []string, authorName string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	normalized := normalizeSubmissionTags(tags)
	if _, err := tx.ExecContext(ctx, `DELETE FROM submission_tag_relations WHERE submission_id = ?`, submissionID); err != nil {
		return err
	}

	for _, tagName := range normalized {
		tagID, err := ensureSubmissionTag(ctx, tx, tagName)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO submission_tag_relations (submission_id, tag_id) VALUES (?, ?)`,
			submissionID,
			tagID,
		); err != nil {
			return err
		}
	}

	if err := recordSubmissionTimeline(ctx, tx, submissionID, "tags_updated", "更新标签", map[string]interface{}{
		"tags": normalized,
	}, authorName); err != nil {
		return err
	}

	return tx.Commit()
}

func normalizeSubmissionTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		result = append(result, tag)
	}
	sort.Strings(result)
	return result
}

func ensureSubmissionTag(ctx context.Context, executor formQueryExecutor, tagName string) (int, error) {
	result, err := executor.ExecContext(
		ctx,
		`INSERT INTO submission_tags (tag_name) VALUES (?)
		 ON DUPLICATE KEY UPDATE tag_name = VALUES(tag_name)`,
		tagName,
	)
	if err != nil {
		return 0, err
	}

	insertID, _ := result.LastInsertId()
	if insertID > 0 {
		return int(insertID), nil
	}

	var tagID int
	if err := executor.QueryRowContext(ctx, `SELECT id FROM submission_tags WHERE tag_name = ? LIMIT 1`, tagName).Scan(&tagID); err != nil {
		return 0, err
	}
	return tagID, nil
}

func recordSubmissionTimeline(
	ctx context.Context,
	executor formExecutor,
	submissionID int,
	eventType string,
	eventSummary string,
	payload interface{},
	authorName string,
) error {
	payloadJSON := ""
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		payloadJSON = string(raw)
	}
	if strings.TrimSpace(authorName) == "" {
		authorName = "管理员"
	}
	_, err := executor.ExecContext(
		ctx,
		`INSERT INTO submission_timeline (submission_id, event_type, event_summary, payload_json, actor_name)
		 VALUES (?, ?, ?, ?, ?)`,
		submissionID,
		strings.TrimSpace(eventType),
		strings.TrimSpace(eventSummary),
		nullIfEmpty(payloadJSON),
		authorName,
	)
	return err
}

func applySubmissionWorkflowUpdate(
	ctx context.Context,
	executor formQueryExecutor,
	submissionID int,
	workflowStatus string,
	assigneeName string,
	followUpAt string,
	authorName string,
	preserveEmptyFields bool,
) (bool, error) {
	var (
		existingWorkflow  string
		existingAssignee  sql.NullString
		existingFollowUp  sql.NullTime
		existingProcessed sql.NullTime
	)
	err := executor.QueryRowContext(
		ctx,
		`SELECT COALESCE(workflow_status, ?), COALESCE(assignee_name, ''), follow_up_at, processed_at
		 FROM souvenirs
		 WHERE id = ?
		 LIMIT 1`,
		submissionWorkflowNew,
		submissionID,
	).Scan(&existingWorkflow, &existingAssignee, &existingFollowUp, &existingProcessed)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if strings.TrimSpace(workflowStatus) == "" {
		workflowStatus = normalizeSubmissionWorkflowStatus(existingWorkflow)
	} else {
		workflowStatus = normalizeSubmissionWorkflowStatus(workflowStatus)
	}

	existingAssigneeName := strings.TrimSpace(existingAssignee.String)
	existingFollowUpText := ""
	if existingFollowUp.Valid {
		existingFollowUpText = existingFollowUp.Time.In(time.Local).Format("2006-01-02 15:04:05")
	}

	assigneeName = strings.TrimSpace(assigneeName)
	if preserveEmptyFields && assigneeName == "" {
		assigneeName = existingAssigneeName
	}
	if preserveEmptyFields && strings.TrimSpace(followUpAt) == "" {
		followUpAt = existingFollowUpText
	}
	followUpValue, err := parseOptionalSubmissionTime(followUpAt)
	if err != nil {
		return false, err
	}

	existingProcessedText := ""
	if existingProcessed.Valid {
		existingProcessedText = existingProcessed.Time.In(time.Local).Format("2006-01-02 15:04:05")
	}
	processedValue := resolveSubmissionProcessedAtValue(existingProcessedText, workflowStatus)

	if _, err := executor.ExecContext(
		ctx,
		`UPDATE souvenirs
		 SET workflow_status = ?, assignee_name = ?, follow_up_at = ?, processed_at = ?
		 WHERE id = ?`,
		workflowStatus,
		nullIfEmpty(assigneeName),
		followUpValue,
		processedValue,
		submissionID,
	); err != nil {
		return false, err
	}

	if err := recordSubmissionTimeline(ctx, executor, submissionID, "workflow_updated", buildSubmissionWorkflowSummary(workflowStatus, assigneeName, followUpAt), map[string]interface{}{
		"workflow_status": workflowStatus,
		"assignee_name":   assigneeName,
		"follow_up_at":    normalizeSubmissionTimeString(followUpAt),
	}, authorName); err != nil {
		return false, err
	}

	return true, nil
}
