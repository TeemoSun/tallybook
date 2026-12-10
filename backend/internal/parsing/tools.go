package parsing

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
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

		case llm.ToolTopTx:
			a, scope, err := p.insightScopeArgs(argsJSON)
			if err != nil {
				return "", err
			}
			if d, _ := a["direction"].(string); d == "income" || d == "expense" {
				scope.Direction = ledger.Direction(d)
			}
			if c, _ := a["category"].(string); strings.TrimSpace(c) != "" {
				scope.Include = []string{strings.TrimSpace(c)}
			}
			n := clampInt(a, 1, ledger.TopMaxN, ledger.TopDefaultN)
			var minCents int64
			if m, ok := a["min_amount"].(float64); ok && m > 0 {
				minCents = int64(m * 100)
			}
			tops, err := p.Ledger.TopTx(scope, n)
			if err != nil {
				return "", err
			}
			return topTxJSON(tops, minCents), nil

		case llm.ToolDaily:
			_, scope, err := p.insightScopeArgs(argsJSON)
			if err != nil {
				return "", err
			}
			ds, err := p.Ledger.DailyStats(scope)
			if err != nil {
				return "", err
			}
			return dailyJSON(ds), nil

		case llm.ToolTrend:
			var a struct {
				Months int `json:"months"`
			}
			_ = json.Unmarshal([]byte(argsJSON), &a)
			if a.Months <= 0 {
				a.Months = 3
			}
			tr, err := p.Ledger.MonthlyTrend(a.Months, tz.Now())
			if err != nil {
				return "", err
			}
			return trendJSON(tr), nil

		case llm.ToolNoteStats:
			a, scope, err := p.insightScopeArgs(argsJSON)
			if err != nil {
				return "", err
			}
			if d, _ := a["direction"].(string); d == "income" || d == "expense" {
				scope.Direction = ledger.Direction(d)
			}
			ns, err := p.Ledger.NoteStats(scope, clampInt(a, 1, ledger.NoteMaxN, ledger.NoteDefaultN))
			if err != nil {
				return "", err
			}
			return noteStatsJSON(ns), nil

		case llm.ToolWeekday:
			_, scope, err := p.insightScopeArgs(argsJSON)
			if err != nil {
				return "", err
			}
			ws, err := p.Ledger.WeekdayStats(scope)
			if err != nil {
				return "", err
			}
			return weekdayJSON(ws), nil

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

// insightScopeArgs 解析洞察类工具的公共参数（period 口径 + direction 留给调用方）。
// 返回原始参数 map（取 limit/min_amount 等散参）与解析好的 StatsScope。
func (p *Pipeline) insightScopeArgs(argsJSON string) (map[string]any, ledger.StatsScope, error) {
	var a map[string]any
	if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
		return nil, ledger.StatsScope{}, fmt.Errorf("参数错误")
	}
	str := func(k string) string {
		v, _ := a[k].(string)
		return v
	}
	q := llm.StatsQuery{
		Period:    str("period"),
		Value:     str("value"),
		StartDate: str("start_date"),
		EndDate:   str("end_date"),
		Direction: str("direction"),
	}
	scope, err := statsScopeFromQuery(q)
	if err != nil {
		return nil, ledger.StatsScope{}, err
	}
	return a, scope, nil
}

// clampInt 从参数 map 取整型并钳制到 [min,max]，缺省 def。
func clampInt(a map[string]any, min, max, def int) int {
	n := 0
	switch v := a["limit"].(type) {
	case float64:
		n = int(v)
	case string:
		var err error
		n, err = strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return def
		}
	default:
		return def
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

// insightJSON 辅助：把 TxInsight 行压缩成对象。
func insightRow(b *strings.Builder, t ledger.TxInsight) {
	fmt.Fprintf(b, `{"seq":%d,"note":%q,"amount":"%s","direction":%q,"category":%q,"date":%q,"weekday":%q}`,
		t.Seq, t.Note, t.AmountText, string(t.Direction), t.CategoryName, t.TxnDate, t.Weekday)
}

// topTxJSON 喂给模型的 Top N 结果。
func topTxJSON(tops []ledger.TxInsight, minCents int64) string {
	var b strings.Builder
	b.WriteString("[")
	for i, t := range tops {
		if i > 0 {
			b.WriteString(",")
		}
		insightRow(&b, t)
	}
	b.WriteString("]")
	if minCents > 0 {
		return fmt.Sprintf(`{"min_amount":%q,"rows":%s}`, ledger.FormatCents(minCents), b.String())
	}
	return b.String()
}

// dailyJSON 喂给模型的按日聚合（日均/峰值已算好；明细最多 31 行防超长）。
func dailyJSON(ds *ledger.DailyStats) string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"total":"%s","count":%d,"active_days":%d,"avg_per_day":"%s","avg_per_active_day":"%s"`,
		ledger.FormatCents(ds.TotalCents), ds.TotalCount, ds.ActiveDays,
		ledger.FormatCents(ds.AvgPerDay), ledger.FormatCents(ds.AvgPerActive))
	if ds.PeakDay != "" {
		fmt.Fprintf(&b, `,"peak":{"date":%q,"amount":"%s"}`, ds.PeakDay, ledger.FormatCents(ds.PeakCents))
	}
	b.WriteString(`,"days":[`)
	for i, d := range ds.Days {
		if i >= 31 {
			fmt.Fprintf(&b, `,{"date":"…","note":"其余 %d 天略"} `, len(ds.Days)-31)
			break
		}
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"date":%q,"weekday":%q,"expense":"%s","count":%d}`,
			d.Date, d.Weekday, ledger.FormatCents(d.ExpenseCents), d.ExpenseCount)
	}
	b.WriteString("]}")
	return b.String()
}

// trendJSON 喂给模型的近 N 月趋势（环比已算好）。
func trendJSON(tr *ledger.MonthlyTrend) string {
	var b strings.Builder
	b.WriteString(`{"months":[`)
	for i, m := range tr.Months {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"month":%q,"income":"%s","expense":"%s","count":%d`,
			m.Month, ledger.FormatCents(m.IncomeCents), ledger.FormatCents(m.ExpenseCents), m.Count)
		if i > 0 {
			fmt.Fprintf(&b, `,"delta_expense":%d,"delta_pct":%.1f`, m.ExpenseDeltaCents, m.ExpenseDeltaPct)
		}
		b.WriteString("}")
	}
	b.WriteString("]")
	if tr.LastFullMonth != "" {
		fmt.Fprintf(&b, `,"last_full_month":%q,"last_full_delta":%d,"last_full_delta_pct":%.1f}`,
			tr.LastFullMonth, tr.LastFullDeltaCts, tr.LastFullDeltaPct)
	} else {
		b.WriteString("}")
	}
	return b.String()
}

// noteStatsJSON 喂给模型的事项 Top N。
func noteStatsJSON(ns []ledger.NoteStat) string {
	var b strings.Builder
	b.WriteString("[")
	for i, n := range ns {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"note":%q,"amount":"%s","count":%d}`, n.Note, ledger.FormatCents(n.AmountCents), n.Count)
	}
	b.WriteString("]")
	return b.String()
}

// weekdayJSON 喂给模型的星期分布（占比已算好）。
func weekdayJSON(ws []ledger.WeekdayStat) string {
	var b strings.Builder
	b.WriteString("[")
	for i, w := range ws {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"weekday":%q,"amount":"%s","count":%d,"pct":%.1f}`, w.Weekday, ledger.FormatCents(w.AmountCents), w.Count, w.Pct)
	}
	b.WriteString("]")
	return b.String()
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
