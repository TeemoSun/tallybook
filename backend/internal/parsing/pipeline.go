package parsing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// Draft 是管线对一条消息的最终裁决，由调用方（webapi 试金石 / inbox worker）消费。
type Draft struct {
	// Kind = record：Entries 可入账（CreateDraft 后由调用方提交 ledger）
	Kind      string   `json:"kind"` // record | clarify | plan | refund_or_transfer | out_of_scope | query | void | bind | reply
	Entries   []Entry  `json:"entries,omitempty"`
	TotalOf   []string `json:"total_of,omitempty"` // 合计条目的分项备注
	Clarify   string   `json:"clarify,omitempty"`  // Kind=clarify 的追问文本
	ReplyText string   `json:"reply_text"`         // 建议回执文本（记账成功/澄清/提示）
	// query 结果
	Month      string `json:"month,omitempty"`
	StatsReply string `json:"stats_reply,omitempty"`
	// void / reply 引用
	Seq     int64  `json:"seq,omitempty"`
	DraftNo int64  `json:"draft_no,omitempty"`
	Amount  string `json:"amount,omitempty"`
	// ModelErr=true 表示模型调用失败转待确认（区别于真实歧义）
	ModelErr bool `json:"model_err,omitempty"`
}

// NowTextFunc 返回当前业务时间文本（'YYYY-MM-DD HH:MM'），供提示词与锚定使用。
func nowText(now time.Time) string {
	return now.In(tz.Location).Format("2006-01-02 15:04")
}

// Pipeline 是解析编排器：L1 意图 → L2 本地记账 → L3 模型。
type Pipeline struct {
	Settings *settings.Store
	Ledger   *ledger.Service
	// ClientFor 从 settings 当前值构建模型客户端（设置变更后热生效）。
	ClientFor func() *llm.Client
}

// ParseMessage 是唯一入口。
// 编排（2026-12-09 二次修订）：L1 只保留零歧义硬指令（撤销/绑定）；其余消息
// ——包括查询与纯金额补充——一律先过 L3 模型裁决（说法千差万别，本地正则
// 不可靠），模型不可用才降级 L2 本地兜底。金额证据复核与零误写不变。
func (p *Pipeline) ParseMessage(ctx context.Context, text string, now time.Time) (Draft, error) {
	nt := nowText(now)

	// L1：确定性硬指令
	it := MatchIntent(text)
	switch it.Kind {
	case IntentBind:
		return Draft{Kind: "bind", Amount: it.Amount, ReplyText: "收到绑定码"}, nil
	case IntentVoid:
		return Draft{Kind: "void", Seq: it.Seq}, nil
	}

	// L3 优先：模型已配置则一律先过模型，其真实裁决（record/clarify/query/reply/…）
	// 即为终审；仅调用失败（ModelErr）时降级 L2 本地兜底。
	if p.ClientFor != nil && p.ClientFor() != nil {
		d, err := p.viaModel(ctx, text, nt)
		if err == nil && !d.ModelErr {
			return d, nil
		}
		// 模型调用失败：继续走 L2，能用本地解析出结果就给结果，
		// 否则才转待确认/澄清。
	}

	// L2：本地解析兜底（模型未配置或调用失败）
	return p.localFallback(text, nt)
}

// localFallback 是模型不可用时的本地兜底（原 L2 层）：查询/纯金额用启发式
// 识别，记账消息用本地解析。
func (p *Pipeline) localFallback(text, nt string) (Draft, error) {
	// 查询兜底（启发式，模型不可用时才走到这）
	if month, ok := isQueryMonth(text, nt[:10]); ok {
		d := Draft{Kind: "query", Month: month}
		if p.Ledger != nil {
			stats, err := p.Ledger.MonthStats(month)
			if err != nil {
				return Draft{}, err
			}
			d.StatsReply = formatStatsReply(stats)
			d.ReplyText = d.StatsReply
		}
		return d, nil
	}
	// 纯金额/草稿回复兜底
	if no, amt, ok := matchReplyIntent(text); ok {
		return Draft{Kind: "reply", DraftNo: no, Amount: amt}, nil
	}

	exp := ParseExpense(text, nt)
	if exp.IsPlan {
		return Draft{Kind: "plan", ReplyText: "这是计划/预算，当前没有入账。实际购买后再发我一次。"}, nil
	}
	if exp.OutOfScope != "" {
		// 模型已试过（或未配置）：维持范围提示。D17 混写拆分交由模型复核的
		// 路径在上面已经走过，到这里不再重复调用。
		return Draft{
			Kind:      "refund_or_transfer",
			ReplyText: "转账/还款/退款暂不计入收支，请在网页端核对原交易处理。",
		}, nil
	}
	if exp.Clarify != "" {
		return Draft{Kind: "clarify", Clarify: exp.Clarify, ReplyText: exp.Clarify}, nil
	}

	// L2 命中：复核金额证据（L2 的 evidence 本来就是原文子串，这里主要校验解析一致性）
	if ok := p.verifyEntries(exp.Entries, text); !ok {
		// 本地证据不一致且模型不可用：宁可不写也不错写
		clarify := "这条我没把握，先记到待确认。你可以在网页补全，或换个说法再发一次。"
		return Draft{Kind: "clarify", Clarify: clarify, ReplyText: clarify}, nil
	}
	return Draft{Kind: "record", Entries: exp.Entries, TotalOf: exp.TotalOf, ReplyText: recordReplyText(exp.Entries, exp.TotalOf)}, nil
}

// viaModel 走 L3 模型解析并复核。模型不可用时返回可操作错误。
func (p *Pipeline) viaModel(ctx context.Context, text, nt string) (Draft, error) {
	client := p.ClientFor()
	if client == nil {
		return Draft{}, fmt.Errorf("模型未配置：请在设置页填写 API 地址/Key/模型名")
	}
	res, err := client.Parse(ctx, text, nt)
	if err != nil {
		// 模型失败 → 待确认，不误写
		return Draft{Kind: "clarify", Clarify: "这条我没把握，先记到待确认。你可以在网页补全，或换个说法再发一次。", ReplyText: "这条我没把握，先记到待确认。", ModelErr: true}, nil
	}
	switch res.Intent {
	case "plan":
		return Draft{Kind: "plan", ReplyText: "这是计划/预算，当前没有入账。实际购买后再发我一次。"}, nil
	case "refund_or_transfer":
		note := res.ScopeNote
		if note == "" {
			note = "转账/还款/退款暂不计入收支。"
		}
		return Draft{Kind: "refund_or_transfer", ReplyText: note}, nil
	case "out_of_scope":
		return Draft{Kind: "out_of_scope", ReplyText: "这条不是一笔收支。当前支持：人民币收支记账、月度查询、撤销。"}, nil
	case "query":
		// 模型裁决的统计查询：month 由模型从语义理解（上月/X月/今年几月），
		// 空串 = 当前月；本地只校验格式，不猜。
		month := res.Month
		if month != "" {
			if len(month) != 7 || month[4] != '-' {
				return Draft{Kind: "clarify", Clarify: "月份没认出来，请用「本月/上月/12月」这类说法。", ReplyText: "月份没认出来，请补一句月份。"}, nil
			}
		}
		d := Draft{Kind: "query", Month: month}
		if p.Ledger != nil {
			stats, err := p.Ledger.MonthStats(month)
			if err != nil {
				return Draft{}, err
			}
			d.StatsReply = formatStatsReply(stats)
			d.ReplyText = d.StatsReply
		}
		return d, nil
	case "reply":
		// 模型裁决的草稿金额补充：首版提示在网页补全（草稿补全走网页）
		return Draft{Kind: "reply", DraftNo: res.DraftNo}, nil
	}

	// intent=record：复核每条 amount_evidence；time_expression 由本地换算（不信任模型日期）
	var entries []Entry
	for _, item := range res.Items {
		cents, err := evidenceToCents(text, item.AmountEvidence)
		if err != nil {
			return Draft{Kind: "clarify", Clarify: "金额识别不一致，请确认这笔的金额。", ReplyText: "金额识别不一致，请确认这笔的金额。"}, nil
		}
		// 相对时间原词锚定到业务时区日期；无法解析则转澄清（宁可不写也不错写）
		var dateStr string
		if item.TimeExpression != "" {
			if hit, ok := FindDate(item.TimeExpression, tz.Now()); ok {
				dateStr = hit.Date
			} else if hit, ok := FindDate(text, tz.Now()); ok {
				// 原词不在原文里时退回全文查找
				dateStr = hit.Date
			} else {
				return Draft{Kind: "clarify", Clarify: "日期没认出来，请用「昨天/12月3号」这类说法，或到网页手动记。", ReplyText: "日期没认出来，请补一句日期。"}, nil
			}
		}
		entries = append(entries, Entry{
			AmountCents: cents, Direction: normalizeDirection(item.DirectionHint, text),
			CategoryHint: canonicalCategory(item.CategoryHint), PaymentHint: item.PaymentHint,
			Note: clampNote(item.Note), Date: dateStr,
		})
	}
	if len(entries) == 0 && res.TotalGroup != nil {
		cents, err := evidenceToCents(text, res.TotalGroup.Evidence)
		if err != nil {
			return Draft{Kind: "clarify", Clarify: "金额识别不一致，请确认这笔的金额。", ReplyText: "金额识别不一致，请确认这笔的金额。"}, nil
		}
		entries = []Entry{{AmountCents: cents, Direction: "expense", Note: strings.Join(res.TotalGroup.ItemNotes, "+")}}
	}
	if len(entries) == 0 {
		if res.Clarify != "" {
			return Draft{Kind: "clarify", Clarify: res.Clarify, ReplyText: res.Clarify}, nil
		}
		return Draft{Kind: "clarify", Clarify: "这条我没解析出金额，花了多少钱？", ReplyText: "这条我没解析出金额，花了多少钱？"}, nil
	}
	return Draft{Kind: "record", Entries: entries, ReplyText: recordReplyText(entries, nil)}, nil
}

// evidenceToCents 复核模型给出的金额证据：必须是原文子串且可解析为正分。
// 证据偶尔带上下文（如「花了三百块」「10块钱左右」）时，退一步在证据片段内
// 提取金额 token 再解析——token 仍是原文子串，零误写不变。
func evidenceToCents(text, evidence string) (int64, error) {
	evidence = strings.TrimSpace(evidence)
	if evidence == "" || !strings.Contains(text, evidence) {
		return 0, fmt.Errorf("证据 %q 不是原文子串", evidence)
	}
	cents, err := ParseAmountCents(evidence)
	if err == nil {
		return cents, nil
	}
	// 整串不可解析：在证据内找金额 token（局部去歧义：块/元/角/毛/分优先，
	// 其次 ≥2 位裸数字），多个候选取第一个可解析的。
	tokens := extractAmounts(evidence)
	for _, t := range tokens {
		if c, e := ParseAmountCents(t.raw); e == nil {
			return c, nil
		}
	}
	return 0, err
}

func normalizeDirection(hint, text string) string {
	switch hint {
	case "income":
		return "income"
	case "expense":
		return "expense"
	}
	return detectDirection(text)
}

// canonicalCategories 是标准分类白名单（与 db migrations 0002/0006 种子一致）。
// 模型的 category_hint 是自由文本，不收敛的话会大量落进「待分类」，反而倒退。
var canonicalCategories = []string{
	// 支出（顺序即展示顺序）
	"餐饮", "交通", "购物", "居住", "娱乐", "医疗", "日用", "通讯", "其他",
	// 收入
	"工资",
}

// canonicalCategory 把模型给出的分类词映射到标准分类；映射不到返回空串
//（空串 = 入库时走待分类，不会挂错）。
func canonicalCategory(hint string) string {
	hint = strings.TrimSpace(hint)
	if hint == "" {
		return ""
	}
	for _, c := range canonicalCategories {
		if hint == c {
			return c
		}
	}
	// 包含匹配兜底：模型可能给「通讯费」「餐饮-夜宵」这类变体
	for _, c := range canonicalCategories {
		if strings.Contains(hint, c) {
			return c
		}
	}
	return ""
}

// clampNote 钳制模型返回的备注：去首尾空白与引号，压到 16 字内（与 L2 备注
// 上限一致）。模型空串是合法输出（备注缺失，回执用分类名兜底）。
func clampNote(note string) string {
	note = strings.TrimSpace(note)
	note = strings.Trim(note, `"'“”「」『』`)
	r := []rune(note)
	if len(r) > 16 {
		note = string(r[:16])
	}
	return note
}

// verifyEntries 校验 L2 条目的证据一致性。
func (p *Pipeline) verifyEntries(entries []Entry, text string) bool {
	for _, e := range entries {
		if !strings.Contains(text, e.Evidence) {
			return false
		}
		if e.AmountCents <= 0 {
			return false
		}
	}
	return true
}

// EscapeMD 转义微信 Markdown 特殊字符，防止用户备注里的 * _ # 等被微信客户端
// 当作格式标记吞掉或变斜体（真机实测：3*4*5 不转义会渲染成斜体 345）。
// 反斜杠转义微信支持：转义后按字面显示。'\\' 必须先转义避免二次转义。
// 导出供 inbox 回执共用。
func EscapeMD(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`*`, `\*`,
		`_`, `\_`,
		`#`, `\#`,
		"`", "\\`",
		`[`, `\[`,
		`]`, `\]`,
		`~`, `\~`,
		`>`, `\>`,
	)
	return r.Replace(s)
}

// recordReplyText 生成回执（方案C，微信 Markdown 渲染）：加粗标题 + 列表项，
// 金额加粗；备注等用户原文经 EscapeMD 转义后回显。
func recordReplyText(entries []Entry, totalOf []string) string {
	var b strings.Builder
	if len(entries) == 1 {
		e := entries[0]
		dir := "支出"
		if e.Direction == "income" {
			dir = "收入"
		}
		fmt.Fprintf(&b, "**已记%s %s 元**", dir, centsText(e.AmountCents))
		if e.Note != "" {
			fmt.Fprintf(&b, "（%s）", EscapeMD(e.Note))
		}
	} else {
		fmt.Fprintf(&b, "**已记 %d 笔**", len(entries))
		for _, e := range entries {
			fmt.Fprintf(&b, "\n- %s **%s 元**", EscapeMD(e.Note), centsText(e.AmountCents))
		}
	}
	if len(totalOf) > 0 {
		fmt.Fprintf(&b, "\n（含 %s）", EscapeMD(strings.Join(totalOf, "+")))
	}
	b.WriteString("\n撤销可在网页端操作或回复「撤销 #编号」。")
	return b.String()
}

// formatStatsReply 生成月度结报（方案D，微信 Markdown 表格渲染）。
func formatStatsReply(stats *ledger.MonthStats) string {
	return fmt.Sprintf("**%s 月结**\n\n| 收入 | 支出 | 结余 |\n|---|---|---|\n| %s | %s | %s |\n\n_统计日期 %s_",
		stats.Month, centsText(stats.IncomeCents), centsText(stats.ExpenseCents), centsText(stats.BalanceCents),
		tz.TodayString())
}

func centsText(c int64) string { return ledger.FormatCents(c) }
