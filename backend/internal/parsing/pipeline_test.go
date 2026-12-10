package parsing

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
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

var anchor = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func TestPipelineLocalPaths(t *testing.T) {
	p := &Pipeline{} // 无 Ledger、无模型：只验证本地兜底层

	cases := []struct {
		in   string
		kind string
	}{
		// 模型未配置时的兜底：查询/纯金额走本地启发式
		{"本月花了多少", "query"},
		{"撤销 #128", "void"},
		{"32", "reply"},
		{"#D12 32", "reply"},
		{"午饭 28.5", "record"},
		{"咖啡 18，打车 22", "record"},
		{"午饭加咖啡一共 35", "record"},
		{"昨天买了双鞋 329", "record"},
		{"收到工资 6500", "record"},
		// plan 意图已删：计划/预算归 out_of_scope 提示（本地兜底正则命中计划词）
		{"明天打算买键盘，预算 299", "out_of_scope"},
		// refund_or_transfer 意图已删：转账/还款/退款按收支入账（本地兜底暂提示，模型在位时入账）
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

// 模型在位时：查询与纯金额一律由模型裁决，L1 只留撤销/绑定。
func TestPipelineModelDecidesQueryAndReply(t *testing.T) {
	// 「12月花了多少」带数字，旧 L1 正则会误判成记账；模型裁决为 query+month
	p := &Pipeline{
		ClientFor: func() *llm.Client {
			return stubModelServer(t, `{"intent":"query","month":"2026-12","items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		},
	}
	d, err := p.ParseMessage(context.Background(), "12月花了多少", anchor)
	if err != nil || d.Kind != "query" || d.Month != "2026-12" {
		t.Fatalf("kind=%s month=%q err=%v clarify=%q", d.Kind, d.Month, err, d.Clarify)
	}
	// 模型把「把 #5 改成 35」裁决为 edit → 转待确认（写操作拦截）
	p2 := &Pipeline{ClientFor: func() *llm.Client {
		return stubModelServer(t, `{"intent":"edit","seq":5,"edit":{"amount_evidence":"35","note":"","category_hint":"","direction_hint":"","payment_hint":"","time_expression":""},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
	}}
	d, err = p2.ParseMessage(context.Background(), "把 #5 改成 35", anchor)
	if err != nil || d.Kind != "edit" || d.PendingOp == nil || d.PendingOp.Seq != 5 || d.PendingOp.EditAmountCents != 3500 {
		t.Fatalf("edit: kind=%s op=%+v err=%v", d.Kind, d.PendingOp, err)
	}
	// 模型把「转给张三 500」裁决为 record+转账分类（新语义：按支出入账）
	p3 := &Pipeline{ClientFor: func() *llm.Client {
		return stubModelServer(t, `{"intent":"record","items":[{"amount_evidence":"500","direction_hint":"expense","category_hint":"转账","payment_hint":"","time_expression":"","note":"张三","computed":false,"math_note":""}],"total_group":null,"clarify":null,"scope_note":null}`)
	}}
	d, err = p3.ParseMessage(context.Background(), "转给张三 500", anchor)
	if err != nil || d.Kind != "record" || len(d.Entries) != 1 {
		t.Fatalf("transfer record: kind=%s entries=%v err=%v", d.Kind, d.Entries, err)
	}
	if d.Entries[0].CategoryHint != "转账" {
		t.Fatalf("category = %q, want 转账", d.Entries[0].CategoryHint)
	}
	// 模型算账裁决：computed → 转待确认（不入库）
	p4 := &Pipeline{ClientFor: func() *llm.Client {
		return stubModelServer(t, `{"intent":"record","items":[{"amount_evidence":"2.5","direction_hint":"expense","category_hint":"日用","payment_hint":"","time_expression":"","note":"三瓶水","computed":true,"math_note":"3瓶×2.5元=7.5元"}],"total_group":null,"clarify":null,"scope_note":null}`)
	}}
	d, err = p4.ParseMessage(context.Background(), "买三瓶水 2.5一瓶", anchor)
	if err != nil || d.Kind != "record" || d.PendingOp == nil || d.PendingOp.Type != "record" {
		t.Fatalf("computed: kind=%s op=%+v err=%v", d.Kind, d.PendingOp, err)
	}
	if len(d.PendingOp.Entries) != 1 || d.PendingOp.Entries[0].AmountCents != 750 {
		t.Fatalf("computed entries = %+v", d.PendingOp.Entries)
	}
	// 模型给出的月份格式非法 → 澄清而非入账/报错
	p5 := &Pipeline{ClientFor: func() *llm.Client {
		return stubModelServer(t, `{"intent":"query","month":" December","items":[],"total_group":null,"clarify":null,"scope_note":null}`)
	}}
	d, err = p5.ParseMessage(context.Background(), "December的时候花了多少", anchor)
	if err != nil || d.Kind != "clarify" {
		t.Fatalf("bad month: kind=%s err=%v clarify=%q", d.Kind, err, d.Clarify)
	}
}

// 模型失败时的兜底回归：查询/纯金额降级本地启发式，记账降级本地解析。
func TestPipelineModelFailureFallback(t *testing.T) {
	p := &Pipeline{ClientFor: func() *llm.Client {
		return llm.NewClient(llm.Config{
			BaseURL: "http://127.0.0.1:1", APIKey: "x", Model: "m",
			Effort: "off", Timeout: 300 * time.Millisecond,
		})
	}}
	for _, c := range []struct{ in, kind string }{
		{"本月花了多少", "query"}, // 无 Ledger 也能出 query 裁决
		{"32", "reply"},
		{"午饭 28.5", "record"},
	} {
		d, err := p.ParseMessage(context.Background(), c.in, anchor)
		if err != nil || d.Kind != c.kind {
			t.Fatalf("%q: kind=%s err=%v (clarify=%q)", c.in, d.Kind, err, d.Clarify)
		}
	}
}

func TestPipelineStatsOrchestration(t *testing.T) {
	// 带真账本：验证统计口径复核与回执生成
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := ledger.New(database)
	mustAdd := func(dir ledger.Direction, cents int64, cat, date string) {
		t.Helper()
		var catID *int64
		if cat != "" {
			cats, _ := svc.ListCategories(dir, true)
			for _, c := range cats {
				if c.Name == cat {
					id := c.ID
					catID = &id
				}
			}
		}
		if _, err := svc.CreateTx(ledger.TxnInput{Direction: dir, AmountCents: cents,
			CategoryID: catID, TxnDate: date, Source: "manual"}); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	mustAdd(ledger.Expense, 1800, "餐饮", "2026-12-01")
	mustAdd(ledger.Expense, 2200, "交通", "2026-12-03")
	mustAdd(ledger.Income, 650000, "工资", "2026-12-06")

	stub := func(content string) *Pipeline {
		return &Pipeline{Ledger: svc, ClientFor: func() *llm.Client { return stubModelServer(t, content) }}
	}

	t.Run("年度口径", func(t *testing.T) {
		p := stub(`{"intent":"query","stats":{"period":"year","value":"2026","direction":"","include_categories":[],"exclude_categories":[]},"items":[],"total_group":null,"clarify":null,"scope_note":null,"note":"今年花得不少"}`)
		d, err := p.ParseMessage(context.Background(), "今年花了多少", anchor)
		if err != nil || d.Kind != "query" || d.Period != "year" {
			t.Fatalf("kind=%s period=%s err=%v clarify=%q", d.Kind, d.Period, err, d.Clarify)
		}
		for _, want := range []string{"**2026 年度账单**", "6500.00", "40.00"} {
			if !contains(d.ReplyText, want) {
				t.Errorf("reply 缺 %q: %q", want, d.ReplyText)
			}
		}
		if !contains(d.ReplyText, "今年花得不少") {
			t.Errorf("模型 note 未追加: %q", d.ReplyText)
		}
	})

	t.Run("自定义区间与方向", func(t *testing.T) {
		p := stub(`{"intent":"query","stats":{"period":"range","start_date":"2026-12-01","end_date":"2026-12-02","direction":"expense"},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		d, err := p.ParseMessage(context.Background(), "12月1号到2号支出多少", anchor)
		if err != nil || d.Kind != "query" {
			t.Fatalf("kind=%s err=%v clarify=%q", d.Kind, err, d.Clarify)
		}
		if !contains(d.ReplyText, "2026-12-01 ~ 2026-12-02") || !contains(d.ReplyText, "18.00") {
			t.Errorf("reply = %q", d.ReplyText)
		}
	})

	t.Run("分类包含", func(t *testing.T) {
		p := stub(`{"intent":"query","stats":{"period":"month","value":"2026-12","include_categories":["餐饮","交通"]},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		d, err := p.ParseMessage(context.Background(), "这个月餐饮和交通一共花了多少", anchor)
		if err != nil || d.Kind != "query" {
			t.Fatalf("kind=%s err=%v", d.Kind, err)
		}
		if !contains(d.ReplyText, "40.00") || !contains(d.ReplyText, "仅统计 餐饮、交通") {
			t.Errorf("reply = %q", d.ReplyText)
		}
	})

	t.Run("分类剔除", func(t *testing.T) {
		p := stub(`{"intent":"query","stats":{"period":"month","value":"2026-12","exclude_categories":["交通"]},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		d, err := p.ParseMessage(context.Background(), "这个月除了打车花了多少", anchor)
		if err != nil || d.Kind != "query" {
			t.Fatalf("kind=%s err=%v", d.Kind, err)
		}
		if !contains(d.ReplyText, "18.00") || !contains(d.ReplyText, "已剔除 交通") {
			t.Errorf("reply = %q", d.ReplyText)
		}
	})

	t.Run("不存在的分类转澄清", func(t *testing.T) {
		p := stub(`{"intent":"query","stats":{"period":"month","value":"2026-12","include_categories":["宠物"]},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		d, err := p.ParseMessage(context.Background(), "这个月宠物花了多少", anchor)
		if err != nil || d.Kind != "clarify" || !contains(d.Clarify, "宠物") {
			t.Fatalf("kind=%s clarify=%q err=%v", d.Kind, d.Clarify, err)
		}
	})

	t.Run("坏期间转澄清", func(t *testing.T) {
		p := stub(`{"intent":"query","stats":{"period":"quarter","value":"2026-Q9"},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		d, err := p.ParseMessage(context.Background(), "2026年Q9花了多少", anchor)
		if err != nil || d.Kind != "clarify" {
			t.Fatalf("kind=%s clarify=%q err=%v", d.Kind, d.Clarify, err)
		}
	})

	t.Run("坏区间转澄清", func(t *testing.T) {
		p := stub(`{"intent":"query","stats":{"period":"range","start_date":"2026-12-05","end_date":"2026-12-01"},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		d, err := p.ParseMessage(context.Background(), "12月5号到1号花了多少", anchor)
		if err != nil || d.Kind != "clarify" {
			t.Fatalf("kind=%s clarify=%q err=%v", d.Kind, d.Clarify, err)
		}
	})

	t.Run("旧month字段兼容", func(t *testing.T) {
		p := stub(`{"intent":"query","month":"2026-12","items":[],"total_group":null,"clarify":null,"scope_note":null}`)
		d, err := p.ParseMessage(context.Background(), "12月花了多少", anchor)
		if err != nil || d.Kind != "query" || d.Month != "2026-12" {
			t.Fatalf("kind=%s month=%q err=%v", d.Kind, d.Month, err)
		}
		if !contains(d.ReplyText, "**2026-12 月结**") {
			t.Errorf("reply = %q", d.ReplyText)
		}
	})
}

func TestPipelineReplyStructure(t *testing.T) {
	// 模型自由 reply：合法结构按 kind 渲染，数字原样引用
	client := stubModelServer(t, `{"intent":"query","stats":{"period":"month","value":"2026-12"},"reply":{"headline":"12月大额盘点","sections":[{"kind":"table","title":"大额明细","rows":[["事项","金额","日期"],["聚餐","60.00","2026-12-07"]]},{"kind":"bullets","items":["日均 18.3 元","单日峰值 12月7日 60.00 元"]},{"kind":"paragraph","text":"整体可控。"}],"followup":"要看 Top 5 吗？"},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
	p2 := &Pipeline{Ledger: ledger.New(mustTestDB(t)), ClientFor: func() *llm.Client { return client }}
	d, err := p2.ParseMessage(context.Background(), "这个月大额盘点一下", anchor)
	if err != nil || d.Kind != "query" {
		t.Fatalf("kind=%s err=%v", d.Kind, err)
	}
	for _, want := range []string{
		"**12月大额盘点**",
		"| 事项 | 金额 | 日期 |",
		"|---|---|---|",
		"- 日均 18.3 元",
		"整体可控。",
		"_要看 Top 5 吗？_",
	} {
		if !contains(d.ReplyText, want) {
			t.Errorf("reply 缺 %q: %q", want, d.ReplyText)
		}
	}
	// 标准月结表不应出现（reply 优先）
	if contains(d.ReplyText, "| 收入 | 支出 | 结余 |") {
		t.Errorf("reply 在位时不应输出默认月结表: %q", d.ReplyText)
	}
}

func TestPipelineReplyInvalidKindFallsBack(t *testing.T) {
	// 非法 kind → 整个 reply 拒绝，回退标准表格（服务不中断）
	client := stubModelServer(t, `{"intent":"query","stats":{"period":"month","value":"2026-12"},"reply":{"sections":[{"kind":"chart","items":["x"]}]},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
	p2 := &Pipeline{Ledger: ledger.New(mustTestDB(t)), ClientFor: func() *llm.Client { return client }}
	d, err := p2.ParseMessage(context.Background(), "看看这个月", anchor)
	if err != nil || d.Kind != "query" {
		t.Fatalf("kind=%s err=%v", d.Kind, err)
	}
	if !contains(d.ReplyText, "| 收入 | 支出 | 结余 |") {
		t.Fatalf("非法 reply 应回退标准月结表: %q", d.ReplyText)
	}
}

func TestPipelineBigAmountThreshold(t *testing.T) {
	svc := ledger.New(mustTestDB(t))
	for _, c := range []struct {
		cents int64
		date  string
	}{{6000, "2026-12-07"}, {2200, "2026-12-03"}, {900, "2026-12-04"}} {
		if _, err := svc.CreateTx(ledger.TxnInput{Direction: ledger.Expense, AmountCents: c.cents,
			TxnDate: c.date, Source: "manual", Note: "测试"}); err != nil {
			t.Fatal(err)
		}
	}
	// 「超过20的」→ 阈值 20 元（2000分）：聚餐60+打车22 = 2笔 82元
	client := stubModelServer(t, `{"intent":"query","stats":{"period":"month","value":"2026-12","min_amount":"20"},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
	p2 := &Pipeline{Ledger: svc, ClientFor: func() *llm.Client { return client }}
	d, err := p2.ParseMessage(context.Background(), "这个月超过20的大额有几笔", anchor)
	if err != nil || d.Kind != "query" {
		t.Fatalf("kind=%s err=%v", d.Kind, err)
	}
	if !contains(d.ReplyText, "≥20.00 大额**：2 笔，合计 82.00") {
		t.Fatalf("大额小节缺失: %q", d.ReplyText)
	}
	// 模型给的阈值不在原话里 → 丢弃走默认口径表（无大额小节）
	client2 := stubModelServer(t, `{"intent":"query","stats":{"period":"month","value":"2026-12","min_amount":"500"},"items":[],"total_group":null,"clarify":null,"scope_note":null}`)
	p4 := &Pipeline{Ledger: svc, ClientFor: func() *llm.Client { return client2 }}
	d, err = p4.ParseMessage(context.Background(), "这个月大额有几笔", anchor)
	if err != nil || d.Kind != "query" {
		t.Fatalf("kind=%s err=%v", d.Kind, err)
	}
	if contains(d.ReplyText, "大额**") {
		t.Fatalf("阈值不在原话应被丢弃: %q", d.ReplyText)
	}
}

// mustTestDB 建一个迁移好的临时账本（reply/阈值类测试用）。
func mustTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return database
}

func TestPipelineHelp(t *testing.T) {
	client := stubModelServer(t, `{"intent":"help"}`)
	p := &Pipeline{ClientFor: func() *llm.Client { return client }}
	draft, err := p.ParseMessage(context.Background(), "你能帮我做什么？", anchor)
	if err != nil || draft.Kind != "help" || draft.PendingOp != nil || len(draft.Entries) != 0 {
		t.Fatalf("draft=%+v err=%v", draft, err)
	}
	for _, want := range []string{"记账", "查账", "改账", "撤销", "确认", "取消"} {
		if !strings.Contains(draft.ReplyText, want) {
			t.Errorf("help reply is missing %q: %s", want, draft.ReplyText)
		}
	}
	for _, command := range []string{"help", "/help", "帮助"} {
		got, err := (&Pipeline{}).ParseMessage(context.Background(), command, anchor)
		if err != nil || got.Kind != "help" || got.ReplyText != draft.ReplyText {
			t.Errorf("%q draft=%+v err=%v", command, got, err)
		}
	}
}

func TestPipelineComputedEdit(t *testing.T) {
	const message = "把 #5 的金额改成 3 瓶水，每瓶 2.5 元"
	for _, tc := range []struct {
		name     string
		evidence string
		note     string
		cents    int64
	}{
		{name: "算式结果", evidence: "2.5 元", note: "3瓶*2.5元=7.5元", cents: 750},
		{name: "数量依据和全角等号", evidence: "3 瓶", note: "3瓶×2.5元＝7.5元", cents: 750},
		{name: "缺少算式", evidence: "2.5 元"},
		{name: "只有单价", note: "3瓶×2.5元"},
		{name: "等号后缺少金额", note: "3瓶×2.5元="},
		{name: "结果是零", note: "2.5元-2.5元=0元"},
		{name: "结果超出上限", note: "100×1000元=100000元"},
		{name: "依据不在原文", evidence: "3.5 元", note: "3瓶×3.5元=10.5元"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := llm.Result{Intent: "edit", Seq: 5, Edit: &llm.EditField{
				Computed: true, MathNote: tc.note, AmountEvidence: tc.evidence,
			}}
			draft, err := (&Pipeline{}).applyModelResult(result, message)
			if err != nil {
				t.Fatal(err)
			}
			if tc.cents == 0 {
				if draft.Kind != "clarify" || draft.PendingOp != nil {
					t.Fatalf("draft = %+v, want clarify without pending op", draft)
				}
				return
			}
			if draft.Kind != "edit" || draft.PendingOp == nil ||
				draft.PendingOp.EditAmountCents != tc.cents ||
				!strings.Contains(draft.PendingOp.Summary, "金额→7.50 元（"+EscapeMD(tc.note)+"）") {
				t.Fatalf("kind=%s pending op=%+v", draft.Kind, draft.PendingOp)
			}
		})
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
	// 方案C：加粗标题
	if !contains(got, "**已记支出 28.50 元**") {
		t.Fatalf("缺加粗标题: %q", got)
	}
}

// 微信 Markdown 渲染（真机实测 2026-12-09）：
// - 3*4*5 不转义会被渲染成斜体 345（星号被吞）
// - 反斜杠转义受支持，转义后按字面显示
// 回执回显用户原文必须经 EscapeMD，此为回归看门。
func TestEscapeMD(t *testing.T) {
	cases := []struct{ in, want string }{
		{"3*4*5", `3\*4\*5`},
		{"a_b_c", `a\_b\_c`},
		{"输出#12", `输出\#12`},
		{"普通备注", "普通备注"},
		{`a\b`, `a\\b`},
	}
	for _, c := range cases {
		if got := EscapeMD(c.in); got != c.want {
			t.Errorf("EscapeMD(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// 多笔回执走列表渲染，备注逐项转义。
func TestRecordReplyTextMultiEscape(t *testing.T) {
	got := recordReplyText([]Entry{
		{AmountCents: 1500, Direction: "expense", Note: "买a*b"},
		{AmountCents: 400, Direction: "expense", Note: "地铁"},
	}, nil)
	if !contains(got, "- 买a\\*b **15.00 元**") {
		t.Fatalf("多笔列表/转义异常: %q", got)
	}
}

func TestFormatStatsReplyTable(t *testing.T) {
	// 月结口径（getStatsReply 的 period=month 形态）
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := ledger.New(database)
	stats, err := svc.MonthStats("")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	got := getStatsReply(&ledger.RangeStats{
		Period: periodOfMonth(stats.Month), IncomeCents: 800000, ExpenseCents: 43550,
		BalanceCents: 756450, IncomeCount: 1, ExpenseCount: 3,
	})
	for _, want := range []string{"**2026-12 月结**", "| 收入 | 支出 | 结余 |", "| 8000.00 | 435.50 | 7564.50 |", "共 4 笔"} {
		if !contains(got, want) {
			t.Fatalf("缺 %q: %q", want, got)
		}
	}
	// 年度/剔除口径标题
	got = getStatsReply(&ledger.RangeStats{
		Period: periodOfYear("2026"), ExpenseCents: 500, ExpenseCount: 1,
		ScopeNote: "(已剔除 转账)",
	})
	for _, want := range []string{"**2026 年度账单**", "已剔除 转账"} {
		if !contains(got, want) {
			t.Fatalf("缺 %q: %q", want, got)
		}
	}
}

// periodOfMonth/yearOf 构造测试用 Period。
func periodOfMonth(m string) tz.Period {
	p, _ := tz.ValidatePeriod(tz.PeriodMonth, m, tz.Now())
	return p
}

func periodOfYear(y string) tz.Period {
	p, _ := tz.ValidatePeriod(tz.PeriodYear, y, tz.Now())
	return p
}

// stubModelServer 起一个 chat/completions 桩，固定返回 content JSON。
func stubModelServer(t *testing.T, content string) *llm.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return llm.NewClient(llm.Config{
		BaseURL: srv.URL, APIKey: "sk-test", Model: "test",
		Effort: "off", Timeout: 3 * time.Second,
	})
}

// 编排翻转回归：模型已配置时，记账消息一律先过模型（即使本地正则也能解析），
// 模型裁决是终审；本地正则只做模型未配置/调用失败的兜底。
func TestPipelineModelFirst(t *testing.T) {
	// 模型给出与正则不同的备注/分类 → 以模型为准
	p := &Pipeline{ClientFor: func() *llm.Client {
		return stubModelServer(t, `{"intent":"record","items":[{"amount_evidence":"10块","direction_hint":"expense","category_hint":"餐饮","payment_hint":"","time_expression":"","note":"早饭"}],"total_group":null,"clarify":null,"scope_note":null}`)
	}}
	d, err := p.ParseMessage(context.Background(), "我刚刚吃早饭花了10块钱，吃的是包子、油条，还有一杯豆浆", anchor)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if d.Kind != "record" || len(d.Entries) != 1 {
		t.Fatalf("kind=%s entries=%d clarify=%q", d.Kind, len(d.Entries), d.Clarify)
	}
	if d.Entries[0].Note != "早饭" {
		t.Errorf("note = %q, want 模型裁决的「早饭」而非正则残渣", d.Entries[0].Note)
	}
}

// 回归：合计条目方向必须锚定原文。修复前 total_group 硬编码 expense，
// 「红包一共收了 100」这类收入合计会被错记成支出。
func TestPipelineTotalGroupDirection(t *testing.T) {
	stub := func(content string) *Pipeline {
		return &Pipeline{ClientFor: func() *llm.Client { return stubModelServer(t, content) }}
	}
	// 收入合计：识别为 income
	p := stub(`{"intent":"record","items":[],"total_group":{"evidence":"一共收了100","item_notes":["红包"]},"clarify":null,"scope_note":null}`)
	d, err := p.ParseMessage(context.Background(), "红包一共收了100", anchor)
	if err != nil || d.Kind != "record" || len(d.Entries) != 1 {
		t.Fatalf("income total: kind=%s entries=%d err=%v", d.Kind, len(d.Entries), err)
	}
	if d.Entries[0].Direction != "income" {
		t.Fatalf("direction = %q, want income（收入合计不得记成支出）", d.Entries[0].Direction)
	}
	// 支出合计：识别为 expense
	p2 := stub(`{"intent":"record","items":[],"total_group":{"evidence":"花了50","item_notes":["午饭"]},"clarify":null,"scope_note":null}`)
	d2, err := p2.ParseMessage(context.Background(), "午饭花了50", anchor)
	if err != nil || d2.Kind != "record" || len(d2.Entries) != 1 {
		t.Fatalf("expense total: kind=%s entries=%d err=%v", d2.Kind, len(d2.Entries), err)
	}
	if d2.Entries[0].Direction != "expense" {
		t.Fatalf("direction = %q, want expense", d2.Entries[0].Direction)
	}
	// 方向锚定失败（无收支动词）→ 澄清而非默认支出
	p3 := stub(`{"intent":"record","items":[],"total_group":{"evidence":"100","item_notes":["某物"]},"clarify":null,"scope_note":null}`)
	d3, err := p3.ParseMessage(context.Background(), "那个东西100", anchor)
	if err != nil || d3.Kind != "clarify" {
		t.Fatalf("ambiguous total: kind=%s err=%v clarify=%q", d3.Kind, err, d3.Clarify)
	}
}

func TestPipelineModelFallbackToLocal(t *testing.T) {
	// 模型连接失败 → 降级 L2 本地解析，仍能入账（不白等）
	p := &Pipeline{ClientFor: func() *llm.Client {
		return llm.NewClient(llm.Config{
			BaseURL: "http://127.0.0.1:1", APIKey: "x", Model: "m",
			Effort: "off", Timeout: 300 * time.Millisecond,
		})
	}}
	d, err := p.ParseMessage(context.Background(), "午饭 28.5", anchor)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if d.Kind != "record" || d.Entries[0].AmountCents != 2850 {
		t.Fatalf("fallback: kind=%s entries=%+v", d.Kind, d.Entries)
	}
	if d.ModelErr {
		t.Error("成功兜底时不应带 ModelErr 标记")
	}
}

func TestPipelineCanonicalCategory(t *testing.T) {
	// 模型自由发挥的分类词收敛到标准分类；完全对不上 → 空（待分类）
	cases := map[string]string{
		"餐饮":      "餐饮",
		"通讯费":     "通讯",
		"餐饮-夜宵":   "餐饮",
		"交通":      "交通",
		" Crypto": "",
		"宠物":      "",
	}
	for in, want := range cases {
		if got := canonicalCategory(in); got != want {
			t.Errorf("canonicalCategory(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPipelineClampNote(t *testing.T) {
	if got := clampNote(`  "早饭·的是包子"  `); got != "早饭·的是包子" {
		t.Errorf("clampNote quotes = %q", got)
	}
	long := strings.Repeat("长", 20)
	if got := clampNote(long); len([]rune(got)) != 16 {
		t.Errorf("clampNote len = %d, want 16", len([]rune(got)))
	}
	if got := clampNote("  "); got != "" {
		t.Errorf("clampNote blank = %q", got)
	}
}

// 回归：确认流支持定向操作编号「确认 #O3」。修复前回执告知用户 #O 编号
// 却被忽略，多操作并存时「确认」永远执行最新一条（错位执行）。
func TestConfirmIntentNumbered(t *testing.T) {
	p := &Pipeline{}
	cases := []struct {
		in   string
		kind string
		seq  int64
	}{
		{"确认 #O3", "confirm_op", 3},
		{"确认 O3", "confirm_op", 3},
		{"取消 #O12", "cancel_op", 12},
		{"确认", "confirm_op", 0},
		{"取消", "cancel_op", 0},
		{"好", "confirm_op", 0},
		{"确认 #5", "", 0}, // 交易编号不是 op 编号，不误吞
	}
	for _, c := range cases {
		d, err := p.ParseMessage(context.Background(), c.in, anchor)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if c.kind == "" {
			if d.Kind == "confirm_op" || d.Kind == "cancel_op" {
				t.Errorf("%q 被误判为 %s", c.in, d.Kind)
			}
			continue
		}
		if d.Kind != c.kind {
			t.Errorf("%q kind = %s, want %s", c.in, d.Kind, c.kind)
		}
		got := int64(0)
		if d.PendingOp != nil {
			got = d.PendingOp.Seq
		}
		if got != c.seq {
			t.Errorf("%q seq = %d, want %d", c.in, got, c.seq)
		}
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
