// Package llm 是 OpenAI 兼容的模型客户端：把记账文本交给云端模型，
// 支持只读查询工具循环（查流水/月结/分类），最终输出结构化 JSON 裁决。
// 金额证据由后端复核，删/改类写操作由后端拦截转待确认——模型无直接写权限。
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// Config 是模型客户端配置（来自 settings 表，保存后热重建）。
type Config struct {
	BaseURL string // 如 https://llm.example.com/v1
	APIKey  string
	Model   string // 如 glm-5.3-flash
	Effort  string // off | low | medium | high
	Timeout time.Duration
}

// 一次对话允许的最大工具轮数（防循环；超过强制要求出裁决）。
const MaxToolRounds = 4

// Item 是模型输出的一条候选条目。
type Item struct {
	AmountEvidence string `json:"amount_evidence"` // 原文金额子串（computed=true 时可为空）
	DirectionHint  string `json:"direction_hint"`
	CategoryHint   string `json:"category_hint"`
	PaymentHint    string `json:"payment_hint"`
	TimeExpression string `json:"time_expression"`
	Note           string `json:"note"`
	// computed=true 表示金额是算出来的（数量×单价、满减等），不是原文直接表达：
	// 后端不直接入账，转待确认（pending_op），回执给用户预览算式等确认。
	Computed bool   `json:"computed,omitempty"`
	MathNote string `json:"math_note,omitempty"` // 算式说明（如「3瓶×2.5元=7.5元」）
}

// TotalGroup 是合计表达。
type TotalGroup struct {
	Evidence  string   `json:"evidence"`
	ItemNotes []string `json:"item_notes"`
}

// EditField 是 edit 裁决里要改的字段（只允许列出的键，后端逐项校验）。
type EditField struct {
	AmountEvidence string `json:"amount_evidence,omitempty"` // 原文子串；computed 时为计算依据
	DirectionHint  string `json:"direction_hint,omitempty"`
	CategoryHint   string `json:"category_hint,omitempty"`
	PaymentHint    string `json:"payment_hint,omitempty"`
	Note           string `json:"note,omitempty"`
	TimeExpression string `json:"time_expression,omitempty"` // 换算成 txn_date
	Computed       bool   `json:"computed,omitempty"`        // 算出来的改账金额 → 转待确认
	MathNote       string `json:"math_note,omitempty"`
}

// StatsQuery 是 query 意图里的统计口径（模型按用户原话判断，后端复核执行）。
// period 与 start_date/end_date 二选一：常规月份/季度/年份用 period，
// 「上周」「12-01 到 12-05」这类相对/碎片时间用起止日期。
type StatsQuery struct {
	Period     string   `json:"period,omitempty"` // month|quarter|year|all|range（空 = month）
	Value      string   `json:"value,omitempty"`  // 'YYYY-MM' | 'YYYY-Qn' | 'YYYY'；all/range 留空
	StartDate  string   `json:"start_date,omitempty"` // 'YYYY-MM-DD'，仅 period=range
	EndDate    string   `json:"end_date,omitempty"`   // 'YYYY-MM-DD'，仅 period=range
	Direction  string   `json:"direction,omitempty"`  // income|expense，空 = 双向
	IncludeCats []string `json:"include_categories,omitempty"` // 只统计这些分类（≤5）
	ExcludeCats []string `json:"exclude_categories,omitempty"` // 剔除这些分类（≤5）；「待分类」= 无分类流水
	MinAmount  string   `json:"min_amount,omitempty"` // 大额阈值（元）；空 = 系统默认
	WithAvg    bool     `json:"with_avg,omitempty"`   // 附平均每笔金额
}

// ReplySection 是自由回复的一个分区（kind 白名单：table|bullets|paragraph）。
type ReplySection struct {
	Kind    string     `json:"kind"` // table | bullets | paragraph
	Title   string     `json:"title,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`    // kind=table：含表头在内的所有行
	Items   []string   `json:"items,omitempty"`   // kind=bullets
	Text    string     `json:"text,omitempty"`    // kind=paragraph
}

// Reply 是模型自由组织的回复结构（自由度在结构内，渲染/转义/钳制在后端）。
type Reply struct {
	Headline string         `json:"headline,omitempty"`
	Sections []ReplySection `json:"sections,omitempty"`
	Followup string         `json:"followup,omitempty"` // 结尾追问（如「要看 Top 5 吗？」）
}

// Result 是模型最终裁决契约（§6.2）。
type Result struct {
	Intent string `json:"intent"` // record | query | void | edit | clarify | help | out_of_scope
	// record 条目
	Items      []Item      `json:"items"`
	TotalGroup *TotalGroup `json:"total_group"`
	// query 裁决的统计口径（旧字段 month 兼容保留：month_stats 消息仍可能只填 month）
	Month string     `json:"month,omitempty"` // 'YYYY-MM'，空 = 当前月
	Stats *StatsQuery `json:"stats,omitempty"` // 新口径；为空时回退 month 字段
	// 自由回复结构（query 场景可选；为空时后端按口径生成标准表格 + note）
	Reply *Reply `json:"reply,omitempty"`
	// void/edit 的目标编号（模型从「#5」或查询工具结果里确定）
	Seq int64 `json:"seq,omitempty"`
	// edit 的修改字段（Model 提供的只读工具里查到什么就填什么）
	Edit *EditField `json:"edit,omitempty"`
	// clarify 追问文本
	Clarify string `json:"clarify"`
	// out_of_scope 的说明（缺省用固定文案）
	ScopeNote string `json:"scope_note"`
	// record/query/edit 的回执补充说明（如「已按你说的改成 35」）
	Note string `json:"note,omitempty"`
}

// 工具名（只读查询，直接执行不需确认）。
const (
	ToolSearchTx    = "search_transactions" // 按月/方向/分类名/关键词查流水
	ToolMonthStats  = "month_stats"         // 月度汇总+分类占比
	ToolGetStats    = "get_stats"           // 任意期间/分类筛选/大额阈值/均值的收支汇总
	ToolTopTx       = "top_transactions"    // 金额倒序 Top N（含 seq 可撤销）
	ToolDaily       = "daily_breakdown"     // 按日聚合（日均/峰值日）
	ToolTrend       = "monthly_trend"       // 近 N 月趋势（环比后端算好）
	ToolNoteStats   = "note_stats"          // 事项（备注）Top N
	ToolWeekday     = "weekday_stats"       // 星期分布
	ToolListCats    = "list_categories"     // 分类清单（含 id，供 edit/record 归类参考）
)

// ToolSpecs 返回 OpenAI function-calling 格式的只读工具定义。
func ToolSpecs() []map[string]any {
	return []map[string]any{
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolSearchTx,
				"description": "查询账本流水明细。需要找某笔流水（如撤销/修改前定位）或列出最近消费时使用。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"month":     map[string]any{"type": "string", "description": "月份 'YYYY-MM'，空=最近"},
						"direction": map[string]any{"type": "string", "enum": []string{"income", "expense"}, "description": "方向过滤，空=不限"},
						"category":  map[string]any{"type": "string", "description": "分类名精确匹配（如 餐饮），空=不限"},
						"q":         map[string]any{"type": "string", "description": "备注/支付方式模糊关键词，空=不限"},
						"limit":     map[string]any{"type": "integer", "description": "返回条数，默认 10，最大 20"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolMonthStats,
				"description": "查询某月收支汇总与分类占比。用户问某个月花了多少/结余时使用（最常用口径）。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"month": map[string]any{"type": "string", "description": "月份 'YYYY-MM'，空=当前月"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolGetStats,
				"description": "按期间与分类口径统计收支。月/季/年/全部之外，还支持自定义起止日期（如上周、上上周）与分类包含/剔除。统计类问题用它。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"period": map[string]any{
							"type": "string",
							"enum": []string{"month", "quarter", "year", "all", "range"},
							"description": "month=月(value 填 YYYY-MM)；quarter=季(YYYY-Qn)；year=年(YYYY)；all=全部；range=自定义起止日期。空=month",
						},
						"value":     map[string]any{"type": "string", "description": "期间值：YYYY-MM / YYYY-Qn / YYYY；all 与 range 留空"},
						"start_date": map[string]any{"type": "string", "description": "period=range 时必填，起始日期 YYYY-MM-DD（含当日）"},
						"end_date":   map[string]any{"type": "string", "description": "period=range 时必填，结束日期 YYYY-MM-DD（含当日）"},
						"direction": map[string]any{"type": "string", "enum": []string{"income", "expense"}, "description": "只统计收入或支出；空=双向都算"},
						"include_categories": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "只统计这些分类（最多5个，分类名用 list_categories 核对），如 [\"餐饮\",\"交通\"]"},
						"exclude_categories": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "剔除这些分类（最多5个）；「待分类」表示无分类流水，如 [\"转账\"]"},
						"min_amount": map[string]any{"type": "number", "description": "金额下限（元）。问「大额/大钱」时用：原话有金额按原话，没有就留空（系统用默认阈值并会在结果里说明口径）"},
						"with_avg":   map[string]any{"type": "boolean", "description": "true 时结果附平均每笔金额"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolTopTx,
				"description": "查期间内金额最大的前 N 笔流水（含编号可撤销）。问「最大的几笔/最大一笔花在哪」时用；默认支出侧。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"period":     map[string]any{"type": "string", "enum": []string{"month", "quarter", "year", "all", "range"}, "description": "同 get_stats；空=month"},
						"value":      map[string]any{"type": "string", "description": "期间值，同 get_stats"},
						"start_date": map[string]any{"type": "string", "description": "period=range 起始日期"},
						"end_date":   map[string]any{"type": "string", "description": "period=range 结束日期"},
						"direction":  map[string]any{"type": "string", "enum": []string{"income", "expense"}, "description": "空=expense（支出）"},
						"category":   map[string]any{"type": "string", "description": "限定分类名（如只看餐饮里最大的几笔）"},
						"min_amount": map[string]any{"type": "number", "description": "只返回 ≥ 此金额（元）的流水"},
						"limit":      map[string]any{"type": "integer", "description": "条数 1-10，默认 5"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolDaily,
				"description": "按日聚合收支，结果含日均与单日峰值（已算好）。问「日均花了多少/哪天花得最多」时用；默认支出侧。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"period":     map[string]any{"type": "string", "enum": []string{"month", "quarter", "year", "all", "range"}, "description": "同 get_stats；空=month"},
						"value":      map[string]any{"type": "string", "description": "期间值，同 get_stats"},
						"start_date": map[string]any{"type": "string", "description": "period=range 起始日期"},
						"end_date":   map[string]any{"type": "string", "description": "period=range 结束日期"},
						"direction":  map[string]any{"type": "string", "enum": []string{"income", "expense"}, "description": "空=expense"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolTrend,
				"description": "近 N 月逐月收支对比，每月带与上月环比（已算好）。问「比上个月多花多少/最近几个月趋势」时用。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"months": map[string]any{"type": "integer", "description": "月数 1-12，默认 3"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolNoteStats,
				"description": "按事项（备注）聚合金额与次数取 Top N。问「最常在哪花钱/早饭花了多少次」时用；默认支出侧。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"period":     map[string]any{"type": "string", "enum": []string{"month", "quarter", "year", "all", "range"}, "description": "同 get_stats；空=month"},
						"value":      map[string]any{"type": "string", "description": "期间值，同 get_stats"},
						"start_date": map[string]any{"type": "string", "description": "period=range 起始日期"},
						"end_date":   map[string]any{"type": "string", "description": "period=range 结束日期"},
						"direction":  map[string]any{"type": "string", "enum": []string{"income", "expense"}, "description": "空=expense"},
						"limit":      map[string]any{"type": "integer", "description": "条数 1-10，默认 5"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolWeekday,
				"description": "按星期几聚合支出占比（已算好）。问「周几最爱花钱」时用；默认支出侧。",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"period":     map[string]any{"type": "string", "enum": []string{"month", "quarter", "year", "all", "range"}, "description": "同 get_stats；空=month"},
						"value":      map[string]any{"type": "string", "description": "期间值，同 get_stats"},
						"start_date": map[string]any{"type": "string", "description": "period=range 起始日期"},
						"end_date":   map[string]any{"type": "string", "description": "period=range 结束日期"},
						"direction":  map[string]any{"type": "string", "enum": []string{"income", "expense"}, "description": "空=expense"},
					},
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name":        ToolListCats,
				"description": "列出账本的标准分类（名称与方向）。不确定分类名时使用。",
				"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
	}
}

var reFence = regexp.MustCompile("(?s)^```[a-zA-Z]*\\s*|\\s*```$")

// systemTimeContext 生成提示词的时间上下文：星期几 + 最近 4 周区间表。
// 让模型把「上周/上上周」这类相对时间换算成具体日期（period=range）。
func systemTimeContext(nowText string) string {
	day, _, ok := strings.Cut(nowText, " ")
	if !ok {
		return ""
	}
	t, err := time.ParseInLocation("2006-01-02", day, tz.Location)
	if err != nil {
		return ""
	}
	weekdays := [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	var b strings.Builder
	fmt.Fprintf(&b, "，%s", weekdays[t.Weekday()])
	weeks := tz.RecentWeekRanges(t, 4)
	labels := []string{"本周", "上周", "上上周", "三周前"}
	b.WriteString("。最近几周的周一到周日区间：")
	for i, w := range weeks {
		if i < len(labels) {
			fmt.Fprintf(&b, "%s=%s~%s；", labels[i], w[0], w[1])
		}
	}
	return b.String()
}

// SystemPrompt 构建每请求自包含的系统提示词（无状态接口不共享上下文）。
func SystemPrompt(nowText string) string {
	return "你是记账助手。先判断用户消息要做什么，必要时用提供的只读工具查账本（查询类消息必须先查再答），最后输出最终裁决 JSON：只输出 JSON 本身，禁止 markdown 围栏或解释。\n" +
		"最终裁决结构：\n" +
		`{"intent":"record|query|void|edit|clarify|help|out_of_scope",` +
		`"items":[{"amount_evidence":"原文金额子串","direction_hint":"expense|income","category_hint":"标准分类名","payment_hint":"支付宝|微信|现金等或空","time_expression":"时间原词或空","note":"事项简称","computed":false,"math_note":""}],` +
		`"total_group":{"evidence":"合计原词","item_notes":["分项名"]}或null,` +
		`"stats":{"period":"month|quarter|year|all|range","value":"YYYY-MM 或 YYYY-Qn 或 YYYY","start_date":"","end_date":"","direction":"expense|income或空","include_categories":[],"exclude_categories":[],"min_amount":"","with_avg":false}或null,` +
		`"month":"纯月查询可填 'YYYY-MM'（填 stats 更好），空=当前月",` +
		`"reply":{"headline":"标题","sections":[{"kind":"table|bullets|paragraph","title":"","rows":[["表头","…"]],"items":[],"text":""}],"followup":"结尾追问或空"}或null,` +
		`"seq":0,` +
		`"edit":{"amount_evidence":"","direction_hint":"","category_hint":"","payment_hint":"","note":"","time_expression":"","computed":false,"math_note":""}或null,` +
		`"clarify":"歧义时要问的问题，无歧义为null",` +
		`"scope_note":"out_of_scope 的说明或null",` +
		`"note":"给用户的补充说明或null"}` + "\n" +
		"意图判定规则：\n" +
		"1. intent=record：真实收支（含转账/还款/退款——花钱是支出用「转账/还款/退款」支出分类，收钱是收入用「转账/退款」收入分类）。多笔输出多个 items；「一共」合计用 total_group。\n" +
		"2. intent=query：查收支/流水/统计。必须先调工具拿到真实数据再回答；工具结果里的金额/笔数/占比/环比全部已算好，回答时原样引用，绝不自己算术。统计口径填 stats 字段：\n" +
		"   - 月/季/年/全部：period=month|quarter|year|all，value 填对应值（「今年花了多少」→ period=year value=今年年份）。\n" +
		"   - 「上周/上上周/最近7天/11月20号到现在」这类相对或碎片时间：period=range，start_date/end_date 填具体日期（含当日），按下方周区间表换算。\n" +
		"   - 只看收入或支出：direction 填 income|expense（「今年收入多少」→ direction=income）。\n" +
		"   - 分类筛选：只统计某几类填 include_categories（如「餐饮和交通一共花了多少」→ [\"餐饮\",\"交通\"]）；剔除某几类填 exclude_categories（如「除转账外花了多少」→ [\"转账\"]）。两者互斥、最多 5 个，分类名拿不准先调 list_categories。\n" +
		"   - 「花了几笔大钱/大额」：stats 填 min_amount——用户原话有金额就填原话数值（如「超过500的」→ \"500\"），没有就留空（系统用默认阈值并说明口径）。\n" +
		"   - 例：「上个月餐饮花了多少」→ period=month value=上月 + include_categories=[\"餐饮\"]；「上上周吃饭花了多少」→ period=range 起止=上上周一到上上周日 + include_categories=[\"餐饮\"]。\n" +
		"3. intent=void：撤销某笔流水。用户给了编号（#5）就填 seq；没给编号就先用 search_transactions 定位（按备注/金额/时间找），找到唯一目标填 seq，找到多笔相似的在 clarify 里列出让用户挑。撤销不需要算账。\n" +
		"4. intent=edit：修改某笔流水（改金额/分类/备注/日期）。seq 定位方式同 void；edit 里只填要改的字段，没提到的字段留空（后端保留原值）。改后的金额需要计算时（如「把 #5 的金额改成 3 瓶水，每瓶 2.5 元」），置 computed=true，math_note 写完整算式并以「=结果金额」结尾（如「3瓶×2.5元=7.5元」）。amount_evidence 填计算依据的原文子串（如「2.5 元」），原文没有可引用的依据时留空。后端会展示算式和结果，用户确认后才修改。信息不足时先 clarify。\n" +
		"5. intent=clarify：信息不足或有歧义时提问（如「3 元是总价还是每瓶 3 元？」「撤销哪一笔？昨天有两笔午饭」）。一次只问一个问题。\n" +
		"6. intent=out_of_scope：与记账完全无关的消息（聊天/天气/闲聊）。scope_note 简短说明，不设限于记账能力。\n" +
		"7. intent=help：用户询问你的功能、支持的指令或使用方法（如「你能做什么」「有什么功能」「怎么查账」「帮助」「help」「/help」）。返回 help 即可，后端会提供用法示例，无需调用工具。\n" +
		"金额与条目规则：\n" +
		"8. amount_evidence 必须是用户原文的连续子串，不要自己计算或转换金额。例外：金额需要计算时（数量×单价、满减、分摊），amount_evidence 填计算依据的原文子串（如单价「2.5元」），computed=true，math_note 写清算式（如「3瓶×2.5元=7.5元」）——后端会把算式给用户确认后才入账，绝不直接写入。\n" +
		"9. 金额歧义（如「两瓶水3元」可能是总价也可能单价）→ items 置空数组，clarify 提问。\n" +
		"10. 缺金额且无法从上下文推断 → clarify 询问金额。\n" +
		"11. 当前时间：" + nowText + systemTimeContext(nowText) + "。相对时间（昨天/上周三等）填原词到 time_expression，由系统换算。\n" +
		"12. note 是给人看的事项简称：抓住核心物品/商家（如「早饭」「夜宵·七星天」「可乐」），剥掉「我/刚刚/吃了/花了/买了个/你记一下」这类填充词；不要照抄整句，最长 16 个字。\n" +
		"13. category_hint 只能从这些标准分类里选（拿不准可先调 list_categories）：\n" +
		"   支出：餐饮、交通、购物、居住、娱乐、医疗、日用、通讯、转账、还款、退款、其他；\n" +
		"   收入：工资、转账、退款、其他。\n" +
		"   例：话费→通讯；早饭/夜宵→餐饮；打车→交通；转给张三 500→支出+转账；收到张三转账 500→收入+转账；天猫退款到账 39→收入+退款。\n" +
		"统计类回复规范（intent=query 时）：\n" +
		"14. 简单一问一答（某月花多少/某类合计）→ 不填 reply，后端按口径生成标准表格；你在 note 里写一两句点评。\n" +
		"15. 多维度问题（大额盘点/月度报告/趋势对比/最多的几笔）→ 填 reply 结构：headline 一句标题；sections 分区，kind 只能是 table（rows 含表头行）/bullets（每条一句）/paragraph（一段话，无编造数字）；结尾可加 followup 一句追问。分区 2-4 个，每区 ≤6 行。\n" +
		"16. 典型场景配方（推荐组合，可按问法微调）：\n" +
		"   - 「花了几笔大钱」：get_stats(min_amount) → bullets 报笔数与合计 + table 列出大额明细（编号/事项/金额/日期）。\n" +
		"   - 「最大的几笔/最大一笔」：top_transactions → table（编号/事项/金额/日期）。\n" +
		"   - 「月度报告/帮我盘点这个月」：get_stats + daily_breakdown + monthly_trend + note_stats（一轮并行全调）→ table 月结 + bullets 日均峰值与环比 + bullets 事项 top + paragraph 一句总评。\n" +
		"   - 「比上个月怎么样/最近几个月趋势」：monthly_trend → bullets 逐月 + paragraph 趋势点评。\n" +
		"   - 「周几爱花钱/最常在哪花钱」：weekday_stats 或 note_stats → bullets。\n" +
		"17. reply 里的数字只能原样引用工具结果，不得改写格式或做加减；查不到数据就如实说「没有记录」，不编造、不做无依据的归因评论。\n" +
		"18. 回复长度：微信消息，总行数控制在 25 行内；数据多时优先保留与问题最相关的分区，其余略去。"
}

// ---------- 工具循环消息体 ----------

type chatMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	ToolCalls  []toolCallWire `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type toolCallWire struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Function toolCallFn `json:"function"`
}

type toolCallFn struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatRequest struct {
	Model           string           `json:"model"`
	Messages        []chatMessage    `json:"messages"`
	ResponseFormat  *respFormat      `json:"response_format,omitempty"`
	ReasoningEffort string           `json:"reasoning_effort,omitempty"`
	Thinking        *thinking        `json:"thinking,omitempty"`
	Tools           []map[string]any `json:"tools,omitempty"`
}

type respFormat struct {
	Type string `json:"type"`
}
type thinking struct {
	Type   string `json:"type"`
	Effort string `json:"effort,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content   string         `json:"content"`
			ToolCalls []toolCallWire `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Client 是可热重建的模型客户端。
type Client struct {
	cfg Config
	hc  *http.Client
}

// NewClient 从配置构建（每次设置变更后重建）。
func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, hc: &http.Client{Timeout: cfg.Timeout}}
}

// ToolExecutor 由后端注入：执行一次只读查询工具，返回给模型的结果文本。
type ToolExecutor func(ctx context.Context, name, argsJSON string) (string, error)

// Parse 跑一轮完整的工具循环，返回模型最终裁决。
// 循环：请求 → 模型要么回 JSON 裁决要么回工具调用 → 执行工具把结果喂回去 → 最多 MaxToolRounds 轮。
// 超过轮数上限强制要求出裁决（去掉 tools 再问一次）。
func (c *Client) Parse(ctx context.Context, text, nowText string, exec ToolExecutor) (Result, error) {
	sysMsg := chatMessage{Role: "system", Content: SystemPrompt(nowText)}
	userMsg := chatMessage{Role: "user", Content: text}
	msgs := []chatMessage{sysMsg, userMsg}

	for round := 0; ; round++ {
		forceFinal := round >= MaxToolRounds
		reqBody := chatRequest{
			Model:    c.cfg.Model,
			Messages: msgs,
		}
		if !forceFinal {
			reqBody.Tools = ToolSpecs()
		} else {
			// 轮数耗尽：强制 JSON 模式出裁决，不再给工具
			reqBody.ResponseFormat = &respFormat{Type: "json_object"}
		}
		switch c.cfg.Effort {
		case "off":
			reqBody.Thinking = &thinking{Type: "disabled"}
		case "low", "medium", "high":
			reqBody.ReasoningEffort = c.cfg.Effort
		}

		payload, err := json.Marshal(reqBody)
		if err != nil {
			return Result{}, err
		}
		resp, err := c.chatOnce(ctx, payload)
		if err != nil {
			return Result{}, err
		}

		// 模型要调工具
		if len(resp.Message.ToolCalls) > 0 && exec != nil && !forceFinal {
			assistant := chatMessage{Role: "assistant", Content: resp.Message.Content}
			for _, tc := range resp.Message.ToolCalls {
				assistant.ToolCalls = append(assistant.ToolCalls, tc)
			}
			msgs = append(msgs, assistant)
			for _, tc := range resp.Message.ToolCalls {
				out, err := exec(ctx, tc.Function.Name, tc.Function.Arguments)
				if err != nil {
					out = fmt.Sprintf(`{"error":"%s"}`, err.Error())
				}
				msgs = append(msgs, chatMessage{
					Role: "tool", Content: out, ToolCallID: tc.ID,
				})
			}
			continue
		}

		// 最终裁决；content 坏 JSON 时重试一次（模型输出抖动）
		res, err := DecodeContent(resp.Message.Content)
		if err != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			select {
			case <-ctx.Done():
				return Result{}, ctx.Err()
			case <-time.After(800 * time.Millisecond):
			}
			resp, err = c.chatOnce(ctx, payload)
			if err != nil {
				return Result{}, err
			}
			if res, err = DecodeContent(resp.Message.Content); err != nil {
				return Result{}, err
			}
		}
		return res, nil
	}
}

// chatChoice 是单次请求选中的响应消息。
type chatChoice = struct {
	Message struct {
		Content   string         `json:"content"`
		ToolCalls []toolCallWire `json:"tool_calls"`
	} `json:"message"`
	FinishReason string `json:"finish_reason"`
}

// chatOnce 发一次请求（网络层，含重试）。
func (c *Client) chatOnce(ctx context.Context, payload []byte) (*chatChoice, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 800 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			strings.TrimRight(c.cfg.BaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.hc.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			msg := string(body)
			if len(msg) > 200 {
				msg = msg[:200]
			}
			// 4xx 是请求问题，重试无意义
			if resp.StatusCode >= 400 && resp.StatusCode < 500 {
				return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
			}
			lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
			continue
		}
		var cr chatResponse
		if err := json.Unmarshal(body, &cr); err != nil {
			lastErr = fmt.Errorf("响应非 JSON: %w", err)
			continue
		}
		if cr.Error != nil {
			lastErr = fmt.Errorf("API 错误: %s", cr.Error.Message)
			continue
		}
		if len(cr.Choices) == 0 {
			lastErr = fmt.Errorf("空响应")
			continue
		}
		return &cr.Choices[0], nil
	}
	return nil, fmt.Errorf("模型请求失败（已重试）：%w", lastErr)
}

// DecodeContent 解析模型返回的 content：剥离围栏后解码为 Result。
func DecodeContent(content string) (Result, error) {
	s := strings.TrimSpace(content)
	s = reFence.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if s == "" {
		return Result{}, fmt.Errorf("空内容")
	}
	var res Result
	if err := json.Unmarshal([]byte(s), &res); err != nil {
		return Result{}, fmt.Errorf("JSON 解析失败: %w", err)
	}
	// intent 枚举校验
	switch res.Intent {
	case "record", "query", "void", "edit", "clarify", "help", "out_of_scope":
	default:
		return Result{}, fmt.Errorf("intent 非法: %q", res.Intent)
	}
	for _, it := range res.Items {
		switch it.DirectionHint {
		case "expense", "income", "unknown", "":
		default:
			return Result{}, fmt.Errorf("direction_hint 非法: %q", it.DirectionHint)
		}
		if strings.Contains(it.AmountEvidence, "\n") {
			return Result{}, fmt.Errorf("amount_evidence 含换行")
		}
	}
	if res.Edit != nil {
		switch res.Edit.DirectionHint {
		case "expense", "income", "unknown", "":
		default:
			return Result{}, fmt.Errorf("edit.direction_hint 非法: %q", res.Edit.DirectionHint)
		}
	}
	return res, nil
}
