package parsing

import (
	"fmt"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// statsScopeFromModel 把模型裁决的统计口径复核转换为账本查询口径。
// 逐字段校验并产出可读错误（编排层转 clarify，绝不静默忽略）。
func statsScopeFromModel(q llm.StatsQuery, now time.Time) (ledger.StatsScope, error) {
	switch q.Direction {
	case "income", "expense", "":
	default:
		return ledger.StatsScope{}, fmt.Errorf("统计方向只能是收入或支出")
	}
	period, err := tz.ValidatePeriod(q.Period, periodValueOf(q), now)
	if err != nil {
		return ledger.StatsScope{}, err
	}
	scope := ledger.StatsScope{Period: period}
	if q.Direction != "" {
		scope.Direction = ledger.Direction(q.Direction)
	}
	for _, c := range q.IncludeCats {
		if name := strings.TrimSpace(c); name != "" {
			scope.Include = append(scope.Include, name)
		}
	}
	for _, c := range q.ExcludeCats {
		if name := strings.TrimSpace(c); name != "" {
			scope.Exclude = append(scope.Exclude, name)
		}
	}
	return scope, nil
}

// periodValueOf 决定 ValidatePeriod 的 value 入参：range 用起止区间，其他用 value。
func periodValueOf(q llm.StatsQuery) string {
	if q.Period == tz.PeriodRange {
		return q.StartDate + ".." + q.EndDate
	}
	return q.Value
}

// resolveStatsScope 执行账本统计（编排统一出口，Ledger 可能为 nil）。
func (p *Pipeline) resolveStatsScope(scope ledger.StatsScope) (*ledger.RangeStats, error) {
	if p.Ledger == nil {
		return nil, ledger.ErrNotFound
	}
	return p.Ledger.RangeStats(scope)
}

// periodTitle 生成口径标题（回执第一行）。
func periodTitle(period tz.Period) string {
	switch period.Kind {
	case tz.PeriodMonth:
		return period.Value + " 月结"
	case tz.PeriodQuarter:
		return period.Value + " 季度账单"
	case tz.PeriodYear:
		return period.Value + " 年度账单"
	case tz.PeriodAll:
		return "全部账单汇总"
	default:
		return fmt.Sprintf("%s ~ %s 账单", period.Start, period.End)
	}
}

// replySectionKinds 是自由回复分区的白名单（超出即拒绝整个 reply，回退标准表格）。
var replySectionKinds = map[string]bool{"table": true, "bullets": true, "paragraph": true}

// replyLimits 防超长（微信消息限制）。
const (
	replyMaxSections  = 5
	replyMaxRows      = 8
	replyMaxItems     = 8
	replyMaxTextRunes = 120
	replyMaxHeadline  = 30
)

// validateReply 复核模型给的 reply 结构：kind 白名单、字段类型、长度钳制。
// 非法 → 返回错误（调用方回退标准表格回复，不中断服务）。
func validateReply(r *llm.Reply) (*llm.Reply, error) {
	if r == nil {
		return nil, nil
	}
	out := &llm.Reply{
		Headline: clampRunes(r.Headline, replyMaxHeadline),
		Followup: clampRunes(r.Followup, replyMaxTextRunes),
	}
	for _, s := range r.Sections {
		if len(out.Sections) >= replyMaxSections {
			break
		}
		if !replySectionKinds[s.Kind] {
			return nil, fmt.Errorf("reply 分区类型非法: %q", s.Kind)
		}
		ns := llm.ReplySection{Kind: s.Kind, Title: clampRunes(s.Title, replyMaxHeadline)}
		switch s.Kind {
		case "table":
			for _, row := range s.Rows {
				if len(ns.Rows) >= replyMaxRows {
					break
				}
				cells := make([]string, 0, len(row))
				for _, c := range row {
					cells = append(cells, clampRunes(c, 24))
				}
				ns.Rows = append(ns.Rows, cells)
			}
		case "bullets":
			for _, it := range s.Items {
				if len(ns.Items) >= replyMaxItems {
					break
				}
				ns.Items = append(ns.Items, clampRunes(it, replyMaxTextRunes))
			}
		case "paragraph":
			ns.Text = clampRunes(s.Text, replyMaxTextRunes)
		}
		out.Sections = append(out.Sections, ns)
	}
	return out, nil
}

// clampRunes 按 rune 截断并去首尾空白。
func clampRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n])
}

// renderReply 把模型 reply 结构渲染成微信 Markdown（转义/格式安全全在后端）。
// 表格行内单元格经 EscapeMD；首列或含 # 编号的编号不二次转义。
func renderReply(r *llm.Reply) string {
	var b strings.Builder
	if r.Headline != "" {
		fmt.Fprintf(&b, "**%s**\n\n", EscapeMD(r.Headline))
	}
	for _, s := range r.Sections {
		if s.Title != "" {
			fmt.Fprintf(&b, "\n**%s**\n", EscapeMD(s.Title))
		}
		switch s.Kind {
		case "table":
			for i, row := range s.Rows {
				if len(row) == 0 {
					continue
				}
				cells := make([]string, len(row))
				for j, c := range row {
					cells[j] = EscapeMD(c)
				}
				fmt.Fprintf(&b, "| %s |\n", strings.Join(cells, " | "))
				if i == 0 {
					b.WriteString("|" + strings.Repeat("---|", len(row)) + "\n")
				}
			}
		case "bullets":
			for _, it := range s.Items {
				fmt.Fprintf(&b, "- %s\n", EscapeMD(it))
			}
		case "paragraph":
			fmt.Fprintf(&b, "\n%s\n", EscapeMD(s.Text))
		}
		b.WriteString("\n")
	}
	if r.Followup != "" {
		fmt.Fprintf(&b, "\n_%s_\n", EscapeMD(r.Followup))
	}
	return strings.TrimRight(b.String(), "\n")
}
// getStatsReply 生成口径化统计回执（微信 Markdown 表格）。
// 模型 note 会在编排层追加在本回复之后。
func getStatsReply(stats *ledger.RangeStats) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**%s**\n\n", periodTitle(stats.Period))
	b.WriteString("| 收入 | 支出 | 结余 |\n|---|---|---|\n")
	fmt.Fprintf(&b, "| %s | %s | %s |\n",
		centsText(stats.IncomeCents), centsText(stats.ExpenseCents), centsText(stats.BalanceCents))
	if stats.IncomeCount > 0 || stats.ExpenseCount > 0 {
		fmt.Fprintf(&b, "\n共 %d 笔（收入 %d / 支出 %d）", stats.IncomeCount+stats.ExpenseCount, stats.IncomeCount, stats.ExpenseCount)
	}
	if stats.ScopeNote != "" {
		b.WriteString("\n" + stats.ScopeNote)
	}
	b.WriteString("\n_统计日期 " + tz.TodayString() + "_")
	return b.String()
}
