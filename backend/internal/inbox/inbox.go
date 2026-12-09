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
	// OnChannelLost 在 -14/401 等会话失效时通知装配层（更新渠道状态显示）。
	OnChannelLost func(reason string)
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
func (s *Store) handleEvent(ctx context.Context, eventID int64, text, sender, ctxToken string, retries int) {
	draft, err := s.pipeline.ParseMessage(ctx, text, time.Now())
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
		if err := commitReplyAndDone(tx, eventID, replyText, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}

	case "clarify", "plan", "refund_or_transfer", "out_of_scope":
		// 非入账裁决：文本回执；clarify 同时保留待确认草稿
		if draft.Kind == "clarify" {
			saveDraft(tx, eventID, text, draft, now)
		}
		if err := commitReplyAndDone(tx, eventID, replyText, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}

	case "query":
		commitReplyAndDone(tx, eventID, draft.StatsReply, now)

	case "void":
		// 撤销在事务C 内直接执行：ledger 方法走同一 *sql.DB（MaxOpenConns=1），
		// 事务持有期间再查询会永久死锁。
		var status string
		err := tx.QueryRowContext(ctx,
			`SELECT status FROM transactions WHERE seq = ?`, draft.Seq,
		).Scan(&status)
		switch {
		case err == sql.ErrNoRows:
			if err := commitReplyAndDone(tx, eventID, fmt.Sprintf("没有找到 #%d 这笔流水，请在网页核对。", draft.Seq), now); err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, err.Error())
				return
			}
		case err != nil:
			tx.Rollback()
			s.retryOrFail(eventID, retries, "撤销查询失败")
			return
		case status == string(ledger.Void):
			if err := commitReplyAndDone(tx, eventID, fmt.Sprintf("#%d 已经撤销过了。", draft.Seq), now); err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, err.Error())
				return
			}
		default:
			res, err := tx.ExecContext(ctx,
				`UPDATE transactions SET status='void', voided_at=?, updated_at=? WHERE seq=? AND status='active'`,
				now, now, draft.Seq)
			if err != nil {
				tx.Rollback()
				s.retryOrFail(eventID, retries, "撤销失败")
				return
			}
			if n, _ := res.RowsAffected(); n == 0 {
				if err := commitReplyAndDone(tx, eventID, fmt.Sprintf("撤销 #%d 失败，请稍后重试。", draft.Seq), now); err != nil {
					tx.Rollback()
					s.retryOrFail(eventID, retries, err.Error())
					return
				}
			} else {
				if err := commitReplyAndDone(tx, eventID, fmt.Sprintf("已撤销 #%d，统计已更新。", draft.Seq), now); err != nil {
					tx.Rollback()
					s.retryOrFail(eventID, retries, err.Error())
					return
				}
			}
		}

	case "bind":
		// 单用户应用：扫码绑定即完成身份建立；私聊再发"绑定 xxx"提示无需绑定
		commitReplyAndDone(tx, eventID, "本账本已通过网页扫码绑定，直接发记账消息即可。", now)

	case "reply":
		// 草稿金额补充：首版提示在网页补全（草稿补全走网页）
		commitReplyAndDone(tx, eventID, "金额补充请在网页「待确认」卡片中完成，保持编号一致。", now)

	default:
		if err := commitReplyAndDone(tx, eventID, replyText, now); err != nil {
			tx.Rollback()
			s.retryOrFail(eventID, retries, err.Error())
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("inbox: 事务C提交失败 ev=%d: %v", eventID, err)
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
		if sendErr == ErrSessionLost {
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
