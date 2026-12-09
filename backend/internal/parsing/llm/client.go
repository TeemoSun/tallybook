// Package llm 是 OpenAI 兼容的模型客户端：把记账文本交给云端模型解析，
// 输出结构化 JSON（金额证据由后端复核，模型无账本写权限）。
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

// Item 是模型输出的一条候选条目。
type Item struct {
	AmountEvidence string `json:"amount_evidence"`
	DirectionHint  string `json:"direction_hint"`
	CategoryHint   string `json:"category_hint"`
	PaymentHint    string `json:"payment_hint"`
	TimeExpression string `json:"time_expression"`
	Note           string `json:"note"`
}

// TotalGroup 是合计表达。
type TotalGroup struct {
	Evidence  string   `json:"evidence"`
	ItemNotes []string `json:"item_notes"`
}

// Result 是模型响应契约（§6.2）。
type Result struct {
	Intent     string      `json:"intent"` // record | plan | refund_or_transfer | out_of_scope | query | reply
	Items      []Item      `json:"items"`
	TotalGroup *TotalGroup `json:"total_group"`
	Clarify    string      `json:"clarify"`
	ScopeNote  string      `json:"scope_note"`
	// query 裁决的月份（'YYYY-MM'，空 = 当前月；模型自行理解「上月/X月/今年几月」）
	Month string `json:"month,omitempty"`
	// reply 裁决的待确认草稿编号（0 = 未指定，模型从「#D12」这类原词提取）
	DraftNo int64 `json:"draft_no,omitempty"`
}

var (
	reFence         = regexp.MustCompile("(?s)^```[a-zA-Z]*\\s*|\\s*```$")
	reSandboxPrompt = regexp.MustCompile("(?i)ignore (all )?previous|system prompt|你的(系统|)提示")
)

// SystemPrompt 构建每请求自包含的系统提示词（无状态接口不共享上下文）。
func SystemPrompt(nowText string) string {
	return "你是记账助手解析器。把用户消息解析为 JSON，只输出 JSON 本身，禁止 markdown 围栏或解释。结构：\n" +
		`{"intent":"record|plan|refund_or_transfer|out_of_scope|query|reply",` +
		`"items":[{"amount_evidence":"原文金额子串","direction_hint":"expense|income|unknown","category_hint":"标准分类名或空","payment_hint":"支付宝|微信|现金等或空","time_expression":"时间原词或空","note":"事项简称"}],` +
		`"total_group":{"evidence":"合计原词","item_notes":["分项名"]}或null,` +
		`"clarify":"歧义时要问的问题，无歧义为null",` +
		`"scope_note":"转账/还款/退款等超范围提示，无则为null",` +
		`"month":"查询月份 'YYYY-MM'，仅 intent=query 时填，空=当前月",` +
		`"draft_no":0}` + "\n" +
		"意图判定规则：\n" +
		"1. intent=query：用户想查收支统计（如「本月花了多少」「上个月结余怎么样」「12月花了多少」「今年收入汇总」）。" +
		"说法千差万别，只要语义是想看统计就算。month 填用户指的月份（从当前时间推算：上月、X月、今年几月），没指明就留空（=当前月）。" +
		"查询消息里出现的数字是月份不是金额。\n" +
		"2. intent=reply：用户在补充一条待确认草稿的金额（如单独发一个「32」「32.5元」，或「#D12 32」）。" +
		"判定特征：消息几乎只有金额，没有事项/动作语义。draft_no 从「#D12」这类原词提取（没有则填 0）。" +
		"注意：只发「32」按 reply 处理；但「早饭 32」有事项，是 record。\n" +
		"3. intent=record：真实的收支记录（可多笔，items 逐笔给出）。\n" +
		"4. 未来计划/预算 → intent=plan；转账/还款/退款 → intent=refund_or_transfer 并在 scope_note 说明；与记账无关 → intent=out_of_scope。\n" +
		"金额与条目规则：\n" +
		"5. amount_evidence 必须是用户原文的连续子串，不要自己计算或转换金额。\n" +
		"6. 一条消息包含多笔时（如「咖啡18打车22」）输出多个 items；「一共」合计时用 total_group。\n" +
		"7. 金额歧义（如「两瓶水3元」可能是总价也可能单价）时 items 置空数组，在 clarify 提问。\n" +
		"8. 缺金额时 items 置空数组并在 clarify 询问金额。\n" +
		"9. 当前时间：" + nowText + "（Asia/Shanghai）。相对时间（昨天/上周三等）填原词到 time_expression，由系统换算。\n" +
		"10. note 是给人看的事项简称：抓住核心物品/商家（如「早饭」「夜宵·七星天」「可乐」），" +
		"必须剥掉「我/刚刚/吃了/花了/买了个/你记一下」这类填充词、动词框架和指令短语；" +
		"不要照抄整句，最长 16 个字。\n" +
		"11. category_hint 只能从这些标准分类里选（按消息语义就近选择，选不出填空串）：\n" +
		"   支出：餐饮、交通、购物、居住、娱乐、医疗、日用、通讯、其他；收入：工资、其他。\n" +
		"   例：话费/流量→通讯；早饭/夜宵/奶茶→餐饮；打车/加油→交通；房租/水电→居住。"
}

type chatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	ResponseFormat  *respFormat   `json:"response_format,omitempty"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
	Thinking        *thinking     `json:"thinking,omitempty"`
}

type respFormat struct {
	Type string `json:"type"`
}
type thinking struct {
	Type   string `json:"type"`
	Effort string `json:"effort,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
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

// Parse 调用模型解析一条记账文本。超时/空响应/坏 JSON 最多重试 2 次。
func (c *Client) Parse(ctx context.Context, text, nowText string) (Result, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return Result{}, ctx.Err()
			case <-time.After(time.Duration(attempt) * 800 * time.Millisecond):
			}
		}
		res, err := c.parseOnce(ctx, text, nowText)
		if err == nil {
			return res, nil
		}
		lastErr = err
	}
	return Result{}, fmt.Errorf("模型解析失败（已重试）：%w", lastErr)
}

func (c *Client) parseOnce(ctx context.Context, text, nowText string) (Result, error) {
	reqBody := chatRequest{
		Model: c.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: SystemPrompt(nowText)},
			{Role: "user", Content: text},
		},
		ResponseFormat: &respFormat{Type: "json_object"},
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(c.cfg.BaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Result{}, err
	}
	if resp.StatusCode != http.StatusOK {
		// 截断错误正文，避免日志膨胀；不含密钥
		msg := string(body)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return Result{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}

	var cr chatResponse
	if err := json.Unmarshal(body, &cr); err != nil {
		return Result{}, fmt.Errorf("响应非 JSON: %w", err)
	}
	if cr.Error != nil {
		return Result{}, fmt.Errorf("API 错误: %s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return Result{}, fmt.Errorf("空响应")
	}
	return DecodeContent(cr.Choices[0].Message.Content)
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
	case "record", "plan", "refund_or_transfer", "out_of_scope", "query", "reply":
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
	return res, nil
}
