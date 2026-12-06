package parsing

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Intent 是 L1 本地意图层的识别结果。
type IntentKind string

const (
	IntentQuery   IntentKind = "query"   // 本月花了多少
	IntentVoid    IntentKind = "void"    // 撤销 #128
	IntentBind    IntentKind = "bind"    // 绑定 123456
	IntentReply   IntentKind = "reply"   // 草稿回复：纯金额 / #D12 32
	IntentUnknown IntentKind = "unknown" // 交给 L2/L3
)

type Intent struct {
	Kind    IntentKind
	Month   string // query: 'YYYY-MM'（空 = 当前月）
	Seq     int64  // void: #编号
	DraftNo int64  // reply: 草稿编号（0 = 未指定）
	Amount  string // reply: 金额原文
	Text    string
}

var (
	reQueryMonth = regexp.MustCompile(`(今年|去年)?(\d{1,2})月`)
	reVoid       = regexp.MustCompile(`^撤销\s*#?(\d+)`)
	reVoidAlt    = regexp.MustCompile(`^删掉\s*#?(\d+)|^取消\s*#?(\d+)`)
	reBind       = regexp.MustCompile(`^绑定\s*([0-9]{6})\s*$`)
	reDraftWith  = regexp.MustCompile(`^#D(\d+)\s+([0-9零一二两三四五六七八九十百千万元角毛块分.,\s]+)$`)
	rePureAmount = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(?:元|块)?$`)
)

// MatchIntent 做 L1 确定性意图识别。命中即返回，不命中返回 IntentUnknown。
func MatchIntent(text string, nowText string) Intent {
	s := strings.TrimSpace(text)

	if m := reBind.FindStringSubmatch(s); m != nil {
		return Intent{Kind: IntentBind, Amount: m[1], Text: s}
	}
	if m := reVoid.FindStringSubmatch(s); m != nil {
		seq, _ := strconv.ParseInt(m[1], 10, 64)
		return Intent{Kind: IntentVoid, Seq: seq, Text: s}
	}
	if m := reVoidAlt.FindStringSubmatch(s); m != nil {
		num := m[1]
		if num == "" {
			num = m[2]
		}
		seq, _ := strconv.ParseInt(num, 10, 64)
		return Intent{Kind: IntentVoid, Seq: seq, Text: s}
	}
	if m := reDraftWith.FindStringSubmatch(s); m != nil {
		no, _ := strconv.ParseInt(m[1], 10, 64)
		return Intent{Kind: IntentReply, DraftNo: no, Amount: strings.TrimSpace(m[2]), Text: s}
	}
	if m := rePureAmount.FindStringSubmatch(s); m != nil {
		return Intent{Kind: IntentReply, Amount: m[1], Text: s}
	}

	// 查询：本月/上月/X月 花了多少/收入/支出/结余
	if isQueryText(s) {
		month := ""
		if strings.Contains(s, "上月") || strings.Contains(s, "上个月") {
			month = nowText[:7]
			// nowText 是 'YYYY-MM-DD'；回退一月
			y, _ := strconv.Atoi(month[:4])
			mm, _ := strconv.Atoi(month[5:7])
			mm--
			if mm == 0 {
				mm = 12
				y--
			}
			month = fmt.Sprintf("%04d-%02d", y, mm)
		} else if m := reQueryMonth.FindStringSubmatch(s); m != nil && m[1] == "" && m[2] != "" {
			mm, _ := strconv.Atoi(m[2])
			if mm >= 1 && mm <= 12 {
				month = fmt.Sprintf("%04d-%02d", currentYear(nowText), mm)
			}
		}
		return Intent{Kind: IntentQuery, Month: month, Text: s}
	}
	return Intent{Kind: IntentUnknown, Text: s}
}

func isQueryText(s string) bool {
	hasWhat := strings.Contains(s, "多少") || strings.Contains(s, "怎么样") || strings.Contains(s, "汇总") || strings.Contains(s, "统计")
	hasScope := strings.Contains(s, "花") || strings.Contains(s, "支出") || strings.Contains(s, "收入") || strings.Contains(s, "结余") || strings.Contains(s, "用了") || strings.Contains(s, "消费")
	// 形如「午饭 28」的记账文本不含疑问词
	return hasWhat && hasScope && !strings.Contains(s, "块") && !regexp.MustCompile(`[0-9]`).MatchString(strings.TrimPrefix(s, "上个月"))
}

func currentYear(nowText string) int {
	y, _ := strconv.Atoi(nowText[:4])
	return y
}
