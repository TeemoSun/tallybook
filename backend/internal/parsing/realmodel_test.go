package parsing

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
)

// TestRealModelRegression 真模型回归（AGENTS.md 约定：解析用例改动时跑一遍）。
// 需 TALLY_BASE_URL/TALLY_API_KEY 环境变量；未配置时跳过，CI 不受影响。
// 密钥来自环境变量，不落盘。
func TestRealModelRegression(t *testing.T) {
	base := os.Getenv("TALLY_BASE_URL")
	key := os.Getenv("TALLY_API_KEY")
	if base == "" || key == "" {
		t.Skip("未配置 TALLY_BASE_URL/TALLY_API_KEY，跳过真模型回归")
	}
	model := os.Getenv("TALLY_MODEL")
	if model == "" {
		model = "glm-5.3-flash"
	}
	p := &Pipeline{ClientFor: func() *llm.Client {
		return llm.NewClient(llm.Config{
			BaseURL: base, APIKey: key, Model: model,
			Effort: "low", Timeout: 30 * time.Second,
		})
	}}
	cases := []struct {
		in      string
		kind    string
		wantCat string
		noteHas string // note 必含
		noteNot string // note 残渣检测：必不含
	}{
		// 真实用户消息（2026-12-09 截图，曾是正则残渣重灾区）
		{"我刚刚吃早饭花了10块钱，吃的是包子、油条，还有一杯豆浆", "record", "餐饮", "早饭", "的是"},
		{"我刚刚吃了顿夜宵，叫七星天，是螃蟹，花了三百块，你记一下", "record", "餐饮", "夜宵", "刚刚"},
		{"话费花了40", "record", "通讯", "话费", "花了"},
		// 2026-12-09 起模型对饮品稳定输出「餐饮」（原为「购物」）；两者皆合理，随模型稳定输出校准
		{"刚刚买可乐花了3块钱", "record", "餐饮", "可乐", "刚刚"},
		// 标准用例集（计划 §6.3 子集：涉及裁决/分类/备注的）
		{"午饭 28.5", "record", "餐饮", "午饭", ""},
		{"昨天买了双鞋 329", "record", "购物", "", ""},
		{"收到工资 6500", "record", "工资", "", ""},
		{"咖啡 18，打车 22", "record", "", "", ""},
		{"午饭加咖啡一共 35", "record", "", "", ""},
		{"午饭三十四块五毛", "record", "", "", ""},
		{"12月3号打车 20", "record", "交通", "", ""},
		// 查询/撤销/改账走模型裁决（2026-12-09 工具化编排）
		{"本月花了多少", "query", "", "", ""},
		{"12月花了多少", "query", "", "", ""},
		{"上个月支出统计一下", "query", "", "", ""},
		// 统计口径扩展（2026-12-11 get_stats）：年/季/相对周/分类筛选
		{"今年花了多少", "query", "", "", ""},
		{"2025年度账单", "query", "", "", ""},
		{"第四季度花了多少", "query", "", "", ""},
		{"上周花了多少", "query", "", "", ""},
		{"上上周吃饭花了多少", "query", "", "", ""},
		{"这个月餐饮和交通一共花了多少", "query", "", "", ""},
		{"今年除了转账支出多少", "query", "", "", ""},
		// agent 化洞察（2026-12-11）：大额/Top/趋势——query 且必须产出口径
		{"我这个月花了几笔大钱？", "query", "", "", ""},
		{"这个月超过200的大额有几笔", "query", "", "", ""},
		{"这个月最大的5笔是什么", "query", "", "", ""},
		{"这个月比上个月多花多少", "query", "", "", ""},
		{"帮我盘点一下这个月", "query", "", "", ""},
		{"转给张三 500", "record", "转账", "", ""},   // 新语义：按支出入账
		{"收到张三还的500", "record", "转账", "", ""}, // 收入+转账
		{"天猫退款39到账了", "record", "退款", "", ""},  // 收入+退款
		{"撤销 #1", "void", "", "", ""},
		{"把 #1 的金额改成35", "edit", "", "", ""},
		{"买了两瓶水，3元", "clarify", "", "", ""},
		{"中午吃了饭", "clarify", "", "", ""},
		{"你能帮我做什么？", "help", "", "", ""},
		{"怎么查账？", "help", "", "", ""},
		{"/help", "help", "", "", ""},
		{"今天天气怎么样", "out_of_scope", "", "", ""},
	}
	for _, c := range cases {
		d, err := p.ParseMessage(context.Background(), c.in, time.Now())
		if err != nil {
			t.Errorf("%q: err=%v", c.in, err)
			continue
		}
		if d.Kind != c.kind {
			t.Errorf("%q: kind=%s want=%s (clarify=%q modelErr=%v)", c.in, d.Kind, c.kind, d.Clarify, d.ModelErr)
			continue
		}
		if c.kind == "query" {
			// 统计裁决必须产出口径与回执（模型可能只填 stats 或旧 month 字段）
			if d.Period == "" {
				t.Errorf("%q: query 无口径（period 空）", c.in)
			}
			continue
		}
		if c.kind == "void" {
			if d.PendingOp == nil || d.PendingOp.Seq != 1 {
				t.Errorf("%q: pendingOp=%+v want seq=1", c.in, d.PendingOp)
			}
			continue
		}
		if c.kind == "edit" {
			if d.PendingOp == nil || d.PendingOp.Edit == nil {
				t.Errorf("%q: pendingOp=%+v want edit", c.in, d.PendingOp)
			}
			continue
		}
		if c.kind == "help" && d.ReplyText != helpReply {
			t.Errorf("%q: reply=%q, want help reply", c.in, d.ReplyText)
		}
		if c.kind != "record" {
			continue
		}
		e := d.Entries[0]
		if c.wantCat != "" && e.CategoryHint != c.wantCat {
			t.Errorf("%q: cat=%q want=%q", c.in, e.CategoryHint, c.wantCat)
		}
		if c.noteHas != "" && !contains(e.Note, c.noteHas) {
			t.Errorf("%q: note=%q 缺 %q", c.in, e.Note, c.noteHas)
		}
		if c.noteNot != "" && contains(e.Note, c.noteNot) {
			t.Errorf("%q: note=%q 含残渣 %q", c.in, e.Note, c.noteNot)
		}
		if e.AmountCents <= 0 {
			t.Errorf("%q: cents=%d", c.in, e.AmountCents)
		}
	}

	d, err := p.ParseMessage(context.Background(), "把 #1 的金额改成 3 瓶水的总价，每瓶 2.5 元", time.Now())
	if err != nil || d.Kind != "edit" || d.PendingOp == nil || d.PendingOp.Edit == nil ||
		!d.PendingOp.Edit.Computed || d.PendingOp.Edit.MathNote == "" || d.PendingOp.EditAmountCents != 750 {
		t.Errorf("算账改账: kind=%s pending_op=%+v clarify=%q err=%v, want computed edit for 750 cents",
			d.Kind, d.PendingOp, d.Clarify, err)
	}
}
