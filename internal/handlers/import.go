package handlers

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	"github.com/gorilla/sessions"
	"github.com/xuri/excelize/v2"
	appsession "souvenir-claim-app/internal/session"
)

type ImportRequest struct {
	ImportType string `json:"import_type"`
	Data       string `json:"data"` // Base64编码的Excel/CSV数据
	FileName   string `json:"file_name"`
}

func ImportHandler(db *sql.DB, store sessions.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := appsession.Get(store, r)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "获取会话失败")
			return
		}

		userID, ok := session.Values["userID"].(int)
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "请先登录")
			return
		}

		req, err := parseImportRequest(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		result, err := db.Exec(`INSERT INTO import_records (admin_id, file_name, import_type) VALUES (?, ?, ?)`,
			userID, req.FileName, req.ImportType)
		if err != nil {
			log.Printf("导入记录创建失败: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "导入失败")
			return
		}

		importID, _ := result.LastInsertId()
		importedCount := 0

		switch req.ImportType {
		case "excel":
			importedCount, err = processExcelData(db, req.Data, importID)
		case "csv":
			importedCount, err = processCSVData(db, req.Data, importID)
		case "manual":
			importedCount, err = processManualData(db, req.Data, importID)
		default:
			err = fmt.Errorf("不支持的导入类型")
		}
		if err != nil {
			log.Printf("导入处理失败: %v", err)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":      "success",
			"imported_id": importID,
			"count":       importedCount,
		})
	}
}

func parseImportRequest(r *http.Request) (ImportRequest, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			return ImportRequest{}, fmt.Errorf("文件解析失败")
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			return ImportRequest{}, fmt.Errorf("请选择导入文件")
		}
		defer file.Close()

		content, err := io.ReadAll(file)
		if err != nil {
			return ImportRequest{}, fmt.Errorf("文件读取失败")
		}

		importType := detectImportType(header.Filename)
		if importType == "" {
			return ImportRequest{}, fmt.Errorf("仅支持 .xlsx 和 .csv 文件")
		}

		return ImportRequest{
			ImportType: importType,
			Data:       base64.StdEncoding.EncodeToString(content),
			FileName:   header.Filename,
		}, nil
	}

	var req ImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return ImportRequest{}, fmt.Errorf("无效请求格式")
	}

	if req.ImportType == "" {
		req.ImportType = "manual"
	}
	if req.FileName == "" {
		req.FileName = "manual_upload"
	}

	return req, nil
}

func detectImportType(fileName string) string {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".xlsx", ".xls":
		return "excel"
	case ".csv":
		return "csv"
	default:
		return ""
	}
}

func processExcelData(db *sql.DB, data string, importID int64) (int, error) {
	dec, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return 0, fmt.Errorf("Excel 数据解码失败")
	}

	f, err := excelize.OpenReader(bytes.NewReader(dec))
	if err != nil {
		return 0, fmt.Errorf("Excel 文件打开失败")
	}
	defer f.Close()

	sheetName := f.GetSheetName(0)
	if sheetName == "" {
		return 0, fmt.Errorf("Excel 文件为空")
	}

	rows, err := f.GetRows(sheetName)
	if err != nil {
		return 0, fmt.Errorf("Excel 读取失败")
	}

	inserted := 0
	for _, row := range rows[1:] { // 跳过标题行
		if len(row) < 2 {
			continue
		}

		username := strings.TrimSpace(row[0])
		email := strings.TrimSpace(row[1])
		department := ""
		if len(row) >= 3 {
			department = strings.TrimSpace(row[2])
		}
		if username == "" || email == "" {
			continue
		}

		if _, err := db.Exec(
			`INSERT INTO imported_users (import_id, username, email, department) VALUES (?, ?, ?, ?)`,
			importID,
			username,
			email,
			department,
		); err != nil {
			log.Printf("Excel 导入用户失败: %v", err)
			continue
		}
		inserted++
	}

	return inserted, nil
}

func processCSVData(db *sql.DB, data string, importID int64) (int, error) {
	dec, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return 0, fmt.Errorf("CSV 数据解码失败")
	}
	r := csv.NewReader(bytes.NewReader(dec))
	records, err := r.ReadAll()
	if err != nil {
		return 0, fmt.Errorf("CSV 读取失败")
	}

	inserted := 0
	for _, row := range records[1:] { // 跳过标题行
		if len(row) >= 2 {
			username := strings.TrimSpace(row[0])
			email := strings.TrimSpace(row[1])
			department := ""
			if len(row) >= 3 {
				department = strings.TrimSpace(row[2])
			}
			if username == "" || email == "" {
				continue
			}

			if _, err := db.Exec(
				`INSERT INTO imported_users (import_id, username, email, department) VALUES (?, ?, ?, ?)`,
				importID,
				username,
				email,
				department,
			); err != nil {
				log.Printf("CSV 导入用户失败: %v", err)
				continue
			}
			inserted++
		}
	}

	return inserted, nil
}

func processManualData(db *sql.DB, data string, importID int64) (int, error) {
	var manualUsers []struct {
		Username   string                 `json:"username"`
		Email      string                 `json:"email"`
		Department string                 `json:"department"`
		Extra      map[string]interface{} `json:"extra"`
	}

	if err := json.Unmarshal([]byte(data), &manualUsers); err != nil {
		return 0, fmt.Errorf("手动数据解析失败")
	}

	inserted := 0
	for _, user := range manualUsers {
		username := strings.TrimSpace(user.Username)
		email := strings.TrimSpace(user.Email)
		if username == "" || email == "" {
			continue
		}

		extraData, _ := json.Marshal(user.Extra)
		if _, err := db.Exec(`INSERT INTO imported_users 
            (import_id, username, email, department, extra_data) 
            VALUES (?, ?, ?, ?, ?)`,
			importID, username, email, strings.TrimSpace(user.Department), extraData); err != nil {

			log.Printf("用户插入失败: %s, 错误详情: %v", user.Username, err)
			continue
		}
		inserted++
	}
	return inserted, nil
}
func UserManagementHandler(db *sql.DB, store sessions.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			query := r.URL.Query()
			page, _ := strconv.Atoi(query.Get("page"))
			pageSize, _ := strconv.Atoi(query.Get("pageSize"))
			keyword := strings.TrimSpace(query.Get("keyword"))
			if page < 1 {
				page = 1
			}
			if pageSize < 1 {
				pageSize = 10
			}

			var users []struct {
				ID         int    `json:"id"`
				Username   string `json:"username"`
				Email      string `json:"email"`
				Department string `json:"department"`
			}

			whereClause := "1 = 1"
			args := make([]interface{}, 0, 6)
			if keyword != "" {
				like := "%" + keyword + "%"
				whereClause += ` AND (CAST(id AS CHAR) LIKE ? OR username LIKE ? OR email LIKE ? OR COALESCE(department, '') LIKE ?)`
				args = append(args, like, like, like, like)
			}

			rowsQuery := `SELECT id, username, email, department FROM imported_users
                WHERE ` + whereClause + `
                ORDER BY id DESC LIMIT ? OFFSET ?`
			args = append(args, pageSize, (page-1)*pageSize)
			rows, err := db.Query(rowsQuery, args...)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "用户查询失败")
				return
			}
			defer rows.Close()

			for rows.Next() {
				var (
					id         int
					username   string
					email      string
					department sql.NullString
				)
				if err := rows.Scan(&id, &username, &email, &department); err != nil {
					continue
				}
				u := struct {
					ID         int    `json:"id"`
					Username   string `json:"username"`
					Email      string `json:"email"`
					Department string `json:"department"`
				}{
					ID:       id,
					Username: username,
					Email:    email,
				}
				if department.Valid {
					u.Department = department.String
				}
				users = append(users, u)
			}

			var total int
			countArgs := args[:len(args)-2]
			_ = db.QueryRow("SELECT COUNT(*) FROM imported_users WHERE "+whereClause, countArgs...).Scan(&total)

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"list":  users,
				"total": total,
			})

		case "DELETE":
			id := mux.Vars(r)["id"]
			_, err := db.Exec("DELETE FROM imported_users WHERE id = ?", id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "删除失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "success"})

		case "POST", "PUT":
			var user struct {
				ID         json.RawMessage `json:"id"`
				Username   string          `json:"username"`
				Email      string          `json:"email"`
				Department string          `json:"department"`
			}
			if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效请求格式")
				return
			}

			userID, err := parseOptionalJSONInt(user.ID)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效请求格式")
				return
			}

			if r.Method == "POST" {
				session, err := appsession.Get(store, r)
				if err != nil {
					writeJSONError(w, http.StatusInternalServerError, "会话读取失败")
					return
				}
				adminID, ok := session.Values["userID"].(int)
				if !ok {
					writeJSONError(w, http.StatusUnauthorized, "请先登录")
					return
				}

				result, err := db.Exec(
					`INSERT INTO import_records (admin_id, file_name, import_type) VALUES (?, ?, ?)`,
					adminID,
					"manual_entry",
					"manual",
				)
				if err != nil {
					writeJSONError(w, http.StatusInternalServerError, "创建导入记录失败")
					return
				}
				importID, _ := result.LastInsertId()

				_, err = db.Exec(`INSERT INTO imported_users (import_id, username, email, department) 
                    VALUES (?, ?, ?, ?)`, importID, user.Username, user.Email, user.Department)
				if err != nil {
					writeJSONError(w, http.StatusBadRequest, "创建用户失败")
					return
				}
			} else {
				if userID < 1 {
					writeJSONError(w, http.StatusBadRequest, "用户ID无效")
					return
				}
				_, err := db.Exec(`UPDATE imported_users SET 
                    username = ?, email = ?, department = ? 
                    WHERE id = ?`,
					user.Username, user.Email, user.Department, userID)
				if err != nil {
					writeJSONError(w, http.StatusBadRequest, "更新用户失败")
					return
				}
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "success"})

		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func parseOptionalJSONInt(raw json.RawMessage) (int, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, nil
	}

	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		return number, nil
	}

	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return 0, nil
		}
		value, err := strconv.Atoi(text)
		if err != nil {
			return 0, err
		}
		return value, nil
	}

	return 0, fmt.Errorf("invalid integer payload")
}
