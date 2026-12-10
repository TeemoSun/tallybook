package ledger

import (
	"fmt"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// 洞察类聚合的默认行数上限（agent 工具参数在此范围内取值）。
const (
	TopDefaultN   = 5
	TopMaxN       = 10
	NoteDefaultN  = 5
	NoteMaxN      = 10
	TrendMaxMonth = 12
)

// TxInsight 是一条流水的人类可读摘要（洞察工具输出；含 seq 便于「撤销 #N」）。
type TxInsight struct {
	Seq          int64  `json:"seq"`
	Direction    Direction `json:"direction"`
	AmountCents  int64  `json:"amount_cents"`
	AmountText   string `json:"amount_text"`
	CategoryName string `json:"category_name"`
	Note         string `json:"note,omitempty"`
	TxnDate      string `json:"txn_date"`
	Weekday      string `json:"weekday,omitempty"` // 周X（仅 Top 工具附注）
}

// DailyStat 是单日聚合行。
type DailyStat struct {
	Date        string `json:"date"`
	Weekday     string `json:"weekday"`
	ExpenseCents int64  `json:"expense_cents"`
	IncomeCents  int64  `json:"income_cents"`
	ExpenseCount int64  `json:"expense_count"`
	IncomeCount  int64  `json:"income_count"`
}

// DailyStats 是按日聚合结果（含派生值：日均、峰值日——模型零算术）。
type DailyStats struct {
	Period       tz.Period   `json:"period"`
	Direction    Direction   `json:"direction,omitempty"`
	Days         []DailyStat `json:"days"`
	ActiveDays   int64       `json:"active_days"` // 有流水的天数
	TotalCents   int64       `json:"total_cents"` // 所选方向合计
	TotalCount   int64       `json:"total_count"`
	AvgPerDay    int64       `json:"avg_per_day_cents"`     // 合计/期间自然日
	AvgPerActive int64       `json:"avg_per_active_cents"`  // 合计/有流水的天数
	PeakDay      string      `json:"peak_day,omitempty"`    // 金额最高的日期
	PeakCents    int64       `json:"peak_cents"`
}

// MonthlyPoint 是单月趋势点（含与上一月环比——后端算好）。
type MonthlyPoint struct {
	Month        string `json:"month"` // 'YYYY-MM'
	IncomeCents  int64  `json:"income_cents"`
	ExpenseCents int64  `json:"expense_cents"`
	Count        int64  `json:"count"`
	// 环比（支出侧，第一个点无环比）
	ExpenseDeltaCents int64   `json:"expense_delta_cents,omitempty"` // 本月-上月
	ExpenseDeltaPct   float64 `json:"expense_delta_pct,omitempty"`   // (本月-上月)/上月×100
}

// MonthlyTrend 是近 N 月趋势（含派生环比）。
type MonthlyTrend struct {
	Months []MonthlyPoint `json:"months"`
	// 完整月对比：最后一个「完整月」与它的上一月（排除进行中的当月，避免误导）
	LastFullMonth    string `json:"last_full_month,omitempty"`
	LastFullDeltaCts int64  `json:"last_full_delta_cents,omitempty"`
	LastFullDeltaPct float64 `json:"last_full_delta_pct,omitempty"`
}

// NoteStat 是事项（备注）聚合行。
type NoteStat struct {
	Note        string `json:"note"`
	AmountCents int64  `json:"amount_cents"`
	Count       int64  `json:"count"`
}

// WeekdayStat 是星期分布行（1=周一 … 7=周日）。
type WeekdayStat struct {
	Weekday     string `json:"weekday"` // 周一…周日
	AmountCents int64  `json:"amount_cents"`
	Count       int64  `json:"count"`
	Pct         float64 `json:"pct"` // 占所选方向总额百分比，后端算好
}

// BigTxSummary 是大额笔数摘要（get_stats min_amount 时输出）。
type BigTxSummary struct {
	MinCents    int64        `json:"min_cents"`
	MinText     string       `json:"min_text"`
	Count       int64        `json:"count"`
	TotalCents  int64        `json:"total_cents"`
	SharePct    float64      `json:"share_pct"` // 占所选方向总额比例
	Top         []TxInsight  `json:"top,omitempty"` // 金额倒序前 TopDefaultN 笔
}

// ---------- 工具实现 ----------

// TopTx 返回期间内按金额倒序的前 n 笔（direction 为空 = 双向混排）。
func (s *Service) TopTx(scope StatsScope, n int) ([]TxInsight, error) {
	if n <= 0 {
		n = TopDefaultN
	}
	if n > TopMaxN {
		n = TopMaxN
	}
	q, args, err := s.insightQuery(scope, "", true)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(
		q+fmt.Sprintf(" ORDER BY t.amount_cents DESC LIMIT %d", n), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TxInsight
	for rows.Next() {
		t, err := scanInsight(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TopTx 默认口径：口语「最大的几笔」指支出；带方向时按方向取。
func (s *Service) TopTxExpense(scope StatsScope, n int) ([]TxInsight, error) {
	if scope.Direction == "" {
		scope.Direction = Expense
	}
	return s.TopTx(scope, n)
}

// DailyStats 按自然日聚合（默认支出侧；Total 取该方向合计）。
func (s *Service) DailyStats(scope StatsScope) (*DailyStats, error) {
	if scope.Direction == "" {
		scope.Direction = Expense
	}
	dir := scope.Direction
	q, args, err := s.insightQuery(scope, "", false)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(q+" GROUP BY t.txn_date ORDER BY t.txn_date", args...)
	if err != nil {
		return nil, err
	}
	type row struct {
		date        string
		exp, inc    int64
		expN, incN  int64
	}
	var rs []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.date, &r.exp, &r.inc, &r.expN, &r.incN); err != nil {
			rows.Close()
			return nil, err
		}
		rs = append(rs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	out := &DailyStats{Period: scope.Period, Direction: dir}
	for _, r := range rs {
		day := DailyStat{Date: r.date, ExpenseCents: r.exp, IncomeCents: r.inc, ExpenseCount: r.expN, IncomeCount: r.incN}
		if t, err := tz.ParseDate(r.date); err == nil {
			day.Weekday = weekdayName(t)
		}
		out.Days = append(out.Days, day)
		if r.exp+r.inc > 0 {
			out.ActiveDays++
		}
		switch {
		case dir == Income:
			out.TotalCents += r.inc
			out.TotalCount += r.incN
		default: // expense（Direction 默认已归一为支出）
			out.TotalCents += r.exp
			out.TotalCount += r.expN
		}
		if r.exp > out.PeakCents && dir != Income {
			out.PeakCents, out.PeakDay = r.exp, r.date
		}
		if r.inc > out.PeakCents && dir == Income {
			out.PeakCents, out.PeakDay = r.inc, r.date
		}
	}
	if n := periodDayCount(scope.Period); n > 0 {
		out.AvgPerDay = out.TotalCents / int64(n)
	}
	if out.ActiveDays > 0 {
		out.AvgPerActive = out.TotalCents / out.ActiveDays
	}
	return out, nil
}

// MonthlyTrend 返回含当月在内的最近 n 个月（旧→新），每月带与上一月支出环比。
func (s *Service) MonthlyTrend(n int, now time.Time) (*MonthlyTrend, error) {
	if n <= 0 {
		n = 3
	}
	if n > TrendMaxMonth {
		n = TrendMaxMonth
	}
	base := now.In(tz.Location)
	start := time.Date(base.Year(), base.Month(), 1, 0, 0, 0, 0, tz.Location).AddDate(0, -(n - 1), 0)
	end := start.AddDate(0, n, 0)
	rows, err := s.db.Query(
		`SELECT substr(txn_date,1,7),
		        COALESCE(SUM(CASE WHEN direction='income'  THEN amount_cents END),0),
		        COALESCE(SUM(CASE WHEN direction='expense' THEN amount_cents END),0),
		        COUNT(*)
		 FROM transactions
		 WHERE status='active' AND txn_date >= ? AND txn_date < ?
		 GROUP BY substr(txn_date,1,7)`,
		start.Format("2006-01-02"), end.Format("2006-01-02"),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byMonth := map[string][3]int64{}
	for rows.Next() {
		var m string
		var inc, exp, cnt int64
		if err := rows.Scan(&m, &inc, &exp, &cnt); err != nil {
			return nil, err
		}
		byMonth[m] = [3]int64{inc, exp, cnt}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := &MonthlyTrend{}
	var prevExp int64
	for i := 0; i < n; i++ {
		mt := start.AddDate(0, i, 0)
		m := mt.Format("2006-01")
		v := byMonth[m]
		p := MonthlyPoint{Month: m, IncomeCents: v[0], ExpenseCents: v[1], Count: v[2]}
		if i > 0 {
			p.ExpenseDeltaCents = v[1] - prevExp
			if prevExp > 0 {
				p.ExpenseDeltaPct = float64(v[1]-prevExp) / float64(prevExp) * 100
			}
		}
		prevExp = v[1]
		out.Months = append(out.Months, p)
	}
	// 完整月对比：进行中的当月数据不完整，取倒数第二个月
	if n >= 2 {
		full := out.Months[n-2]
		out.LastFullMonth = full.Month
		out.LastFullDeltaCts = full.ExpenseDeltaCents
		out.LastFullDeltaPct = full.ExpenseDeltaPct
	}
	return out, nil
}

// NoteStats 按备注聚合（空备注排除；同义写法不归一化——已知边界）。
// 默认支出侧（口语「最常花钱」指支出）；带方向时按方向聚合。
func (s *Service) NoteStats(scope StatsScope, n int) ([]NoteStat, error) {
	if n <= 0 {
		n = NoteDefaultN
	}
	if n > NoteMaxN {
		n = NoteMaxN
	}
	if scope.Direction == "" {
		scope.Direction = Expense
	}
	q, args, err := s.insightQuery(scope, "t.note != ''", false)
	if err != nil {
		return nil, err
	}
	// 覆写 SELECT：按方向取 备注/金额/笔数 三列
	sumCol := "COALESCE(SUM(CASE WHEN t.direction='expense' THEN t.amount_cents END),0)"
	if scope.Direction == Income {
		sumCol = "COALESCE(SUM(CASE WHEN t.direction='income' THEN t.amount_cents END),0)"
	}
	q = strings.Replace(q,
		"SELECT t.txn_date,COALESCE(SUM(CASE WHEN t.direction='expense' THEN t.amount_cents END),0),COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount_cents END),0),COALESCE(SUM(CASE WHEN t.direction='expense' THEN 1 END),0),COALESCE(SUM(CASE WHEN t.direction='income'  THEN 1 END),0)",
		"SELECT t.note, "+sumCol+", COUNT(*)", 1)
	rows, err := s.db.Query(
		q+fmt.Sprintf(" GROUP BY t.note ORDER BY SUM(t.amount_cents) DESC LIMIT %d", n), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NoteStat
	for rows.Next() {
		var ns NoteStat
		if err := rows.Scan(&ns.Note, &ns.AmountCents, &ns.Count); err != nil {
			return nil, err
		}
		out = append(out, ns)
	}
	return out, rows.Err()
}

// WeekdayStats 按星期聚合（默认支出侧；占比后端算好）。
func (s *Service) WeekdayStats(scope StatsScope) ([]WeekdayStat, error) {
	if scope.Direction == "" {
		scope.Direction = Expense
	}
	q, args, err := s.insightQuery(scope, "", false)
	if err != nil {
		return nil, err
	}
	// 覆写 SELECT：按星期聚合，取 星期序/金额/笔数 三列；%w：0=周日
	sumCol := "COALESCE(SUM(CASE WHEN t.direction='expense' THEN t.amount_cents END),0)"
	if scope.Direction == Income {
		sumCol = "COALESCE(SUM(CASE WHEN t.direction='income' THEN t.amount_cents END),0)"
	}
	q = strings.Replace(q,
		"SELECT t.txn_date,COALESCE(SUM(CASE WHEN t.direction='expense' THEN t.amount_cents END),0),COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount_cents END),0),COALESCE(SUM(CASE WHEN t.direction='expense' THEN 1 END),0),COALESCE(SUM(CASE WHEN t.direction='income'  THEN 1 END),0)",
		"SELECT CAST(strftime('%w', t.txn_date) AS INTEGER), "+sumCol+", COUNT(*)", 1)
	rows, err := s.db.Query(
		q+" GROUP BY CAST(strftime('%w', t.txn_date) AS INTEGER) ORDER BY 2 DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type wd struct {
		dow int
		sum int64
		cnt int64
	}
	var ws []wd
	total := int64(0)
	for rows.Next() {
		var w wd
		if err := rows.Scan(&w.dow, &w.sum, &w.cnt); err != nil {
			return nil, err
		}
		ws = append(ws, w)
		total += w.sum
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]WeekdayStat, 0, len(ws))
	for _, w := range ws {
		pct := 0.0
		if total > 0 {
			pct = float64(w.sum) / float64(total) * 100
		}
		out = append(out, WeekdayStat{
			Weekday:     weekdayNameCN(w.dow),
			AmountCents: w.sum,
			Count:       w.cnt,
			Pct:         pct,
		})
	}
	return out, nil
}

// BigTxSummary 大额摘要（含派生占比与 Top 行；供 get_stats 与 /api/insights 复用）。
func (s *Service) BigTxSummary(scope StatsScope, minCents int64) (*BigTxSummary, error) {
	if minCents <= 0 {
		return nil, validErr("大额阈值必须是正金额")
	}
	if minCents > MaxAmountCents {
		minCents = MaxAmountCents
	}
	// 同口径合计（含分类筛选）作为占比分母；Direction 默认支出侧，与其他洞察一致
	if scope.Direction == "" {
		scope.Direction = Expense
	}
	full, err := s.RangeStats(scope)
	if err != nil {
		return nil, err
	}
	base := full.ExpenseCents
	if scope.Direction == Income {
		base = full.IncomeCents
	}
	q, args, err := s.insightQuery(scope, "t.amount_cents >= ?", true)
	if err != nil {
		return nil, err
	}
	args = append(args, minCents) // extraCond 的占位符
	rows, err := s.db.Query(q+" ORDER BY t.amount_cents DESC", args...)
	if err != nil {
		return nil, err
	}
	out := &BigTxSummary{MinCents: minCents, MinText: FormatCents(minCents)}
	var top []TxInsight
	for rows.Next() {
		t, err := scanInsight(rows, true)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out.Count++
		out.TotalCents += t.AmountCents
		if len(top) < TopDefaultN {
			top = append(top, t)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out.Top = top
	if base > 0 {
		out.SharePct = float64(out.TotalCents) / float64(base) * 100
	}
	return out, nil
}

// ---------- 内部 ----------

// DebugInsightQuery 导出查询构造用于测试诊断（生产代码不使用）。
func (s *Service) DebugInsightQuery(scope StatsScope, extraCond string, withWeekday bool) (string, []any, error) {
	return s.insightQuery(scope, extraCond, withWeekday)
}

// insightQuery 组装洞察类查询：SELECT 基列 FROM transactions t WHERE 口径。
// 默认 SELECT 输出 [日期, 支出合计, 收入合计, 支出笔数, 收入笔数]（DailyStats 用）；
// withWeekday=true 时输出流水行 [日期,方向,金额,分类,备注,seq]（Top/大额用）。
// 聚合工具（note/weekday）按需覆写 SELECT 列。extraCond 追加条件与占位符。
func (s *Service) insightQuery(scope StatsScope, extraCond string, withWeekday bool) (string, []any, error) {
	if scope.Direction != "" && !scope.Direction.Valid() {
		return "", nil, validErr("direction 必须是 income|expense")
	}
	conds := []string{"t.status = 'active'"}
	var args []any
	if scope.Period.Kind != tz.PeriodAll {
		if scope.Period.Start == "" || scope.Period.End == "" {
			return "", nil, validErr("期间起止日期缺失")
		}
		conds = append(conds, "t.txn_date >= ?", "t.txn_date < ?")
		args = append(args, scope.Period.Start, scope.Period.EndExcl())
	}
	if scope.Direction != "" {
		conds = append(conds, "t.direction = ?")
		args = append(args, string(scope.Direction))
	}
	if len(scope.Include) > 0 || len(scope.Exclude) > 0 || strings.Join(append(scope.Include, scope.Exclude...), "") != "" {
		// 分类筛选走与 RangeStats 相同的解析（名字→ids；互斥校验）
		includeIDs, excludeIDs, excludeUncat, err := s.resolveStatsCats(scope)
		if err != nil {
			return "", nil, err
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
	}
	if extraCond != "" {
		conds = append(conds, extraCond)
	}
	selects := "t.txn_date," +
		"COALESCE(SUM(CASE WHEN t.direction='expense' THEN t.amount_cents END),0)," +
		"COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount_cents END),0)," +
		"COALESCE(SUM(CASE WHEN t.direction='expense' THEN 1 END),0)," +
		"COALESCE(SUM(CASE WHEN t.direction='income'  THEN 1 END),0)"
	if withWeekday {
		selects = "t.txn_date, t.direction, t.amount_cents, COALESCE(c.name,'待分类'), COALESCE(t.note,''), t.seq"
	}
	q := "SELECT " + selects + " FROM transactions t LEFT JOIN categories c ON c.id = t.category_id WHERE " +
		strings.Join(conds, " AND ")
	return q, args, nil
}

func scanInsight(rows rowsScanner, weekday bool) (TxInsight, error) {
	var t TxInsight
	var dir string
	if err := rows.Scan(&t.TxnDate, &dir, &t.AmountCents, &t.CategoryName, &t.Note, &t.Seq); err != nil {
		return t, err
	}
	t.Direction = Direction(dir)
	t.AmountText = FormatCents(t.AmountCents)
	if weekday {
		if dt, err := tz.ParseDate(t.TxnDate); err == nil {
			t.Weekday = weekdayName(dt)
		}
	}
	return t, nil
}

// rowsScanner 便于测试替身（当前仅 *sql.Rows 实现它）。
type rowsScanner interface{ Scan(dest ...any) error }

func periodDayCount(p tz.Period) int {
	if p.Kind == tz.PeriodAll {
		return 0 // 无自然日概念：DailyStats 场景不会传 all
	}
	st, err1 := tz.ParseDate(p.Start)
	et, err2 := tz.ParseDate(p.End)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(et.Sub(st).Hours()/24) + 1
}

func weekdayName(t time.Time) string {
	names := []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	return names[int(t.Weekday()+6)%7]
}

func weekdayNameCN(dow int) string {
	names := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	return names[dow]
}
