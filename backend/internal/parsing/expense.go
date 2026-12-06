package parsing

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// Entry 是 L2 从一条消息中拆出的记账条目（金额已解析为分）。
type Entry struct {
	AmountCents  int64  `json:"amount_cents"`
	Direction    string `json:"direction"` // income | expense（unknown 表示无法确定）
	CategoryHint string `json:"category_hint,omitempty"`
	PaymentHint  string `json:"payment_hint,omitempty"`
	Note         string `json:"note,omitempty"`
	Evidence     string `json:"evidence,omitempty"` // 金额原文片段
	HasDate      bool   `json:"-"`
	Date         string `json:"date,omitempty"`
	HasTime      bool   `json:"-"`
	Time         string `json:"time,omitempty"`
}

// Expense 是 L2 对整条消息的解析结果。
type Expense struct {
	Entries    []Entry
	BatchID    string   // 多笔时非空
	TotalOf    []string // 合计条目保留的分项备注
	Clarify    string   // 非空 = 需要澄清（此时 Entries 应被忽略）
	IsPlan     bool     // 计划/预算
	OutOfScope string   // 转账/还款/退款等范围提示
}

var (
	reAmountToken   = regexp.MustCompile(`[0-9][0-9,]*(?:\.[0-9]+)?(?:元|块|圆)?|零一二两三四五六七八九十百千万]+(?:元|块|圆|角|毛|分)|[0-9]+(?:元|块)??[零一二两三四五六七八九十]+(?:角|毛|分)?`)
	rePayMethod     = regexp.MustCompile(`支付宝|微信|现金|银行卡|信用卡|花呗|扫码|刷卡`)
	rePlanWords     = regexp.MustCompile(`打算|准备|想要|预算|计划|到时候|到时候再说|如果.*就|等.*再`)
	reTransferWords = regexp.MustCompile(`转账|转给|转了|汇款|还款|还信用卡|还贷|还花呗|退款|退了|报销`)
	reTotalWords    = regexp.MustCompile(`一共|总共|合计|共计`)
	reCountUnits    = regexp.MustCompile(`([两\d]+)\s*(个|只|瓶|杯|盒|包|箱|斤|kg|公斤|份|碗|桶|条|件|双|套)`)
)

// ParseExpense 把一条自然语言消息解析为记账草稿（L2 本地层）。
// now 为消息锚点时间（业务时区）。
func ParseExpense(text string, nowText string) Expense {
	s := strings.TrimSpace(text)

	if rePlanWords.MatchString(s) {
		return Expense{IsPlan: true}
	}
	if m := reTransferWords.FindString(s); m != "" {
		return Expense{OutOfScope: m}
	}

	pay := rePayMethod.FindString(s)
	totalMode := reTotalWords.MatchString(s)

	// 1) 找日期/时刻表达
	var dateHit DateHit
	var timeHit TimeHit
	remainder := s
	if h, ok := FindDate(s, tz.Now()); ok {
		dateHit = h
		remainder = StripSpans(remainder, [2]int{h.Start, h.End})
	}
	if h, ok := FindTime(remainder, tz.Now()); ok {
		timeHit = h
		remainder = StripSpans(remainder, [2]int{h.Start, h.End})
	}
	remainder = strings.TrimSpace(remainder)

	// 2) 找金额 token（去掉日期/时刻后）
	amounts := extractAmounts(remainder)

	// 3) 分类分支
	if len(amounts) == 0 {
		return Expense{Clarify: "这笔花了多少钱？（例如：午饭 28.5）"}
	}

	if totalMode && len(amounts) == 1 {
		// 「午饭加咖啡一共 35」：合计条目
		note := cleanupNote(stripAmountTokens(stripPay(stripTotal(remainder)), amounts))
		items := splitItems(remainder)
		cents, err := ParseAmountCents(amounts[0].raw)
		if err != nil {
			return Expense{Clarify: fmt.Sprintf("金额 %q 无法识别：%v", amounts[0].raw, err)}
		}
		return Expense{
			Entries: []Entry{{
				AmountCents: cents, Direction: "expense", PaymentHint: pay,
				Note: note, Evidence: amounts[0].raw,
				HasDate: dateHit.Date != "", Date: dateHit.Date,
				HasTime: timeHit.Time != "", Time: timeHit.Time,
			}},
			TotalOf: items,
		}
	}

	if len(amounts) == 1 {
		// 单笔；先检查数量歧义（如「两瓶水 3元」）
		// 总价还是单价有歧义 → 澄清
		if q := reCountUnits.FindStringSubmatch(remainder); q != nil && !strings.Contains(remainder, "单价") {
			qty := quantityToNumber(q[1])
			if qty > 1 {
				amountPlain := strings.TrimSuffix(amounts[0].raw, "元")
				amountPlain = strings.TrimSuffix(amountPlain, "块")
				return Expense{Clarify: fmt.Sprintf("%s%s是总价，还是每%s %s 元？", q[1], q[2], q[2], amountPlain)}
			}
		}
		cents, err := ParseAmountCents(amounts[0].raw)
		if err != nil {
			return Expense{Clarify: fmt.Sprintf("金额 %q 无法识别：%v", amounts[0].raw, err)}
		}
		note := cleanupNote(stripAmountTokens(stripPay(remainder), amounts))
		return Expense{
			Entries: []Entry{{
				AmountCents: cents, Direction: detectDirection(remainder), CategoryHint: detectCategory(remainder), PaymentHint: pay,
				Note: note, Evidence: amounts[0].raw,
				HasDate: dateHit.Date != "", Date: dateHit.Date,
				HasTime: timeHit.Time != "", Time: timeHit.Time,
			}},
		}
	}

	// 多笔：咖啡 18，打车 22 → 按分隔符/动词切分条目
	if len(amounts) > 1 && !totalMode {
		entries, ok := splitMultiEntries(s, remainder, amounts, pay, dateHit, timeHit)
		if ok {
			return Expense{Entries: entries, BatchID: "batch"}
		}
		return Expense{Clarify: "这条消息里有多个金额，请分开说明每笔的金额与内容"}
	}

	return Expense{Clarify: "无法确定金额，请补充"}
}

type amountToken struct {
	raw   string
	start int
	end   int
}

// cc 是中文数字字符类。
const cc = `零一二两三四五六七八九十百千万`

// reAmountMaster 是金额 token 主正则（分支按优先级）：
//  1. 阿拉伯数字，可带 元/块 + 可选 1-2 位尾数（34块5 / 28块50）
//  2. 中文数字 + 角/毛 (+中文数字+分)（五毛 / 三毛八分）
//  3. 中文数字 + 元/块/圆 + 可选中文数字尾数（三十四块五毛 / 一块五 / 两块 / 二十元三毛八分）
//  4. 裸中文数字（≥2 字）（一百二十三 / 十二）
var reAmountMaster = regexp.MustCompile(
	`(?:[0-9][0-9,]*(?:\.[0-9]+)?(?:[元块圆](?:[0-9]{1,2}(?:[角毛])?)?)?` +
		`|` + "[" + cc + `]+[角毛](?:[` + cc + `]+分)?` +
		`|` + "[" + cc + `]+[元块圆](?:[` + cc + `]+(?:[角毛])?(?:[` + cc + `]+分)?)?` +
		`|` + "[" + cc + `]+)`)

func extractAmounts(text string) []amountToken {
	var out []amountToken
	for _, loc := range reAmountMaster.FindAllStringSubmatchIndex(text, -1) {
		raw := text[loc[0]:loc[1]]
		// 裸中文数字：只有含位权（十百千万）或长度 ≥2 字才算金额（「两瓶」的两不独立成金额）
		if !strings.ContainsAny(raw, "0123456789元块圆角毛分") {
			runes := []rune(raw)
			if len(runes) < 2 && !strings.ContainsAny(raw, "十百千万") {
				continue
			}
		}
		out = append(out, amountToken{raw: raw, start: loc[0], end: loc[1]})
	}
	if len(out) > 1 {
		for i := 0; i < len(out); i++ {
			for j := i + 1; j < len(out); j++ {
				if out[j].start < out[i].start {
					out[i], out[j] = out[j], out[i]
				}
			}
		}
		var dedup []amountToken
		prevEnd := -1
		for _, t := range out {
			if t.start >= prevEnd {
				dedup = append(dedup, t)
				prevEnd = t.end
			}
		}
		out = dedup
	}
	return out
}

// splitItems 从「A加B一共X」提取分项名列表。
func splitItems(text string) []string {
	t := stripPay(stripTotal(text))
	t = stripAmountTokens(t, extractAmounts(t))
	var items []string
	for _, part := range regexp.MustCompile(`加|和|与|、|，|,`).Split(t, -1) {
		p := strings.TrimSpace(part)
		if p != "" {
			items = append(items, p)
		}
	}
	return items
}

func splitMultiEntries(orig, remainder string, amounts []amountToken, pay string, dateHit DateHit, timeHit TimeHit) ([]Entry, bool) {
	// 以金额位置为界切分原文片段，每段一条
	// 用原文本切（保持「咖啡 18，打车 22」的逗号结构）
	segments := splitAround(orig, amounts)
	if len(segments) != len(amounts) {
		return nil, false
	}
	var entries []Entry
	for i, seg := range segments {
		note := cleanupNote(stripAmountTokens(stripPay(seg), extractAmounts(seg)))
		if note == "" {
			note = fmt.Sprintf("第%d笔", i+1)
		}
		cents, err := ParseAmountCents(amounts[i].raw)
		if err != nil {
			return nil, false
		}
		entries = append(entries, Entry{
			AmountCents: cents, Direction: detectDirection(seg), CategoryHint: detectCategory(seg), PaymentHint: payIn(seg, pay),
			Note: note, Evidence: amounts[i].raw,
			HasDate: dateHit.Date != "", Date: dateHit.Date,
			HasTime: timeHit.Time != "", Time: timeHit.Time,
		})
	}
	return entries, true
}

// splitAround 把文本按金额 token 位置切分为 n 段（每段含一个金额）。
func splitAround(text string, amounts []amountToken) []string {
	var segs []string
	prev := 0
	for _, a := range amounts {
		if a.start < prev {
			return nil
		}
		segs = append(segs, text[prev:a.end])
		prev = a.end
	}
	if prev < len(text) {
		// 尾部剩余文字（如「，支付宝」）并入最后一段
		segs[len(segs)-1] += text[prev:]
	}
	return segs
}

func payIn(seg, fallback string) string {
	if p := rePayMethod.FindString(seg); p != "" {
		return p
	}
	return fallback
}

var reStripTotal = regexp.MustCompile(`一共|总共|合计|共计`)
var rePayStrip = regexp.MustCompile(`(支付宝|微信|现金|银行卡|信用卡|花呗|扫码|刷卡)`)

func stripTotal(s string) string { return reStripTotal.ReplaceAllString(s, "") }
func stripPay(s string) string   { return rePayStrip.ReplaceAllString(s, "") }

func stripAmountTokens(s string, tokens []amountToken) string {
	spans := make([][2]int, 0, len(tokens))
	for _, t := range tokens {
		spans = append(spans, [2]int{t.start, t.end})
	}
	return StripSpans(s, spans...)
}

var rePunct = regexp.MustCompile(`^[，。、,.\s]+|[，。、,.\s]+$`)

func cleanupNote(s string) string {
	s = rePunct.ReplaceAllString(strings.TrimSpace(s), "")
	s = strings.ReplaceAll(s, "买了", "")
	s = strings.ReplaceAll(s, "买了双", "买")
	if len([]rune(s)) > 30 {
		s = string([]rune(s)[:30])
	}
	return s
}

func detectDirection(s string) string {
	if regexp.MustCompile(`收到|工资|入账|进账|收入|退款到|红包|奖金|报销款`).MatchString(s) {
		return "income"
	}
	return "expense"
}

var categoryHints = []struct {
	re     *regexp.Regexp
	parent string
}{
	{regexp.MustCompile(`午饭|晚饭|早饭|早餐|午餐|晚餐|吃饭|饭|餐|咖啡|奶茶|早点|夜宵|外卖`), "餐饮"},
	{regexp.MustCompile(`打车|出租|地铁|公交|加油|停车|高铁|火车|机票|车费|网约车`), "交通"},
	{regexp.MustCompile(`鞋|衣服|裤子|袜子|包|购物|买|超市|淘宝|京东|拼多多`), "购物"},
	{regexp.MustCompile(`房租|水电|物业|燃气|网费|话费|宽带|充电`), "居住"},
	{regexp.MustCompile(`电影|游戏|演出|旅游|旅行|酒店|KTV|健身|娱乐`), "娱乐"},
	{regexp.MustCompile(`药|医院|看病|挂号|体检|医疗`), "医疗"},
	{regexp.MustCompile(`纸|水|洗发水|牙膏|日用|洗衣|家务`), "日用"},
	{regexp.MustCompile(`工资|薪资|薪酬`), "工资"},
}

func detectCategory(s string) string {
	for _, c := range categoryHints {
		if c.re.MatchString(s) {
			return c.parent
		}
	}
	return ""
}

// quantityToNumber 把「两/2/12」转为整数。
func quantityToNumber(s string) int64 {
	if n, err := ParseAmountCents(s); err == nil {
		return n / 100
	}
	if s == "两" {
		return 2
	}
	var n int64
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n = n*10 + int64(r-'0')
		} else if r == '两' {
			n = n*10 + 2
		} else {
			return 0
		}
	}
	return n
}
