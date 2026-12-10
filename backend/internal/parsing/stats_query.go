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
