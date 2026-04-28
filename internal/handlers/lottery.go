package handlers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	lotteryDrawStatusPending   = "pending"
	lotteryDrawStatusSubmitted = "submitted"
)

type lotteryQueryer interface {
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

type lotteryPrize struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Category     string `json:"category"`
	ValueLabel   string `json:"value_label"`
	DisplayOrder int    `json:"display_order"`
	IsActive     bool   `json:"is_active"`
}

type lotteryPrizeRecord struct {
	ID             int
	PrizeKey       string
	Title          string
	Category       string
	ValueLabel     string
	TotalStock     int
	RemainingStock int
	DisplayOrder   int
	IsActive       bool
	UpdatedAt      time.Time
}

type lotteryDrawRecord struct {
	ID              int
	GeneratedLinkID int
	PrizeID         int
	DrawToken       string
	Status          string
	SubmissionID    sql.NullInt64
	CreatedAt       time.Time
	SubmittedAt     sql.NullTime
	Prize           lotteryPrizeRecord
}

func LotteryConfigHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		prizes, err := loadLotteryPrizes(r.Context(), db, true, false, false)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "奖池配置加载失败")
			return
		}

		data := map[string]interface{}{
			"prizes": serializeLotteryPrizes(prizes),
		}

		linkHash := strings.TrimSpace(r.URL.Query().Get("link_hash"))
		if linkHash != "" {
			link, found, err := getLinkByHash(r.Context(), db, linkHash, false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "链接状态查询失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "链接不存在")
				return
			}
			if normalizePageTemplate(link.PageTemplate) != pageTemplateLottery {
				writeJSONError(w, http.StatusBadRequest, "当前链接不是抽奖页面链接")
				return
			}
			if activityActive, activityStatusCode, _ := resolveActivityAvailability(time.Now(), link.Activity); !activityActive {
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

			data["link"] = map[string]interface{}{
				"hash":                  link.Hash,
				"status":                statusLabel,
				"status_code":           statusCode,
				"max_submissions":       link.MaxSubmissions,
				"submission_count":      effectiveCount,
				"remaining_submissions": remaining,
			}

			pendingDraw, pendingFound, err := getPendingLotteryDrawByLinkID(r.Context(), db, link.ID, false)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "待提交抽奖结果恢复失败")
				return
			}
			if pendingFound {
				data["pending_draw"] = serializeLotteryDrawPublic(pendingDraw)
			}
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   data,
		})
	}
}

func LotteryDrawHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			LinkHash string `json:"link_hash"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
			return
		}

		req.LinkHash = strings.TrimSpace(req.LinkHash)
		if req.LinkHash == "" {
			writeJSONError(w, http.StatusBadRequest, "缺少链接标识")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		link, found, err := getLinkByHash(r.Context(), tx, req.LinkHash, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "链接状态查询失败")
			return
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "链接不存在")
			return
		}
		if normalizePageTemplate(link.PageTemplate) != pageTemplateLottery {
			writeJSONError(w, http.StatusBadRequest, "当前链接不是抽奖页面链接")
			return
		}
		if activityActive, activityStatusCode, _ := resolveActivityAvailability(time.Now(), link.Activity); !activityActive {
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

		pendingDraw, pendingFound, err := getPendingLotteryDrawByLinkID(r.Context(), tx, link.ID, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "待提交抽奖结果查询失败")
			return
		}
		if pendingFound {
			if err := tx.Commit(); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "抽奖结果恢复失败")
				return
			}

			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"reused": true,
					"prize":  serializeLotteryDrawPublic(pendingDraw),
					"link": map[string]interface{}{
						"hash":                  link.Hash,
						"status":                statusLabel,
						"status_code":           statusCode,
						"max_submissions":       link.MaxSubmissions,
						"submission_count":      effectiveCount,
						"remaining_submissions": remaining,
					},
				},
			})
			return
		}

		prizes, err := loadLotteryPrizes(r.Context(), tx, true, true, true)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "奖池加载失败")
			return
		}
		if len(prizes) == 0 {
			writeJSONError(w, http.StatusConflict, "当前奖池已发放完毕")
			return
		}

		selectedPrize, err := pickWeightedLotteryPrize(prizes)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "抽奖失败，请稍后重试")
			return
		}

		result, err := tx.ExecContext(
			r.Context(),
			`UPDATE lottery_prizes
			 SET remaining_stock = remaining_stock - 1
			 WHERE id = ? AND remaining_stock > 0`,
			selectedPrize.ID,
		)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "奖池库存更新失败")
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			writeJSONError(w, http.StatusConflict, "奖项库存不足，请重新抽奖")
			return
		}

		drawToken := uuid.NewString()
		if _, err := tx.ExecContext(
			r.Context(),
			`INSERT INTO lottery_draw_records
				(generated_link_id, prize_id, draw_token, status)
			 VALUES (?, ?, ?, ?)`,
			link.ID,
			selectedPrize.ID,
			drawToken,
			lotteryDrawStatusPending,
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "抽奖结果保存失败")
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "抽奖结果提交失败")
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"reused": false,
				"prize": map[string]interface{}{
					"draw_token": drawToken,
					"prize":      serializeLotteryPrize(selectedPrize),
				},
				"link": map[string]interface{}{
					"hash":                  link.Hash,
					"status":                statusLabel,
					"status_code":           statusCode,
					"max_submissions":       link.MaxSubmissions,
					"submission_count":      effectiveCount,
					"remaining_submissions": remaining,
				},
			},
		})
	}
}

func loadLotteryPrizes(ctx context.Context, queryer lotteryQueryer, activeOnly bool, inStockOnly bool, lock bool) ([]lotteryPrizeRecord, error) {
	conditions := make([]string, 0, 2)
	if activeOnly {
		conditions = append(conditions, "is_active = 1")
	}
	if inStockOnly {
		conditions = append(conditions, "remaining_stock > 0")
	}

	query := `
		SELECT
			id,
			prize_key,
			title,
			category,
			value_label,
			total_stock,
			remaining_stock,
			display_order,
			is_active,
			updated_at
		FROM lottery_prizes
	`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY display_order ASC, id ASC"
	if lock {
		query += " FOR UPDATE"
	}

	rows, err := queryer.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]lotteryPrizeRecord, 0)
	for rows.Next() {
		record, scanErr := scanLotteryPrize(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		results = append(results, record)
	}

	return results, nil
}

func getLotteryPrizeByID(ctx context.Context, queryer lotteryQueryer, id int) (lotteryPrizeRecord, bool, error) {
	record, err := scanLotteryPrize(queryer.QueryRowContext(
		ctx,
		`SELECT id, prize_key, title, category, value_label, total_stock, remaining_stock, display_order, is_active, updated_at
		 FROM lottery_prizes
		 WHERE id = ?
		 LIMIT 1`,
		id,
	).Scan)
	if err == sql.ErrNoRows {
		return lotteryPrizeRecord{}, false, nil
	}
	if err != nil {
		return lotteryPrizeRecord{}, false, err
	}
	return record, true, nil
}

func getPendingLotteryDrawByLinkID(ctx context.Context, queryer lotteryQueryer, linkID int, lock bool) (lotteryDrawRecord, bool, error) {
	query := `
		SELECT
			dr.id,
			dr.generated_link_id,
			dr.prize_id,
			dr.draw_token,
			dr.status,
			dr.submission_id,
			dr.created_at,
			dr.submitted_at,
			p.id,
			p.prize_key,
			p.title,
			p.category,
			p.value_label,
			p.total_stock,
			p.remaining_stock,
			p.display_order,
			p.is_active,
			p.updated_at
		FROM lottery_draw_records dr
		INNER JOIN lottery_prizes p ON p.id = dr.prize_id
		WHERE dr.generated_link_id = ?
		  AND dr.status = ?
		ORDER BY dr.id DESC
		LIMIT 1
	`
	if lock {
		query += " FOR UPDATE"
	}

	record, err := scanLotteryDraw(queryer.QueryRowContext(ctx, query, linkID, lotteryDrawStatusPending).Scan)
	if err == sql.ErrNoRows {
		return lotteryDrawRecord{}, false, nil
	}
	if err != nil {
		return lotteryDrawRecord{}, false, err
	}
	return record, true, nil
}

func getPendingLotteryDrawByToken(ctx context.Context, queryer lotteryQueryer, linkID int, drawToken string, lock bool) (lotteryDrawRecord, bool, error) {
	query := `
		SELECT
			dr.id,
			dr.generated_link_id,
			dr.prize_id,
			dr.draw_token,
			dr.status,
			dr.submission_id,
			dr.created_at,
			dr.submitted_at,
			p.id,
			p.prize_key,
			p.title,
			p.category,
			p.value_label,
			p.total_stock,
			p.remaining_stock,
			p.display_order,
			p.is_active,
			p.updated_at
		FROM lottery_draw_records dr
		INNER JOIN lottery_prizes p ON p.id = dr.prize_id
		WHERE dr.generated_link_id = ?
		  AND dr.draw_token = ?
		  AND dr.status = ?
		LIMIT 1
	`
	if lock {
		query += " FOR UPDATE"
	}

	record, err := scanLotteryDraw(queryer.QueryRowContext(ctx, query, linkID, drawToken, lotteryDrawStatusPending).Scan)
	if err == sql.ErrNoRows {
		return lotteryDrawRecord{}, false, nil
	}
	if err != nil {
		return lotteryDrawRecord{}, false, err
	}
	return record, true, nil
}

func pickWeightedLotteryPrize(prizes []lotteryPrizeRecord) (lotteryPrizeRecord, error) {
	totalWeight := 0
	for _, prize := range prizes {
		if prize.RemainingStock > 0 {
			totalWeight += prize.RemainingStock
		}
	}
	if totalWeight < 1 {
		return lotteryPrizeRecord{}, fmt.Errorf("no available lottery prize")
	}

	roll, err := rand.Int(rand.Reader, big.NewInt(int64(totalWeight)))
	if err != nil {
		return lotteryPrizeRecord{}, err
	}

	target := int(roll.Int64()) + 1
	current := 0
	for _, prize := range prizes {
		if prize.RemainingStock < 1 {
			continue
		}
		current += prize.RemainingStock
		if target <= current {
			return prize, nil
		}
	}

	return prizes[len(prizes)-1], nil
}

func scanLotteryPrize(scan func(dest ...interface{}) error) (lotteryPrizeRecord, error) {
	var record lotteryPrizeRecord
	if err := scan(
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
	); err != nil {
		return lotteryPrizeRecord{}, err
	}
	return record, nil
}

func scanLotteryDraw(scan func(dest ...interface{}) error) (lotteryDrawRecord, error) {
	var record lotteryDrawRecord
	if err := scan(
		&record.ID,
		&record.GeneratedLinkID,
		&record.PrizeID,
		&record.DrawToken,
		&record.Status,
		&record.SubmissionID,
		&record.CreatedAt,
		&record.SubmittedAt,
		&record.Prize.ID,
		&record.Prize.PrizeKey,
		&record.Prize.Title,
		&record.Prize.Category,
		&record.Prize.ValueLabel,
		&record.Prize.TotalStock,
		&record.Prize.RemainingStock,
		&record.Prize.DisplayOrder,
		&record.Prize.IsActive,
		&record.Prize.UpdatedAt,
	); err != nil {
		return lotteryDrawRecord{}, err
	}
	return record, nil
}

func serializeLotteryPrizes(records []lotteryPrizeRecord) []lotteryPrize {
	results := make([]lotteryPrize, 0, len(records))
	for _, record := range records {
		results = append(results, serializeLotteryPrize(record))
	}
	return results
}

func serializeLotteryPrize(record lotteryPrizeRecord) lotteryPrize {
	return lotteryPrize{
		ID:           record.PrizeKey,
		Title:        record.Title,
		Category:     record.Category,
		ValueLabel:   record.ValueLabel,
		DisplayOrder: record.DisplayOrder,
		IsActive:     record.IsActive,
	}
}

func serializeLotteryDrawPublic(record lotteryDrawRecord) map[string]interface{} {
	payload := map[string]interface{}{
		"draw_token": record.DrawToken,
		"prize":      serializeLotteryPrize(record.Prize),
		"status":     record.Status,
		"created_at": record.CreatedAt.In(time.Local).Format(linkTimeLayout),
	}
	if record.SubmittedAt.Valid {
		payload["submitted_at"] = record.SubmittedAt.Time.In(time.Local).Format(linkTimeLayout)
	} else {
		payload["submitted_at"] = ""
	}
	return payload
}
