package inbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing"
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
)

type harness struct {
	store   *Store
	ledger  *ledger.Service
	db      *sql.DB
	replies []string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st, err := settings.New(database)
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	ld := ledger.New(database)
	h := &harness{
		store:  NewStore(database, st, &parsing.Pipeline{Ledger: ld}, ld),
		ledger: ld,
		db:     database,
	}
	h.store.SendReply = func(_ context.Context, _, _, text string) error {
		h.replies = append(h.replies, text)
		return nil
	}
	return h
}

func (h *harness) ingestAndWait(t *testing.T, text string) {
	t.Helper()
	ok, err := h.store.Ingest(context.Background(), Inbound{
		Channel: "wechat", BotID: "b1", ConversationID: "c1",
		MessageID:    text + time.Now().Format("150405.000000000"),
		SenderOpenID: "user-1", ReceivedAt: time.Now(),
		Text: text, ContextToken: "ctx-1",
	})
	if err != nil || !ok {
		t.Fatalf("ingest: ok=%v err=%v", ok, err)
	}
	// 单次处理循环（同步驱动，不依赖 500ms tick）
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h.store.processOne(context.Background()) {
			// 事件处理完即返回
			var status string
			if err := h.db.QueryRow(
				`SELECT status FROM inbound_events WHERE raw_text=? ORDER BY id DESC LIMIT 1`, text,
			).Scan(&status); err == nil && status == "done" {
				return
			}
		} else {
			time.Sleep(20 * time.Millisecond)
		}
	}
	t.Fatalf("event not done within deadline: %q", text)
}

func TestWorkerRecordAndReply(t *testing.T) {
	h := newHarness(t)
	h.ingestAndWait(t, "午饭 28.5")
	var seq int64
	var cents int64
	if err := h.db.QueryRow(
		`SELECT seq, amount_cents FROM transactions WHERE source='wechat'`).Scan(&seq, &cents); err != nil {
		t.Fatalf("no transaction: %v", err)
	}
	if cents != 2850 || seq != 1 {
		t.Fatalf("seq=%d cents=%d", seq, cents)
	}
	// 回执已入队（事务C）；驱动一次回执发送（事务D）
	h.drainReplies()
	if len(h.replies) != 1 || !strings.Contains(h.replies[0], "#1") {
		t.Fatalf("replies = %v", h.replies)
	}
}

// drainReplies 手动消费全部 queued 回执（绕过 RunReplyWorker 的定时循环）。
func (h *harness) drainReplies() {
	for {
		var id int64
		var toUser, ctxToken, content string
		err := h.db.QueryRow(
			`SELECT r.id, e.sender_openid, COALESCE(e.context_token,''), r.content
			 FROM outbound_replies r JOIN inbound_events e ON e.id = r.inbound_event_id
			 WHERE r.status='queued' ORDER BY r.created_at LIMIT 1`,
		).Scan(&id, &toUser, &ctxToken, &content)
		if err != nil {
			return
		}
		sendErr := h.store.SendReply(context.Background(), toUser, ctxToken, content)
		now := time.Now().UTC().Format(time.RFC3339)
		if sendErr == nil {
			h.db.Exec(`UPDATE outbound_replies SET status='sent', sent_at=? WHERE id=?`, now, id)
		} else {
			h.db.Exec(`UPDATE outbound_replies SET status='failed', last_error=? WHERE id=?`, sendErr.Error(), id)
		}
	}
}

func TestWorkerVoidNoDeadlock(t *testing.T) {
	// 评审 high#1 的回归测试：撤销现在走确认流（pending_ops → 确认 → 事务外执行），
	// 事务持有期间不再嵌套调 ledger（原死锁场景天然消失，测试仍保留看门）
	h := newHarness(t)
	h.ingestAndWait(t, "午饭 28.5") // #1
	h.ingestAndWait(t, "撤销 #1")   // → pending op
	var status string
	if err := h.db.QueryRow(
		`SELECT status FROM transactions WHERE seq=1`).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "active" {
		t.Fatalf("确认前 status = %s, want active", status)
	}
	h.drainReplies()
	// 确认执行
	h.ingestAndWait(t, "确认")
	if err := h.db.QueryRow(
		`SELECT status FROM transactions WHERE seq=1`).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "void" {
		t.Fatalf("确认后 status = %s, want void", status)
	}
	h.drainReplies()
	if len(h.replies) < 2 || !strings.Contains(h.replies[len(h.replies)-1], "已撤销") {
		t.Fatalf("replies = %v", h.replies)
	}
}

func TestWorkerVoidCancel(t *testing.T) {
	h := newHarness(t)
	h.ingestAndWait(t, "午饭 28.5") // #1
	h.ingestAndWait(t, "撤销 #1")
	h.drainReplies()
	h.ingestAndWait(t, "取消")
	h.drainReplies()
	var status string
	if err := h.db.QueryRow(
		`SELECT status FROM transactions WHERE seq=1`).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "active" {
		t.Fatalf("取消后 status = %s, want active", status)
	}
	if !strings.Contains(h.replies[len(h.replies)-1], "已取消") {
		t.Fatalf("replies = %v", h.replies)
	}
}

func TestWorkerVoidUnknownSeq(t *testing.T) {
	// 编号不存在：pending op 仍落库（模型/本地都不查库），确认时才报不存在
	h := newHarness(t)
	h.ingestAndWait(t, "撤销 #99")
	h.drainReplies()
	if len(h.replies) != 1 || !strings.Contains(h.replies[0], "撤销 #99") {
		t.Fatalf("replies = %v", h.replies)
	}
	h.ingestAndWait(t, "确认")
	h.drainReplies()
	if !strings.Contains(h.replies[len(h.replies)-1], "不存在") {
		t.Fatalf("确认执行 replies = %v", h.replies)
	}
}

// 没有待确认操作时回「确认」：不应误执行任何东西。
func TestConfirmWithNoPendingOp(t *testing.T) {
	h := newHarness(t)
	h.ingestAndWait(t, "确认")
	h.drainReplies()
	if len(h.replies) != 1 || !strings.Contains(h.replies[0], "没有待确认") {
		t.Fatalf("replies = %v", h.replies)
	}
	var n int64
	h.db.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&n)
	if n != 0 {
		t.Fatalf("误产生流水 %d 笔", n)
	}
}

// 算账条目：必须转待确认（pending_ops），确认后才入账。
func TestComputedRecordNeedsConfirm(t *testing.T) {
	h := newHarness(t)
	// 本地兜底不会产生 computed；直接注入 pending op 模拟模型算账裁决
	op := &parsing.PendingOp{
		Type:    "record",
		Entries: []parsing.Entry{{AmountCents: 750, Direction: "expense", Note: "三瓶水", MathNote: "3瓶×2.5元=7.5元"}},
		Summary: "以下记账待你确认（共 1 笔）：\n- 支出 三瓶水 **7.50 元**（3瓶×2.5元=7.5元）",
	}
	h.ingestAndWait(t, "买三瓶水 2.5一瓶")
	h.drainReplies()
	// 直接落一个 pending op 并确认执行（模拟模型裁决后的确认流）
	tx, err := h.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	opNo, err := h.store.savePendingOpTx(tx, 1, op, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if opNo != 1 {
		t.Fatalf("opNo = %d", opNo)
	}
	tx.Commit()
	h.ingestAndWait(t, "确认")
	h.drainReplies()
	var cents int64
	var seq int64
	if err := h.db.QueryRow(
		`SELECT seq, amount_cents FROM transactions WHERE note='三瓶水'`).Scan(&seq, &cents); err != nil {
		t.Fatalf("computed record not created: %v", err)
	}
	if cents != 750 || seq < 1 {
		t.Fatalf("seq=%d cents=%d", seq, cents)
	}
}

func TestHelpOnlyReplies(t *testing.T) {
	h := newHarness(t)
	h.ingestAndWait(t, "帮助")
	h.drainReplies()
	if len(h.replies) != 1 || !strings.Contains(h.replies[0], "微信记账用法") {
		t.Fatalf("replies = %v", h.replies)
	}
	var total int
	if err := h.db.QueryRow(`SELECT (SELECT COUNT(*) FROM transactions) +
		(SELECT COUNT(*) FROM pending_ops) + (SELECT COUNT(*) FROM pending_drafts)`).Scan(&total); err != nil || total != 0 {
		t.Fatalf("total=%d err=%v, help must only reply", total, err)
	}
}

func TestComputedEditNeedsConfirm(t *testing.T) {
	h := newHarness(t)
	h.ingestAndWait(t, "买水 10 元")
	h.drainReplies()
	edit := llm.Result{Intent: "edit", Seq: 1, Edit: &llm.EditField{
		Computed: true, AmountEvidence: "2.5 元", MathNote: "3瓶×2.5元=7.5元",
	}}
	content, err := json.Marshal(edit)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": string(content)}}},
		})
	}))
	defer server.Close()
	client := llm.NewClient(llm.Config{BaseURL: server.URL, APIKey: "test", Model: "test", Timeout: time.Second})
	h.store.pipeline.ClientFor = func() *llm.Client { return client }

	assertAmount := func(want int64) {
		t.Helper()
		tx, err := h.ledger.GetTxBySeq(1)
		if err != nil || tx.AmountCents != want {
			t.Fatalf("transaction=%+v err=%v, want %d cents", tx, err, want)
		}
	}
	const message = "把 #1 的金额改成 3 瓶水，每瓶 2.5 元"
	h.ingestAndWait(t, message)
	h.drainReplies()
	if len(h.replies) != 2 || !strings.Contains(h.replies[1], "金额→7.50 元（3瓶×2.5元=7.5元）") {
		t.Fatalf("replies = %v", h.replies)
	}
	assertAmount(1000)
	h.ingestAndWait(t, "取消 #O1")
	assertAmount(1000)
	h.ingestAndWait(t, message)
	h.ingestAndWait(t, "确认 #O2")
	assertAmount(750)
}

// 回执改微信 Markdown（方案C）后的回归：编号行加粗 + 列表项 + 金额加粗；
// 用户原文（备注）必须经 EscapeMD，* 不许裸奔（真机实测会被渲染成斜体吞字）。
func TestRecordReplyMarkdownFormat(t *testing.T) {
	h := newHarness(t)
	h.ingestAndWait(t, "买a*b_线 28.5")
	h.drainReplies()
	if len(h.replies) != 1 {
		t.Fatalf("replies = %v", h.replies)
	}
	r := h.replies[0]
	for _, want := range []string{"**已记账 #1**", "- ", "**28.50 元**", `a\*b\_线`} {
		if !strings.Contains(r, want) {
			t.Fatalf("回执缺 %q: %q", want, r)
		}
	}
}

// 大额入账提醒：≥阈值（默认 100 元）的支出入账后，回执尾部追加本月第 N 笔计数；
// 小额与收入不触发；settings 改阈值后生效。
func TestBigTxNotice(t *testing.T) {
	h := newHarness(t)
	// 300 元支出：超过默认阈值
	h.ingestAndWait(t, "买了个耳机 300")
	h.drainReplies()
	if len(h.replies) != 1 || !strings.Contains(h.replies[0], "本月第 1 笔 ≥100.00 元大额") {
		t.Fatalf("replies = %v", h.replies)
	}
	// 200 元：第 2 笔
	h.ingestAndWait(t, "饭钱 200")
	h.drainReplies()
	if len(h.replies) != 2 || !strings.Contains(h.replies[1], "本月第 2 笔") {
		t.Fatalf("replies = %v", h.replies)
	}
	// 50 元：不触发
	h.ingestAndWait(t, "水 50")
	h.drainReplies()
	if len(h.replies) != 3 || strings.Contains(h.replies[2], "大额") {
		t.Fatalf("小额不应触发: %v", h.replies[2])
	}
	// 收入大额不触发（口径仅支出）
	h.ingestAndWait(t, "收到工资 8000")
	h.drainReplies()
	if len(h.replies) != 4 || strings.Contains(h.replies[3], "大额") {
		t.Fatalf("收入不应触发: %v", h.replies[3])
	}
	// 提高阈值到 500 元 → 原有记录都不再算大额
	if err := h.store.settings.Update(map[string]string{"stats.big_amount_cents": "50000"}); err != nil {
		t.Fatalf("put: %v", err)
	}
	h.ingestAndWait(t, "充电器 150")
	h.drainReplies()
	if len(h.replies) != 5 || strings.Contains(h.replies[4], "大额") {
		t.Fatalf("阈值调整后 150 元不应触发: %v", h.replies[4])
	}
}

func TestIngestIdempotent(t *testing.T) {
	h := newHarness(t)
	in := Inbound{Channel: "wechat", BotID: "b", ConversationID: "c",
		MessageID: "m-1", SenderOpenID: "u", ReceivedAt: time.Now(), Text: "午饭 30"}
	ok1, err := h.store.Ingest(context.Background(), in)
	ok2, _ := h.store.Ingest(context.Background(), in)
	if !ok1 || ok2 || err != nil {
		t.Fatalf("ok1=%v ok2=%v err=%v", ok1, ok2, err)
	}
}
