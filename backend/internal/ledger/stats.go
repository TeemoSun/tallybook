package ledger

import (
	"database/sql"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// MonthStats 是月度收支汇总。
type MonthStats struct {
	Month            string      `json:"month"`        // 'YYYY-MM'
	IncomeCents      int64       `json:"income_cents"` // 统计口径：仅 active
	ExpenseCents     int64       `json:"expense_cents"`
	BalanceCents     int64       `json:"balance_cents"` // income - expense
	IncomeBreakdown  []Breakdown `json:"income_breakdown"`
	ExpenseBreakdown []Breakdown `json:"expense_breakdown"`
}

// Breakdown 是分类占比行。
type Breakdown struct {
	CategoryID   *int64 `json:"category_id,omitempty"`
	CategoryName string `json:"category_name"`
	AmountCents  int64  `json:"amount_cents"`
	Count        int64  `json:"count"`
}

// MonthStats 汇总指定月份（'YYYY-MM'，空 = 当前月）的收入/支出/结余与分类占比。
func (s *Service) MonthStats(month string) (*MonthStats, error) {
	if month == "" {
		month = tz.Now().Format("2006-01")
	}
	start, end, err := tz.MonthBounds(month)
	if err != nil {
		return nil, validErr("%v", err)
	}
	stats := &MonthStats{Month: month}
	if err := s.db.QueryRow(
		`SELECT
		   COALESCE(SUM(CASE WHEN direction='income'  THEN amount_cents END), 0),
		   COALESCE(SUM(CASE WHEN direction='expense' THEN amount_cents END), 0)
		 FROM transactions
		 WHERE txn_date >= ? AND txn_date < ? AND status = 'active'`,
		start, end,
	).Scan(&stats.IncomeCents, &stats.ExpenseCents); err != nil {
		return nil, err
	}
	if stats.IncomeBreakdown, err = s.statsBreakdown("income", start, end); err != nil {
		return nil, err
	}
	if stats.ExpenseBreakdown, err = s.statsBreakdown("expense", start, end); err != nil {
		return nil, err
	}
	stats.BalanceCents = stats.IncomeCents - stats.ExpenseCents
	return stats, nil
}

func (s *Service) statsBreakdown(direction, start, end string) ([]Breakdown, error) {
	rows, err := s.db.Query(
		`SELECT t.category_id, COALESCE(c.name, '待分类'),
		        SUM(t.amount_cents), COUNT(*)
		 FROM transactions t LEFT JOIN categories c ON c.id = t.category_id
		 WHERE t.txn_date >= ? AND t.txn_date < ? AND t.status = 'active' AND t.direction = ?
		 GROUP BY t.category_id, c.name
		 ORDER BY SUM(t.amount_cents) DESC`,
		start, end, direction,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Breakdown
	for rows.Next() {
		var b Breakdown
		var catID sql.NullInt64
		if err := rows.Scan(&catID, &b.CategoryName, &b.AmountCents, &b.Count); err != nil {
			return nil, err
		}
		if catID.Valid {
			id := catID.Int64
			b.CategoryID = &id
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
