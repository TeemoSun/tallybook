package wechat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// BindPhase 是绑定会话的阶段。
type BindPhase string

const (
	BindWaitingQR BindPhase = "waiting_scan"    // 二维码已生成，等待扫码
	BindScaned    BindPhase = "scaned"          // 已扫码，等待确认
	BindNeedPin   BindPhase = "need_verifycode" // 需要输入手机上的 PIN 数字
	BindConfirmed BindPhase = "confirmed"       // 绑定成功
	BindFailed    BindPhase = "failed"          // 失败（Reason 说明）
	BindExpired   BindPhase = "expired"         // 二维码过期（自动换码中或次数用尽）
)

// BindSession 是一次扫码绑定的状态机（单用户应用：同时最多一个会话）。
type BindSession struct {
	ID        string
	Phase     BindPhase
	Reason    string // failed 时的原因
	QRPNG     []byte // 二维码 PNG（waiting_scan 阶段有效）
	CreatedAt time.Time

	client  *Client
	qrcode  string
	verify  string // 暂存 PIN（本次请求不带，下次轮询带上）
	refresh int    // 过期/锁定换码计数（>3 停止）
	result  QRStatus
	cancel  context.CancelFunc
	done    chan struct{}

	mu sync.Mutex
}

// Manager 管理绑定会话与绑定结果回调。
type Manager struct {
	mu      sync.Mutex
	session *BindSession
	// OnConfirmed 在 confirmed 时被调用（保存 token、建立身份、启动连接器）。
	// 返回错误会将会话置为 failed。
	OnConfirmed func(ctx context.Context, res QRStatus) error
	NewClient   func(baseURL, token, channelVersion string) *Client
}

// StartBind 创建新的绑定会话；已有会话在跑则先取消（单用户：以最后一次点击为准）。
func (m *Manager) StartBind(ctx context.Context, channelVersion string) (string, []byte, error) {
	m.mu.Lock()
	if s := m.session; s != nil {
		select {
		case <-s.done:
			m.session = nil // 已结束
		default:
			// 仍在运行：取消并等其退出
			s.cancel()
			m.mu.Unlock()
			select {
			case <-s.done:
			case <-time.After(3 * time.Second):
			}
			m.mu.Lock()
			m.session = nil
		}
	}
	m.mu.Unlock()

	client := m.NewClient("", "", channelVersion)
	qr, err := client.GetBotQRCode(ctx)
	if err != nil {
		return "", nil, err
	}
	png, err := qrPNG(qr.QRImgURL)
	if err != nil {
		return "", nil, fmt.Errorf("生成二维码: %w", err)
	}

	idBytes := make([]byte, 8)
	if _, err := randomRead(idBytes); err != nil {
		return "", nil, err
	}
	s := &BindSession{
		ID:        hex.EncodeToString(idBytes),
		Phase:     BindWaitingQR,
		QRPNG:     png,
		CreatedAt: time.Now(),
		client:    client,
		qrcode:    qr.Qrcode,
		done:      make(chan struct{}),
	}
	m.mu.Lock()
	m.session = s
	m.mu.Unlock()

	runCtx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go s.poll(runCtx, m)
	return s.ID, png, nil
}

// SubmitVerify 提交 PIN 数字（need_verifycode 阶段）。
func (m *Manager) SubmitVerify(_, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.session
	if s == nil {
		return fmt.Errorf("没有进行中的绑定会话")
	}
	if s.Phase != BindNeedPin {
		return fmt.Errorf("当前阶段不需要 PIN")
	}
	s.mu.Lock()
	s.verify = code
	s.mu.Unlock()
	return nil
}

// Status 返回当前会话状态（sessionID 可空 = 取当前）。
func (m *Manager) Status() (BindPhase, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.session
	if s == nil {
		return BindFailed, "没有绑定会话"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Phase, s.Reason
}

// Stop 取消当前会话（如果有）。
func (m *Manager) Stop() {
	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s != nil {
		s.cancel()
	}
}

// poll 驱动状态轮询直至终态。
func (s *BindSession) poll(ctx context.Context, m *Manager) {
	defer close(s.done)
	defer s.cancel()
	// 整体超时：10 分钟
	deadline := time.Now().Add(10 * time.Minute)

	for {
		if time.Now().After(deadline) {
			s.fail("绑定超时，请重试")
			return
		}
		s.mu.Lock()
		vcode := s.verify
		s.mu.Unlock()
		if vcode != "" {
			// 协议：带 verify_code 的那次轮询本身不带（need_verifycode 后下一次才带）
			// 实现：verify 已暂存，本次轮询带上
		}

		st, err := s.client.GetQRCodeStatus(ctx, s.qrcode, vcode)
		if err != nil {
			s.fail(err.Error())
			return
		}
		// 消费掉暂存的 PIN（无论成功与否，本次轮询已携带）
		s.mu.Lock()
		s.verify = ""
		s.mu.Unlock()

		switch {
		case st.Status == StatusConfirmed || st.Status == StatusBindedRedirect:
			s.mu.Lock()
			s.result = *st
			s.Phase = BindConfirmed
			s.mu.Unlock()
			if m.OnConfirmed != nil {
				if err := m.OnConfirmed(ctx, *st); err != nil {
					s.fail("绑定成功但初始化失败: " + err.Error())
					return
				}
			}
			return
		case st.Status == StatusScaned || st.Status == StatusScanedRedirect:
			s.setPhase(BindScaned)
		case NeedsVerifyCode(st.Status):
			s.setPhase(BindNeedPin)
		case st.Status == StatusExpired || st.Status == StatusVerifyBlocked:
			s.refresh++
			if s.refresh > 3 {
				s.fail("二维码过期次数过多，请稍后重试")
				return
			}
			qr, err := s.client.GetBotQRCode(ctx)
			if err != nil {
				s.fail("换码失败: " + err.Error())
				return
			}
			png, err := qrPNG(qr.QRImgURL)
			if err != nil {
				s.fail("生成二维码: " + err.Error())
				return
			}
			s.mu.Lock()
			s.qrcode = qr.Qrcode
			s.QRPNG = png
			s.Phase = BindWaitingQR
			s.mu.Unlock()
		case st.Status == StatusWait:
			// 保持当前阶段
		}
		// 长轮询在服务端 hold；这里小睡防止紧转
		select {
		case <-ctx.Done():
			s.fail("绑定已取消")
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (s *BindSession) setPhase(p BindPhase) {
	s.mu.Lock()
	s.Phase = p
	s.mu.Unlock()
}

func (s *BindSession) fail(reason string) {
	s.mu.Lock()
	s.Phase = BindFailed
	s.Reason = reason
	s.mu.Unlock()
}

// randomRead 填充随机字节（session id 非安全凭证，但用 crypto/rand 成本为零）。
func randomRead(b []byte) (int, error) { return rand.Read(b) }
