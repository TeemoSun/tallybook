package wechat

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"
)

// Connector 是微信渠道连接器：长轮询收消息 → 归一化事件交给 handler。
type Connector struct {
	mu          sync.RWMutex
	client      *Client
	handler     func(InboundEvent)
	healthy     bool
	lastEventAt *time.Time
	lastError   string
	needRescan  bool
	pauseUntil  time.Time
	cancel      context.CancelFunc
	running     bool
	botIDValue  string
	stopped     chan struct{}
}

// InboundEvent 是归一化入站事件（与 channel 抽象一致）。
type InboundEvent struct {
	Channel        string // "wechat"
	BotID          string // ilink_bot_id
	ConversationID string // session_id
	MessageID      string // strconv(message_id)
	SenderOpenID   string // from_user_id
	SentAt         *time.Time
	ReceivedAt     time.Time
	Text           string
	ContextToken   string
}

// NewConnector 构建连接器。handler 在独立 goroutine 顺序调用（单 worker 语义由 inbox 保证）。
func NewConnector(token, baseURL, channelVersion string, handler func(InboundEvent)) *Connector {
	return &Connector{
		client:  New(baseURL, token, channelVersion),
		handler: handler,
	}
}

// Start 启动收消息循环（幂等）。
func (c *Connector) Start(ctx context.Context) {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	c.running = true
	c.healthy = true
	c.needRescan = false
	c.stopped = make(chan struct{})
	runCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	c.mu.Unlock()

	go func() {
		defer close(c.stopped)
		defer func() {
			c.mu.Lock()
			c.running = false
			c.mu.Unlock()
		}()
		log.Printf("wechat: 收消息循环启动")
		// iLink 生命周期上报（协议建议；失败仅记日志）
		if err := c.client.NotifyStart(runCtx); err != nil {
			log.Printf("wechat: notifyStart: %v", err)
		}
		c.loop(runCtx)
		if err := c.client.NotifyStop(context.Background()); err != nil {
			log.Printf("wechat: notifyStop: %v", err)
		}
		log.Printf("wechat: 收消息循环退出")
	}()
}

// Stop 停止循环并等待其退出（换绑时保证旧 loop 不再跑）。
func (c *Connector) Stop() {
	c.mu.Lock()
	cancel := c.cancel
	stopped := c.stopped
	c.healthy = false
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if stopped != nil {
		select {
		case <-stopped:
		case <-time.After(5 * time.Second):
			log.Printf("wechat: Stop 等待循环退出超时")
		}
	}
}

// Healthy 渠道健康。
func (c *Connector) Healthy() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.healthy && !c.needRescan && time.Now().After(c.pauseUntil)
}

// NeedRescan token 失效，需要重新扫码。
func (c *Connector) NeedRescan() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.needRescan
}

// LastEventAt 最后收消息时间。
func (c *Connector) LastEventAt() *time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastEventAt
}

// LastError 最近错误文本。
func (c *Connector) LastError() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastError
}

// Send 直接经连接器发送文本（回执 worker 用）。
func (c *Connector) Send(ctx context.Context, toUser, contextToken, text string) error {
	return c.client.SendMessage(ctx, toUser, contextToken, text)
}

// loop 长轮询主循环。
func (c *Connector) loop(ctx context.Context) {
	buf := ""
	for {
		// -14 暂停恢复检查
		c.mu.RLock()
		paused := time.Now().Before(c.pauseUntil)
		c.mu.RUnlock()
		if paused {
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
			continue
		}

		resp, err := c.client.GetUpdates(ctx, buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if err == ErrSessionExpired {
				// 会话过期：暂停 1h，标记需重扫
				c.mu.Lock()
				c.pauseUntil = time.Now().Add(time.Hour)
				c.needRescan = true
				c.lastError = "会话过期(-14)：已暂停收消息，请重新扫码绑定"
				c.mu.Unlock()
				log.Printf("wechat: %v", ErrSessionExpired)
				continue
			}
			c.mu.Lock()
			c.lastError = err.Error()
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}

		if resp.GetUpdatesBuf != "" {
			buf = resp.GetUpdatesBuf
		}
		now := time.Now()
		c.mu.Lock()
		c.lastEventAt = &now
		c.lastError = ""
		c.mu.Unlock()

		for i := range resp.Msgs {
			m := &resp.Msgs[i]
			if m.MessageType != 1 || m.GroupID != "" {
				continue // 只处理用户私聊文本
			}
			text := strings.TrimSpace(m.Text())
			if text == "" {
				continue
			}
			var sentAt *time.Time
			if m.CreateTimeMs > 0 {
				t := time.UnixMilli(m.CreateTimeMs)
				sentAt = &t
			}
			ev := InboundEvent{
				Channel:        "wechat",
				BotID:          c.client.Token[:min(8, len(c.client.Token))], // 仅日志区分用途
				ConversationID: m.SessionID,
				MessageID:      itoa(m.MessageID),
				SenderOpenID:   m.FromUserID,
				SentAt:         sentAt,
				ReceivedAt:     now,
				Text:           text,
				ContextToken:   m.ContextToken,
			}
			// BotID 应取 confirmed 时的 ilink_bot_id；连接器持有
			ev.BotID = c.botID()
			c.handler(ev)
		}
	}
}

// SetBotID 由绑定成功回调设置。
func (c *Connector) SetBotID(id string) {
	c.mu.Lock()
	c.botIDValue = id
	c.mu.Unlock()
}

func (c *Connector) botID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.botIDValue
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
