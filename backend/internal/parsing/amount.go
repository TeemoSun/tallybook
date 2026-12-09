// Package parsing 实现聊天记账解析：本地意图层（L1）、本地金额与日期层（L2）、
// 云端模型层（L3，见 llm 子包）由 pipeline 统一编排。
package parsing

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
)

var cnDigitMap = map[rune]int{
	'零': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
	'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
}

var (
	// 纯阿拉伯数字金额：28.5 / 1,299.99 / 329元 / 28块 / 3块钱（末尾单位可选，
	// 「钱」为口语后缀，可单独收尾或跟在元/块/圆后）
	reArabicAmount = regexp.MustCompile(`^([0-9][0-9,]*)(?:\.([0-9]+))?((?:元|块|圆))?钱?$`)
)

// AmountError 表示金额无法解析或超出限制。
type AmountError struct{ Msg string }

func (e *AmountError) Error() string { return e.Msg }

func amountErr(format string, a ...any) error {
	return &AmountError{Msg: fmt.Sprintf(format, a...)}
}

// ParseAmountCents 把一个金额表达解析为整数分。
// 支持形式：
//   - 阿拉伯数字：28.5 / 28.50元 / 1,299.99 / 329块
//   - 数字+元角分：28元5角 / 28元5角8分 / 3元
//   - 中文数字：三十四块五毛 / 两块 / 二十元三毛八分 / 五毛 / 一百二十三 / 一块五 / 34块5
//
// 「块/元」后跟随的裸数字按角处理（一块五 = 1.50）。超过单笔上限或非正数返回 *AmountError。
func ParseAmountCents(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	s = strings.NewReplacer(",", "", "，", "", " ", "", "　", "").Replace(s)
	if s == "" {
		return 0, amountErr("金额为空")
	}
	if cents, ok := parseArabicAmount(s); ok {
		return validateCents(cents, raw)
	}
	if cents, ok := parseChineseAmount(s); ok {
		return validateCents(cents, raw)
	}
	return 0, amountErr("无法识别金额 %q", raw)
}

func validateCents(cents int64, raw string) (int64, error) {
	if cents <= 0 {
		return 0, amountErr("金额必须大于 0（得到 %q）", raw)
	}
	if cents > ledger.MaxAmountCents {
		return 0, amountErr("金额超过单笔上限 %.2f 元", float64(ledger.MaxAmountCents)/100)
	}
	return cents, nil
}

func parseArabicAmount(s string) (int64, bool) {
	m := reArabicAmount.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	yuan, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	if err != nil {
		return 0, false
	}
	if yuan > ledger.MaxAmountCents/100+1 {
		return 0, false // 明显超限，交给上层校验给出准确错误
	}
	cents := yuan * 100
	if m[2] != "" {
		switch len(m[2]) {
		case 1: // 角
			cents += int64(m[2][0]-'0') * 10
		case 2: // 分
			cents += int64(m[2][0]-'0')*10 + int64(m[2][1]-'0')
		case 3: // 厘：四舍五入到分
			cents += (int64(m[2][0]-'0')*100 + int64(m[2][1]-'0')*10 + int64(m[2][2]-'0') + 5) / 10
		default:
			return 0, false
		}
	}
	return cents, true
}

// parseChineseAmount 解析中文/混合数字金额（含 元/块/角/毛/分 单位）。
func parseChineseAmount(s string) (int64, bool) {
	var yuan, cur, pending int64
	var jiao, fen int64
	yuanSeen := false

	i := 0
	for i < len(s) {
		r := rune(s[i])
		if r < 128 && unicode.IsDigit(r) {
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			n, err := strconv.ParseInt(s[i:j], 10, 64)
			if err != nil {
				return 0, false
			}
			pending = n
			i = j
			continue
		}
		r, size := decodeRune(s, i)
		switch r {
		case '零':
			// 占位，忽略
		case '一', '二', '两', '三', '四', '五', '六', '七', '八', '九':
			pending = int64(cnDigitMap[r])
		case '十':
			if pending == 0 {
				pending = 1
			}
			cur += pending * 10
			pending = 0
		case '百':
			if pending == 0 {
				pending = 1
			}
			cur += pending * 100
			pending = 0
		case '千':
			if pending == 0 {
				pending = 1
			}
			cur += pending * 1000
			pending = 0
		case '万':
			yuan += (cur + pending) * 10000
			cur, pending = 0, 0
		case '元', '块', '圆':
			yuan += cur + pending
			cur, pending = 0, 0
			yuanSeen = true
		case '钱':
			// 口语后缀「块钱/元钱」：钱本身无数值语义。允许出现在 元/块/圆
			// 之后（3块钱）或单独收尾（三十钱罕见但容忍）；前面累计值进元。
			if !yuanSeen {
				yuan += cur + pending
				cur, pending = 0, 0
				yuanSeen = true
			}
		case '角', '毛':
			base := cur + pending
			if base > 9 {
				return 0, false // 角位不能超过 9
			}
			jiao = base
			cur, pending = 0, 0
		case '分':
			base := cur + pending
			if base > 9 {
				return 0, false
			}
			fen = base
			cur, pending = 0, 0
		default:
			return 0, false
		}
		i += size
	}

	if yuanSeen {
		// 「一块五」「34块5」：块/元后的裸数字按角处理；「28块50」两位数按分处理
		if pending > 0 || cur > 0 {
			rest := cur + pending
			switch {
			case rest >= 1 && rest <= 9:
				if jiao == 0 && fen == 0 {
					jiao = rest
					cur, pending = 0, 0
				}
			case rest >= 10 && rest <= 99:
				if jiao == 0 && fen == 0 {
					fen = rest
					cur, pending = 0, 0
				}
			}
			if cur > 0 || pending > 0 {
				return 0, false // 元后剩余数字无法解释
			}
		}
	} else {
		yuan += cur + pending
	}
	cents := yuan*100 + jiao*10 + fen
	return cents, true
}

func decodeRune(s string, i int) (rune, int) {
	for size := 1; size <= 4 && i+size <= len(s); size++ {
		r := []rune(s[i : i+size])
		if len(r) == 1 && r[0] != utf8RuneErr {
			return r[0], size
		}
	}
	return utf8RuneErr, 1
}

const utf8RuneErr = '\uFFFD'
