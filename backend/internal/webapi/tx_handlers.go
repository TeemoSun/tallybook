package webapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
)

func (d *Deps) handleListTx(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ledger.TxFilter{
		Month:     q.Get("month"),
		Direction: ledger.Direction(q.Get("direction")),
		Q:         q.Get("q"),
	}
	if v := q.Get("category_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "category_id 必须是整数")
			return
		}
		f.CategoryID = &id
	}
	if v := q.Get("cursor"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "cursor 必须是整数")
			return
		}
		f.CursorID = id
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			writeErr(w, http.StatusBadRequest, "limit 必须是正整数")
			return
		}
		f.Limit = n
	}
	txs, err := d.Ledger.ListTx(f)
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	var next int64
	if len(txs) == ledgerFullPage(f.Limit) {
		next = txs[len(txs)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": txs, "next_cursor": next})
}

func ledgerFullPage(limit int) int {
	if limit <= 0 {
		return 50
	}
	return limit
}

type txnBody struct {
	Direction     string `json:"direction"`
	AmountCents   int64  `json:"amount_cents"`
	CategoryID    *int64 `json:"category_id"`
	PaymentMethod string `json:"payment_method"`
	Note          string `json:"note"`
	TxnDate       string `json:"txn_date"`
	TxnTime       string `json:"txn_time"`
	Source        string `json:"source"`
}

func (b *txnBody) toInput(defaultSource string) ledger.TxnInput {
	src := b.Source
	if src == "" {
		src = defaultSource
	}
	return ledger.TxnInput{
		Direction:     ledger.Direction(b.Direction),
		AmountCents:   b.AmountCents,
		CategoryID:    b.CategoryID,
		PaymentMethod: strings.TrimSpace(b.PaymentMethod),
		Note:          strings.TrimSpace(b.Note),
		TxnDate:       b.TxnDate,
		TxnTime:       strings.TrimSpace(b.TxnTime),
		Source:        src,
	}
}

func (d *Deps) handleCreateTx(w http.ResponseWriter, r *http.Request) {
	var body txnBody
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := d.Ledger.CreateTx(body.toInput("manual"))
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, tx)
}

func (d *Deps) handleUpdateTx(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body txnBody
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := d.Ledger.UpdateTx(id, body.toInput("manual"))
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tx)
}

func (d *Deps) handleVoidTx(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := d.Ledger.VoidTx(id); err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "void"})
}

// handleStats 统计接口：支持 period=month|quarter|year|all|range + value/start_date/end_date，
// 旧参数 month=YYYY-MM 完全兼容（等价 period=month&value=month）。
func (d *Deps) handleStats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	period, err := ledger.ParseStatsRequest(
		q.Get("period"), q.Get("value"), q.Get("start_date"), q.Get("end_date"), q.Get("month"),
	)
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	stats, err := d.Ledger.RangeStats(ledger.StatsScope{Period: period})
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (d *Deps) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	data, err := d.Ledger.ExportCSV(r.URL.Query().Get("month"))
	if err != nil {
		writeLedgerErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="tallybook.csv"`)
	_, _ = w.Write(data)
}

// writeLedgerErr 把领域错误映射为 HTTP 状态码。
func writeLedgerErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ledger.ErrNotFound), errors.Is(err, ledger.ErrAlreadyVoided):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ledger.ErrValidation), errors.Is(err, ledger.ErrCategoryBad):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, "内部错误")
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "id 必须是正整数")
		return 0, false
	}
	return id, true
}

func readJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return errors.New("请求体不能为空")
	}
	return json.NewDecoder(r.Body).Decode(v)
}
