package parsing

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// isQueryStats 是 L1/L2 兜底的统计识别：判断消息是否统计类查询，
// 并解析期间口径（月/季/年/全部/自定义区间）与收支方向。
// 模型在位时不走这条路（模型裁决优先）；这里保证模型不可用时统计也能用。
// 返回 ok=false 表示不是统计查询（维持原查询/记账判定流程）。
func isQueryStats(s string, now time.Time) (scope ledger.StatsScope, ok bool) {
	if !isQueryText(s) {
		return ledger.StatsScope{}, false
	}
	period, hasPeriod := matchStatsPeriod(s, now)
	if !hasPeriod {
		// 纯「本月/这个月」或未指明期间 → 当前月（原行为）
		if !mentionsMonth(s) && !mentionsPeriodWord(s) {
			return ledger.StatsScope{}, false
		}
		period = mustMonthPeriod(now)
	}
	scope = ledger.StatsScope{Period: period}
	if strings.Contains(s, "收入") || strings.Contains(s, "进账") || strings.Contains(s, "入账") {
		scope.Direction = ledger.Income
	} else if strings.Contains(s, "支出") || strings.Contains(s, "花") || strings.Contains(s, "消费") || strings.Contains(s, "用了") {
		scope.Direction = ledger.Expense
	}
	return scope, true
}

// matchStatsPeriod 从文本解析期间口径；未识别返回 ok=false。
// 按具体→泛排序：周区间/天数 → 月份 → 上月 → 季度 → 年份 → 全部。
func matchStatsPeriod(s string, now time.Time) (tz.Period, bool) {
	// 自定义区间：「本周/上周/上上周/三周前」（周一~周日）
	if p, ok := matchRecentWeeks(s, now); ok {
		return p, true
	}
	// 「近/最近/过去 N 天」
	if m := reRecentDays.FindStringSubmatch(s); m != nil {
		n := atoiSafe(m[1], 0)
		if n >= 1 && n <= 366 {
			start := now.AddDate(0, 0, -(n - 1))
			if p, err := tz.RangeDates(tz.DateString(start), tz.DateString(now)); err == nil {
				return p, true
			}
		}
	}
	// 月份（含「去年12月」「2025年12月」「今年3月」形态）：比季度/年份更具体，优先
	if m := reQueryMonth.FindStringSubmatch(s); m != nil && m[2] != "" {
		mm := atoiSafe(m[2], 0)
		if mm >= 1 && mm <= 12 {
			y := now.Year()
			switch m[1] {
			case "去年":
				y--
			case "", "今年":
			default: // "2025" 形态（正则捕获含「年」尾时剥掉）
				y = atoiSafe(strings.TrimSuffix(m[1], "年"), y)
			}
			if p, err := tz.ValidatePeriod(tz.PeriodMonth, fmt.Sprintf("%04d-%02d", y, mm), now); err == nil {
				return p, true
			}
		}
	}
	// 上月：无「X月」数字时（「上个月支出怎么样」）
	if strings.Contains(s, "上月") || strings.Contains(s, "上个月") {
		if p, err := tz.ValidatePeriod(tz.PeriodMonth, prevMonthValue(now), now); err == nil {
			return p, true
		}
	}
	// 季度：今年Q3 / 2026-Q2 / 去年Q4 / 第四季度
	if m := reQuarter.FindStringSubmatch(s); m != nil {
		y := now.Year()
		q := 0
		if m[2] != "" { // Qn 形态
			switch m[1] {
			case "去年":
				y--
			case "", "今年":
			default:
				y = atoiSafe(m[1], y)
			}
			q = atoiSafe(m[2], 0)
		} else if m[3] != "" { // 第X季度形态
			q = chineseNum(m[3])
		}
		if q >= 1 && q <= 4 {
			if p, err := tz.ValidatePeriod(tz.PeriodQuarter, fmt.Sprintf("%04d-Q%d", y, q), now); err == nil {
				return p, true
			}
		}
	}
	// 年份：去年 / 今年 / 2025年 / 2025（最泛）
	if strings.Contains(s, "去年") || strings.Contains(s, "上一年") {
		if p, err := tz.ValidatePeriod(tz.PeriodYear, strconv.Itoa(now.Year()-1), now); err == nil {
			return p, true
		}
	}
	if strings.Contains(s, "今年") || strings.Contains(s, "本年度") || strings.Contains(s, "这一年") {
		if p, err := tz.ValidatePeriod(tz.PeriodYear, strconv.Itoa(now.Year()), now); err == nil {
			return p, true
		}
	}
	if m := reYearOnly.FindStringSubmatch(s); m != nil {
		if p, err := tz.ValidatePeriod(tz.PeriodYear, m[1], now); err == nil {
			return p, true
		}
	}
	// 全部时间（放最后：「全部」也可能出现在无关语境）
	if strings.Contains(s, "所有") || strings.Contains(s, "全部") || strings.Contains(s, "记账以来") {
		if p, err := tz.ValidatePeriod(tz.PeriodAll, "", now); err == nil {
			return p, true
		}
	}
	return tz.Period{}, false
}

// matchRecentWeeks 识别「上周/上上周/本周/这周」为周一~周日区间。
func matchRecentWeeks(s string, now time.Time) (tz.Period, bool) {
	week := 0 // 0=本周 1=上周 2=上上周 3=三周前
	switch {
	case strings.Contains(s, "上上周"), strings.Contains(s, "上上礼拜"), strings.Contains(s, "前一周"):
		week = 2
	case strings.Contains(s, "上周"), strings.Contains(s, "上礼拜"), strings.Contains(s, "上一周"):
		week = 1
	case strings.Contains(s, "本周"), strings.Contains(s, "这周"), strings.Contains(s, "这一周"), strings.Contains(s, "本礼拜"):
		week = 0
	case strings.Contains(s, "三周前"), strings.Contains(s, "三周"):
		week = 3
	default:
		return tz.Period{}, false
	}
	monday := tz.WeekBounds(now)
	mt, _ := tz.ParseDate(monday)
	start := mt.AddDate(0, 0, -7*week)
	end := start.AddDate(0, 0, 6)
	p, err := tz.RangeDates(tz.DateString(start), tz.DateString(end))
	return p, err == nil
}

func mustMonthPeriod(now time.Time) tz.Period {
	p, _ := tz.ValidatePeriod(tz.PeriodMonth, "", now)
	return p
}

func prevMonthValue(now time.Time) string {
	y, m := now.Year(), int(now.Month())-1
	if m == 0 {
		y, m = y-1, 12
	}
	return fmt.Sprintf("%04d-%02d", y, m)
}

// atoiSafe 解析十进制整数；非法或空串返回 def。
func atoiSafe(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// chineseNum 一二三四 → 1234；其他返回 0。
func chineseNum(s string) int {
	switch s {
	case "一", "1":
		return 1
	case "二", "2":
		return 2
	case "三", "3":
		return 3
	case "四", "4":
		return 4
	}
	return 0
}

func mentionsMonth(s string) bool {
	return strings.Contains(s, "本月") || strings.Contains(s, "这个月") || strings.Contains(s, "当月") ||
		reQueryMonth.MatchString(s)
}

func mentionsPeriodWord(s string) bool {
	// 未指明期间的统计措辞（「花了多少」）→ 当前月；但「花了多少」本身也可能是记账边缘，
	// 交给 isQueryText 的金额排除先行把关，这里只认明确期间词
	return strings.Contains(s, "今年") || strings.Contains(s, "去年") || strings.Contains(s, "季度") ||
		strings.Contains(s, "Q") || strings.Contains(s, "年") || strings.Contains(s, "周") ||
		strings.Contains(s, "汇总") || strings.Contains(s, "统计")
}

var (
	reQuarter    = regexp.MustCompile(`(?:(\d{4})|今年|去年)?[Qq]\s*([1-4])|第\s*([一二三四1-4])\s*季度`)
	reYearOnly   = regexp.MustCompile(`(?:^|[^\d])(20\d{2})年?`)
	reRecentDays = regexp.MustCompile(`(?:近|最近|过去)\s*([1-9]\d{0,2})\s*天`)
)
