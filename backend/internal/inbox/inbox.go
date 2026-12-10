// Package inbox 实现入站事件的持久化、幂等、单 worker 消费与回执队列。
// 事务边界（对应实施计划 §5）：
//
//	A: 事件落库（INSERT OR IGNORE，幂等）
//	B: worker 取事件 received→processing
//	C: 流水/草稿 + done + 回执入队（单短事务原子提交）
//	D: 回执发送状态更新
package inbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// Inbound 是渠道归一化后的入站事件。
type Inbound struct {
	Channel        string
	BotID          string
	ConversationID string
	MessageID      string
	SenderOpenID   string
	SentAt         *time.Time
	ReceivedAt     time.Time
	Text           string
	ContextToken   string
}

// Store 是 inbox 持久层。
type Store struct {
	db       *sql.DB
	settings *settings.Store
	pipeline *parsing.Pipeline
	ledger   *ledger.Service
	// SendReply 由渠道连接器实现（回执 worker 在事务外调用）。
	SendReply func(ctx context.Context, toUser, contextToken, text string) error
}

func NewStore(database *sql.DB, st *settings.Store, pl *parsing.Pipeline, ld *ledger.Service) *Store {
	return &Store{db: database, settings: st, pipeline: pl, ledger: ld}
}

// Ingest 事务A：事件落库（幂等）。返回是否新事件。
func (s *Store) Ingest(ctx context.Context, in Inbound) (bool, error) {
	sentAt := ""
	if in.SentAt != nil {
		sentAt = in.SentAt.UTC().Format(time.RFC3339)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO inbound_events
		   (channel, bot_id, conversation_id, message_id, sender_openid,
		    sent_at, received_at, status, raw_text, context_token, created_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		in.Channel, in.BotID, in.ConversationID, in.MessageID, in.SenderOpenID,
		sentAt, in.ReceivedAt.UTC().Format(time.RFC3339), "received", in.Text, in.ContextToken,
		in.ReceivedAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RecoverStartup 启动恢复：遗留 processing 复位 received。
func (s *Store) RecoverStartup() error {
	_, err := s.db.Exec(`UPDATE inbound_events SET status='received' WHERE status='processing'`)
	return err
}

// RunWorker 单 goroutine 消费循环。
func (s *Store) RunWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
		ok := s.processOne(ctx)
		if !ok {
			continue
		}
	}
}

// processOne 取一条 received 事件处理；true 表示处理了一条。
// next_retry_at 未到期的事件不参与认领（解析失败退避）。
func (s *Store) processOne(ctx context.Context) bool {
	// 事务B：取最旧 received → processing
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false
	}
	var id int64
	var text string
	var sender string
	var ctxToken string
	var retries int
	err = tx.QueryRowContext(ctx,
		`SELECT id, COALESCE(raw_text,''), sender_openid, COALESCE(context_token,''), retries
		 FROM inbound_events
		 WHERE status='received' AND (next_retry_at IS NULL OR next_retry_at <= ?)
		 ORDER BY received_at LIMIT 1`,
		time.Now().UTC().Format(time.RFC3339),
	).Scan(&id, &text, &sender, &ctxToken, &retries)
	if err == sql.ErrNoRows {
		tx.Rollback()
		return false
	}
	if err != nil {
		tx.Rollback()
		return false
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE inbound_events SET status='processing' WHERE id=? AND status='received'`, id)
	if err != nil {
		tx.Rollback()
		return false
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// 已被其他执行体认领（双实例防线）
		tx.Rollback()
		return false
	}
	if err := tx.Commit(); err != nil {
		return false
	}

	s.handleEvent(ctx, id, text, sender, ctxToken, retries)
	return true
}

// handleEvent 解析并事务C原子提交。
// 写操作安全模型（零误写延伸）：
//   - record（原文证据）：事务C 直接入账（原行为）
//   - record(computed)/void/edit：只落 pending_ops 待确认，绝不直接写
//   - confirm_op/cancel_op：确认流执行——ledger 写在事务外做，事务C 只做
//     claim（pending 状态翻转）与回执入队；claim 守卫防重复执行
func (s *Store) handleEvent(ctx context.Context, eventID int64, text, sender, ctxToken string, retries int) {
	// 澄清闭环：本条消息若是回答上一条追问，带上草稿编号重裁决
	draftNo := s.openDraftNoFor(text)
	draft, err := s.pipeline.ParseWithDraft(ctx, text, time.Now(), draftNo)
	if err != nil {
		// 解析层错误（如模型未配置）：重试计数
		s.retryOrFail(eventID, retries, err.Error())
		return
	}

	// 事务C：按裁决原子提交
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	replyText := draft.ReplyText

	switch draft.Kind {
	case "record":
		// 算账（computed）条目：转待确认，不入库
		if draft.PendingOp != nil && draft.PendingOp.Type == "record" {
			opNo, err := s.savePendingOpTx(tx, eventID, draft.PendingOp, now)
			if err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, err.Error())
				return
			}
			reply := fmt.Sprintf("%s\n回复「确认」入账，「取消」放弃（#O%d）", draft.PendingOp.Summary, opNo)
			if err := commitReplyAndDone(tx, eventID, reply, now); err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, err.Error())
				return
			}
			break
		}
		var added []addedTx
		batchID := ""
		if len(draft.Entries) > 1 {
			batchID = fmt.Sprintf("ev-%d", eventID)
		}
		today := tz.TodayString()
		for i, e := range draft.Entries {
			catID, catName, err := s.categoryID(tx, e.Direction, e.CategoryHint)
			if err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, "分类查询失败")
				return
			}
			// 日期/时刻：优先显式表达，否则消息时间（本地日期；时刻仅有显式表达时记录）
			txnDate := today
			var txnTime string
			if e.Date != "" {
				txnDate = e.Date
			}
			if e.Time != "" {
				txnTime = e.Time
			}
			var seq int64
			if err := tx.QueryRowContext(ctx,
				`SELECT COALESCE(MAX(seq),0)+1 FROM transactions`).Scan(&seq); err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, "编号分配失败")
				return
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO transactions
				   (seq, direction, amount_cents, category_id, payment_method, note,
				    txn_date, txn_time, source, batch_id, batch_index, inbound_event_id,
				    status, created_at, updated_at)
				 VALUES (?,?,?,?,?,?,?,?,?,?,?,?, 'active', ?, ?)`,
				seq, e.Direction, e.AmountCents, catID, nullIfEmpty(e.PaymentHint),
				nullIfEmpty(e.Note), txnDate, nullIfEmpty(txnTime), "wechat",
				nullIfEmpty(batchID), i, eventID, now, now,
			); err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, err.Error())
				return
			}
			added = append(added, addedTx{seq: seq, note: e.Note, cat: catName, cents: e.AmountCents, date: txnDate, income: e.Direction == "income"})
		}
		replyText = composeRecordReply(added, today)
		// 大额入账提醒：金额 ≥ 阈值（settings，默认 100 元）时在回执尾部
		// 追加本月第 N 笔计数。查询用事务内连接（单写连接红线：事务持有期间
		// 不得再对 *sql.DB 发查询）。查询失败不阻断入账——提醒是锦上添花。
		replyText = s.appendBigTxNoticeTx(tx, added, today, replyText)
		// 澄清闭环：本次是从草稿回答入账的，顺手把草稿关掉
		if draftNo > 0 {
			tx.Exec(`UPDATE pending_drafts SET status='resolved', updated_at=? WHERE id=? AND status='open'`, now, draftNo)
		}
		if err := commitReplyAndDone(tx, eventID, replyText, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}

	case "void", "edit":
		// 删/改类写操作：一律落 pending_ops 等用户确认（含精确「撤销 #N」）
		opNo, err := s.savePendingOpTx(tx, eventID, draft.PendingOp, now)
		if err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}
		reply := fmt.Sprintf("%s\n回复「确认」执行，「取消」放弃（#O%d）", draft.PendingOp.Summary, opNo)
		if err := commitReplyAndDone(tx, eventID, reply, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}

	case "query", "clarify", "help", "out_of_scope", "reply":
		// 非入账裁决：文本回执；clarify 同时保留待确认草稿（澄清闭环 + 网页兜底）
		if draft.Kind == "clarify" {
			saveDraft(tx, eventID, text, draft, now)
		}
		if err := commitReplyAndDone(tx, eventID, replyText, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}

	case "confirm_op", "cancel_op":
		// 确认流：本消息是对某个 pending op 的应答（「确认 #O3」定向，纯「确认」取最新）
		tx.Rollback()
		var opNo int64
		if draft.PendingOp != nil {
			opNo = draft.PendingOp.Seq
		}
		s.handleConfirm(ctx, eventID, text, draft.Kind, sender, ctxToken, now, opNo)
		return

	default:
		if err := commitReplyAndDone(tx, eventID, replyText, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}
	}

	if err := tx.Commit(); err != nil {
		// Commit 失败 = 事务C 整体未持久化（defer 已回滚）：事件停在 processing，
		// 必须复位重试，否则不再被认领、回执永久丢失（与事务内失败同语义）。
		s.retryOrFail(eventID, retries, "事务提交失败: "+err.Error())
	}
}

// openDraftNoFor 澄清闭环：取最新的 open 草稿（有追问待回答时）。
// 只取一条最近的——单人场景不会并发。
func (s *Store) openDraftNoFor(text string) int64 {
	var no int64
	s.db.QueryRow(
		`SELECT id FROM pending_drafts WHERE status='open' ORDER BY id DESC LIMIT 1`,
	).Scan(&no)
	return no
}

// OpenDraftContext 供 pipeline 注入：读取 open 草稿的原文与追问。
func (s *Store) OpenDraftContext(draftNo int64) (rawText, clarify string, ok bool) {
	var payload string
	err := s.db.QueryRow(
		`SELECT payload FROM pending_drafts WHERE id=? AND status='open'`, draftNo,
	).Scan(&payload)
	if err != nil {
		return "", "", false
	}
	var pl struct {
		Text    string `json:"text"`
		Clarify string `json:"clarify"`
	}
	if err := json.Unmarshal([]byte(payload), &pl); err != nil {
		return "", "", false
	}
	return pl.Text, pl.Clarify, true
}

// savePendingOpTx 在事务C内落待确认操作（op_no MAX+1 由单写连接串行化保证）。
func (s *Store) savePendingOpTx(tx *sql.Tx, eventID int64, op *parsing.PendingOp, now string) (int64, error) {
	payload, err := json.Marshal(op)
	if err != nil {
		return 0, fmt.Errorf("op 序列化失败: %w", err)
	}
	var no int64
	if err := tx.QueryRow(`SELECT COALESCE(MAX(op_no),0)+1 FROM pending_ops`).Scan(&no); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(
		`INSERT INTO pending_ops (op_no, inbound_event_id, op_type, payload, summary, status, created_at, updated_at)
		 VALUES (?,?,?,?,?, 'pending', ?, ?)`, no, eventID, op.Type, string(payload), op.Summary, now, now,
	); err != nil {
		return 0, err
	}
	return no, nil
}

// handleConfirm 执行/放弃一个 pending op。写操作在事务外执行（单写连接死锁防线），
// 事务内只做 claim（pending→confirmed/cancelled 翻转守卫）与回执入队。
func (s *Store) handleConfirm(ctx context.Context, eventID int64, text, kind, sender, ctxToken, now string, opNo int64) {
	confirm := kind == "confirm_op"

	// claim：按 op_no（定向「确认 #O3」）或最新 pending op 翻转状态（守卫防重复执行）
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	var opID int64
	var opType, payload string
	q := `SELECT id, op_type, payload FROM pending_ops WHERE status='pending'`
	var args []any
	if opNo > 0 {
		q += ` AND op_no=?`
		args = append(args, opNo)
	}
	q += ` ORDER BY id DESC LIMIT 1`
	err = tx.QueryRowContext(ctx, q, args...).Scan(&opID, &opType, &payload)
	if err == sql.ErrNoRows {
		// 没有待确认的操作
		var msg string
		switch {
		case opNo > 0:
			msg = fmt.Sprintf("没有编号 #O%d 的待确认操作（可能已过期或已处理）。", opNo)
		case confirm:
			msg = "没有待确认的操作。"
		default:
			msg = "当前没有要取消的操作。"
		}
		if err := commitReplyAndDone(tx, eventID, msg, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, 0, err.Error())
			return
		}
		tx.Commit()
		return
	}
	if err != nil {
		tx.Rollback()
		return
	}
	newStatus := "cancelled"
	if confirm {
		newStatus = "confirmed"
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE pending_ops SET status=?, updated_at=? WHERE id=? AND status='pending'`,
		newStatus, now, opID)
	if err != nil {
		tx.Rollback()
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		tx.Rollback() // 已被处理（并发防线）
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("inbox: 确认claim提交失败 ev=%d: %v", eventID, err)
		return
	}

	if !confirm {
		// 取消：直接回执
		s.enqueueReplyAndDone(eventID, "已取消。", now)
		return
	}

	// 执行（事务外；ledger 操作内部自管短事务）
	var op parsing.PendingOp
	if err := json.Unmarshal([]byte(payload), &op); err != nil {
		s.markOpFailed(opID, "payload 解析失败: "+err.Error())
		s.enqueueReplyAndDone(eventID, "操作执行失败，请在网页核对。", now)
		return
	}
	reply, execErr := s.executeOp(op)
	if execErr != nil {
		s.markOpFailed(opID, execErr.Error())
		s.enqueueReplyAndDone(eventID, "操作执行失败："+execErr.Error()+"\n请在网页核对。", now)
		return
	}
	s.db.Exec(`UPDATE pending_ops SET updated_at=? WHERE id=?`, now, opID)
	s.enqueueReplyAndDone(eventID, reply, now)
}

// executeOp 在事务外执行已确认的写操作。
func (s *Store) executeOp(op parsing.PendingOp) (string, error) {
	switch op.Type {
	case "void":
		t, err := s.ledger.GetTxBySeq(op.Seq)
		if err != nil {
			return "", fmt.Errorf("#%d 不存在", op.Seq)
		}
		if t.Status == ledger.Void {
			return "", fmt.Errorf("#%d 已经撤销过了", op.Seq)
		}
		if err := s.ledger.VoidTx(t.ID); err != nil {
			return "", err
		}
		return fmt.Sprintf("已撤销 #%d，统计已更新。", op.Seq), nil

	case "edit":
		t, err := s.ledger.GetTxBySeq(op.Seq)
		if err != nil {
			return "", fmt.Errorf("#%d 不存在", op.Seq)
		}
		if t.Status == ledger.Void {
			return "", fmt.Errorf("#%d 已经撤销过了，不能修改", op.Seq)
		}
		in := ledger.TxnInput{
			Direction:     t.Direction,
			AmountCents:   t.AmountCents,
			CategoryID:    t.CategoryID,
			PaymentMethod: t.PaymentMethod,
			Note:          t.Note,
			TxnDate:       t.TxnDate,
			TxnTime:       t.TxnTime,
			Source:        "wechat",
		}
		e := op.Edit
		if e == nil {
			return "", fmt.Errorf("修改内容为空")
		}
		switch {
		case op.EditAmountCents > 0:
			in.AmountCents = op.EditAmountCents
		case e.Computed:
			return "", fmt.Errorf("算账修改缺少确认金额，请重新发起修改")
		case e.AmountEvidence != "":
			// 兼容升级前已保存的普通改账操作。
			c, err := ledger.ParseInputCents(e.AmountEvidence)
			if err != nil {
				return "", fmt.Errorf("金额 %q 无法解析", e.AmountEvidence)
			}
			in.AmountCents = c
		}
		if e.DirectionHint == "income" || e.DirectionHint == "expense" {
			in.Direction = ledger.Direction(e.DirectionHint)
		}
		if e.CategoryHint != "" {
			dir := in.Direction
			if c, err := s.ledger.FindCategoryByName(dir, e.CategoryHint); err == nil && c != nil {
				in.CategoryID = &c.ID
			}
		}
		if e.Note != "" {
			in.Note = e.Note
		}
		if e.TimeExpression != "" {
			if hit, ok := parsing.FindDate(e.TimeExpression, tz.Now()); ok {
				in.TxnDate = hit.Date
			}
		}
		nt, err := s.ledger.UpdateTx(t.ID, in)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("已修改 #%d：%s %s %s 元（%s）", op.Seq, nt.TxnDate, nt.Note, ledger.FormatCents(nt.AmountCents), nt.CategoryName), nil

	case "record":
		var added []addedTx
		today := tz.TodayString()
		for _, e := range op.Entries {
			// 分类提示与日期在确认流中保持与裁决一致（不静默落待分类/今天）
			var catID any
			if e.CategoryHint != "" {
				if c, err := s.ledger.FindCategoryByName(ledger.Direction(e.Direction), e.CategoryHint); err == nil && c != nil {
					catID = c.ID
				}
			}
			txnDate := today
			if e.Date != "" {
				txnDate = e.Date
			}
			created, err := s.ledger.CreateTx(ledger.TxnInput{
				Direction:     ledger.Direction(e.Direction),
				AmountCents:   e.AmountCents,
				CategoryID:    catIDPtr(catID),
				PaymentMethod: e.PaymentHint,
				Note:          e.Note,
				TxnDate:       txnDate,
				Source:        "wechat",
			})
			if err != nil {
				return "", err
			}
			added = append(added, addedTx{seq: created.Seq, note: e.Note, cat: created.CategoryName, cents: e.AmountCents, date: today, income: e.Direction == "income"})
		}
		return composeRecordReply(added, today), nil
	}
	return "", fmt.Errorf("未知操作类型 %q", op.Type)
}

// markOpFailed 把 pending op 置 failed（网页可见）。
func (s *Store) markOpFailed(opID int64, reason string) {
	s.db.Exec(`UPDATE pending_ops SET status='failed', updated_at=? WHERE id=?`,
		time.Now().UTC().Format(time.RFC3339), opID)
	_ = reason
}

// enqueueReplyAndDone 事务外补录回执（确认流专用）：回执入队 + 事件 done。
func (s *Store) enqueueReplyAndDone(eventID int64, replyText, now string) {
	if _, err := s.db.Exec(
		`INSERT INTO outbound_replies (inbound_event_id, content, status, attempts, created_at)
		 VALUES (?, ?, 'queued', 0, ?)`, eventID, replyText, now,
	); err != nil {
		log.Printf("inbox: 确认回执入队失败 ev=%d: %v", eventID, err)
	}
	s.db.Exec(`UPDATE inbound_events SET status='done' WHERE id=?`, eventID)
}

// RunPendingOpSweep 每小时把超过 30 分钟的 pending op 置 expired。
func (s *Store) RunPendingOpSweep(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
		cut := time.Now().UTC().Add(-30 * time.Minute).Format(time.RFC3339)
		s.db.Exec(`UPDATE pending_ops SET status='expired', updated_at=? WHERE status='pending' AND created_at < ?`, cut, cut)
	}
}

// commitReplyAndDone 在事务C内：回执入队 + 事件 done。
// 失败必须让调用方回滚重试：吞掉错误 = 回执永久丢失。
func commitReplyAndDone(tx *sql.Tx, eventID int64, replyText, now string) error {
	if _, err := tx.Exec(
		`INSERT INTO outbound_replies (inbound_event_id, content, status, attempts, created_at)
		 VALUES (?, ?, 'queued', 0, ?)`, eventID, replyText, now,
	); err != nil {
		return fmt.Errorf("回执入队失败 ev=%d: %w", eventID, err)
	}
	if _, err := tx.Exec(`UPDATE inbound_events SET status='done' WHERE id=?`, eventID); err != nil {
		return fmt.Errorf("事件置done失败 ev=%d: %w", eventID, err)
	}
	return nil
}

// appendBigTxNoticeTx 事务C内：本次入账含 ≥ 阈值金额时，在回执尾部追加
// 「这是本月第 N 笔 ≥X 元大额」。N 含本次（先插入后查询，见调用点顺序）。
// settings 未配置用默认 100 元；查询失败静默返回原文（提醒不阻断入账）。
func (s *Store) appendBigTxNoticeTx(tx *sql.Tx, added []addedTx, today, replyText string) string {
	bigDefault := int64(10000) // 100.00 元
	threshold := s.settings.Int("stats.big_amount_cents", bigDefault)
	if threshold <= 0 {
		threshold = bigDefault
	}
	maxCents := int64(0)
	for _, a := range added {
		if !a.income && a.cents > maxCents {
			maxCents = a.cents
		}
	}
	if maxCents < threshold {
		return replyText
	}
	monthStart := today[:7] + "-01"
	var n int64
	if err := tx.QueryRow(
		`SELECT COUNT(*) FROM transactions
		 WHERE status='active' AND direction='expense' AND amount_cents >= ?
		   AND txn_date >= ? AND txn_date < date(?, '+1 month')`,
		threshold, monthStart, monthStart,
	).Scan(&n); err != nil || n == 0 {
		return replyText
	}
	return fmt.Sprintf("%s\n（这是本月第 %d 笔 ≥%s 元大额）", replyText, n, ledger.FormatCents(threshold))
}

// saveDraft 保存待确认草稿（事务C内）。
func saveDraft(tx *sql.Tx, eventID int64, rawText string, draft parsing.Draft, now string) {
	var no int64
	if err := tx.QueryRow(`SELECT COALESCE(MAX(draft_no),0)+1 FROM pending_drafts`).Scan(&no); err != nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"text": rawText, "clarify": draft.Clarify, "kind": draft.Kind,
	})
	if _, err := tx.Exec(
		`INSERT INTO pending_drafts (draft_no, inbound_event_id, payload, status, reply_status, created_at, updated_at)
		 VALUES (?,?,?, 'open', 'pending', ?, ?)`, no, eventID, string(payload), now, now,
	); err != nil {
		log.Printf("inbox: 草稿保存失败 ev=%d: %v", eventID, err)
	}
}

// categoryID 把分类提示转为 id 与名称（不存在则 NULL=待分类）。
// 方向严格匹配：防止 income 流水挂到 expense 分类（与 ledger.validateCategory 同语义）。
func (s *Store) categoryID(tx *sql.Tx, direction, hint string) (any, string, error) {
	if hint == "" {
		return nil, "", nil
	}
	var id int64
	var name string
	err := tx.QueryRow(
		`SELECT id, name FROM categories WHERE name=? AND enabled=1 AND direction=? LIMIT 1`,
		hint, direction,
	).Scan(&id, &name)
	if err == sql.ErrNoRows {
		return nil, "", nil // 归待分类
	}
	if err != nil {
		return nil, "", err
	}
	return id, name, nil
}

// addedTx 是回执组装所需的入账摘要。
type addedTx struct {
	seq    int64
	note   string
	cat    string
	cents  int64
	date   string
	income bool
}

// catIDPtr 把分类查询结果转为 TxnInput 的指针形态（0 值/未命中 = nil 待分类）。
func catIDPtr(v any) *int64 {
	switch id := v.(type) {
	case int64:
		if id > 0 {
			return &id
		}
	case int:
		if id > 0 {
			p := int64(id)
			return &p
		}
	}
	return nil
}

// composeRecordReply 生成入账回执（方案C，微信 Markdown 渲染）：加粗标题 +
// 列表项，编号与金额加粗，跨日带日期；撤销提示一行收尾。
// 备注/分类等用户原文经 parsing.EscapeMD 转义后回显，防止 * _ 等被微信当格式标记。
func composeRecordReply(added []addedTx, today string) string {
	item := func(a addedTx) string {
		name := a.note
		if name == "" {
			name = a.cat
		}
		amt := ledger.FormatCents(a.cents)
		if a.income {
			amt = "+" + amt
		}
		var b strings.Builder
		fmt.Fprintf(&b, "#%d ", a.seq)
		if name != "" && name != "待分类" {
			fmt.Fprintf(&b, "%s ", parsing.EscapeMD(name))
		}
		fmt.Fprintf(&b, "**%s 元**", amt)
		if a.cat != "" && a.cat != "待分类" {
			fmt.Fprintf(&b, "（%s）", parsing.EscapeMD(a.cat))
		}
		if a.date != "" && a.date != today {
			if t, err := tz.ParseDate(a.date); err == nil {
				fmt.Fprintf(&b, "，%d月%d日", int(t.Month()), t.Day())
			}
		}
		return b.String()
	}
	var b strings.Builder
	if len(added) == 1 {
		fmt.Fprintf(&b, "**已记账 #%d**\n- %s", added[0].seq, item(added[0]))
		fmt.Fprintf(&b, "\n回复「撤销 #%d」可撤销", added[0].seq)
	} else {
		fmt.Fprintf(&b, "**已记账 %d 笔**", len(added))
		for _, a := range added {
			fmt.Fprintf(&b, "\n- %s", item(a))
		}
		fmt.Fprintf(&b, "\n回复「撤销 #编号」可逐笔撤销")
	}
	return b.String()
}

// retryOrFail 解析失败退避重试（10s/60s）；≥3 置 failed（网页可见）。
func (s *Store) retryOrFail(eventID int64, retries int, reason string) {
	retries++
	if retries >= 3 {
		_, err := s.db.Exec(
			`UPDATE inbound_events SET status='failed', fail_reason=?, retries=? WHERE id=?`,
			reason, retries, eventID,
		)
		if err != nil {
			log.Printf("inbox: 置failed失败 ev=%d: %v", eventID, err)
		}
		return
	}
	// 退避梯度：第1次失败 10s，第2次 60s
	delay := map[int]int{1: 10, 2: 60}[retries]
	next := time.Now().UTC().Add(time.Duration(delay) * time.Second).Format(time.RFC3339)
	_, err := s.db.Exec(
		`UPDATE inbound_events SET status='received', retries=?, fail_reason=?, next_retry_at=? WHERE id=?`,
		retries, reason, next, eventID,
	)
	if err != nil {
		log.Printf("inbox: 重试复位失败 ev=%d: %v", eventID, err)
	}
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// ErrSessionLost 表示渠道会话失效：回执冻结（不计 attempts），恢复后自动续跑。
var ErrSessionLost = fmt.Errorf("渠道会话失效，回执已冻结等待恢复")

// RunReplyWorker 回执 worker（事务D）：发送在事务外，状态更新短事务。
func (s *Store) RunReplyWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(700 * time.Millisecond):
		}
		// 取到期回执（JOIN 事件拿发送对象与 context_token）
		var id int64
		var toUser, ctxToken, content string
		err := s.db.QueryRowContext(ctx,
			`SELECT r.id, e.sender_openid, COALESCE(e.context_token,''), r.content
			 FROM outbound_replies r JOIN inbound_events e ON e.id = r.inbound_event_id
			 WHERE r.status='queued' AND (r.next_retry_at IS NULL OR r.next_retry_at <= ?)
			 ORDER BY r.created_at LIMIT 1`,
			time.Now().UTC().Format(time.RFC3339),
		).Scan(&id, &toUser, &ctxToken, &content)
		if err != nil {
			continue
		}
		sendErr := s.SendReply(ctx, toUser, ctxToken, content)
		now := time.Now().UTC().Format(time.RFC3339)
		if sendErr == nil {
			s.db.Exec(`UPDATE outbound_replies SET status='sent', sent_at=? WHERE id=?`, now, id)
			continue
		}
		// 渠道失效：冻结（不烧 attempts），渠道恢复后继续投递
		if errors.Is(sendErr, ErrSessionLost) {
			s.db.Exec(`UPDATE outbound_replies SET next_retry_at=?, last_error=? WHERE id=?`,
				time.Now().UTC().Add(30*time.Second).Format(time.RFC3339), sendErr.Error(), id)
			continue
		}
		// 退避重试：5s/30s/5m；attempts≥4 放弃
		var attempts int
		s.db.QueryRow(`SELECT attempts FROM outbound_replies WHERE id=?`, id).Scan(&attempts)
		attempts++
		if attempts >= 4 {
			s.db.Exec(`UPDATE outbound_replies SET status='failed', attempts=?, last_error=? WHERE id=?`,
				attempts, sendErr.Error(), id)
			continue
		}
		delay := map[int]int{1: 5, 2: 30, 3: 300}[attempts]
		next := time.Now().UTC().Add(time.Duration(delay) * time.Second).Format(time.RFC3339)
		s.db.Exec(`UPDATE outbound_replies SET attempts=?, next_retry_at=?, last_error=? WHERE id=?`,
			attempts, next, sendErr.Error(), id)
	}
}

// PendingCount 返回待处理数量（网页 overview 用）。
func (s *Store) PendingCount() (events int64, drafts int64, replies int64, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*) FROM inbound_events WHERE status IN ('received','processing')`).Scan(&events)
	if err != nil {
		return
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM pending_drafts WHERE status='open'`).Scan(&drafts)
	if err != nil {
		return
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM outbound_replies WHERE status='queued'`).Scan(&replies)
	return
}

// RunRetentionSweep 每小时执行一次保留期清理（原文/回执记录）。
// settings 键 retention.raw_days / retention.reply_days 控制天数。
func (s *Store) RunRetentionSweep(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
		rawDays := s.settings.Int("retention.raw_days", 14)
		replyDays := s.settings.Int("retention.reply_days", 7)
		rawCut := time.Now().UTC().AddDate(0, 0, -int(rawDays)).Format(time.RFC3339)
		replyCut := time.Now().UTC().AddDate(0, 0, -int(replyDays)).Format(time.RFC3339)
		// 仅清理已完成事件的原文（received/processing 保留供重试）
		r1, err := s.db.Exec(
			`UPDATE inbound_events SET raw_text=NULL
			 WHERE status IN ('done','failed') AND created_at < ? AND raw_text IS NOT NULL`, rawCut)
		if err != nil {
			log.Printf("retention: 原文清理失败: %v", err)
		}
		// 清理已发送/已放弃的回执记录（保留 failed 供网页排查，窗口内保留）
		r2, err := s.db.Exec(
			`DELETE FROM outbound_replies WHERE status='sent' AND sent_at < ?`, replyCut)
		if err != nil {
			log.Printf("retention: 回执清理失败: %v", err)
		}
		if r1 != nil {
			if n, _ := r1.RowsAffected(); n > 0 {
				log.Printf("retention: 清理原文 %d 条", n)
			}
		}
		if r2 != nil {
			if n, _ := r2.RowsAffected(); n > 0 {
				log.Printf("retention: 清理回执 %d 条", n)
			}
		}
	}
}

// LastEventAt 最后一条入站事件时间。
func (s *Store) LastEventAt() *time.Time {
	var ts sql.NullString
	if err := s.db.QueryRow(
		`SELECT MAX(received_at) FROM inbound_events`).Scan(&ts); err != nil || !ts.Valid {
		return nil
	}
	t, err := time.Parse(time.RFC3339, ts.String)
	if err != nil {
		return nil
	}
	return &t
}
