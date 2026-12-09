package parsing

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

var (
	reFullDate   = regexp.MustCompile(`(20\d{2})年(\d{1,2})月(\d{1,2})[号日]?`)
	reMonthDay   = regexp.MustCompile(`(\d{1,2})月(\d{1,2})[号日]`)
	reDayOfMonth = regexp.MustCompile(`(?:^|[^\d月号日])(\d{1,2})[号日]`)
	reRelDay     = regexp.MustCompile(`大前天|前天|昨天|昨日|前日|今天|今日|当天|刚刚|刚才|刚|刚刚刚`)
	reWeekday    = regexp.MustCompile(`(上上周|上周|本周|这周|下周)([一二三四五六日天])|(星期|礼拜|周)([一二三四五六日天])`)
	reTimeOfDay  = regexp.MustCompile(`(早上|上午|中午|下午|晚上|夜里|半夜)?(\d{1,2})[点时](半|(\d{1,2})分?)?`)
	reClockTime  = regexp.MustCompile(`(\d{1,2}):(\d{2})`)
)

// DateHit 是从文本中定位到的日期表达。
type DateHit struct {
	Date  string // 'YYYY-MM-DD'
	Start int
	End   int
}

// FindDate 在文本中查找日期表达，锚点为 now（业务时区），找不到返回 ok=false。
// 记账以过去为默认：未显式给出年份且结果落在未来时，回退到去年/上月/上周的同表达。
func FindDate(text string, now time.Time) (DateHit, bool) {
	now = now.In(tz.Location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, tz.Location)

	if m := reFullDate.FindStringSubmatchIndex(text); m != nil {
		y, _ := strconv.Atoi(text[m[2]:m[3]])
		mo, _ := strconv.Atoi(text[m[4]:m[5]])
		d, _ := strconv.Atoi(text[m[6]:m[7]])
		date, ok := buildDate(y, mo, d, now.Year())
		if ok {
			return DateHit{date, m[0], m[1]}, true
		}
	}
	if m := reMonthDay.FindStringSubmatchIndex(text); m != nil {
		mo, _ := strconv.Atoi(text[m[2]:m[3]])
		d, _ := strconv.Atoi(text[m[4]:m[5]])
		date, ok := buildDate(now.Year(), mo, d, now.Year())
		if ok {
			return DateHit{date, m[0], m[1]}, true
		}
	}
	if m := reRelDay.FindStringSubmatchIndex(text); m != nil {
		word := text[m[0]:m[1]]
		offset := map[string]int{"大前天": -3, "前天": -2, "昨天": -1, "昨日": -1, "前日": -1, "今天": 0, "今日": 0, "当天": 0, "刚刚": 0, "刚才": 0, "刚": 0, "刚刚刚": 0}[word]
		return DateHit{today.AddDate(0, 0, offset).Format("2006-01-02"), m[0], m[1]}, true
	}
	if m := reWeekday.FindStringSubmatchIndex(text); m != nil {
		// 两组备选：上上周/上周/本周/这周/下周 + X，或 星期/礼拜/周 + X
		var prefix, wdName string
		var start, end int
		if m[2] >= 0 {
			prefix, wdName = text[m[2]:m[3]], text[m[4]:m[5]]
			start, end = m[0], m[1]
		} else {
			prefix, wdName = text[m[6]:m[7]], text[m[8]:m[9]]
			start, end = m[0], m[1]
		}
		weekday := weekdayFromName(wdName)
		if weekday < 0 {
			return DateHit{}, false
		}
		var d time.Time
		switch prefix {
		case "上上周":
			d = weekOf(today, -2, weekday)
		case "上周":
			d = weekOf(today, -1, weekday)
		case "本周", "这周":
			d = weekOf(today, 0, weekday)
		case "下周":
			d = weekOf(today, 1, weekday)
		default: // 裸 星期X/礼拜X/周X：默认本周，未来则回上周
			d = weekOf(today, 0, weekday)
			if d.After(today) {
				d = d.AddDate(0, 0, -7)
			}
		}
		return DateHit{d.Format("2006-01-02"), start, end}, true
	}
	if m := reDayOfMonth.FindStringSubmatchIndex(text); m != nil {
		d, _ := strconv.Atoi(text[m[2]:m[3]])
		date, ok := buildDate(now.Year(), int(now.Month()), d, now.Year())
		if ok {
			t, _ := tz.ParseDate(date)
			if t.After(today) {
				// 回到上月同日；月末溢出由 AddDate 归一化到上月末
				back := t.AddDate(0, -1, 0)
				date = back.Format("2006-01-02")
			}
			// 只返回数字组区间，避免吞掉前导字符
			return DateHit{date, m[2], m[3]}, true
		}
	}
	return DateHit{}, false
}

// buildDate 构造合法日期；月份/日期非法或日溢出当月（如 2月30日）返回 false
// ——time.Date 会把溢出日静默归一到下月，那不是用户说的日期，必须澄清。
func buildDate(y, mo, d, curYear int) (string, bool) {
	if mo < 1 || mo > 12 || d < 1 || d > 31 || y < 2000 || y > curYear+1 {
		return "", false
	}
	t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, tz.Location)
	if t.Month() != time.Month(mo) || t.Day() != d {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func weekdayFromName(name string) int {
	switch name {
	case "一":
		return 1
	case "二":
		return 2
	case "三":
		return 3
	case "四":
		return 4
	case "五":
		return 5
	case "六":
		return 6
	case "日", "天":
		return 7
	}
	return -1
}

// weekOf 返回以周一为首周、相对 today 所在周 offset 周、第 weekday（1=周一…7=周日）天。
func weekOf(today time.Time, offset, weekday int) time.Time {
	dow := (int(today.Weekday()) + 6) % 7 // 周一=0…周日=6
	monday := today.AddDate(0, 0, -dow)
	return monday.AddDate(0, 0, weekday-1+offset*7)
}

// TimeHit 是从文本中定位到的时刻表达（'HH:MM'）。
type TimeHit struct {
	Time  string
	Start int
	End   int
}

// FindTime 在文本中查找时刻表达。支持 HH:MM 与「X点半 / X点X分」，上午/下午/晚上等前缀调整。
func FindTime(text string, _ time.Time) (TimeHit, bool) {
	if m := reClockTime.FindStringSubmatchIndex(text); m != nil {
		hour, _ := strconv.Atoi(text[m[2]:m[3]])
		minute, _ := strconv.Atoi(text[m[4]:m[5]])
		if hour <= 23 && minute <= 59 {
			return TimeHit{fmt.Sprintf("%02d:%02d", hour, minute), m[0], m[1]}, true
		}
		return TimeHit{}, false
	}
	m := reTimeOfDay.FindStringSubmatchIndex(text)
	if m == nil {
		return TimeHit{}, false
	}
	hour, _ := strconv.Atoi(text[m[4]:m[5]])
	minute := 0
	if m[6] >= 0 {
		if text[m[6]:m[7]] == "半" {
			minute = 30
		} else if m[8] >= 0 {
			minute, _ = strconv.Atoi(text[m[8]:m[9]])
		}
	}
	prefix := ""
	if m[2] >= 0 {
		prefix = text[m[2]:m[3]]
	}
	switch prefix {
	case "下午", "晚上", "夜里":
		if hour < 12 {
			hour += 12
		}
	case "中午":
		if hour < 11 {
			hour += 12 // 中午1点 → 13:00；中午12点保持 12:00
		}
	case "半夜", "早上", "上午":
		// 半夜/清晨按 0-11 点原值处理
	}
	if hour > 23 || minute > 59 {
		return TimeHit{}, false
	}
	return TimeHit{fmt.Sprintf("%02d:%02d", hour, minute), m[0], m[1]}, true
}

// StripSpans 依序移除文本中 [start,end) 区间（要求区间按位置升序且互不重叠）。
func StripSpans(text string, spans ...[2]int) string {
	var b strings.Builder
	prev := 0
	for _, s := range spans {
		if s[0] < prev || s[1] > len(text) || s[0] >= s[1] {
			continue
		}
		b.WriteString(text[prev:s[0]])
		prev = s[1]
	}
	b.WriteString(text[prev:])
	return b.String()
}
