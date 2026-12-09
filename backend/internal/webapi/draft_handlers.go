package webapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// listOpenDrafts 返回 open 状态的待确认草稿（含解析摘要）。
func (d *Deps) listOpenDrafts(w http.ResponseWriter, _ *http.Request) {
	rows, err := d.Ledger.DB().Query(
		`SELECT g.id, g.draft_no, g.inbound_event_id, g.payload, g.created_at,
		        COALESCE(e.raw_text,'')
		 FROM pending_drafts g LEFT JOIN inbound_events e ON e.id = g.inbound_event_id
		 WHERE g.status = 'open'
		 ORDER BY g.created_at DESC LIMIT 100`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	defer rows.Close()
	type draft struct {
		ID       int64  `json:"id"`
		DraftNo  int64  `json:"draft_no"`
		EventID  *int64 `json:"event_id,omitempty"`
		Payload  string `json:"payload"`
		Text     string `json:"text"`
		Clarify  string `json:"clarify"`
		Kind     string `json:"kind"`
		RawText  string `json:"raw_text"`
		CreateAt string `json:"created_at"`
	}
	var items []draft
	for rows.Next() {
		var it draft
		var evID sql.NullInt64
		if err := rows.Scan(&it.ID, &it.DraftNo, &evID, &it.Payload, &it.CreateAt, &it.RawText); err != nil {
			writeErr(w, http.StatusInternalServerError, "内部错误")
			return
		}
		if evID.Valid {
			v := evID.Int64
			it.EventID = &v
		}
		// payload: {"text":..,"clarify":..,"kind":..}
		var pl struct {
			Text    string `json:"text"`
			Clarify string `json:"clarify"`
			Kind    string `json:"kind"`
		}
		_ = json.Unmarshal([]byte(it.Payload), &pl)
		it.Text, it.Clarify, it.Kind = pl.Text, pl.Clarify, pl.Kind
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// resolveDraft 补全草稿入账：金额（分）+ 方向 + 可选分类/日期/备注。
// 入账与草稿置 resolved 必须在同一短事务：分开提交时第二步失败会把草稿留在
// open 状态，用户重试即重复入账（webapi 是第二个写入方，单写连接串行化
// 依然保护 MAX(seq)+1 分配——事务内不再对 *sql.DB 发查询）。
func (d *Deps) resolveDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Direction   string `json:"direction"`
		AmountCents int64  `json:"amount_cents"`
		CategoryID  *int64 `json:"category_id"`
		Payment     string `json:"payment_method"`
		Note        string `json:"note"`
		Date        string `json:"txn_date"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Date == "" {
		body.Date = tz.TodayString()
	}
	tx, err := d.Ledger.DB().Begin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	defer tx.Rollback()

	// 先认领草稿（open→resolved 守卫防重复执行；0 行 = 已处理/不存在）
	res, err := tx.Exec(
		`UPDATE pending_drafts SET status='resolved', updated_at=?
		 WHERE id=? AND status='open'`, nowUTC(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "草稿不存在或已处理")
		return
	}
	txIn, err := d.Ledger.CreateTxInTx(tx, ledger.TxnInput{
		Direction:     ledger.Direction(body.Direction),
		AmountCents:   body.AmountCents,
		CategoryID:    body.CategoryID,
		PaymentMethod: body.Payment,
		Note:          body.Note,
		TxnDate:       body.Date,
		Source:        "web_parse_draft",
	})
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	// 入站事件置 done（若仍 processing/received）；失败非致命（重试幂等）
	if _, err := tx.Exec(
		`UPDATE inbound_events SET status='done'
		 WHERE id = (SELECT inbound_event_id FROM pending_drafts WHERE id=?) AND status IN ('received','processing')`, id); err != nil {
		_ = err
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	writeJSON(w, http.StatusOK, txIn)
}

// cancelDraft 放弃草稿。
func (d *Deps) cancelDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	res, err := d.Ledger.DB().Exec(
		`UPDATE pending_drafts SET status='cancelled', updated_at=? WHERE id=? AND status='open'`, nowUTC(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "草稿不存在或已处理")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

// listFailedEvents 返回 failed 状态的入站事件（网页可见，支持重放）。
func (d *Deps) listFailedEvents(w http.ResponseWriter, _ *http.Request) {
	rows, err := d.Ledger.DB().Query(
		`SELECT id, message_id, COALESCE(raw_text,''), COALESCE(fail_reason,''), retries, received_at
		 FROM inbound_events WHERE status='failed' ORDER BY received_at DESC LIMIT 50`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	defer rows.Close()
	type failedEvent struct {
		ID         int64  `json:"id"`
		MessageID  string `json:"message_id"`
		Text       string `json:"text"`
		Reason     string `json:"reason"`
		Retries    int    `json:"retries"`
		ReceivedAt string `json:"received_at"`
	}
	var items []failedEvent
	for rows.Next() {
		var it failedEvent
		if err := rows.Scan(&it.ID, &it.MessageID, &it.Text, &it.Reason, &it.Retries, &it.ReceivedAt); err != nil {
			writeErr(w, http.StatusInternalServerError, "内部错误")
			return
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// retryFailedEvent 把 failed 事件复位为 received（worker 将重跑解析）。
func (d *Deps) retryFailedEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	res, err := d.Ledger.DB().Exec(
		`UPDATE inbound_events SET status='received', retries=0, fail_reason=NULL, next_retry_at=NULL WHERE id=? AND status='failed'`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "内部错误")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "事件不存在或不在 failed 状态")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "queued"})
}
