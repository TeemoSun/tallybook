package inbox

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing"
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
	// 评审 high#1 的回归测试：撤销分支在事务C 内不再嵌套调 ledger
	h := newHarness(t)
	h.ingestAndWait(t, "午饭 28.5") // #1
	h.ingestAndWait(t, "撤销 #1")
	var status string
	if err := h.db.QueryRow(
		`SELECT status FROM transactions WHERE seq=1`).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "void" {
		t.Fatalf("status = %s, want void", status)
	}
	h.drainReplies()
	if len(h.replies) != 2 || !strings.Contains(h.replies[1], "已撤销") {
		t.Fatalf("replies = %v", h.replies)
	}
}

func TestWorkerVoidUnknownSeq(t *testing.T) {
	h := newHarness(t)
	h.ingestAndWait(t, "撤销 #99")
	h.drainReplies()
	if len(h.replies) != 1 || !strings.Contains(h.replies[0], "没有找到") {
		t.Fatalf("replies = %v", h.replies)
	}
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
