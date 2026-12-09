package parsing

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/parsing/llm"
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
