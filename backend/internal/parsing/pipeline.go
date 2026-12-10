// Package parsing 实现消息解析编排：
//
//	L1 本地硬指令（撤销 #N；确认/取消 待确认操作）
//	L3 云端模型（未命中硬指令时优先走模型，带只读查询工具循环）
//	L2 本地兜底（仅模型未配置/调用失败时：帮助指令、查询/纯金额启发式 + 本地金额日期解析）
//
// 零误写不变：模型金额必须给出原文证据（evidence 子串且本地可解析）；
// 需要计算的金额（computed）与删/改类写操作（void/edit）一律转待确认（pending_ops），
// 用户在聊天里回「确认」才执行。
package parsing

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

const helpReply = "**微信记账用法**\n" +
	"- 记账可发「昨天打车 22 元」或「收到工资 6500 元」\n" +
	"- 查账可发「上个月花了多少？」「今年花了多少」「查最近 5 笔打车」\n" +
	"- 统计可发「上上周吃饭花了多少」「今年除了转账支出多少」「餐饮和交通一共花了多少」\n" +
	"- 改账可发「把 #12 的金额改成 35 元」\n" +
	"- 撤销可发「撤销 #12」\n\n" +
	"算账入账、改账和撤销会先发预览。核对后回复「确认」或「取消」。有多项待确认时，可以指定操作编号，例如「确认 #O3」。"

// Draft 是管线对一条消息的最终裁决，由调用方（webapi 试金石 / inbox worker）消费。
type Draft struct {
	Kind    string  `json:"kind"` // record | query | void | edit | clarify | help | out_of_scope | confirm_op | cancel_op | reply
	Entries []Entry `json:"entries,omitempty"`
	// 写操作待确认（void/edit/computed record）：非空 = 落 pending_ops 等确认
	PendingOp *PendingOp `json:"pending_op,omitempty"`
	TotalOf   []string   `json:"total_of,omitempty"` // 合计条目的分项备注
	// clarify 追问文本
	Clarify string `json:"clarify,omitempty"`
	// query 结果：period 便于展示；month 兼容保留（口径为月时回填）
	Period string `json:"period,omitempty"` // month|quarter|year|all|range
	Value  string `json:"value,omitempty"`  // 期间值
	Month  string `json:"month,omitempty"`
	// reply 引用（本地兜底场景：纯金额草稿补充）
	DraftNo int64  `json:"draft_no,omitempty"`
	Amount  string `json:"amount,omitempty"`
	// ReplyText 直接回复文本（query/out_of_scope/确认执行结果等）
	ReplyText string `json:"reply_text"`
	// ModelErr=true 表示模型调用失败转待确认（区别于真实歧义）
	ModelErr bool `json:"model_err,omitempty"`
}

// PendingOp 是一个待用户确认的写操作。
type PendingOp struct {
	Type            string         `json:"type"` // void | edit | record
	Seq             int64          `json:"seq,omitempty"`
	Edit            *llm.EditField `json:"edit,omitempty"`
	EditAmountCents int64          `json:"edit_amount_cents,omitempty"` // 已复核、展示给用户的新金额
	Entries         []Entry        `json:"entries,omitempty"`           // computed record 的条目（金额已算好）
	Summary         string         `json:"summary"`                     // 预览文本（回执展示）
}

// NowTextFunc 返回当前业务时间文本（'YYYY-MM-DD HH:MM'），供提示词与锚定使用。
func nowText(now time.Time) string {
	return now.In(tz.Location).Format("2006-01-02 15:04")
}

// Pipeline 是解析编排器：L1 硬指令 → L3 模型（工具循环）→ L2 本地兜底。
type Pipeline struct {
	Ledger *ledger.Service
	// ClientFor 从 settings 当前值构建模型客户端（设置变更后热生效）。
	ClientFor func() *llm.Client
	// OpenDraft 给定 open 草稿编号返回 (原文, 追问文本)；用于澄清闭环上下文。
	// 由 inbox 注入（读 pending_drafts），试金石场景为 nil。
	OpenDraft func(draftNo int64) (rawText, clarify string, ok bool)
}

// ParseMessage 是唯一入口。
func (p *Pipeline) ParseMessage(ctx context.Context, text string, now time.Time) (Draft, error) {
	return p.ParseWithDraft(ctx, text, now, 0)
}

// ParseWithDraft 支持携带 open 草稿上下文（澄清闭环）。
// draftNo > 0 时把草稿原文与追问拼进模型输入。
func (p *Pipeline) ParseWithDraft(ctx context.Context, text string, now time.Time, draftNo int64) (Draft, error) {
	nt := nowText(now)

	// L1：确定性硬指令
	if it := MatchIntent(text); it.Kind == IntentVoid {
		return Draft{Kind: "void", PendingOp: &PendingOp{
			Type: "void", Seq: it.Seq,
			Summary: fmt.Sprintf("撤销 #%d", it.Seq),
		}}, nil
	}
	if kind, op := matchConfirmIntent(text); kind != "" {
		return Draft{Kind: kind, PendingOp: op}, nil
	}

	modelInput := text
	if draftNo > 0 && p.OpenDraft != nil {
		if raw, clarify, ok := p.OpenDraft(draftNo); ok {
			modelInput = fmt.Sprintf("[此前消息]：%s\n[你的追问]：%s\n[用户现在的回答]：%s\n（如果现在信息足够，直接给出最终裁决；回答的是金额就按 record 处理）",
				raw, clarify, text)
		}
	}

	// L3：模型已配置则一律先过模型（工具循环），裁决即终审
	if p.ClientFor != nil && p.ClientFor() != nil {
		d, err := p.viaModel(ctx, modelInput, nt, text)
		if err == nil && !d.ModelErr {
			return d, nil
		}
		// 模型调用失败：降级 L2 本地兜底
	}

	// L2：本地解析兜底
	return p.localFallback(text, nt)
}

// matchConfirmIntent 本地直判确认/取消（不进模型：这是对 pending_op 的应答）。
// 支持「确认 #O3」定向形态：多操作并存时用户可指定执行哪一条；
// 无编号时 opNo=0，inbox 按最新 pending op 执行。
func matchConfirmIntent(text string) (kind string, op *PendingOp) {
	s := strings.TrimSpace(text)
	reConfirmNo := regexp.MustCompile(`^(确认|确定)\s*#?\s*O(\d+)$`)
	reCancelNo := regexp.MustCompile(`^(取消)\s*#?\s*O(\d+)$`)
	if m := reConfirmNo.FindStringSubmatch(s); m != nil {
		no, _ := strconv.ParseInt(m[2], 10, 64)
		return "confirm_op", &PendingOp{Type: "confirm", Seq: no}
	}
	if m := reCancelNo.FindStringSubmatch(s); m != nil {
		no, _ := strconv.ParseInt(m[2], 10, 64)
		return "cancel_op", &PendingOp{Type: "cancel", Seq: no}
	}
	switch s {
	case "确认", "确定", "好", "可以", "是的", "对":
		return "confirm_op", nil
	case "取消", "算了", "不确认", "不要", "不":
		return "cancel_op", nil
	}
	return "", nil
}

// localFallback 是模型不可用时的本地兜底（原 L2 层）。
func (p *Pipeline) localFallback(text, nt string) (Draft, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "help", "/help", "帮助":
		return Draft{Kind: "help", ReplyText: helpReply}, nil
	}
	// 查询兜底（启发式，模型不可用时才走到这）：期间/方向口径识别（今年/季度/上周…）
	if scope, ok := isQueryStats(text, tz.Now()); ok {
		d := Draft{Kind: "query", Period: scope.Period.Kind, Value: scope.Period.Value, Month: scope.Period.Value}
		if p.Ledger != nil {
			stats, err := p.Ledger.RangeStats(scope)
			if err != nil {
				return Draft{}, err
			}
			d.ReplyText = getStatsReply(stats)
		}
		return d, nil
	}
	// 纯金额/草稿回复兜底：模型不可用时无法把裸金额锚定到条目（方向/分类缺失），
	// 绝不自动入账——引导网页补全（澄清草稿保持 open，网页可见）。
	if no, amt, ok := matchReplyIntent(text); ok {
		return Draft{
			Kind: "reply", DraftNo: no, Amount: amt,
			ReplyText: "模型暂时不可用，这条金额没法核对入账。请到网页端在「待处理」里补全，或稍后再发一次。",
		}, nil
	}

	exp := ParseExpense(text, nt)
	if exp.IsPlan {
		return Draft{Kind: "out_of_scope", ReplyText: "这是计划/预算，当前没有入账。实际购买后再发我一次。"}, nil
	}
	if exp.OutOfScope != "" {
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

// viaModel 走 L3 模型工具循环并复核裁决。
func (p *Pipeline) viaModel(ctx context.Context, modelInput, nt, rawText string) (Draft, error) {
	client := p.ClientFor()
	if client == nil {
		return Draft{}, fmt.Errorf("模型未配置：请在设置页填写 API 地址/Key/模型名")
	}
	exec := p.toolExecutor()
	res, err := client.Parse(ctx, modelInput, nt, exec)
	if err != nil {
		// 模型失败 → 待确认，不误写
		return Draft{Kind: "clarify", Clarify: "这条我没把握，先记到待确认。你可以在网页补全，或换个说法再发一次。", ReplyText: "这条我没把握，先记到待确认。", ModelErr: true}, nil
	}
	return p.applyModelResult(res, rawText)
}

// applyModelResult 把模型裁决复核转换为 Draft（写操作拦截转待确认）。
func (p *Pipeline) applyModelResult(res llm.Result, rawText string) (Draft, error) {
	switch res.Intent {
	case "query":
		return p.queryFromResult(res, rawText)

	case "void":
		if res.Seq <= 0 {
			return Draft{Kind: "clarify", Clarify: "请告诉我要撤销哪一笔（编号或内容）。", ReplyText: "请告诉我要撤销哪一笔。"}, nil
		}
		return Draft{Kind: "void", PendingOp: &PendingOp{
			Type:    "void",
			Seq:     res.Seq,
			Summary: fmt.Sprintf("撤销 #%d", res.Seq),
		}}, nil

	case "edit":
		if res.Seq <= 0 || res.Edit == nil {
			return Draft{Kind: "clarify", Clarify: "请说明要改哪一笔、改成什么。", ReplyText: "请说明要改哪一笔、改成什么。"}, nil
		}
		edit := res.Edit
		var cents int64
		if edit.Computed {
			if evidence := strings.TrimSpace(edit.AmountEvidence); evidence != "" && !strings.Contains(rawText, evidence) {
				return Draft{Kind: "clarify", Clarify: "修改金额与原文对不上，请直接说改成多少。", ReplyText: "修改金额与原文对不上。"}, nil
			}
			note := strings.ReplaceAll(edit.MathNote, "＝", "=")
			equal := strings.LastIndexByte(note, '=')
			if equal > 0 && strings.TrimSpace(note[:equal]) != "" {
				cents, _ = ParseAmountCents(note[equal+1:])
			}
			if cents <= 0 {
				msg := "算式里没有可用的结果，请直接说要改成多少。"
				return Draft{Kind: "clarify", Clarify: msg, ReplyText: msg}, nil
			}
		} else if edit.AmountEvidence != "" {
			var err error
			cents, err = evidenceToCents(rawText, edit.AmountEvidence)
			if err != nil {
				return Draft{Kind: "clarify", Clarify: "修改金额与原文对不上，请直接说改成多少。", ReplyText: "修改金额与原文对不上。"}, nil
			}
		}
		summary := fmt.Sprintf("修改 #%d", res.Seq)
		if parts := editSummaryFields(edit, cents); parts != "" {
			summary += "：" + parts
		}
		return Draft{Kind: "edit", PendingOp: &PendingOp{
			Type: "edit", Seq: res.Seq, Edit: edit, EditAmountCents: cents, Summary: summary,
		}}, nil

	case "clarify":
		if res.Clarify == "" {
			return Draft{Kind: "clarify", Clarify: "这条我没把握，能再说清楚一点吗？", ReplyText: "这条我没把握，能再说清楚一点吗？"}, nil
		}
		return Draft{Kind: "clarify", Clarify: res.Clarify, ReplyText: res.Clarify}, nil

	case "help":
		return Draft{Kind: "help", ReplyText: helpReply}, nil

	case "out_of_scope":
		note := res.ScopeNote
		if note == "" {
			note = "这条和记账没关系。我可以帮你记账、查收支、改账或撤销流水。"
		}
		return Draft{Kind: "out_of_scope", ReplyText: note}, nil
	}

	// intent=record
	return p.recordFromItems(res, rawText)
}

// queryFromResult 复核 query 裁决：优先 stats 口径，兼容旧 month 字段；
// 口径非法/分类名不存在 → clarify（转待确认兜底），绝不静默改口径。
// 模型给了合法 reply 结构就用模型组织的回复；非法/缺失回退标准表格。
func (p *Pipeline) queryFromResult(res llm.Result, rawText string) (Draft, error) {
	if res.Stats == nil {
		// 旧契约兼容：模型只填 month
		month := res.Month
		if month != "" && (len(month) != 7 || month[4] != '-') {
			return Draft{Kind: "clarify", Clarify: "月份没认出来，请用「本月/上月/12月」这类说法。", ReplyText: "月份没认出来，请补一句月份。"}, nil
		}
		res.Stats = &llm.StatsQuery{Period: tz.PeriodMonth, Value: month}
	}
	scope, minCents, err := p.statsScopeWithThreshold(*res.Stats, rawText)
	if err != nil {
		msg := "这个统计口径我没认出来：" + err.Error() + "。可以用「本月/上月/今年/Q4/上周X到X/只算餐饮」这类说法。"
		return Draft{Kind: "clarify", Clarify: msg, ReplyText: "统计口径没认出来，请换个说法。"}, nil
	}
	d := Draft{Kind: "query", Period: scope.Period.Kind, Value: scope.Period.Value, Month: scope.Period.Value}
	if p.Ledger != nil {
		stats, err := p.resolveStatsScope(scope)
		if err != nil {
			if errors.Is(err, ledger.ErrValidation) || errors.Is(err, ledger.ErrCategoryBad) {
				msg := "这个统计口径查不了：" + err.Error()
				return Draft{Kind: "clarify", Clarify: msg, ReplyText: "统计口径查不了，请换个说法。"}, nil
			}
			return Draft{}, err
		}
		d.ReplyText = p.statsReplyText(stats, *res.Stats, minCents, res)
	}
	return d, nil
}

// statsScopeWithThreshold 复核口径并解析大额阈值：min_amount 必须是用户原话
// 出现过的数字（零误写延伸——查询参数也不接受模型凭空给的值），否则回退默认阈值。
func (p *Pipeline) statsScopeWithThreshold(q llm.StatsQuery, rawText string) (ledger.StatsScope, int64, error) {
	scope, err := statsScopeFromModel(q, tz.Now())
	if err != nil {
		return ledger.StatsScope{}, 0, err
	}
	minCents := int64(0)
	if v := strings.TrimSpace(q.MinAmount); v != "" {
		if strings.Contains(rawText, v) {
			if cents, err := ParseAmountCents(v); err == nil && cents > 0 {
				minCents = cents
			}
		}
		// 阈值不在原话或不可解析：丢弃走默认（不是错误——口径仍可用）
	}
	return scope, minCents, nil
}

// statsReplyText 生成 query 回执文本：有合法 reply 用模型结构，否则标准表格；
// 大额阈值在位时追加「大额」小节；模型 note 追加在最后。
func (p *Pipeline) statsReplyText(stats *ledger.RangeStats, q llm.StatsQuery, minCents int64, res llm.Result) string {
	var parts []string
	if reply, err := validateReply(res.Reply); err == nil && reply != nil && len(reply.Sections) > 0 {
		parts = append(parts, renderReply(reply))
	} else {
		parts = append(parts, getStatsReply(stats))
	}
	if minCents > 0 {
		scope := ledger.StatsScope{
			Period: stats.Period, Direction: stats.Direction,
			Include: q.IncludeCats, Exclude: q.ExcludeCats,
		}
		if bs, err := p.Ledger.BigTxSummary(scope, minCents); err == nil {
			if bs.Count > 0 {
				var b strings.Builder
				fmt.Fprintf(&b, "\n**≥%s 大额**：%d 笔，合计 %s", bs.MinText, bs.Count, centsText(bs.TotalCents))
				for i, t := range bs.Top {
					if i >= 3 {
						break
					}
					note := t.Note
					if note == "" {
						note = t.CategoryName
					}
					fmt.Fprintf(&b, "\n- #%d %s %s（%s）", t.Seq, EscapeMD(note), t.AmountText, t.TxnDate)
				}
				parts = append(parts, b.String())
			} else {
				parts = append(parts, fmt.Sprintf("\n该期间没有 ≥%s 的大额支出。", bs.MinText))
			}
		}
	}
	if res.Note != "" {
		parts = append(parts, res.Note)
	}
	return strings.Join(parts, "\n")
}

// recordFromItems 复核 record 条目：算账（computed）转待确认，原文证据直接入账。
func (p *Pipeline) recordFromItems(res llm.Result, rawText string) (Draft, error) {
	var direct, computed []Entry
	for _, item := range res.Items {
		var cents int64
		if item.Computed {
			// 算账条目：金额来自计算，必须从证据片段里解析出依据单价（仍是原文子串），
			// 最终金额以算式呈现给用户确认——这里只记录，不入库。
			if item.MathNote == "" {
				return Draft{Kind: "clarify", Clarify: "这笔要算一下账，请告诉我算式或直接说总额。", ReplyText: "这笔要算一下账，请告诉我算式或直接说总额。"}, nil
			}
			// 从证据片段提取可解析金额 token 作为"依据"复核（如单价 2.5 元）
			if item.AmountEvidence != "" {
				if _, err := evidenceToCents(rawText, item.AmountEvidence); err != nil {
					// 证据本身不可解析也允许：算账的依据可能就是数量词——但金额必须有出处
					// 若 math_note 里的最终金额无法本地验证，全部交给用户确认兜底
					_ = err
				}
			}
			cents = computedCentsFromNote(item.MathNote)
			if cents <= 0 {
				return Draft{Kind: "clarify", Clarify: fmt.Sprintf("算式「%s」我算不出金额，请直接说总额。", item.MathNote), ReplyText: "算式没算出来，请直接说总额。"}, nil
			}
			// 相对时间锚定与 direct 条目一致：确认流里日期不得静默漂移到今天
			var dateStr string
			if item.TimeExpression != "" {
				if hit, ok := FindDate(item.TimeExpression, tz.Now()); ok {
					dateStr = hit.Date
				} else if hit, ok := FindDate(rawText, tz.Now()); ok {
					dateStr = hit.Date
				} else {
					return Draft{Kind: "clarify", Clarify: "日期没认出来，请用「昨天/12月3号」这类说法，或到网页手动记。", ReplyText: "日期没认出来，请补一句日期。"}, nil
				}
			}
			computed = append(computed, Entry{
				AmountCents: cents, Direction: normalizeDirection(item.DirectionHint, rawText),
				CategoryHint: canonicalCategory(item.CategoryHint), PaymentHint: item.PaymentHint,
				Note: clampNote(item.Note), MathNote: item.MathNote, Date: dateStr,
			})
			continue
		}
		// 原文证据条目：零误写复核
		c, err := evidenceToCents(rawText, item.AmountEvidence)
		if err != nil {
			return Draft{Kind: "clarify", Clarify: "金额识别不一致，请确认这笔的金额。", ReplyText: "金额识别不一致，请确认这笔的金额。"}, nil
		}
		cents = c
		// 相对时间原词锚定到业务时区日期；无法解析则转澄清（宁可不写也不错写）
		var dateStr string
		if item.TimeExpression != "" {
			if hit, ok := FindDate(item.TimeExpression, tz.Now()); ok {
				dateStr = hit.Date
			} else if hit, ok := FindDate(rawText, tz.Now()); ok {
				// 原词不在原文里时退回全文查找
				dateStr = hit.Date
			} else {
				return Draft{Kind: "clarify", Clarify: "日期没认出来，请用「昨天/12月3号」这类说法，或到网页手动记。", ReplyText: "日期没认出来，请补一句日期。"}, nil
			}
		}
		direct = append(direct, Entry{
			AmountCents: cents, Direction: normalizeDirection(item.DirectionHint, rawText),
			CategoryHint: canonicalCategory(item.CategoryHint), PaymentHint: item.PaymentHint,
			Note: clampNote(item.Note), Date: dateStr,
		})
	}

	// 合计条目（total_group）：方向必须本地锚定原文（收入词→income，否则支出），
	// 锚定失败转澄清——绝不默认记支出（「红包一共收了 100」会被错记成支出）。
	if len(direct) == 0 && len(computed) == 0 && res.TotalGroup != nil {
		cents, err := evidenceToCents(rawText, res.TotalGroup.Evidence)
		if err != nil {
			return Draft{Kind: "clarify", Clarify: "金额识别不一致，请确认这笔的金额。", ReplyText: "金额识别不一致，请确认这笔的金额。"}, nil
		}
		dir := detectDirectionStrict(rawText)
		if dir == "" {
			return Draft{Kind: "clarify", Clarify: "这笔是收入还是支出？", ReplyText: "这笔是收入还是支出？"}, nil
		}
		direct = []Entry{{AmountCents: cents, Direction: dir, Note: strings.Join(res.TotalGroup.ItemNotes, "+")}}
	}

	if len(direct) == 0 && len(computed) == 0 {
		if res.Clarify != "" {
			return Draft{Kind: "clarify", Clarify: res.Clarify, ReplyText: res.Clarify}, nil
		}
		return Draft{Kind: "clarify", Clarify: "这条我没解析出金额，花了多少钱？", ReplyText: "这条我没解析出金额，花了多少钱？"}, nil
	}

	// 有算账条目 → 整批转待确认（一并预览，确认后一次入账）
	if len(computed) > 0 {
		all := append(append([]Entry{}, direct...), computed...)
		return Draft{Kind: "record", PendingOp: &PendingOp{
			Type:    "record",
			Entries: all,
			Summary: recordPreviewText(all),
		}}, nil
	}

	return Draft{
		Kind: "record", Entries: direct, TotalOf: totalOfOf(res),
		ReplyText: recordReplyText(direct, totalOfOf(res)),
	}, nil
}

// totalOfOf 提取合计分项备注。
func totalOfOf(res llm.Result) []string {
	if res.TotalGroup != nil {
		return res.TotalGroup.ItemNotes
	}
	return nil
}

// computedCentsFromNote 从算式文本里提取最终金额（等号/冒号后的最后一个金额 token）。
// 算式本身是模型给的，金额仍会经用户确认后才入账——这里只求一个预览值。
func computedCentsFromNote(note string) int64 {
	tokens := extractAmounts(note)
	if len(tokens) == 0 {
		return 0
	}
	// 取算式里最后一个可解析金额作为结果（约定算式以「=7.5元」收尾）
	for i := len(tokens) - 1; i >= 0; i-- {
		if c, err := ParseAmountCents(tokens[i].raw); err == nil {
			return c
		}
	}
	return 0
}

// recordPreviewText 生成待确认记账的预览文本。
func recordPreviewText(entries []Entry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "以下记账待你确认（共 %d 笔）：", len(entries))
	for _, e := range entries {
		dir := "支出"
		if e.Direction == "income" {
			dir = "收入"
		}
		fmt.Fprintf(&b, "\n- %s %s **%s 元**", dir, EscapeMD(e.Note), ledger.FormatCents(e.AmountCents))
		if e.MathNote != "" {
			fmt.Fprintf(&b, "（%s）", EscapeMD(e.MathNote))
		}
		if e.Date != "" {
			fmt.Fprintf(&b, "，%s", e.Date)
		}
	}
	return b.String()
}

// editSummaryFields 生成修改预览的字段列表。
func editSummaryFields(e *llm.EditField, cents int64) string {
	var parts []string
	if cents > 0 {
		amount := "金额→" + ledger.FormatCents(cents) + " 元"
		if e.Computed {
			amount += "（" + EscapeMD(e.MathNote) + "）"
		}
		parts = append(parts, amount)
	}
	if e.CategoryHint != "" {
		parts = append(parts, "分类→"+e.CategoryHint)
	}
	if e.Note != "" {
		parts = append(parts, "备注→"+e.Note)
	}
	if e.TimeExpression != "" {
		parts = append(parts, "日期→"+e.TimeExpression)
	}
	if e.DirectionHint == "income" {
		parts = append(parts, "方向→收入")
	}
	if e.DirectionHint == "expense" {
		parts = append(parts, "方向→支出")
	}
	return strings.Join(parts, "、")
}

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
	// 转账类（2026-12-09：按收支方向入账，迁移 0007 种子）
	"转账", "还款", "退款",
}

// canonicalCategory 把模型给出的分类词映射到标准分类；映射不到返回空串
// （空串 = 入库时走待分类，不会挂错）。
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

func centsText(c int64) string { return ledger.FormatCents(c) }
