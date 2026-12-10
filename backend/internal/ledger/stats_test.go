package ledger_test

import (
	"errors"
	"testing"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// statsFixtures 建一组跨月/跨年/跨方向/含撤销的流水，供统计口径断言。
// 2026-12: 餐饮1800×2 + 交通2200 + 日用900（1笔撤销） + 待分类500；工资650000
// 2026-11: 餐饮3300；2025-12: 餐饮1200
func statsFixtures(t *testing.T, s *ledger.Service) {
	t.Helper()
	mk := func(dir ledger.Direction, cents int64, cat *int64, date string, note string) {
		mustCreate(t, s, ledger.TxnInput{Direction: dir, AmountCents: cents, CategoryID: cat,
			TxnDate: date, Source: "manual", Note: note})
	}
	eat := catID(t, s, "expense", "餐饮")
	tra := catID(t, s, "expense", "交通")
	dai := catID(t, s, "expense", "日用")
	wage := catID(t, s, "income", "工资")
	mk(ledger.Expense, 1800, eat, "2026-12-01", "午饭")
	mk(ledger.Expense, 1800, eat, "2026-12-02", "晚饭")
	mk(ledger.Expense, 2200, tra, "2026-12-03", "打车")
	mk(ledger.Expense, 900, dai, "2026-12-04", "纸巾")
	mk(ledger.Expense, 500, nil, "2026-12-05", "待分类")
	mk(ledger.Income, 650000, wage, "2026-12-06", "工资")
	mk(ledger.Expense, 3300, eat, "2026-11-20", "上月聚餐")
	mk(ledger.Expense, 1200, eat, "2025-12-25", "去年消费")
	voided := mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 5000,
		TxnDate: "2026-12-05", Source: "manual", Note: "应撤销"})
	if err := s.VoidTx(voided.ID); err != nil {
		t.Fatalf("void: %v", err)
	}
}

func mustPeriod(t *testing.T, kind, value string, now time.Time) tz.Period {
	t.Helper()
	p, err := tz.ValidatePeriod(kind, value, now)
	if err != nil {
		t.Fatalf("period %s/%s: %v", kind, value, err)
	}
	return p
}

func TestRangeStatsPeriods(t *testing.T) {
	s := newLedger(t)
	statsFixtures(t, s)
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, tz.Location)

	cases := []struct {
		name         string
		kind, value  string
		wantIncome   int64
		wantExpense  int64
		wantExpCount int64
	}{
		{"当前月", tz.PeriodMonth, "2026-12", 650000, 7200, 5},
		{"上月", tz.PeriodMonth, "2026-11", 0, 3300, 1},
		{"去年12月", tz.PeriodMonth, "2025-12", 0, 1200, 1},
		{"全年", tz.PeriodYear, "2026", 650000, 10500, 6},
		{"去年全年", tz.PeriodYear, "2025", 0, 1200, 1},
		{"第四季度", tz.PeriodQuarter, "2026-Q4", 650000, 10500, 6},
		{"第三季度", tz.PeriodQuarter, "2026-Q3", 0, 0, 0},
		{"全部时间", tz.PeriodAll, "", 650000, 11700, 7},
		{"自定义区间", tz.PeriodRange, "", 0, 3600, 2}, // 12-01..12-02
	}
	for _, c := range cases {
		var period tz.Period
		if c.kind == tz.PeriodRange {
			period = mustPeriod(t, tz.PeriodRange, "2026-12-01..2026-12-02", now)
		} else {
			period = mustPeriod(t, c.kind, c.value, now)
		}
		stats, err := s.RangeStats(ledger.StatsScope{Period: period})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if stats.IncomeCents != c.wantIncome || stats.ExpenseCents != c.wantExpense ||
			stats.BalanceCents != c.wantIncome-c.wantExpense || stats.ExpenseCount != c.wantExpCount {
			t.Errorf("%s: income=%d expense=%d count=%d, want %d/%d/%d",
				c.name, stats.IncomeCents, stats.ExpenseCents, stats.ExpenseCount,
				c.wantIncome, c.wantExpense, c.wantExpCount)
		}
	}
}

func TestRangeStatsDirectionFilter(t *testing.T) {
	s := newLedger(t)
	statsFixtures(t, s)
	period := mustPeriod(t, tz.PeriodYear, "2026", time.Now())

	inc, err := s.RangeStats(ledger.StatsScope{Period: period, Direction: ledger.Income})
	if err != nil {
		t.Fatalf("income: %v", err)
	}
	if inc.ExpenseCents != 0 || inc.IncomeCents != 650000 || len(inc.ExpenseBreakdown) != 0 {
		t.Fatalf("income scope: %+v", inc)
	}
	exp, err := s.RangeStats(ledger.StatsScope{Period: period, Direction: ledger.Expense})
	if err != nil {
		t.Fatalf("expense: %v", err)
	}
	if exp.IncomeCents != 0 || exp.ExpenseCents != 10500 {
		t.Fatalf("expense scope: %+v", exp)
	}
	// 非法方向
	if _, err := s.RangeStats(ledger.StatsScope{Period: period, Direction: "transfer"}); !errors.Is(err, ledger.ErrValidation) {
		t.Fatalf("bad direction err = %v", err)
	}
}

func TestRangeStatsIncludeCategories(t *testing.T) {
	s := newLedger(t)
	statsFixtures(t, s)
	period := mustPeriod(t, tz.PeriodMonth, "2026-12", time.Now())

	// 餐饮+交通合计（多类合计）
	stats, err := s.RangeStats(ledger.StatsScope{Period: period, Include: []string{"餐饮", "交通"}})
	if err != nil {
		t.Fatalf("include: %v", err)
	}
	if stats.ExpenseCents != 5800 || stats.ExpenseCount != 3 {
		t.Fatalf("餐饮+交通 = %d/%d, want 5800/3", stats.ExpenseCents, stats.ExpenseCount)
	}
	if stats.ScopeNote == "" || !contains(stats.ScopeNote, "仅统计") {
		t.Fatalf("scope note = %q", stats.ScopeNote)
	}
	// 单类
	stats, err = s.RangeStats(ledger.StatsScope{Period: period, Include: []string{"日用"}})
	if err != nil {
		t.Fatalf("include one: %v", err)
	}
	if stats.ExpenseCents != 900 || stats.ExpenseCount != 1 {
		t.Fatalf("日用 = %d/%d, want 900/1", stats.ExpenseCents, stats.ExpenseCount)
	}
	// 同名双向分类：支出/收入都有「转账」时按名字双向匹配
	t1 := mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 700, CategoryID: catID(t, s, "expense", "转账"), TxnDate: "2026-12-06", Source: "manual"})
	t2 := mustCreate(t, s, ledger.TxnInput{Direction: ledger.Income, AmountCents: 800, CategoryID: catID(t, s, "income", "转账"), TxnDate: "2026-12-06", Source: "manual"})
	_ = t1
	stats, err = s.RangeStats(ledger.StatsScope{Period: period, Include: []string{"转账"}})
	if err != nil {
		t.Fatalf("include transfer: %v", err)
	}
	if stats.ExpenseCents != 700 || stats.IncomeCents != 800 {
		t.Fatalf("转账双向: exp=%d inc=%d, want 700/800", stats.ExpenseCents, stats.IncomeCents)
	}
	_ = t2
	// 包含里出现不存在的分类 → 校验错误（绝不静默忽略）
	if _, err := s.RangeStats(ledger.StatsScope{Period: period, Include: []string{"宠物"}}); !errors.Is(err, ledger.ErrValidation) {
		t.Fatalf("unknown include err = %v", err)
	}
}

func TestRangeStatsExcludeCategories(t *testing.T) {
	s := newLedger(t)
	statsFixtures(t, s)
	period := mustPeriod(t, tz.PeriodMonth, "2026-12", time.Now())

	// 剔除餐饮后：2200 + 900 + 500（待分类不受 NOT IN 影响仍计入）
	stats, err := s.RangeStats(ledger.StatsScope{Period: period, Exclude: []string{"餐饮"}})
	if err != nil {
		t.Fatalf("exclude: %v", err)
	}
	if stats.ExpenseCents != 3600 || stats.ExpenseCount != 3 {
		t.Fatalf("剔除餐饮 = %d/%d, want 3600/3", stats.ExpenseCents, stats.ExpenseCount)
	}
	if stats.ScopeNote == "" || !contains(stats.ScopeNote, "已剔除") {
		t.Fatalf("scope note = %q", stats.ScopeNote)
	}
	// 剔除餐饮+交通+日用：只剩待分类 500
	stats, err = s.RangeStats(ledger.StatsScope{Period: period, Exclude: []string{"餐饮", "交通", "日用"}})
	if err != nil {
		t.Fatalf("exclude multi: %v", err)
	}
	if stats.ExpenseCents != 500 || stats.ExpenseCount != 1 {
		t.Fatalf("剔除三类 = %d/%d, want 500/1", stats.ExpenseCents, stats.ExpenseCount)
	}
	// 剔除待分类：1800+1800+2200+900（撤销的本来就不算）
	stats, err = s.RangeStats(ledger.StatsScope{Period: period, Exclude: []string{"待分类"}})
	if err != nil {
		t.Fatalf("exclude uncat: %v", err)
	}
	if stats.ExpenseCents != 6700 || stats.ExpenseCount != 4 {
		t.Fatalf("剔除待分类 = %d/%d, want 6700/4", stats.ExpenseCents, stats.ExpenseCount)
	}
	// 不存在的分类 → 校验错误
	if _, err := s.RangeStats(ledger.StatsScope{Period: period, Exclude: []string{"不存在"}}); !errors.Is(err, ledger.ErrValidation) {
		t.Fatalf("unknown exclude err = %v", err)
	}
	// 包含与剔除互斥
	if _, err := s.RangeStats(ledger.StatsScope{Period: period, Include: []string{"餐饮"}, Exclude: []string{"交通"}}); !errors.Is(err, ledger.ErrValidation) {
		t.Fatalf("include+exclude err = %v", err)
	}
}

func TestRangeStatsBreakdownReflectsScope(t *testing.T) {
	s := newLedger(t)
	statsFixtures(t, s)
	period := mustPeriod(t, tz.PeriodMonth, "2026-12", time.Now())

	// 剔除后 breakdown 不含被剔除分类
	stats, err := s.RangeStats(ledger.StatsScope{Period: period, Exclude: []string{"餐饮"}})
	if err != nil {
		t.Fatalf("exclude: %v", err)
	}
	for _, b := range stats.ExpenseBreakdown {
		if b.CategoryName == "餐饮" {
			t.Fatalf("剔除后 breakdown 仍含餐饮: %+v", stats.ExpenseBreakdown)
		}
	}
	// 含待分类行
	stats, err = s.RangeStats(ledger.StatsScope{Period: period, Exclude: []string{"餐饮"}})
	if err != nil {
		t.Fatalf("exclude2: %v", err)
	}
	foundUncat := false
	for _, b := range stats.ExpenseBreakdown {
		if b.CategoryName == "待分类" && b.AmountCents == 500 {
			foundUncat = true
		}
	}
	if !foundUncat {
		t.Fatalf("breakdown 缺待分类行: %+v", stats.ExpenseBreakdown)
	}
}
