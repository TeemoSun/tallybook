package parsing

import (
	"context"
	"testing"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
)

var anchor = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func TestPipelineLocalPaths(t *testing.T) {
	p := &Pipeline{} // 无 Ledger、无模型：只验证本地层

	cases := []struct {
		in   string
		kind string
	}{
		{"本月花了多少", "query"},
		{"撤销 #128", "void"},
		{"绑定 654321", "bind"},
		{"32", "reply"},
		{"#D12 32", "reply"},
		{"午饭 28.5", "record"},
		{"咖啡 18，打车 22", "record"},
		{"午饭加咖啡一共 35", "record"},
		{"昨天买了双鞋 329", "record"},
		{"收到工资 6500", "record"},
		{"明天打算买键盘，预算 299", "plan"},
		{"昨天那单退款 39", "refund_or_transfer"},
		{"转给张三 500", "refund_or_transfer"},
	}
	for _, c := range cases {
		d, err := p.ParseMessage(context.Background(), c.in, anchor)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if d.Kind != c.kind {
			t.Errorf("%q kind = %s, want %s (clarify=%q)", c.in, d.Kind, c.kind, d.Clarify)
		}
	}
}

func TestPipelineClarifyOnAmbiguity(t *testing.T) {
	p := &Pipeline{}
	d, err := p.ParseMessage(context.Background(), "买了两瓶水，3元", anchor)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if d.Kind != "clarify" {
		t.Fatalf("kind = %s, want clarify", d.Kind)
	}
	if d.Clarify == "" || !contains(d.Clarify, "总价") {
		t.Fatalf("clarify = %q", d.Clarify)
	}
	// 缺金额
	d, err = p.ParseMessage(context.Background(), "中午吃了饭", anchor)
	if err != nil || d.Kind != "clarify" {
		t.Fatalf("missing amount: kind=%s err=%v", d.Kind, err)
	}
}

func TestPipelineMultiEntryAmounts(t *testing.T) {
	p := &Pipeline{}
	d, _ := p.ParseMessage(context.Background(), "咖啡 18，打车 22", anchor)
	if d.Kind != "record" || len(d.Entries) != 2 {
		t.Fatalf("kind=%s entries=%d", d.Kind, len(d.Entries))
	}
	if d.Entries[0].AmountCents != 1800 || d.Entries[1].AmountCents != 2200 {
		t.Fatalf("amounts = %d, %d", d.Entries[0].AmountCents, d.Entries[1].AmountCents)
	}
	// 合计
	d, _ = p.ParseMessage(context.Background(), "午饭加咖啡一共 35", anchor)
	if d.Kind != "record" || len(d.Entries) != 1 || d.Entries[0].AmountCents != 3500 {
		t.Fatalf("total: kind=%s entries=%+v", d.Kind, d.Entries)
	}
	if len(d.TotalOf) != 2 {
		t.Fatalf("totalOf = %v", d.TotalOf)
	}
}

func TestPipelineEvidenceTamperRejected(t *testing.T) {
	// 模型返回的 evidence 不是原文子串 → 必须澄清而非入账
	client := llm.NewClient(llm.Config{
		BaseURL: "http://127.0.0.1:1", APIKey: "x", Model: "m", Effort: "off", Timeout: time.Second,
	})
	_ = client
	// 直接测 evidenceToCents 复核逻辑
	if _, err := evidenceToCents("午饭 28.5", "999"); err == nil {
		t.Fatal("non-substring evidence must be rejected")
	}
	if _, err := evidenceToCents("午饭 28.5", "28.5"); err != nil {
		t.Fatalf("valid evidence rejected: %v", err)
	}
}

func TestRecordReplyText(t *testing.T) {
	got := recordReplyText([]Entry{
		{AmountCents: 2850, Direction: "expense", Note: "午饭"},
	}, nil)
	if !contains(got, "28.50") || !contains(got, "午饭") {
		t.Fatalf("reply = %q", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
