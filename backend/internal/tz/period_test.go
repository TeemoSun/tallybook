package tz

import (
	"strings"
	"testing"
	"time"
)

func TestValidatePeriodMonth(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, Location)
	p, err := ValidatePeriod(PeriodMonth, "2026-02", now)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if p.Kind != PeriodMonth || p.Value != "2026-02" || p.Start != "2026-02-01" || p.End != "2026-02-28" {
		t.Fatalf("period = %+v", p)
	}
	if p.EndExcl() != "2026-03-01" {
		t.Fatalf("endExcl = %q", p.EndExcl())
	}
	// 空值 = 当前月
	p, err = ValidatePeriod(PeriodMonth, "", now)
	if err != nil || p.Value != "2026-12" || p.Start != "2026-12-01" || p.End != "2026-12-31" {
		t.Fatalf("current month: %+v err=%v", p, err)
	}
	// kind 空串视同 month
	p, err = ValidatePeriod("", "2026-11", now)
	if err != nil || p.Value != "2026-11" {
		t.Fatalf("empty kind: %+v err=%v", p, err)
	}
	// 闰年
	p, _ = ValidatePeriod(PeriodMonth, "2028-02", now)
	if p.End != "2028-02-29" {
		t.Fatalf("leap: %+v", p)
	}
}

func TestValidatePeriodQuarter(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, Location)
	p, err := ValidatePeriod(PeriodQuarter, "2026-Q2", now)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if p.Value != "2026-Q2" || p.Start != "2026-04-01" || p.End != "2026-06-30" {
		t.Fatalf("period = %+v", p)
	}
	// 空值 = 当前季度（12 月 → Q4）
	p, err = ValidatePeriod(PeriodQuarter, "", now)
	if err != nil || p.Value != "2026-Q4" || p.Start != "2026-10-01" || p.End != "2026-12-31" {
		t.Fatalf("current quarter: %+v err=%v", p, err)
	}
	for _, bad := range []string{"2026-Q5", "2026-q1", "2026Q1", "26-Q1", "2026-06"} {
		if _, err := ValidatePeriod(PeriodQuarter, bad, now); err == nil {
			t.Errorf("quarter %q should fail", bad)
		}
	}
}

func TestValidatePeriodYear(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, Location)
	p, err := ValidatePeriod(PeriodYear, "2025", now)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if p.Value != "2025" || p.Start != "2025-01-01" || p.End != "2025-12-31" || p.EndExcl() != "2026-01-01" {
		t.Fatalf("period = %+v", p)
	}
	p, err = ValidatePeriod(PeriodYear, "", now)
	if err != nil || p.Value != "2026" {
		t.Fatalf("current year: %+v err=%v", p, err)
	}
	for _, bad := range []string{"26", "2026-01-01", "abc", "1999", "2101"} {
		if _, err := ValidatePeriod(PeriodYear, bad, now); err == nil {
			t.Errorf("year %q should fail", bad)
		}
	}
}

func TestValidatePeriodAllAndRange(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, Location)
	p, err := ValidatePeriod(PeriodAll, "", now)
	if err != nil || p.Kind != PeriodAll || p.Start != "" || p.End != "" || p.EndExcl() != "" {
		t.Fatalf("all: %+v err=%v", p, err)
	}
	p, err = ValidatePeriod(PeriodRange, "2026-11-30..2026-12-06", now)
	if err != nil {
		t.Fatalf("range err: %v", err)
	}
	if p.Kind != PeriodRange || p.Start != "2026-11-30" || p.End != "2026-12-06" {
		t.Fatalf("range: %+v", p)
	}
	// 起止倒置
	if _, err := ValidatePeriod(PeriodRange, "2026-12-06..2026-11-30", now); err == nil {
		t.Fatal("inverted range should fail")
	}
	// 坏日期
	for _, bad := range []string{"2026-13-01..2026-12-31", "2026-12-01..2026-12-32", "abc..2026-12-31", "2026-12-01"} {
		if _, err := ValidatePeriod(PeriodRange, bad, now); err == nil {
			t.Errorf("range %q should fail", bad)
		}
	}
	// 超大跨度
	if _, err := ValidatePeriod(PeriodRange, "2000-01-01..2099-12-31", now); err == nil {
		t.Fatal("oversized range should fail")
	}
	// 已拆字段入口
	p, err = RangeDates("2026-01-01", "2026-01-31")
	if err != nil || p.Start != "2026-01-01" || p.End != "2026-01-31" {
		t.Fatalf("RangeDates: %+v err=%v", p, err)
	}
	if _, err := RangeDates("2026-01-02", "2026-01-01"); err == nil {
		t.Fatal("inverted RangeDates should fail")
	}
	// 未知 kind
	if _, err := ValidatePeriod("week", "2026-W1", now); err == nil || !strings.Contains(err.Error(), "期间口径") {
		t.Fatalf("unknown kind err = %v", err)
	}
}

func TestWeekBoundsAndRanges(t *testing.T) {
	// 2026-12-06 是周日 → 本周一是 11-30
	cases := []struct {
		day  string
		mon  string
		sun  string
	}{
		{"2026-12-06", "2026-11-30", "2026-12-06"},
		{"2026-12-07", "2026-12-07", "2026-12-13"},
		{"2026-12-31", "2026-12-28", "2027-01-03"},
	}
	for _, c := range cases {
		day, _ := ParseDate(c.day)
		mon, sun := WeekRange(day)
		if mon != c.mon || sun != c.sun {
			t.Errorf("WeekRange(%s) = %s..%s, want %s..%s", c.day, mon, sun, c.mon, c.sun)
		}
	}
	// 最近 4 周：index 0 = 本周
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, Location)
	weeks := RecentWeekRanges(now, 4)
	want := [][2]string{
		{"2026-11-30", "2026-12-06"},
		{"2026-11-23", "2026-11-29"},
		{"2026-11-16", "2026-11-22"},
		{"2026-11-09", "2026-11-15"},
	}
	if len(weeks) != 4 {
		t.Fatalf("weeks len = %d", len(weeks))
	}
	for i, w := range want {
		if weeks[i][0] != w[0] || weeks[i][1] != w[1] {
			t.Errorf("weeks[%d] = %v, want %v", i, weeks[i], w)
		}
	}
}
