package parsing

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// toolExecutor 构建模型只读工具执行器（查流水/月结/分类，无写权限）。
// 工具结果压缩成紧凑 JSON 文本喂回模型；模型拿到的编号/分类名即真实账本数据。
func (p *Pipeline) toolExecutor() llm.ToolExecutor {
	return func(ctx context.Context, name, argsJSON string) (string, error) {
		if p.Ledger == nil {
			return "", fmt.Errorf("账本不可用")
		}
		switch name {
		case llm.ToolSearchTx:
			var a struct {
				Month     string `json:"month"`
				Direction string `json:"direction"`
				Category  string `json:"category"`
				Q         string `json:"q"`
				Limit     int    `json:"limit"`
			}
			if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
				return "", fmt.Errorf("参数错误")
			}
			f := ledger.TxFilter{Month: a.Month, Q: a.Q, Limit: a.Limit}
			if f.Limit <= 0 || f.Limit > 20 {
				f.Limit = 10
			}
			if a.Direction == "income" || a.Direction == "expense" {
				f.Direction = ledger.Direction(a.Direction)
			}
			if a.Category != "" {
				// 分类名 → id（方向未知时双向都试）
				for _, dir := range []ledger.Direction{ledger.Expense, ledger.Income} {
					if c, err := p.Ledger.FindCategoryByName(dir, a.Category); err == nil && c != nil {
						f.CategoryID = &c.ID
						break
					}
				}
			}
			txs, err := p.Ledger.ListTx(f)
			if err != nil {
				return "", err
			}
			return searchTxJSON(txs), nil

		case llm.ToolMonthStats:
			var a struct {
				Month string `json:"month"`
			}
			_ = json.Unmarshal([]byte(argsJSON), &a)
			stats, err := p.Ledger.MonthStats(a.Month)
			if err != nil {
				return "", err
			}
			return statsJSON(stats), nil

		case llm.ToolGetStats:
			var a llm.StatsQuery
			if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
				return "", fmt.Errorf("参数错误")
			}
			scope, err := statsScopeFromQuery(a)
			if err != nil {
				return "", err
			}
			stats, err := p.Ledger.RangeStats(scope)
			if err != nil {
				return "", err
			}
			return rangeStatsJSON(stats), nil

		case llm.ToolListCats:
			var out []map[string]any
			for _, dir := range []ledger.Direction{ledger.Expense, ledger.Income} {
				cats, err := p.Ledger.ListCategories(dir, false)
				if err != nil {
					return "", err
				}
				for _, c := range cats {
					out = append(out, map[string]any{"name": c.Name, "direction": string(dir), "enabled": c.Enabled})
				}
			}
			b, _ := json.Marshal(out)
			return string(b), nil
		}
		return "", fmt.Errorf("未知工具 %q", name)
	}
}

// txJSON 是喂给模型的流水摘要（压缩字段，不暴露内部 id 之外的东西）。
func searchTxJSON(txs []ledger.Transaction) string {
	if len(txs) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteString("[")
	for i, t := range txs {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(fmt.Sprintf(`{"seq":%d,"note":%q,"amount":"%s","direction":%q,"category":%q,"date":%q,"status":%q}`,
			t.Seq, t.Note, ledger.FormatCents(t.AmountCents), string(t.Direction), t.CategoryName, t.TxnDate, string(t.Status)))
	}
	b.WriteString("]")
	return b.String()
}

// statsJSON 喂给模型的月结摘要（含分类占比）。
func statsJSON(s *ledger.MonthStats) string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"month":%q,"income":"%s","expense":"%s","balance":"%s","expense_breakdown":[`,
		s.Month, ledger.FormatCents(s.IncomeCents), ledger.FormatCents(s.ExpenseCents), ledger.FormatCents(s.BalanceCents))
	for i, bd := range s.ExpenseBreakdown {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"category":%q,"amount":"%s","count":%d}`, bd.CategoryName, ledger.FormatCents(bd.AmountCents), bd.Count)
	}
	b.WriteString("],\"income_breakdown\":[")
	for i, bd := range s.IncomeBreakdown {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"category":%q,"amount":"%s","count":%d}`, bd.CategoryName, ledger.FormatCents(bd.AmountCents), bd.Count)
	}
	b.WriteString("]}")
	return b.String()
}

// statsScopeFromQuery 把模型的统计口径转换为账本查询口径（复核入口）。
func statsScopeFromQuery(q llm.StatsQuery) (ledger.StatsScope, error) {
	period, err := tz.ValidatePeriod(q.Period, periodValue(q), tz.Now())
	if err != nil {
		return ledger.StatsScope{}, err
	}
	scope := ledger.StatsScope{Period: period}
	if q.Direction == "income" || q.Direction == "expense" {
		scope.Direction = ledger.Direction(q.Direction)
	} else if q.Direction != "" {
		return ledger.StatsScope{}, fmt.Errorf("direction 必须是 income|expense 或空")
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

// periodValue 决定 ValidatePeriod 的 value 入参：range 用起止区间，其他用 value。
func periodValue(q llm.StatsQuery) string {
	if q.Period == tz.PeriodRange {
		return q.StartDate + ".." + q.EndDate
	}
	return q.Value
}

// rangeStatsJSON 喂给模型的期间统计摘要（含口径说明与分类占比）。
func rangeStatsJSON(s *ledger.RangeStats) string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"period":%q,"value":%q,"start":%q,"end":%q`,
		s.Period.Kind, s.Period.Value, s.Period.Start, s.Period.End)
	if s.ScopeNote != "" {
		fmt.Fprintf(&b, `,"scope":%q`, s.ScopeNote)
	}
	fmt.Fprintf(&b, `,"income":"%s","income_count":%d,"expense":"%s","expense_count":%d,"balance":"%s"`,
		ledger.FormatCents(s.IncomeCents), s.IncomeCount,
		ledger.FormatCents(s.ExpenseCents), s.ExpenseCount,
		ledger.FormatCents(s.BalanceCents))
	if s.Direction == "" || s.Direction == ledger.Expense {
		writeBreakdown(&b, "expense_breakdown", s.ExpenseBreakdown)
	}
	if s.Direction == "" || s.Direction == ledger.Income {
		writeBreakdown(&b, "income_breakdown", s.IncomeBreakdown)
	}
	b.WriteString("}")
	return b.String()
}

func writeBreakdown(b *strings.Builder, key string, items []ledger.Breakdown) {
	fmt.Fprintf(b, `,%s":[`, key)
	for i, bd := range items {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(b, `{"category":%q,"amount":"%s","count":%d}`, bd.CategoryName, ledger.FormatCents(bd.AmountCents), bd.Count)
	}
	b.WriteString("]")
}
