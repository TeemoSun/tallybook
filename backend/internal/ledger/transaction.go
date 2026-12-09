package ledger

import (
	"database/sql"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

// CreateTx 创建一条流水，seq 在事务内 MAX+1 分配。
func (s *Service) CreateTx(in TxnInput) (*Transaction, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := s.validateCategory(in.Direction, in.CategoryID); err != nil {
		return nil, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t, err := insertTx(tx, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetTx(t.ID)
}

// CreateTxInTx 在调用方提供的事务内创建流水（resolveDraft 等需要把
// 入账与其他写入原子提交的场景）。校验通过后插入，不提交事务；
// 注意：事务内不得再对同一 *sql.DB 发起查询（单写连接死锁防线）。
func (s *Service) CreateTxInTx(tx *sql.Tx, in TxnInput) (*Transaction, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := s.validateCategoryInTx(tx, in.Direction, in.CategoryID); err != nil {
		return nil, err
	}
	return insertTx(tx, in)
}

// insertTx 在给定事务内完成 seq 分配与插入（调用方负责提交）。
func insertTx(tx *sql.Tx, in TxnInput) (*Transaction, error) {
	var seq int64
	if err := tx.QueryRow(
		`SELECT COALESCE(MAX(seq), 0) + 1 FROM transactions`,
	).Scan(&seq); err != nil {
		return nil, err
	}
	now := nowUTC()
	res, err := tx.Exec(
		`INSERT INTO transactions
		   (seq, direction, amount_cents, category_id, payment_method, note,
		    txn_date, txn_time, source, status, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?, 'active', ?, ?)`,
		seq, string(in.Direction), in.AmountCents, in.CategoryID,
		nullIfEmpty(in.PaymentMethod), nullIfEmpty(in.Note),
		in.TxnDate, nullIfEmpty(in.TxnTime), in.Source, now, now,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Transaction{
		ID: id, Seq: seq, Direction: in.Direction, AmountCents: in.AmountCents,
		CategoryID: in.CategoryID, PaymentMethod: nullStr(in.PaymentMethod),
		Note: nullStr(in.Note), TxnDate: in.TxnDate, TxnTime: nullStr(in.TxnTime),
		Source: in.Source, Status: Active, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// nullStr 空串归零值（与 nullIfEmpty 落库行为一致）。
func nullStr(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

// UpdateTx 修改流水（仅 active 可改；seq 与编号不变）。
func (s *Service) UpdateTx(id int64, in TxnInput) (*Transaction, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := s.validateCategory(in.Direction, in.CategoryID); err != nil {
		return nil, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		`UPDATE transactions SET
		   direction = ?, amount_cents = ?, category_id = ?, payment_method = ?,
		   note = ?, txn_date = ?, txn_time = ?, updated_at = ?
		 WHERE id = ? AND status = 'active'`,
		string(in.Direction), in.AmountCents, in.CategoryID,
		nullIfEmpty(in.PaymentMethod), nullIfEmpty(in.Note),
		in.TxnDate, nullIfEmpty(in.TxnTime), nowUTC(), id,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// 区分不存在与已撤销
		var status string
		err := tx.QueryRow(`SELECT status FROM transactions WHERE id = ?`, id).Scan(&status)
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		if err == nil && status == string(Void) {
			return nil, ErrAlreadyVoided
		}
		return nil, ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetTx(id)
}

// VoidTx 软删除：标记 void，统计同步排除。
func (s *Service) VoidTx(id int64) error {
	res, err := s.db.Exec(
		`UPDATE transactions
		 SET status = 'void', voided_at = ?, updated_at = ?
		 WHERE id = ? AND status = 'active'`,
		nowUTC(), nowUTC(), id,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var status string
		err := s.db.QueryRow(`SELECT status FROM transactions WHERE id = ?`, id).Scan(&status)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err == nil && status == string(Void) {
			return ErrAlreadyVoided
		}
		return ErrNotFound
	}
	return nil
}

// GetTx 按 id 读取。
func (s *Service) GetTx(id int64) (*Transaction, error) {
	row := s.txQueryRow("WHERE t.id = ?", id)
	t, err := scanTx(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return t, err
}

// GetTxBySeq 按 #编号 读取（撤销命令用）。
func (s *Service) GetTxBySeq(seq int64) (*Transaction, error) {
	row := s.txQueryRow("WHERE t.seq = ?", seq)
	t, err := scanTx(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return t, err
}

// txSelect 是流水读取的统一列清单（加列时只改这里）。
const txSelect = `SELECT t.id, t.seq, t.direction, t.amount_cents, t.category_id,
	COALESCE(c.name, '待分类'), COALESCE(t.payment_method, ''), COALESCE(t.note, ''),
	t.txn_date, COALESCE(t.txn_time, ''), t.source, COALESCE(t.batch_id, ''),
	t.status, t.created_at, t.updated_at
 FROM transactions t LEFT JOIN categories c ON c.id = t.category_id`

func (s *Service) txQueryRow(where string, arg any) *sql.Row {
	return s.db.QueryRow(txSelect+` `+where, arg)
}

type rowScanner interface{ Scan(dest ...any) error }

func scanTx(row rowScanner) (*Transaction, error) {
	var t Transaction
	var dir, status string
	var catID sql.NullInt64
	err := row.Scan(
		&t.ID, &t.Seq, &dir, &t.AmountCents, &catID, &t.CategoryName,
		&t.PaymentMethod, &t.Note, &t.TxnDate, &t.TxnTime, &t.Source,
		&t.BatchID, &status, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	t.Direction = Direction(dir)
	t.Status = Status(status)
	if catID.Valid {
		id := catID.Int64
		t.CategoryID = &id
	}
	return &t, nil
}

// TxFilter 是列表筛选条件。
type TxFilter struct {
	Month      string // 'YYYY-MM'，空 = 不限
	Direction  Direction
	CategoryID *int64
	Q          string // 备注/支付方式模糊匹配
	CursorID   int64  // 分页游标（按 id 倒序翻页）
	Limit      int    // 默认 50，上限 200
}

// ListTx 按筛选条件倒序分页读取。
func (s *Service) ListTx(f TxFilter) ([]Transaction, error) {
	if f.Month != "" {
		if _, _, err := tz.MonthBounds(f.Month); err != nil {
			return nil, validErr("%v", err)
		}
	}
	if f.Direction != "" && !f.Direction.Valid() {
		return nil, validErr("direction 必须是 income|expense")
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	var conds []string
	var args []any
	if f.Month != "" {
		start, end, _ := tz.MonthBounds(f.Month)
		conds = append(conds, "t.txn_date >= ? AND t.txn_date < ?")
		args = append(args, start, end)
	}
	if f.Direction != "" {
		conds = append(conds, "t.direction = ?")
		args = append(args, string(f.Direction))
	}
	if f.CategoryID != nil {
		conds = append(conds, "t.category_id = ?")
		args = append(args, *f.CategoryID)
	}
	if f.Q != "" {
		conds = append(conds, "(t.note LIKE ? ESCAPE '\\' OR t.payment_method LIKE ? ESCAPE '\\')")
		pat := "%" + escapeLike(f.Q) + "%"
		args = append(args, pat, pat)
	}
	if f.CursorID > 0 {
		conds = append(conds, "t.id < ?")
		args = append(args, f.CursorID)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit)

	rows, err := s.db.Query(txSelect+` `+where+`
		 ORDER BY t.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Transaction
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
