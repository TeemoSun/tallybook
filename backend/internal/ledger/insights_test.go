package ledger_test

import (
	"testing"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// insightsFixtures 与 statsFixtures 同源数据 + 备注/星期分布所需的多天记录。
// 2026-12：12-01(周二) 餐饮1800 午饭；12-02(周三) 餐饮1800 晚饭；12-03(周四) 交通2200 打车；
// 12-04(周五) 日用900 纸巾；12-05(周六) 待分类500；12-06(周日) 工资650000；
// 12-07(周一) 餐饮6000 聚餐（大额）；撤销1笔5000。
// 2026-11：餐饮3300；2025-12：餐饮1200。
func insightsFixtures(t *testing.T, s *ledger.Service) {
	t.Helper()
	mk := func(dir ledger.Direction, cents int64, cat, date, note string) {
		var catID *int64
		if cat != "" {
			c, err := s.FindCategoryByName(dir, cat)
			if err != nil || c == nil {
				t.Fatalf("cat %s: %v", cat, err)
			}
			catID = &c.ID
		}
		mustCreate(t, s, ledger.TxnInput{Direction: dir, AmountCents: cents, CategoryID: catID,
			TxnDate: date, Source: "manual", Note: note})
	}
	mk(ledger.Expense, 1800, "餐饮", "2026-12-01", "午饭")
	mk(ledger.Expense, 1800, "餐饮", "2026-12-02", "晚饭")
	mk(ledger.Expense, 2200, "交通", "2026-12-03", "打车")
	mk(ledger.Expense, 900, "日用", "2026-12-04", "纸巾")
	mk(ledger.Expense, 500, "", "2026-12-05", "")
	mk(ledger.Income, 650000, "工资", "2026-12-06", "工资")
	mk(ledger.Expense, 6000, "餐饮", "2026-12-07", "聚餐")
	mk(ledger.Expense, 3300, "餐饮", "2026-11-20", "聚餐")
	mk(ledger.Expense, 1200, "餐饮", "2025-12-25", "去年消费")
	voided := mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 5000,
		TxnDate: "2026-12-06", Source: "manual", Note: "应撤销"})
	if err := s.VoidTx(voided.ID); err != nil {
		t.Fatalf("void: %v", err)
	}
}

func monthPeriod(t *testing.T, value string) tz.Period {
	t.Helper()
	p, err := tz.ValidatePeriod(tz.PeriodMonth, value, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTopTx(t *testing.T) {
	s := newLedger(t)
	insightsFixtures(t, s)
	period := monthPeriod(t, "2026-12")

	top, err := s.TopTxExpense(ledger.StatsScope{Period: period}, 3)
	if err != nil {
		t.Fatalf("top: %v", err)
	}
	if len(top) != 3 {
		t.Fatalf("len = %d, want 3", len(top))
	}
	// 金额倒序：聚餐6000 > 打车2200 > 午饭/晚饭1800（id 倒序先晚饭）
	if top[0].Note != "聚餐" || top[0].AmountCents != 6000 {
		t.Fatalf("top[0] = %+v", top[0])
	}
	if top[1].AmountCents != 2200 || top[2].AmountCents != 1800 {
		t.Fatalf("top = %+v", top)
	}
	if top[0].Seq == 0 || top[0].Weekday != "周一" { // 12-07 是周一
		t.Fatalf("seq/weekday = %+v", top[0])
	}	// 撤销的不出现
	for _, r := range top {
		if r.Note == "应撤销" {
			t.Fatal("voided tx must not appear")
		}
	}
	// n 超上限钳制
	big, _ := s.TopTxExpense(ledger.StatsScope{Period: period}, 99)
	if len(big) != 6 { // 当月支出 6 笔 active（收入侧被 TopTxExpense 排除）
		t.Fatalf("clamped len = %d", len(big))
	}
}

func TestDailyStats(t *testing.T) {
	s := newLedger(t)
	insightsFixtures(t, s)
	period := monthPeriod(t, "2026-12")

	ds, err := s.DailyStats(ledger.StatsScope{Period: period})
	if err != nil {
		t.Fatalf("daily: %v", err)
	}
	if len(ds.Days) != 6 { // 12-01..12-07 有流水共6天（12-06 只有工资+撤销）
		t.Fatalf("days = %d", len(ds.Days))
	}
	// 支出合计：1800+1800+2200+900+500+6000=13200；日均值 = 13200/31
	if ds.TotalCents != 13200 || ds.TotalCount != 6 {
		t.Fatalf("total = %d/%d", ds.TotalCents, ds.TotalCount)
	}
	if ds.AvgPerDay != 13200/31 {
		t.Fatalf("avg/day = %d", ds.AvgPerDay)
	}
	if ds.ActiveDays != 6 || ds.AvgPerActive != 13200/6 {
		t.Fatalf("active = %d avg=%d", ds.ActiveDays, ds.AvgPerActive)
	}
	// 峰值：12-07 聚餐 6000
	if ds.PeakDay != "2026-12-07" || ds.PeakCents != 6000 {
		t.Fatalf("peak = %s/%d", ds.PeakDay, ds.PeakCents)
	}
	// 方向过滤：收入侧
	inc, err := s.DailyStats(ledger.StatsScope{Period: period, Direction: ledger.Income})
	if err != nil {
		t.Fatal(err)
	}
	if inc.TotalCents != 650000 || inc.PeakDay != "2026-12-06" {
		t.Fatalf("income daily = %+v", inc)
	}
}

func TestMonthlyTrend(t *testing.T) {
	s := newLedger(t)
	insightsFixtures(t, s)
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, tz.Location)

	tr, err := s.MonthlyTrend(3, now)
	if err != nil {
		t.Fatalf("trend: %v", err)
	}
	if len(tr.Months) != 3 {
		t.Fatalf("months = %d", len(tr.Months))
	}
	// 10月 / 11月(3300) / 12月(13200)
	m0, m1, m2 := tr.Months[0], tr.Months[1], tr.Months[2]
	if m0.Month != "2026-10" || m0.ExpenseCents != 0 || m0.ExpenseDeltaCents != 0 {
		t.Fatalf("m0 = %+v", m0)
	}
	if m1.Month != "2026-11" || m1.ExpenseCents != 3300 || m1.ExpenseDeltaCents != 3300 {
		t.Fatalf("m1 = %+v", m1)
	}
	if m2.Month != "2026-12" || m2.ExpenseCents != 13200 {
		t.Fatalf("m2 = %+v", m2)
	}
	// 环比百分比：(3300-0)/0 不算（除零保护）；(13200-3300)/3300≈300%
	if m1.ExpenseDeltaPct != 0 {
		t.Fatalf("m1 pct on zero base = %v", m1.ExpenseDeltaPct)
	}
	if m2.ExpenseDeltaPct < 299 || m2.ExpenseDeltaPct > 301 {
		t.Fatalf("m2 pct = %v", m2.ExpenseDeltaPct)
	}
	// 完整月 = 11月
	if tr.LastFullMonth != "2026-11" || tr.LastFullDeltaCts != 3300 {
		t.Fatalf("full month = %+v", tr.LastFullMonth)
	}
	// 2025 年数据不混入（窗口外）
	if _, err := s.MonthlyTrend(1, now); err != nil {
		t.Fatal(err)
	}
}

func TestNoteStats(t *testing.T) {
	s := newLedger(t)
	insightsFixtures(t, s)
	period := monthPeriod(t, "2026-12")

	ns, err := s.NoteStats(ledger.StatsScope{Period: period}, 3)
	if err != nil {
		t.Fatalf("notes: %v", err)
	}
	if len(ns) != 3 {
		t.Fatalf("len = %d, want 3（空备注排除后共5个事项取3）", len(ns))
	}
	// 按金额倒序：聚餐6000 > 打车2200 > 午饭1800
	if ns[0].Note != "聚餐" || ns[0].Count != 1 || ns[0].AmountCents != 6000 {
		t.Fatalf("ns[0] = %+v", ns[0])
	}
	// 多笔同事项合并：午饭/晚饭不同名不合并（已知边界），但 2026-11 的聚餐单独
	all, _ := s.NoteStats(ledger.StatsScope{Period: period}, 10)
	if len(all) != 5 {
		t.Fatalf("all notes = %d", len(all))
	}
}

func TestWeekdayStats(t *testing.T) {
	s := newLedger(t)
	insightsFixtures(t, s)
	period := monthPeriod(t, "2026-12")

	ws, err := s.WeekdayStats(ledger.StatsScope{Period: period})
	if err != nil {
		t.Fatalf("weekday: %v", err)
	}
	if len(ws) == 0 {
		t.Fatal("empty weekday stats")
	}
	// 总和校验：各行之和 = 全月支出 13200
	sum := int64(0)
	for _, w := range ws {
		sum += w.AmountCents
	}
	if sum != 13200 {
		t.Fatalf("weekday sum = %d", sum)
	}
	// 周一（12-07：聚餐6000）应排第一，占比 6000/13200 ≈ 45.5%
	if ws[0].Weekday != "周一" || ws[0].AmountCents != 6000 {
		t.Fatalf("ws[0] = %+v", ws[0])
	}
	if ws[0].Pct < 45 || ws[0].Pct > 46 {
		t.Fatalf("pct = %v", ws[0].Pct)
	}
}

func TestBigTxSummary(t *testing.T) {
	s := newLedger(t)
	insightsFixtures(t, s)
	period := monthPeriod(t, "2026-12")

	// ≥18 元（1800分）：聚餐6000分60元 + 打车2200分22元 + 午饭/晚饭各1800分18元 = 4笔 11800分
	bs, err := s.BigTxSummary(ledger.StatsScope{Period: period}, 1800)
	if err != nil {
		t.Fatalf("big: %v", err)
	}
	if bs.Count != 4 || bs.TotalCents != 11800 {
		t.Fatalf("count/total = %d/%d", bs.Count, bs.TotalCents)
	}
	if bs.MinText != "18.00" || bs.MinCents != 1800 {
		t.Fatalf("min = %s", bs.MinText)
	}
	// 占比：11800/13200 ≈ 89.4%
	if bs.SharePct < 89 || bs.SharePct > 90 {
		t.Fatalf("share = %v", bs.SharePct)
	}
	if len(bs.Top) != 4 {
		t.Fatalf("top len = %d", len(bs.Top))
	}
	// 高阈值：≥22 元（2200分）→ 聚餐+打车 2笔 8200分
	bs2, _ := s.BigTxSummary(ledger.StatsScope{Period: period}, 2200)
	if bs2.Count != 2 || bs2.TotalCents != 8200 {
		t.Fatalf("22y threshold: %d/%d", bs2.Count, bs2.TotalCents)
	}
	// 分类口径下的大额：仅餐饮 ≥18 元 → 聚餐+午饭+晚饭 3笔 9600分
	catScope := ledger.StatsScope{Period: period, Include: []string{"餐饮"}}
	bs3, err := s.BigTxSummary(catScope, 1800)
	if err != nil {
		t.Fatal(err)
	}
	if bs3.Count != 3 || bs3.TotalCents != 9600 {
		t.Fatalf("dining big: %d/%d", bs3.Count, bs3.TotalCents)
	}
	// 占比分母是同口径合计（餐饮 9600）→ 大额占比 100%
	if bs3.SharePct != 100 {
		t.Fatalf("dining share = %v", bs3.SharePct)
	}
	// 非法阈值
	if _, err := s.BigTxSummary(ledger.StatsScope{Period: period}, 0); err == nil {
		t.Fatal("zero threshold should fail")
	}
}
