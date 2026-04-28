package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"souvenir-claim-app/internal/securedata"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

var lotteryPrizeKeyPattern = regexp.MustCompile(`[^a-z0-9-]+`)

type lotteryPrizeAdminRecord struct {
	lotteryPrizeRecord
	PendingDraws   int
	SubmittedDraws int
}

type lotteryPrizeDetailRecord struct {
	ID          int                    `json:"id"`
	DrawToken   string                 `json:"draw_token"`
	Status      string                 `json:"status"`
	CreatedAt   string                 `json:"created_at"`
	SubmittedAt string                 `json:"submitted_at"`
	LinkHash    string                 `json:"link_hash"`
	User        map[string]interface{} `json:"user"`
	Submission  map[string]interface{} `json:"submission"`
}

func LotteryPrizeListHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		prizes, err := loadLotteryAdminPrizes(db)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "奖项列表加载失败")
			return
		}

		stats := map[string]int{
			"total_prizes":     len(prizes),
			"active_prizes":    0,
			"total_stock":      0,
			"remaining_stock":  0,
			"pending_draws":    0,
			"submitted_draws":  0,
			"consumed_stock":   0,
			"available_prizes": 0,
		}

		items := make([]map[string]interface{}, 0, len(prizes))
		for _, prize := range prizes {
			consumed := prize.TotalStock - prize.RemainingStock
			if prize.IsActive {
				stats["active_prizes"]++
			}
			if prize.RemainingStock > 0 {
				stats["available_prizes"]++
			}
			stats["total_stock"] += prize.TotalStock
			stats["remaining_stock"] += prize.RemainingStock
			stats["pending_draws"] += prize.PendingDraws
			stats["submitted_draws"] += prize.SubmittedDraws
			stats["consumed_stock"] += consumed

			items = append(items, serializeLotteryPrizeAdmin(prize))
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"stats":  stats,
				"prizes": items,
			},
		})
	}
}

func LotteryPrizeDetailHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(mux.Vars(r)["id"])
		if err != nil || id < 1 {
			writeJSONError(w, http.StatusBadRequest, "无效的奖项ID")
			return
		}

		switch r.Method {
		case http.MethodGet:
			prize, found, err := getLotteryPrizeByID(r.Context(), db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "奖项详情加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "奖项不存在")
				return
			}

			pending, submitted, err := loadLotteryPrizeDrawCounters(db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "奖项统计加载失败")
				return
			}

			records, err := loadLotteryPrizeDetailRecords(db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "奖项开奖记录加载失败")
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"prize": serializeLotteryPrizeAdmin(lotteryPrizeAdminRecord{
						lotteryPrizeRecord: prize,
						PendingDraws:       pending,
						SubmittedDraws:     submitted,
					}),
					"records": records,
				},
			})
		case http.MethodPut:
			var payload struct {
				Title        string `json:"title"`
				Category     string `json:"category"`
				ValueLabel   string `json:"value_label"`
				TotalStock   int    `json:"total_stock"`
				DisplayOrder int    `json:"display_order"`
				IsActive     bool   `json:"is_active"`
			}

			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}

			existing, found, err := getLotteryPrizeByID(r.Context(), db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "奖项详情加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "奖项不存在")
				return
			}

			title := strings.TrimSpace(payload.Title)
			category := strings.TrimSpace(payload.Category)
			valueLabel := strings.TrimSpace(payload.ValueLabel)
			if title == "" || category == "" || valueLabel == "" {
				writeJSONError(w, http.StatusBadRequest, "标题、分类和值不能为空")
				return
			}
			if payload.TotalStock < 0 {
				writeJSONError(w, http.StatusBadRequest, "库存总量不能小于 0")
				return
			}
			if payload.DisplayOrder < 1 {
				writeJSONError(w, http.StatusBadRequest, "排序值必须大于 0")
				return
			}

			consumed := existing.TotalStock - existing.RemainingStock
			if payload.TotalStock < consumed {
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("当前奖项已有 %d 份已被占用，库存总量不能小于这个值", consumed))
				return
			}
			newRemaining := payload.TotalStock - consumed

			if _, err := db.Exec(
				`UPDATE lottery_prizes
				 SET title = ?, category = ?, value_label = ?, total_stock = ?, remaining_stock = ?, display_order = ?, is_active = ?
				 WHERE id = ?`,
				title,
				category,
				valueLabel,
				payload.TotalStock,
				newRemaining,
				payload.DisplayOrder,
				payload.IsActive,
				id,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "奖项更新失败")
				return
			}

			updated, _, err := getLotteryPrizeByID(r.Context(), db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "奖项更新结果读取失败")
				return
			}
			pending, submitted, err := loadLotteryPrizeDrawCounters(db, id)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "奖项统计加载失败")
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": serializeLotteryPrizeAdmin(lotteryPrizeAdminRecord{
					lotteryPrizeRecord: updated,
					PendingDraws:       pending,
					SubmittedDraws:     submitted,
				}),
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func LotteryPrizeCreateHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			PrizeKey     string `json:"prize_key"`
			Title        string `json:"title"`
			Category     string `json:"category"`
			ValueLabel   string `json:"value_label"`
			TotalStock   int    `json:"total_stock"`
			DisplayOrder int    `json:"display_order"`
			IsActive     bool   `json:"is_active"`
		}

		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		title := strings.TrimSpace(payload.Title)
		category := strings.TrimSpace(payload.Category)
		valueLabel := strings.TrimSpace(payload.ValueLabel)
		if title == "" || category == "" || valueLabel == "" {
			writeJSONError(w, http.StatusBadRequest, "标题、分类和值不能为空")
			return
		}
		if payload.TotalStock < 0 {
			writeJSONError(w, http.StatusBadRequest, "库存总量不能小于 0")
			return
		}
		if payload.DisplayOrder < 1 {
			writeJSONError(w, http.StatusBadRequest, "排序值必须大于 0")
			return
		}

		prizeKey := normalizeLotteryPrizeKey(payload.PrizeKey)
		if prizeKey == "" {
			prizeKey = fmt.Sprintf("lottery-prize-%d", time.Now().Unix())
		}

		result, err := db.Exec(
			`INSERT INTO lottery_prizes
				(prize_key, title, category, value_label, total_stock, remaining_stock, display_order, is_active)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			prizeKey,
			title,
			category,
			valueLabel,
			payload.TotalStock,
			payload.TotalStock,
			payload.DisplayOrder,
			payload.IsActive,
		)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
				writeJSONError(w, http.StatusBadRequest, "奖项标识重复，请更换后重试")
				return
			}
			writeJSONError(w, http.StatusInternalServerError, "奖项创建失败")
			return
		}

		insertID, _ := result.LastInsertId()
		created, found, err := getLotteryPrizeByID(r.Context(), db, int(insertID))
		if err != nil || !found {
			writeJSONError(w, http.StatusInternalServerError, "奖项创建结果读取失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": serializeLotteryPrizeAdmin(lotteryPrizeAdminRecord{
				lotteryPrizeRecord: created,
				PendingDraws:       0,
				SubmittedDraws:     0,
			}),
		})
	}
}

func loadLotteryAdminPrizes(db *sql.DB) ([]lotteryPrizeAdminRecord, error) {
	rows, err := db.Query(`
		SELECT
			p.id,
			p.prize_key,
			p.title,
			p.category,
			p.value_label,
			p.total_stock,
			p.remaining_stock,
			p.display_order,
			p.is_active,
			p.updated_at,
			COALESCE(stats.pending_draws, 0),
			COALESCE(stats.submitted_draws, 0)
		FROM lottery_prizes p
		LEFT JOIN (
			SELECT
				prize_id,
				SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END) AS pending_draws,
				SUM(CASE WHEN status = 'submitted' THEN 1 ELSE 0 END) AS submitted_draws
			FROM lottery_draw_records
			GROUP BY prize_id
		) stats ON stats.prize_id = p.id
		ORDER BY p.display_order ASC, p.id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]lotteryPrizeAdminRecord, 0)
	for rows.Next() {
		var record lotteryPrizeAdminRecord
		if err := rows.Scan(
			&record.ID,
			&record.PrizeKey,
			&record.Title,
			&record.Category,
			&record.ValueLabel,
			&record.TotalStock,
			&record.RemainingStock,
			&record.DisplayOrder,
			&record.IsActive,
			&record.UpdatedAt,
			&record.PendingDraws,
			&record.SubmittedDraws,
		); err != nil {
			return nil, err
		}
		results = append(results, record)
	}

	return results, nil
}

func loadLotteryPrizeDrawCounters(db *sql.DB, prizeID int) (int, int, error) {
	var pending int
	var submitted int
	err := db.QueryRow(
		`SELECT
			COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'submitted' THEN 1 ELSE 0 END), 0)
		 FROM lottery_draw_records
		 WHERE prize_id = ?`,
		prizeID,
	).Scan(&pending, &submitted)
	if err != nil {
		return 0, 0, err
	}
	return pending, submitted, nil
}

func loadLotteryPrizeDetailRecords(db *sql.DB, prizeID int) ([]lotteryPrizeDetailRecord, error) {
	rows, err := db.Query(`
		SELECT
			dr.id,
			dr.draw_token,
			dr.status,
			dr.created_at,
			dr.submitted_at,
			COALESCE(gl.link_hash, ''),
			COALESCE(gl.user_id, 0),
			`+mysqlPreferredTextExpr("adr.name", "u.username")+`,
			`+mysqlPreferredTextExpr("adr.email", "u.email")+`,
			`+mysqlPreferredTextExpr("adr.department", "u.department")+`,
			COALESCE(s.id, 0),
			COALESCE(s.name, ''),
			COALESCE(s.employee_id, ''),
			COALESCE(s.phone, ''),
			COALESCE(s.address, '')
		FROM lottery_draw_records dr
		LEFT JOIN generated_links gl ON gl.id = dr.generated_link_id
		LEFT JOIN activity_delivery_recipients adr ON adr.generated_link_id = gl.id
		LEFT JOIN imported_users u ON u.id = gl.user_id
		LEFT JOIN souvenirs s ON s.id = dr.submission_id
		WHERE dr.prize_id = ?
		ORDER BY dr.id DESC
		LIMIT 100
	`, prizeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]lotteryPrizeDetailRecord, 0)
	for rows.Next() {
		var (
			record               lotteryPrizeDetailRecord
			createdAt            time.Time
			submittedAt          sql.NullTime
			userID               int
			submissionID         int
			userName             string
			userEmail            string
			userDepartment       string
			submissionName       string
			submissionEmployeeID string
			submissionPhone      string
			submissionAddress    string
		)

		if err := rows.Scan(
			&record.ID,
			&record.DrawToken,
			&record.Status,
			&createdAt,
			&submittedAt,
			&record.LinkHash,
			&userID,
			&userName,
			&userEmail,
			&userDepartment,
			&submissionID,
			&submissionName,
			&submissionEmployeeID,
			&submissionPhone,
			&submissionAddress,
		); err != nil {
			return nil, err
		}

		var err error
		submissionName, err = securedata.DecryptString(submissionName)
		if err != nil {
			return nil, err
		}
		submissionEmployeeID, err = securedata.DecryptString(submissionEmployeeID)
		if err != nil {
			return nil, err
		}
		submissionPhone, err = securedata.DecryptString(submissionPhone)
		if err != nil {
			return nil, err
		}
		submissionAddress, err = securedata.DecryptString(submissionAddress)
		if err != nil {
			return nil, err
		}

		record.CreatedAt = createdAt.In(time.Local).Format(linkTimeLayout)
		if submittedAt.Valid {
			record.SubmittedAt = submittedAt.Time.In(time.Local).Format(linkTimeLayout)
		}
		record.User = map[string]interface{}{
			"id":         userID,
			"username":   userName,
			"email":      userEmail,
			"department": userDepartment,
		}
		if submissionID > 0 {
			record.Submission = map[string]interface{}{
				"id":          submissionID,
				"name":        submissionName,
				"employee_id": submissionEmployeeID,
				"phone":       submissionPhone,
				"address":     submissionAddress,
			}
		} else {
			record.Submission = map[string]interface{}{
				"id":          0,
				"name":        "",
				"employee_id": "",
				"phone":       "",
				"address":     "",
			}
		}

		records = append(records, record)
	}

	return records, nil
}

func serializeLotteryPrizeAdmin(record lotteryPrizeAdminRecord) map[string]interface{} {
	consumed := record.TotalStock - record.RemainingStock
	return map[string]interface{}{
		"id":              record.ID,
		"prize_key":       record.PrizeKey,
		"title":           record.Title,
		"category":        record.Category,
		"value_label":     record.ValueLabel,
		"total_stock":     record.TotalStock,
		"remaining_stock": record.RemainingStock,
		"consumed_stock":  consumed,
		"display_order":   record.DisplayOrder,
		"is_active":       record.IsActive,
		"pending_draws":   record.PendingDraws,
		"submitted_draws": record.SubmittedDraws,
		"updated_at":      record.UpdatedAt.In(time.Local).Format(linkTimeLayout),
	}
}

func normalizeLotteryPrizeKey(value string) string {
	key := strings.ToLower(strings.TrimSpace(value))
	key = lotteryPrizeKeyPattern.ReplaceAllString(key, "-")
	key = strings.Trim(key, "-")
	key = strings.ReplaceAll(key, "--", "-")
	return key
}
