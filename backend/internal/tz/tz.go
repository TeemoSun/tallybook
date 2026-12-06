// Package tz 提供业务时区（Asia/Shanghai）与本地日期工具。
package tz

import (
	"fmt"
	"time"

	// 编译进二进制的 IANA 时区数据（distroless 无系统 tzdata）。
	_ "time/tzdata"
)

var Location = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		// tzdata 已嵌入，正常不会走到这里
		return time.FixedZone("Asia/Shanghai", 8*3600)
	}
	return loc
}()

// Now 返回业务时区的当前时间。
func Now() time.Time { return time.Now().In(Location) }

// DateString 格式化本地交易日 '2006-01-02'。
func DateString(t time.Time) string { return t.In(Location).Format("2006-01-02") }

// TodayString 当前本地交易日。
func TodayString() string { return DateString(Now()) }

// ParseDate 解析 '2006-01-02'，返回业务时区当天零点。
func ParseDate(s string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", s, Location)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: %w", s, err)
	}
	return t, nil
}

// ValidDate 检查日期格式合法且在合理范围（2000-01-01 ~ 9999-12-31 由格式保证）。
func ValidDate(s string) bool {
	_, err := ParseDate(s)
	return err == nil
}

// ValidTime 检查 'HH:MM' 形态。
func ValidTime(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h, m := s[0:2], s[3:5]
	hn, err1 := fmt.Sscanf(h, "%d", new(int))
	mn, err2 := fmt.Sscanf(m, "%d", new(int))
	if err1 != nil || err2 != nil || hn != 1 || mn != 1 {
		return false
	}
	hh, _ := strconvAtoi(h)
	mm, _ := strconvAtoi(m)
	return hh >= 0 && hh <= 23 && mm >= 0 && mm <= 59
}

func strconvAtoi(s string) (int, error) {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("non-digit")
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

// MonthBounds 解析 'YYYY-MM'，返回 [首日, 次月首日) 区间（用于 SQL 范围查询）。
func MonthBounds(month string) (string, string, error) {
	t, err := time.ParseInLocation("2006-01", month, Location)
	if err != nil {
		return "", "", fmt.Errorf("invalid month %q: %w", month, err)
	}
	start := t.Format("2006-01-02")
	next := t.AddDate(0, 1, 0).Format("2006-01-02")
	return start, next, nil
}
