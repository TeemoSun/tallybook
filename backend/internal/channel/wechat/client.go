// Package wechat 实现微信个人号官方 Bot API（iLink）客户端。
// 协议依据 Tencent/openclaw-weixin docs/protocol_zh_CN.md（官方公开文档）。
package wechat

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://ilinkai.weixin.qq.com"

// Version 插件版本号：三段数字（可带后缀），服务端按前三段识别。
// 过高会被拒，默认跟随官方 openclaw-weixin 主线版本，可经 settings 覆盖。
const DefaultChannelVersion = "3.0.1"

// Client 是 iLink Bot API 客户端（单 bot_token 会话）。
type Client struct {
	HTTP           *http.Client
	BaseURL        string // 默认 DefaultBaseURL；confirmed 响应可返回不同 baseurl
	Token          string // bot_token；扫码绑定前为空
	ChannelVersion string
	BotAgent       string
}

// New 构建客户端。
func New(baseURL, token, channelVersion string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if channelVersion == "" {
		channelVersion = DefaultChannelVersion
	}
	return &Client{
		HTTP:           &http.Client{Timeout: 45 * time.Second},
		BaseURL:        strings.TrimRight(baseURL, "/"),
		Token:          token,
		ChannelVersion: channelVersion,
		BotAgent:       "TallyBook",
	}
}

// QRCoding 是 get_bot_qrcode 的响应。
type QRCoding struct {
	Qrcode   string `json:"qrcode"`             // 轮询用 key
	QRImgURL string `json:"qrcode_img_content"` // 展示用（微信可识别的 URL）
}

// GetBotQRCode 获取绑定二维码（本人绑定：不带 bot_spam_ticket）。
func (c *Client) GetBotQRCode(ctx context.Context) (*QRCoding, error) {
	body := map[string]any{
		"local_token_list": []any{},
	}
	var out QRCoding
	if err := c.do(ctx, http.MethodPost, "/ilink/bot/get_bot_qrcode?bot_type=3", body, &out, false); err != nil {
		return nil, fmt.Errorf("get_bot_qrcode: %w", err)
	}
	if out.Qrcode == "" || out.QRImgURL == "" {
		return nil, fmt.Errorf("get_bot_qrcode: 响应缺少 qrcode 字段")
	}
	return &out, nil
}

// QRStatus 是 get_qrcode_status 的响应（长轮询）。
type QRStatus struct {
	Status       string `json:"status"`
	BotToken     string `json:"bot_token"`
	BotID        string `json:"ilink_bot_id"`
	BaseURL      string `json:"baseurl"`
	UserID       string `json:"ilink_user_id"`
	RedirectHost string `json:"redirect_host"`
}

// 状态常量（协议 §轮询绑定状态与 PIN）。
const (
	StatusWait           = "wait"
	StatusScaned         = "scaned"
	StatusConfirmed      = "confirmed"
	StatusExpired        = "expired"
	StatusVerifyBlocked  = "verify_code_blocked"
	StatusScanedRedirect = "scaned_but_redirect"
	StatusBindedRedirect = "binded_redirect"
)

// NeedsVerifyCode 判断状态是否要求输入 PIN（need_verifycode / confirmed_but_need_verifycode）。
func NeedsVerifyCode(status string) bool {
	return strings.Contains(status, "need_verifycode")
}

// GetQRCodeStatus 轮询二维码状态（verifyCode 可空）。
// 网络超时/EOF 按 wait 语义返回（协议约定）；HTTP 4xx/解析失败上抛为真实错误。
func (c *Client) GetQRCodeStatus(ctx context.Context, qrcode, verifyCode string) (*QRStatus, error) {
	q := "/ilink/bot/get_qrcode_status?qrcode=" + url.QueryEscape(qrcode)
	if verifyCode != "" {
		q += "&verify_code=" + url.QueryEscape(verifyCode)
	}
	var out QRStatus
	err := c.do(ctx, http.MethodGet, q, nil, &out, false)
	if err != nil {
		// 区分网络类错误（超时/EOF/连接失败 → wait 继续）与服务器明确拒绝（4xx → fail）
		if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
			return &QRStatus{Status: StatusWait}, nil
		}
		if strings.Contains(err.Error(), "HTTP 5") {
			// 服务端临时故障：按 wait 继续（与协议"请求失败当 wait"一致）
			return &QRStatus{Status: StatusWait}, nil
		}
		if strings.Contains(err.Error(), "HTTP 4") || strings.Contains(err.Error(), "解析失败") {
			return nil, err // 明确拒绝：绑定会话应失败并展示原因
		}
		// 其余（连接失败等）按 wait
		return &QRStatus{Status: StatusWait}, nil
	}
	if out.RedirectHost != "" {
		c.BaseURL = "https://" + strings.Trim(out.RedirectHost, "/")
	}
	return &out, nil
}

// Message 是入站消息（WeixinMessage 子集，只取本产品需要的字段）。
type Message struct {
	Seq          int64         `json:"seq"`
	MessageID    int64         `json:"message_id"`
	FromUserID   string        `json:"from_user_id"`
	ToUserID     string        `json:"to_user_id"`
	ClientID     string        `json:"client_id"`
	CreateTimeMs int64         `json:"create_time_ms"`
	SessionID    string        `json:"session_id"`
	GroupID      string        `json:"group_id"`
	MessageType  int           `json:"message_type"` // 1 用户 2 Bot
	MessageState int           `json:"message_state"`
	ContextToken string        `json:"context_token"`
	ItemList     []MessageItem `json:"item_list"`
}

// MessageItem 是消息内容项。
type MessageItem struct {
	Type     int `json:"type"` // 1 文本
	TextItem struct {
		Text string `json:"text"`
	} `json:"text_item"`
}

// Text 返回文本内容（type=1 拼接）。
func (m *Message) Text() string {
	var b strings.Builder
	for _, it := range m.ItemList {
		if it.Type == 1 {
			b.WriteString(it.TextItem.Text)
		}
	}
	return b.String()
}

// GetUpdatesResponse 是 getupdates 的响应。
type GetUpdatesResponse struct {
	Ret                  int       `json:"ret"`
	Errcode              int       `json:"errcode"`
	Errmsg               string    `json:"errmsg"`
	Msgs                 []Message `json:"msgs"`
	GetUpdatesBuf        string    `json:"get_updates_buf"`
	LongpollingTimeoutMs int       `json:"longpolling_timeout_ms"`
}

// ErrSessionExpired 是 -14 会话过期错误。
var ErrSessionExpired = fmt.Errorf("iLink 会话过期(-14)：暂停后需重新扫码")

// GetUpdates 长轮询收消息。buf 首次传空串；返回新游标与消息。
func (c *Client) GetUpdates(ctx context.Context, buf string) (*GetUpdatesResponse, error) {
	body := map[string]any{
		"get_updates_buf": buf,
		"base_info":       c.baseInfo(),
	}
	var out GetUpdatesResponse
	if err := c.do(ctx, http.MethodPost, "/ilink/bot/getupdates", body, &out, true); err != nil {
		return nil, err
	}
	if out.Ret == -14 || out.Errcode == -14 {
		return nil, ErrSessionExpired
	}
	return &out, nil
}

// SendMessage 发送文本消息（contextToken 来自对应入站消息；可为空，服务端可能拒绝）。
func (c *Client) SendMessage(ctx context.Context, toUserID, contextToken, text string) error {
	msg := map[string]any{
		"from_user_id":  "",
		"to_user_id":    toUserID,
		"client_id":     fmt.Sprintf("tallybook-%d", time.Now().UnixNano()),
		"message_type":  2,
		"message_state": 2,
		"item_list": []any{
			map[string]any{
				"type":      1,
				"text_item": map[string]any{"text": text},
			},
		},
	}
	if contextToken != "" {
		msg["context_token"] = contextToken
	}
	body := map[string]any{
		"msg":       msg,
		"base_info": c.baseInfo(),
	}
	var out struct {
		Ret    int    `json:"ret"`
		Errmsg string `json:"errmsg"`
	}
	if err := c.do(ctx, http.MethodPost, "/ilink/bot/sendmessage", body, &out, true); err != nil {
		return err
	}
	if out.Ret != 0 {
		if out.Ret == -14 {
			return ErrSessionExpired
		}
		return fmt.Errorf("sendmessage ret=%d: %s", out.Ret, out.Errmsg)
	}
	return nil
}

// NotifyStart 连接建立时调用。
func (c *Client) NotifyStart(ctx context.Context) error {
	return c.notify(ctx, "/ilink/bot/msg/notifystart")
}

// NotifyStop 停止时调用。
func (c *Client) NotifyStop(ctx context.Context) error {
	return c.notify(ctx, "/ilink/bot/msg/notifystop")
}

func (c *Client) notify(ctx context.Context, path string) error {
	var out struct {
		Ret int `json:"ret"`
	}
	return c.do(ctx, http.MethodPost, path, map[string]any{"base_info": c.baseInfo()}, &out, true)
}

func (c *Client) baseInfo() map[string]any {
	return map[string]any{
		"channel_version": c.ChannelVersion,
		"bot_agent":       c.BotAgent,
	}
}

// wechatUIN 生成 X-WECHAT-UIN：随机 uint32 十进制字符串再 base64。
func wechatUIN() string {
	n := rand.Uint32()
	return base64.StdEncoding.EncodeToString([]byte(strconv.FormatUint(uint64(n), 10)))
}

// do 执行一次 API 调用。authed=true 时带 Bearer 与 base_info（getupdates/sendmessage 等）。
func (c *Client) do(ctx context.Context, method, path string, body any, out any, authed bool) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reqBody)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("iLink-App-Id", "bot")
	req.Header.Set("iLink-App-ClientVersion", versionCode(c.ChannelVersion))
	if authed {
		req.Header.Set("AuthorizationType", "ilink_bot_token")
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("X-WECHAT-UIN", wechatUIN())

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		msg := string(data)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("响应解析失败: %w", err)
		}
	}
	return nil
}

// versionCode 把三段版本编码为 0x00MMNNPP 的十进制字符串。
func versionCode(v string) string {
	var a, b, p int
	if _, err := fmt.Sscanf(v, "%d.%d.%d", &a, &b, &p); err != nil {
		a, b, p = 3, 0, 1
	}
	if a > 0xFF {
		a = 0xFF
	}
	if b > 0xFF {
		b = 0xFF
	}
	if p > 0xFF {
		p = 0xFF
	}
	return strconv.Itoa(a<<16 | b<<8 | p)
}
