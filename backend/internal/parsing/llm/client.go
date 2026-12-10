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

// Result 是模型最终裁决契约（§6.2）。
type Result struct {
	Intent string `json:"intent"` // record | query | void | edit | clarify | help | out_of_scope
	// record 条目
	Items      []Item      `json:"items"`
	TotalGroup *TotalGroup `json:"total_group"`
	// query 裁决的月份（'YYYY-MM'，空 = 当前月）
	Month string `json:"month,omitempty"`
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
	ToolSearchTx   = "search_transactions" // 按月/方向/分类名/关键词查流水
	ToolMonthStats = "month_stats"         // 月度汇总+分类占比
	ToolListCats   = "list_categories"     // 分类清单（含 id，供 edit/record 归类参考）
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
				"description": "查询某月收支汇总与分类占比。用户问花了多少/结余/统计时使用。",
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
				"name":        ToolListCats,
				"description": "列出账本的标准分类（名称与方向）。不确定分类名时使用。",
				"parameters":  map[string]any{"type": "object", "properties": map[string]any{}},
			},
		},
	}
}

var reFence = regexp.MustCompile("(?s)^```[a-zA-Z]*\\s*|\\s*```$")

// SystemPrompt 构建每请求自包含的系统提示词（无状态接口不共享上下文）。
func SystemPrompt(nowText string) string {
	return "你是记账助手。先判断用户消息要做什么，必要时用提供的只读工具查账本（查询类消息必须先查再答），最后输出最终裁决 JSON：只输出 JSON 本身，禁止 markdown 围栏或解释。\n" +
		"最终裁决结构：\n" +
		`{"intent":"record|query|void|edit|clarify|help|out_of_scope",` +
		`"items":[{"amount_evidence":"原文金额子串","direction_hint":"expense|income","category_hint":"标准分类名","payment_hint":"支付宝|微信|现金等或空","time_expression":"时间原词或空","note":"事项简称","computed":false,"math_note":""}],` +
		`"total_group":{"evidence":"合计原词","item_notes":["分项名"]}或null,` +
		`"month":"查询月份 'YYYY-MM'，仅 query 时填，空=当前月",` +
		`"seq":0,` +
		`"edit":{"amount_evidence":"","direction_hint":"","category_hint":"","payment_hint":"","note":"","time_expression":"","computed":false,"math_note":""}或null,` +
		`"clarify":"歧义时要问的问题，无歧义为null",` +
		`"scope_note":"out_of_scope 的说明或null",` +
		`"note":"给用户的补充说明或null"}` + "\n" +
		"意图判定规则：\n" +
		"1. intent=record：真实收支（含转账/还款/退款——花钱是支出用「转账/还款/退款」支出分类，收钱是收入用「转账/退款」收入分类）。多笔输出多个 items；「一共」合计用 total_group。\n" +
		"2. intent=query：查收支/流水。必须先调 month_stats 或 search_transactions 工具拿到真实数据，再在 note 里用人话总结（如「本月餐饮共 320 元，最大一笔是周三天猫超市 128 元」）。\n" +
		"3. intent=void：撤销某笔流水。用户给了编号（#5）就填 seq；没给编号就先用 search_transactions 定位（按备注/金额/时间找），找到唯一目标填 seq，找到多笔相似的在 clarify 里列出让用户挑。撤销不需要算账。\n" +
		"4. intent=edit：修改某笔流水（改金额/分类/备注/日期）。seq 定位方式同 void；edit 里只填要改的字段，没提到的字段留空（后端保留原值）。改后的金额需要计算时（如「把 #5 的金额改成 3 瓶水，每瓶 2.5 元」），置 computed=true，math_note 写完整算式并以「=结果金额」结尾（如「3瓶×2.5元=7.5元」）。amount_evidence 填计算依据的原文子串（如「2.5 元」），原文没有可引用的依据时留空。后端会展示算式和结果，用户确认后才修改。信息不足时先 clarify。\n" +
		"5. intent=clarify：信息不足或有歧义时提问（如「3 元是总价还是每瓶 3 元？」「撤销哪一笔？昨天有两笔午饭」）。一次只问一个问题。\n" +
		"6. intent=out_of_scope：与记账完全无关的消息（聊天/天气/闲聊）。scope_note 简短说明，不设限于记账能力。\n" +
		"7. intent=help：用户询问你的功能、支持的指令或使用方法（如「你能做什么」「有什么功能」「怎么查账」「帮助」「help」「/help」）。返回 help 即可，后端会提供用法示例，无需调用工具。\n" +
		"金额与条目规则：\n" +
		"8. amount_evidence 必须是用户原文的连续子串，不要自己计算或转换金额。例外：金额需要计算时（数量×单价、满减、分摊），amount_evidence 填计算依据的原文子串（如单价「2.5元」），computed=true，math_note 写清算式（如「3瓶×2.5元=7.5元」）——后端会把算式给用户确认后才入账，绝不直接写入。\n" +
		"9. 金额歧义（如「两瓶水3元」可能是总价也可能单价）→ items 置空数组，clarify 提问。\n" +
		"10. 缺金额且无法从上下文推断 → clarify 询问金额。\n" +
		"11. 当前时间：" + nowText + "（Asia/Shanghai）。相对时间（昨天/上周三等）填原词到 time_expression，由系统换算。\n" +
		"12. note 是给人看的事项简称：抓住核心物品/商家（如「早饭」「夜宵·七星天」「可乐」），剥掉「我/刚刚/吃了/花了/买了个/你记一下」这类填充词；不要照抄整句，最长 16 个字。\n" +
		"13. category_hint 只能从这些标准分类里选（拿不准可先调 list_categories）：\n" +
		"   支出：餐饮、交通、购物、居住、娱乐、医疗、日用、通讯、转账、还款、退款、其他；\n" +
		"   收入：工资、转账、退款、其他。\n" +
		"   例：话费→通讯；早饭/夜宵→餐饮；打车→交通；转给张三 500→支出+转账；收到张三转账 500→收入+转账；天猫退款到账 39→收入+退款。"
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
