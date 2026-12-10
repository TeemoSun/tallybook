package parsing

import (
	"testing"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

func mustCents(t *testing.T, raw string) int64 {
	t.Helper()
	c, err := ParseAmountCents(raw)
	if err != nil {
		t.Fatalf("ParseAmountCents(%q): %v", raw, err)
	}
	return c
}

func TestParseAmountCentsArabic(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"28.5", 2850}, {"28.50元", 2850}, {"329", 32900}, {"1,299.99", 129999},
		{"3元", 300}, {"0.01", 1}, {"99999.99", 9999999}, {"28块", 2800},
		{"12.345", 1235}, // 厘四舍五入
	}
	for _, c := range cases {
		if got := mustCents(t, c.in); got != c.want {
			t.Errorf("%q = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseAmountCentsChinese(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"三十四块五毛", 3450}, {"两块", 200}, {"一块五", 150}, {"34块5", 3450},
		{"五毛", 50}, {"三毛八分", 38}, {"一百二十三", 12300}, {"二十元三毛八分", 2038},
		{"十二块", 1200}, {"三千五百元", 350000}, {"两万", 2000000}, {"一百零五块六毛", 10560},
	}
	for _, c := range cases {
		if got := mustCents(t, c.in); got != c.want {
			t.Errorf("%q = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseAmountCentsErrors(t *testing.T) {
	for _, s := range []string{"", "abc", "0", "-5", "100000", "第3"} {
		if _, err := ParseAmountCents(s); err == nil {
			t.Errorf("%q: expected error", s)
		}
	}
	// 100000 元 = 10,000,000 分 > MaxAmountCents
	if _, err := ParseAmountCents("100000"); err == nil {
		t.Error("100000 should exceed limit")
	}
}

func TestFindDate(t *testing.T) {
	// 2026-12-06 是周日
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, tz.Location)
	cases := []struct {
		in   string
		want string
	}{
		{"昨天买了双鞋", "2026-12-05"},
		{"前天打车", "2026-12-04"},
		{"大前天吃饭", "2026-12-03"},
		{"12月3号打车 20", "2026-12-03"},
		{"2026年11月15日加油", "2026-11-15"},
		{"上周五吃饭 55", "2026-11-27"}, // 上上周不对：上周五 = 11-27
		{"上周三买菜", "2026-11-25"},
		{"上上周五喝酒", "2026-11-20"},
		{"下周三领工资", "2026-12-09"},
		{"3号交房租", "2026-12-03"},
		{"周一看电影", "2026-11-30"}, // 今天周日：当周周一(11-30)已过去，保持本周
	}
	for _, c := range cases {
		got, ok := FindDate(c.in, now)
		if !ok {
			t.Errorf("%q: no date found", c.in)
			continue
		}
		if got.Date != c.want {
			t.Errorf("%q = %s, want %s", c.in, got.Date, c.want)
		}
	}
}

func TestFindTime(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"中午12点半吃饭", "12:30"},
		{"下午3点咖啡", "15:00"},
		{"晚上8点15看电影", "20:15"},
		{"早上7点40班车", "07:40"},
		{"12:30 吃饭", "12:30"},
		{"9点开会", "09:00"},
	}
	for _, c := range cases {
		got, ok := FindTime(c.in, time.Now())
		if !ok {
			t.Errorf("%q: no time found", c.in)
			continue
		}
		if got.Time != c.want {
			t.Errorf("%q = %s, want %s", c.in, got.Time, c.want)
		}
	}
	// 非法：25点
	if _, ok := FindTime("25点吃饭", time.Now()); ok {
		t.Error("25点 should not parse")
	}
}

func TestMatchIntent(t *testing.T) {
	cases := []struct {
		in   string
		kind IntentKind
		seq  int64
	}{
		{"撤销 #128", IntentVoid, 128},
		{"撤销128", IntentVoid, 128},
		{"删掉 #12", IntentVoid, 12},
		{"取消 #9", IntentVoid, 9},
		// 查询/纯金额/旧绑定码不再走 L1 硬指令（2026-12-09 二次修订）：
		// 一律进 L3 模型；微信 ClawBot 一对一绑定，聊天内绑定无从发生
		{"绑定 654321", IntentUnknown, 0},
		{"本月花了多少", IntentUnknown, 0},
		{"32", IntentUnknown, 0},
		{"#D12 32", IntentUnknown, 0},
		{"午饭 28.5", IntentUnknown, 0},
	}
	for _, c := range cases {
		got := MatchIntent(c.in)
		if got.Kind != c.kind {
			t.Errorf("%q kind = %s, want %s", c.in, got.Kind, c.kind)
		}
		if c.seq != 0 && got.Seq != c.seq {
			t.Errorf("%q seq = %d, want %d", c.in, got.Seq, c.seq)
		}
	}
}

// 本地兜底启发式（仅模型不可用时走）：纯金额与统计口径识别保持可用。
func TestLocalFallbackHeuristics(t *testing.T) {
	no, amt, ok := matchReplyIntent("32")
	if !ok || no != 0 || amt != "32" {
		t.Fatalf("matchReplyIntent(32) = %d %q %v", no, amt, ok)
	}
	no, amt, ok = matchReplyIntent("#D12 32.5")
	if !ok || no != 12 || amt != "32.5" {
		t.Fatalf("matchReplyIntent(#D12 32.5) = %d %q %v", no, amt, ok)
	}
	if _, _, ok := matchReplyIntent("午饭 32"); ok {
		t.Fatal("带事项的文本不应识别为纯金额回复")
	}
	// 统计口径兜底（模型不可用时）：期间识别覆盖月/季/年/相对周
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, tz.Location) // 周日
	scope, ok := isQueryStats("本月花了多少", now)
	if !ok || scope.Period.Value != "2026-12" {
		t.Fatalf("isQueryStats(本月) = %+v %v", scope, ok)
	}
	scope, ok = isQueryStats("上个月支出怎么样", now)
	if !ok || scope.Period.Value != "2026-11" || scope.Direction != ledger.Expense {
		t.Fatalf("isQueryStats(上个月支出) = %+v %v", scope, ok)
	}
	scope, ok = isQueryStats("今年收入多少", now)
	if !ok || scope.Period.Kind != tz.PeriodYear || scope.Direction != ledger.Income {
		t.Fatalf("isQueryStats(今年收入) = %+v %v", scope, ok)
	}
	scope, ok = isQueryStats("去年12月花了多少", now)
	if !ok || scope.Period.Value != "2025-12" {
		t.Fatalf("isQueryStats(去年12月) = %+v %v", scope, ok)
	}
	scope, ok = isQueryStats("上上周花了多少", now)
	if !ok || scope.Period.Kind != tz.PeriodRange || scope.Period.Start != "2026-11-16" || scope.Period.End != "2026-11-22" {
		t.Fatalf("isQueryStats(上上周) = %+v %v", scope, ok)
	}
	scope, ok = isQueryStats("2026年Q4花了多少", now)
	if !ok || scope.Period.Value != "2026-Q4" {
		t.Fatalf("isQueryStats(Q4) = %+v %v", scope, ok)
	}
	scope, ok = isQueryStats("最近7天花了多少", now)
	if !ok || scope.Period.Kind != tz.PeriodRange || scope.Period.Start != "2026-11-30" {
		t.Fatalf("isQueryStats(近7天) = %+v %v", scope, ok)
	}
	if _, ok := isQueryStats("午饭 32", now); ok {
		t.Fatal("记账文本不应识别为统计查询")
	}
}
