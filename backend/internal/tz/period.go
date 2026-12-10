package tz

import (
	"fmt"
	"time"
)

// 统计期间口径。
const (
	PeriodMonth   = "month"   // 'YYYY-MM'
	PeriodQuarter = "quarter" // 'YYYY-Qn'
	PeriodYear    = "year"    // 'YYYY'
	PeriodAll     = "all"     // 不限时间
	PeriodRange   = "range"   // 自定义起止日期（闭区间）
)

// 期间/年份的合法范围（避免无意义的历史/未来大区间拖慢聚合）。
const (
	MinYear = 2000
	MaxYear = 2100
	// RangeMaxDays 自定义区间最大跨度（约 5 年）。
	RangeMaxDays = 366 * 5
)

// Period 是一段统计时间。Start/End 为闭区间业务日期（'YYYY-MM-DD'，含首尾）；
// all 时两者为空串。Value 是规范化口径值（month 'YYYY-MM'、quarter 'YYYY-Qn'、
// year 'YYYY'，all/range 为空串，range 区间看 Start/End）。
type Period struct {
	Kind  string `json:"kind"`
	Value string `json:"value,omitempty"`
	Start string `json:"start,omitempty"` // 闭区间起点（含当日）
	End   string `json:"end,omitempty"`   // 闭区间终点（含当日）
}

// EndExcl 返回 SQL 半开区间上界（End 次日）；all 返回空串。
// 与既有 `txn_date >= ? AND txn_date < ?` 查询风格配套。
func (p Period) EndExcl() string {
	if p.Kind == PeriodAll {
		return ""
	}
	t, err := ParseDate(p.End)
	if err != nil {
		return ""
	}
	return DateString(t.AddDate(0, 0, 1))
}

// ValidatePeriod 校验 kind/value 合法并补全 Start/End。
// month/quarter/year 的 value 为空时默认当前期间。
func ValidatePeriod(kind, value string, now time.Time) (Period, error) {
	now = now.In(Location)
	switch kind {
	case "", PeriodMonth:
		month := value
		if month == "" {
			month = now.Format("2006-01")
		}
		// MonthBounds 返回 [首日, 次月首日) 半开区间；Period 是闭区间，End 收一天
		start, next, err := MonthBounds(month)
		if err != nil {
			return Period{}, fmt.Errorf("月份格式必须是 YYYY-MM")
		}
		nt, _ := ParseDate(next)
		return Period{Kind: PeriodMonth, Value: month, Start: start, End: DateString(nt.AddDate(0, 0, -1))}, nil

	case PeriodQuarter:
		y, q := 0, 0
		if value == "" {
			y, q = now.Year(), (int(now.Month())-1)/3+1
		} else if n, _ := fmt.Sscanf(value, "%d-Q%d", &y, &q); n != 2 || value != quarterValue(y, q) {
			return Period{}, fmt.Errorf("季度格式必须是 YYYY-Q1 ~ YYYY-Q4")
		}
		if y < MinYear || y > MaxYear || q < 1 || q > 4 {
			return Period{}, fmt.Errorf("季度超出合法范围")
		}
		start := time.Date(y, time.Month(3*(q-1)+1), 1, 0, 0, 0, 0, Location)
		end := start.AddDate(0, 3, 0).AddDate(0, 0, -1)
		return Period{Kind: PeriodQuarter, Value: quarterValue(y, q),
			Start: DateString(start), End: DateString(end)}, nil

	case PeriodYear:
		y := 0
		if value == "" {
			y = now.Year()
		} else if _, err := fmt.Sscanf(value, "%d", &y); err != nil || value != fmt.Sprintf("%04d", y) {
			return Period{}, fmt.Errorf("年份格式必须是 YYYY")
		}
		if y < MinYear || y > MaxYear {
			return Period{}, fmt.Errorf("年份超出合法范围")
		}
		start := time.Date(y, 1, 1, 0, 0, 0, 0, Location)
		return Period{Kind: PeriodYear, Value: fmt.Sprintf("%04d", y),
			Start: DateString(start), End: DateString(start.AddDate(1, 0, -1))}, nil

	case PeriodAll:
		return Period{Kind: PeriodAll}, nil

	case PeriodRange:
		return RangePeriod(value)
	default:
		return Period{}, fmt.Errorf("期间口径必须是 month|quarter|year|all|range")
	}
}

// RangePeriod 解析自定义闭区间（value 形如 '2026-11-30..2026-12-06'）。
func RangePeriod(value string) (Period, error) {
	var startS, endS string
	if n, _ := fmt.Sscanf(value, "%10s..%10s", &startS, &endS); n != 2 {
		return Period{}, fmt.Errorf("区间格式必须是 起..止（YYYY-MM-DD）")
	}
	return rangeDates(startS, endS)
}

// RangeDates 由起止日期构造闭区间期间（供调用方已拆好字段时使用）。
func RangeDates(start, end string) (Period, error) {
	return rangeDates(start, end)
}

func rangeDates(start, end string) (Period, error) {
	st, err := ParseDate(start)
	if err != nil {
		return Period{}, fmt.Errorf("起始日期格式必须是 YYYY-MM-DD")
	}
	et, err := ParseDate(end)
	if err != nil {
		return Period{}, fmt.Errorf("结束日期格式必须是 YYYY-MM-DD")
	}
	if st.After(et) {
		return Period{}, fmt.Errorf("起始日期不能晚于结束日期")
	}
	if st.Year() < MinYear || et.Year() > MaxYear {
		return Period{}, fmt.Errorf("日期超出合法范围")
	}
	if int(et.Sub(st).Hours()/24)+1 > RangeMaxDays {
		return Period{}, fmt.Errorf("区间跨度不能超过 %d 天", RangeMaxDays)
	}
	return Period{Kind: PeriodRange, Start: start, End: end}, nil
}

func quarterValue(y, q int) string { return fmt.Sprintf("%04d-Q%d", y, q) }

// WeekBounds 返回 t 所在周的周一日期（周一起始，业务时区）。
func WeekBounds(t time.Time) string {
	d := t.In(Location)
	wd := int(d.Weekday())
	if wd == 0 {
		wd = 7
	}
	return DateString(d.AddDate(0, 0, -(wd - 1)))
}

// WeekRange 返回 t 所在周的 [周一, 周日] 闭区间。
func WeekRange(t time.Time) (string, string) {
	mon := WeekBounds(t)
	mt, _ := ParseDate(mon)
	return mon, DateString(mt.AddDate(0, 0, 6))
}

// RecentWeekRanges 返回含本周在内的最近 n 周区间（index 0 = 本周），
// 每项为 [周一, 周日]。供提示词让模型换算「上周/上上周」这类相对时间。
func RecentWeekRanges(now time.Time, n int) [][2]string {
	out := make([][2]string, 0, n)
	mon, _ := WeekRange(now)
	mt, _ := ParseDate(mon)
	for i := 0; i < n; i++ {
		s := mt.AddDate(0, 0, -7*i)
		out = append(out, [2]string{DateString(s), DateString(s.AddDate(0, 0, 6))})
	}
	return out
}
