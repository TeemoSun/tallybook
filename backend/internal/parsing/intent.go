package parsing

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Intent 是本地意图识别的结果。
//
// 编排（2026-12-09 二次修订）：L1 只保留撤销这一条零歧义硬指令——那是命令
// 而非语义，进模型反而有误判风险。查询与纯金额补充的「说法千差万别」，本地正则
// 不可靠（如「12月花了多少」带数字会被误判为记账），一律交 L3 模型裁决；
// 本地启发式（matchReplyIntent/isQueryMonth）只作模型未配置/调用失败时的兜底。
// 旧 D8 绑定码指令已删除：微信 ClawBot 是协议级一对一绑定（只有扫码人本人
// 能给 Bot 发消息），网页扫码即完成身份建立，聊天内绑定无从发生。
type IntentKind string

const (
	IntentVoid IntentKind = "void" // 撤销 #128
	IntentUnknown IntentKind = "unknown" // 交给 L3/L2
)

type Intent struct {
	Kind IntentKind
	Seq  int64 // void: #编号
}

var reVoid    = regexp.MustCompile(`^撤销\s*#?(\d+)`)
var reVoidAlt = regexp.MustCompile(`^删掉\s*#?(\d+)|^取消\s*#?(\d+)`)

// MatchIntent 做 L1 硬指令识别。命中即返回，不命中返回 IntentUnknown（走 L3/L2）。
func MatchIntent(text string) Intent {
	s := strings.TrimSpace(text)

	if m := reVoid.FindStringSubmatch(s); m != nil {
		seq, _ := strconv.ParseInt(m[1], 10, 64)
		return Intent{Kind: IntentVoid, Seq: seq}
	}
	if m := reVoidAlt.FindStringSubmatch(s); m != nil {
		num := m[1]
		if num == "" {
			num = m[2]
		}
		seq, _ := strconv.ParseInt(num, 10, 64)
		return Intent{Kind: IntentVoid, Seq: seq}
	}
	return Intent{Kind: IntentUnknown}
}

// ---------- 以下为本地兜底启发式（仅模型不可用时使用） ----------

var (
	reReplyDraftWith = regexp.MustCompile(`^#D(\d+)\s+([0-9零一二两三四五六七八九十百千万元角毛块分.,\s]+)$`)
	reReplyPureAmt   = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(?:元|块)?$`)
)

// matchReplyIntent 本地兜底：识别纯金额/草稿编号回复（模型不可用时）。
// 返回 draftNo（0=未指定）与金额原文；非该形态返回 ok=false。
func matchReplyIntent(text string) (draftNo int64, amount string, ok bool) {
	s := strings.TrimSpace(text)
	if m := reReplyDraftWith.FindStringSubmatch(s); m != nil {
		no, _ := strconv.ParseInt(m[1], 10, 64)
		return no, strings.TrimSpace(m[2]), true
	}
	if m := reReplyPureAmt.FindStringSubmatch(s); m != nil {
		return 0, m[1], true
	}
	return 0, "", false
}

var reQueryMonth = regexp.MustCompile(`(今年|去年)?(\d{1,2})月`)

// isQueryMonth 本地兜底：判断查询消息指向的月份（模型不可用时）。
// 支持「上月/上个月」「X月」「今年X月」；空串 = 当前月。不是查询返回 ok=false。
func isQueryMonth(s, nowText string) (month string, ok bool) {
	if !isQueryText(s) {
		return "", false
	}
	if strings.Contains(s, "上月") || strings.Contains(s, "上个月") {
		// nowText 是 'YYYY-MM-DD'；回退一月
		y, _ := strconv.Atoi(nowText[:4])
		mm, _ := strconv.Atoi(nowText[5:7])
		mm--
		if mm == 0 {
			mm = 12
			y--
		}
		return fmt.Sprintf("%04d-%02d", y, mm), true
	}
	if m := reQueryMonth.FindStringSubmatch(s); m != nil && m[1] == "" && m[2] != "" {
		mm, _ := strconv.Atoi(m[2])
		if mm >= 1 && mm <= 12 {
			return fmt.Sprintf("%04d-%02d", currentYear(nowText), mm), true
		}
	}
	return "", true // 是查询但没指明月份 → 当前月
}

func isQueryText(s string) bool {
	hasWhat := strings.Contains(s, "多少") || strings.Contains(s, "怎么样") || strings.Contains(s, "汇总") || strings.Contains(s, "统计")
	hasScope := strings.Contains(s, "花") || strings.Contains(s, "支出") || strings.Contains(s, "收入") || strings.Contains(s, "结余") || strings.Contains(s, "用了") || strings.Contains(s, "消费")
	if !hasWhat || !hasScope {
		return false
	}
	// 排除记账文本：金额 token（数字紧跟 元/块/角 或小数）或「X瓶/X个」类数量词。
	// 「12月花了多少」的月份数字不能按此排除——月份数字后跟「月」。
	amountLike := regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?(?:元|块|角|毛|分)|[0-9]+\.[0-9]|[两\d]+\s*(个|只|瓶|杯|盒|包|箱|斤|kg|公斤|份|碗|桶|条|件|双|套)`)
	cleaned := strings.TrimSpace(s)
	// 剥掉「12月/1月」这类月份表达后再判断金额形态
	cleaned = regexp.MustCompile(`(今年|去年)?\d{1,2}月`).ReplaceAllString(cleaned, "")
	return !amountLike.MatchString(cleaned)
}

func currentYear(nowText string) int {
	y, _ := strconv.Atoi(nowText[:4])
	return y
}
