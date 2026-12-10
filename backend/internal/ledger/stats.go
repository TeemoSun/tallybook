package ledger

import (
	"database/sql"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// 分类筛选上限（防提示词/参数塞爆；够覆盖「餐饮+交通+日用」类口语组合）。
const statsMaxCats = 5

// RangeStats 是任意期间的收支汇总（统计口径：仅 active）。
type RangeStats struct {
	Period      tz.Period   `json:"period"` // 期间口径（kind/value/start/end）
	Direction   Direction   `json:"direction,omitempty"` // 空 = 双向
	IncomeCents  int64      `json:"income_cents"`
	ExpenseCents int64      `json:"expense_cents"`
	BalanceCents int64      `json:"balance_cents"` // income - expense
	IncomeCount  int64      `json:"income_count"`
	ExpenseCount int64      `json:"expense_count"`
	IncomeBreakdown  []Breakdown `json:"income_breakdown"`
	ExpenseBreakdown []Breakdown `json:"expense_breakdown"`
	// 口径说明（分类筛选时非空，回执与前端展示用）
	ScopeNote string `json:"scope_note,omitempty"`
}

// Breakdown 是分类占比行。
type Breakdown struct {
	CategoryID   *int64 `json:"category_id,omitempty"`
	CategoryName string `json:"category_name"`
	AmountCents  int64  `json:"amount_cents"`
	Count        int64  `json:"count"`
}

// StatsScope 是统计口径：期间 + 方向 + 分类包含/剔除。
// Include/Exclude 填分类名（与流水同名的收入/支出分类都可匹配，方向明确时收敛）；
// 两者互斥；「待分类」仅在 Exclude 中有语义（剔除无分类流水）。
type StatsScope struct {
	Period    tz.Period
	Direction Direction
	Include   []string
	Exclude   []string
}

// validate 规范化分类筛选：校验互斥、数量、名字存在；返回（包含 ids, 排除 ids,
// 是否剔除待分类）。名字解析对流水分类名做精确匹配。
func (s *Service) resolveStatsCats(scope StatsScope) (includeIDs, excludeIDs []int64, excludeUncategorized bool, err error) {
	if len(scope.Include) > 0 && len(scope.Exclude) > 0 {
		return nil, nil, false, validErr("分类不能同时指定包含和剔除")
	}
	if len(scope.Include) > statsMaxCats || len(scope.Exclude) > statsMaxCats {
		return nil, nil, false, validErr("分类筛选最多 %d 个", statsMaxCats)
	}
	cats, err := s.ListCategories("", true)
	if err != nil {
		return nil, nil, false, err
	}
	// 同名分类可能双向都有（转账/退款/其他）；名字 → 双向 id 集合
	nameIDs := map[string][]int64{}
	unknown := map[string]bool{}
	for _, c := range cats {
		nameIDs[c.Name] = append(nameIDs[c.Name], c.ID)
	}
	collect := func(names []string) []int64 {
		var ids []int64
		for _, name := range names {
			if name == "待分类" {
				// 包含「待分类」没有意义（用空分类聚合即可），只允许出现在剔除里
				if len(scope.Include) > 0 {
					err = validErr("「待分类」不能用于包含筛选")
					return nil
				}
				excludeUncategorized = true
				continue
			}
			ids2, ok := nameIDs[name]
			if !ok {
				unknown[name] = true
				continue
			}
			ids = append(ids, ids2...)
		}
		return ids
	}
	includeIDs = collect(scope.Include)
	if err != nil {
		return nil, nil, false, err
	}
	excludeIDs = collect(scope.Exclude)
	if err != nil {
		return nil, nil, false, err
	}
	if len(unknown) > 0 {
		names := make([]string, 0, len(unknown))
		for name := range unknown {
			names = append(names, name)
		}
		return nil, nil, false, validErr("账本里没有这些分类：%s", strings.Join(names, "、"))
	}
	return includeIDs, excludeIDs, excludeUncategorized, nil
}

// RangeStats 按口径聚合收支（SQL 级过滤，金额不做模型口算）。
func (s *Service) RangeStats(scope StatsScope) (*RangeStats, error) {
	if scope.Direction != "" && !scope.Direction.Valid() {
		return nil, validErr("direction 必须是 income|expense")
	}
	includeIDs, excludeIDs, excludeUncat, err := s.resolveStatsCats(scope)
	if err != nil {
		return nil, err
	}

	conds := []string{"t.status = 'active'"}
	var args []any
	if scope.Period.Kind != tz.PeriodAll {
		if scope.Period.Start == "" || scope.Period.End == "" {
			return nil, validErr("期间起止日期缺失")
		}
		conds = append(conds, "t.txn_date >= ?", "t.txn_date < ?")
		args = append(args, scope.Period.Start, scope.Period.EndExcl())
	}
	if scope.Direction != "" {
		conds = append(conds, "t.direction = ?")
		args = append(args, string(scope.Direction))
	}
	if len(includeIDs) > 0 {
		conds = append(conds, "t.category_id IN ("+placeholders(len(includeIDs))+")")
		for _, id := range includeIDs {
			args = append(args, id)
		}
	}
	if len(excludeIDs) > 0 {
		conds = append(conds, "(t.category_id IS NULL OR t.category_id NOT IN ("+placeholders(len(excludeIDs))+"))")
		for _, id := range excludeIDs {
			args = append(args, id)
		}
	}
	if excludeUncat {
		conds = append(conds, "t.category_id IS NOT NULL")
	}
	where := strings.Join(conds, " AND ")

	stats := &RangeStats{
		Period:    scope.Period,
		Direction: scope.Direction,
		ScopeNote: scopeNote(scope, includeIDs, excludeIDs, excludeUncat),
	}
	if err := s.db.QueryRow(
		`SELECT
		   COALESCE(SUM(CASE WHEN direction='income'  THEN amount_cents END), 0),
		   COALESCE(SUM(CASE WHEN direction='expense' THEN amount_cents END), 0),
		   COALESCE(SUM(CASE WHEN direction='income'  THEN 1 END), 0),
		   COALESCE(SUM(CASE WHEN direction='expense' THEN 1 END), 0)
		 FROM transactions t WHERE `+where,
		args...,
	).Scan(&stats.IncomeCents, &stats.ExpenseCents, &stats.IncomeCount, &stats.ExpenseCount); err != nil {
		return nil, err
	}
	stats.BalanceCents = stats.IncomeCents - stats.ExpenseCents

	// 方向筛选时只查对应方向的占比，避免无效半边
	dirs := []Direction{Income, Expense}
	if scope.Direction != "" {
		dirs = []Direction{scope.Direction}
	}
	for _, dir := range dirs {
		rows, err := s.db.Query(
			`SELECT t.category_id, COALESCE(c.name, '待分类'),
			        SUM(t.amount_cents), COUNT(*)
			 FROM transactions t LEFT JOIN categories c ON c.id = t.category_id
			 WHERE `+where+` AND t.direction = ?
			 GROUP BY t.category_id, c.name
			 ORDER BY SUM(t.amount_cents) DESC`,
			append(args, string(dir))...,
		)
		if err != nil {
			return nil, err
		}
		breakdown, err := scanBreakdown(rows)
		if err != nil {
			return nil, err
		}
		if dir == Income {
			stats.IncomeBreakdown = breakdown
		} else {
			stats.ExpenseBreakdown = breakdown
		}
	}
	return stats, nil
}

func scanBreakdown(rows *sql.Rows) ([]Breakdown, error) {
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

// scopeNote 生成口径说明（回执/前端展示）。
func scopeNote(scope StatsScope, includeIDs, excludeIDs []int64, excludeUncat bool) string {
	var parts []string
	if len(scope.Include) > 0 {
		parts = append(parts, "仅统计 "+strings.Join(scope.Include, "、"))
	}
	if len(scope.Exclude) > 0 {
		parts = append(parts, "已剔除 "+strings.Join(scope.Exclude, "、"))
	}
	if excludeUncat && len(scope.Exclude) == 0 {
		parts = append(parts, "已剔除 待分类")
	}
	if len(parts) == 0 {
		return ""
	}
	return "(" + strings.Join(parts, "；") + ")"
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// ParseStatsRequest 把 HTTP 查询参数转换为期间口径（webapi /api/stats 用）。
// month 参数兼容旧接口；period 缺省为 month。
func ParseStatsRequest(period, value, startDate, endDate, month string) (tz.Period, error) {
	if month != "" && period == "" {
		period, value = tz.PeriodMonth, month
	}
	p, err := tz.ValidatePeriod(period, periodHTTPValue(period, value, startDate, endDate), time.Now())
	if err != nil {
		return tz.Period{}, validErr("%v", err)
	}
	return p, nil
}

func periodHTTPValue(period, value, startDate, endDate string) string {
	if period == tz.PeriodRange {
		return startDate + ".." + endDate
	}
	return value
}

// MonthStats 汇总指定月份（'YYYY-MM'，空 = 当前月）。旧接口，内部走 RangeStats。
func (s *Service) MonthStats(month string) (*MonthStats, error) {
	if month == "" {
		month = tz.Now().Format("2006-01")
	}
	period, err := tz.ValidatePeriod(tz.PeriodMonth, month, time.Now())
	if err != nil {
		return nil, validErr("%v", err)
	}
	stats, err := s.RangeStats(StatsScope{Period: period})
	if err != nil {
		return nil, err
	}
	return &MonthStats{
		Month:            month,
		IncomeCents:      stats.IncomeCents,
		ExpenseCents:     stats.ExpenseCents,
		BalanceCents:     stats.BalanceCents,
		IncomeBreakdown:  stats.IncomeBreakdown,
		ExpenseBreakdown: stats.ExpenseBreakdown,
	}, nil
}

// MonthStats 是月度收支汇总（网页月结卡契约，字段不变）。
type MonthStats struct {
	Month            string      `json:"month"`        // 'YYYY-MM'
	IncomeCents      int64       `json:"income_cents"` // 统计口径：仅 active
	ExpenseCents     int64       `json:"expense_cents"`
	BalanceCents     int64       `json:"balance_cents"` // income - expense
	IncomeBreakdown  []Breakdown `json:"income_breakdown"`
	ExpenseBreakdown []Breakdown `json:"expense_breakdown"`
}
