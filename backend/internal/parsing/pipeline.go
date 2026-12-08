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

// ParseMessage 是唯一入口。modelOK=false 时（未配置模型）只走本地层。
func (p *Pipeline) ParseMessage(ctx context.Context, text string, now time.Time) (Draft, error) {
	nt := nowText(now)

	// L1：确定性意图
	it := MatchIntent(text, nt[:10])
	switch it.Kind {
	case IntentBind:
		return Draft{Kind: "bind", Amount: it.Amount, ReplyText: "收到绑定码"}, nil
	case IntentVoid:
		return Draft{Kind: "void", Seq: it.Seq}, nil
	case IntentQuery:
		d := Draft{Kind: "query", Month: it.Month}
		if p.Ledger != nil {
			stats, err := p.Ledger.MonthStats(it.Month)
			if err != nil {
				return Draft{}, err
			}
			d.StatsReply = formatStatsReply(stats)
			d.ReplyText = d.StatsReply
		}
		return d, nil
	case IntentReply:
		return Draft{Kind: "reply", DraftNo: it.DraftNo, Amount: it.Amount}, nil
	}

	// L2：本地记账解析
	exp := ParseExpense(text, nt)
	if exp.IsPlan {
		return Draft{Kind: "plan", ReplyText: "这是计划/预算，当前没有入账。实际购买后再发我一次。"}, nil
	}
	if exp.OutOfScope != "" {
		// D17：混写消息（「转了500给妈妈，还买了个杯子30」）可能含真实记账条目，
		// 让 L3 复核拆分；模型不可用或拆不出时维持范围提示。
		return p.viaModelIfUseful(ctx, text, nt, Draft{
			Kind:      "refund_or_transfer",
			ReplyText: "转账/还款/退款暂不计入收支，请在网页端核对原交易处理。",
		})
	}
	if exp.Clarify != "" {
		// L3 复核：模型可能从本地正则看不到的结构里拆出条目（如多笔混写）
		return p.viaModelIfUseful(ctx, text, nt, Draft{Kind: "clarify", Clarify: exp.Clarify, ReplyText: exp.Clarify})
	}

	// L2 命中：复核金额证据（L2 的 evidence 本来就是原文子串，这里主要校验解析一致性）
	if ok := p.verifyEntries(exp.Entries, text); !ok {
		// 本地证据不一致：交给 L3 或澄清
		return p.viaModel(ctx, text, nt)
	}
	return Draft{Kind: "record", Entries: exp.Entries, TotalOf: exp.TotalOf, ReplyText: recordReplyText(exp.Entries, exp.TotalOf)}, nil
}

// viaModelIfUseful 缺金额时的 L3 复核路径：模型可能拆出本地正则看不到的结构。
// 模型不可用或仍失败时退回 L2 的澄清话术。
func (p *Pipeline) viaModelIfUseful(ctx context.Context, text, nt string, fallback Draft) (Draft, error) {
	if p.ClientFor == nil || p.ClientFor() == nil {
		return fallback, nil
	}
	d, err := p.viaModel(ctx, text, nt)
	if err != nil || d.ModelErr {
		return fallback, nil
	}
	// L3 也给不出可入账结果时保留本地澄清话术
	if d.Kind != "record" {
		return fallback, nil
	}
	return d, nil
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
			CategoryHint: item.CategoryHint, PaymentHint: item.PaymentHint,
			Note: item.Note, Date: dateStr,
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
func evidenceToCents(text, evidence string) (int64, error) {
	evidence = strings.TrimSpace(evidence)
	if evidence == "" || !strings.Contains(text, evidence) {
		return 0, fmt.Errorf("证据 %q 不是原文子串", evidence)
	}
	return ParseAmountCents(evidence)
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

func recordReplyText(entries []Entry, totalOf []string) string {
	var b strings.Builder
	if len(entries) == 1 {
		e := entries[0]
		dir := "支出"
		if e.Direction == "income" {
			dir = "收入"
		}
		fmt.Fprintf(&b, "已记%s %s 元", dir, centsText(e.AmountCents))
		if e.Note != "" {
			fmt.Fprintf(&b, "（%s）", e.Note)
		}
	} else {
		fmt.Fprintf(&b, "已记 %d 笔：", len(entries))
		for i, e := range entries {
			if i > 0 {
				b.WriteString("，")
			}
			fmt.Fprintf(&b, "%s %s 元", e.Note, centsText(e.AmountCents))
		}
	}
	if len(totalOf) > 0 {
		fmt.Fprintf(&b, "（含 %s）", strings.Join(totalOf, "+"))
	}
	b.WriteString("。撤销可在网页端操作或回复「撤销 #编号」。")
	return b.String()
}

func formatStatsReply(stats *ledger.MonthStats) string {
	return fmt.Sprintf("%s 月结：收入 %s 元，支出 %s 元，结余 %s 元。（统计日期 %s）",
		stats.Month, centsText(stats.IncomeCents), centsText(stats.ExpenseCents), centsText(stats.BalanceCents),
		tz.TodayString())
}

func centsText(c int64) string {
	neg := ""
	if c < 0 {
		neg = "-"
		c = -c
	}
	return fmt.Sprintf("%s%d.%02d", neg, c/100, c%100)
}
