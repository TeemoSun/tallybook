package ledger_test

import (
	"errors"
	"testing"

	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/ledger"
)

func newLedger(t *testing.T) *ledger.Service {
	t.Helper()
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return ledger.New(database)
}

func catID(t *testing.T, s *ledger.Service, direction, name string) *int64 {
	t.Helper()
	cats, err := s.ListCategories(ledger.Direction(direction), true)
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	for _, c := range cats {
		if c.Name == name && c.Direction == ledger.Direction(direction) {
			id := c.ID
			return &id
		}
	}
	t.Fatalf("category %s/%s not found", direction, name)
	return nil
}

func mustCreate(t *testing.T, s *ledger.Service, in ledger.TxnInput) *ledger.Transaction {
	t.Helper()
	tx, err := s.CreateTx(in)
	if err != nil {
		t.Fatalf("create tx: %v", err)
	}
	return tx
}

func TestCreateTxAllocatesSequentialSeq(t *testing.T) {
	s := newLedger(t)
	a := mustCreate(t, s, ledger.TxnInput{
		Direction: ledger.Expense, AmountCents: 2850,
		TxnDate: "2026-12-06", Source: "manual", Note: "午饭",
	})
	b := mustCreate(t, s, ledger.TxnInput{
		Direction: ledger.Income, AmountCents: 650000,
		TxnDate: "2026-12-06", Source: "manual", Note: "工资",
	})
	if a.Seq != 1 || b.Seq != 2 {
		t.Fatalf("seq = %d, %d; want 1, 2", a.Seq, b.Seq)
	}
	if a.CategoryName != "待分类" {
		t.Fatalf("nil category should show 待分类, got %q", a.CategoryName)
	}
}

func TestCreateTxValidation(t *testing.T) {
	s := newLedger(t)
	cases := []struct {
		name string
		in   ledger.TxnInput
	}{
		{"零金额", ledger.TxnInput{Direction: ledger.Expense, AmountCents: 0, TxnDate: "2026-12-06", Source: "manual"}},
		{"负金额", ledger.TxnInput{Direction: ledger.Expense, AmountCents: -5, TxnDate: "2026-12-06", Source: "manual"}},
		{"超上限", ledger.TxnInput{Direction: ledger.Expense, AmountCents: ledger.MaxAmountCents + 1, TxnDate: "2026-12-06", Source: "manual"}},
		{"坏日期", ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, TxnDate: "12/06", Source: "manual"}},
		{"坏时刻", ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, TxnDate: "2026-12-06", TxnTime: "25:00", Source: "manual"}},
		{"坏方向", ledger.TxnInput{Direction: "transfer", AmountCents: 100, TxnDate: "2026-12-06", Source: "manual"}},
		{"坏来源", ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, TxnDate: "2026-12-06", Source: "web"}},
		{"分类方向不符", ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, TxnDate: "2026-12-06", Source: "manual", CategoryID: catID(t, s, "income", "工资")}},
		{"分类不存在", ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, TxnDate: "2026-12-06", Source: "manual", CategoryID: int64Ptr(999)}},
	}
	for _, c := range cases {
		if _, err := s.CreateTx(c.in); err == nil {
			t.Errorf("%s: expected error, got nil", c.name)
		}
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestVoidTxExcludesFromStats(t *testing.T) {
	s := newLedger(t)
	tx := mustCreate(t, s, ledger.TxnInput{
		Direction: ledger.Expense, AmountCents: 5000, CategoryID: catID(t, s, "expense", "餐饮"),
		TxnDate: "2026-12-06", Source: "manual",
	})
	mustCreate(t, s, ledger.TxnInput{
		Direction: ledger.Income, AmountCents: 10000,
		TxnDate: "2026-12-05", Source: "manual",
	})

	stats, err := s.MonthStats("2026-12")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.ExpenseCents != 5000 || stats.IncomeCents != 10000 || stats.BalanceCents != 5000 {
		t.Fatalf("stats before void: %+v", stats)
	}

	if err := s.VoidTx(tx.ID); err != nil {
		t.Fatalf("void: %v", err)
	}
	if err := s.VoidTx(tx.ID); !errors.Is(err, ledger.ErrAlreadyVoided) {
		t.Fatalf("double void err = %v, want ErrAlreadyVoided", err)
	}

	stats, err = s.MonthStats("2026-12")
	if err != nil {
		t.Fatalf("stats after void: %v", err)
	}
	if stats.ExpenseCents != 0 || stats.BalanceCents != 10000 {
		t.Fatalf("stats after void: %+v", stats)
	}
	// 撤销后不可修改
	_, err = s.UpdateTx(tx.ID, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 1, TxnDate: "2026-12-06", Source: "manual"})
	if !errors.Is(err, ledger.ErrAlreadyVoided) {
		t.Fatalf("update voided err = %v, want ErrAlreadyVoided", err)
	}
}

func TestListTxFilterAndPagination(t *testing.T) {
	s := newLedger(t)
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, TxnDate: "2026-11-30", Source: "manual"})
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 200, TxnDate: "2026-12-01", Source: "manual"})
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Income, AmountCents: 300, TxnDate: "2026-12-02", Source: "manual"})
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 400, TxnDate: "2026-12-03", Source: "manual", Note: "打车"})

	dec, err := s.ListTx(ledger.TxFilter{Month: "2026-12"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(dec) != 3 {
		t.Fatalf("dec len = %d, want 3", len(dec))
	}
	if dec[0].AmountCents != 400 { // id 倒序
		t.Fatalf("order wrong: first = %d", dec[0].AmountCents)
	}

	inc, err := s.ListTx(ledger.TxFilter{Month: "2026-12", Direction: ledger.Income})
	if err != nil {
		t.Fatalf("list income: %v", err)
	}
	if len(inc) != 1 || inc[0].AmountCents != 300 {
		t.Fatalf("income filter: %+v", inc)
	}

	q, err := s.ListTx(ledger.TxFilter{Q: "打车"})
	if err != nil {
		t.Fatalf("list q: %v", err)
	}
	if len(q) != 1 || q[0].Note != "打车" {
		t.Fatalf("q filter: %+v", q)
	}

	page1, err := s.ListTx(ledger.TxFilter{Limit: 2})
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	page2, err := s.ListTx(ledger.TxFilter{Limit: 2, CursorID: page1[len(page1)-1].ID})
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page1) != 2 || len(page2) != 2 {
		t.Fatalf("pagination: %d + %d, want 2+2", len(page1), len(page2))
	}
	if page1[0].ID <= page2[0].ID {
		t.Fatal("page2 must be older records")
	}
}

func TestMonthStatsBreakdown(t *testing.T) {
	s := newLedger(t)
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 1800, CategoryID: catID(t, s, "expense", "餐饮"), TxnDate: "2026-12-01", Source: "manual"})
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 2200, CategoryID: catID(t, s, "expense", "交通"), TxnDate: "2026-12-01", Source: "manual"})
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 900, CategoryID: catID(t, s, "expense", "餐饮"), TxnDate: "2026-12-02", Source: "manual"})

	stats, err := s.MonthStats("2026-12")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.ExpenseCents != 4900 {
		t.Fatalf("expense = %d, want 4900", stats.ExpenseCents)
	}
	if len(stats.ExpenseBreakdown) != 2 {
		t.Fatalf("breakdown rows = %d, want 2", len(stats.ExpenseBreakdown))
	}
	if stats.ExpenseBreakdown[0].CategoryName != "餐饮" || stats.ExpenseBreakdown[0].AmountCents != 2700 || stats.ExpenseBreakdown[0].Count != 2 {
		t.Fatalf("breakdown[0] = %+v", stats.ExpenseBreakdown[0])
	}
}

func TestExportCSV(t *testing.T) {
	s := newLedger(t)
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 2850, CategoryID: catID(t, s, "expense", "餐饮"), TxnDate: "2026-12-06", TxnTime: "12:30", Source: "wechat", Note: "午饭", PaymentMethod: "支付宝"})

	data, err := s.ExportCSV("2026-12")
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	if len(data) < 3 || data[0] != 0xEF || data[1] != 0xBB || data[2] != 0xBF {
		t.Fatal("CSV must start with UTF-8 BOM")
	}
	text := string(data[3:])
	for _, want := range []string{"编号", "28.50", "餐饮", "12:30", "午饭", "支付宝", "有效"} {
		if !contains(text, want) {
			t.Fatalf("csv missing %q in %q", want, text)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// 回归：备注等用户可控字段以 = + - @ 开头时必须中和，防止 Excel 打开导出文件执行公式。
func TestExportCSVSanitizesFormulaInjection(t *testing.T) {
	s := newLedger(t)
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, TxnDate: "2026-12-06", Source: "manual", Note: "=cmd|'/c calc'!A1"})
	mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 200, TxnDate: "2026-12-06", Source: "manual", Note: "-1+1"})

	data, err := s.ExportCSV("2026-12")
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	text := string(data)
	if contains(text, "\"=cmd") || contains(text, "\n=cmd") {
		t.Fatalf("公式未被中和: %q", text)
	}
	for _, want := range []string{"'=cmd|'/c calc'!A1", "'-1+1"} {
		if !contains(text, want) {
			t.Fatalf("csv missing sanitized %q in %q", want, text)
		}
	}
}

func TestCategoryCRUD(t *testing.T) {
	s := newLedger(t)
	cat, err := s.CreateCategory(ledger.Expense, "宠物")
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	if err := s.UpdateCategory(cat.ID, "宠物用品", nil, nil); err != nil {
		t.Fatalf("update category: %v", err)
	}
	tx := mustCreate(t, s, ledger.TxnInput{Direction: ledger.Expense, AmountCents: 100, CategoryID: &cat.ID, TxnDate: "2026-12-06", Source: "manual"})
	if err := s.DeleteCategory(cat.ID); err == nil {
		t.Fatal("delete referenced category should fail")
	}
	_ = tx

	unused, err := s.CreateCategory(ledger.Expense, "临时")
	if err != nil {
		t.Fatalf("create unused: %v", err)
	}
	if err := s.DeleteCategory(unused.ID); err != nil {
		t.Fatalf("delete unused: %v", err)
	}
}
