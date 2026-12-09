package webapi

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/TeemoSun/tallybook/backend/internal/channel/wechat"
	"github.com/TeemoSun/tallybook/backend/internal/inbox"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
)

// WechatDeps 汇总微信渠道的运行时组件（main 装配后注入）。
// Conn 的读写必须走 GetConn/SetConn：换绑在后台 goroutine 重建连接器，
// HTTP handler 与回执 worker 并发读，裸指针是数据竞争（评审 A1）。
type WechatDeps struct {
	mu       sync.RWMutex
	conn     *wechat.Connector
	Manager  *wechat.Manager
	Store    *inbox.Store
	Settings *settings.Store
	// onConnRebuild 在 wechat.* 配置变化时由设置保存路径触发（main 注册重建逻辑）。
	onConnRebuild func()
}

// SetConnRebuildHook 注册热重建回调。
func (d *WechatDeps) SetConnRebuildHook(fn func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.onConnRebuild = fn
}

var wechatDeps *WechatDeps

// SetWechatDeps 由 main 装配（仅启动时调用一次）。
func SetWechatDeps(d *WechatDeps) { wechatDeps = d }

// GetConn 返回当前连接器（可能为 nil：未绑定）。
func (d *WechatDeps) GetConn() *wechat.Connector {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.conn
}

// SetConn 原子替换连接器（换绑时调用；旧连接器应已 Stop 并等待退出）。
func (d *WechatDeps) SetConn(c *wechat.Connector) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.conn = c
}

// handleWechatBindStart 开始扫码绑定。
func handleWechatBindStart(w http.ResponseWriter, r *http.Request) {
	if wechatDeps == nil {
		writeErr(w, http.StatusServiceUnavailable, "微信渠道未装配")
		return
	}
	d := wechatDeps
	d.mu.Lock()
	mgr := d.Manager
	d.mu.Unlock()

	_, png, err := mgr.StartBind(r.Context(), d.Settings.Get("wechat.channel_version"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// 返回 PNG 二进制（前端轮询 /api/wechat/bind/status 获取状态；
	// 单用户单会话，无需 session id 关联）
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(png)
}

// handleWechatBindStatus 轮询绑定状态。
func handleWechatBindStatus(w http.ResponseWriter, _ *http.Request) {
	if wechatDeps == nil {
		writeErr(w, http.StatusServiceUnavailable, "微信渠道未装配")
		return
	}
	phase, reason := wechatDeps.Manager.Status()
	var connected, needRescan bool
	var lastErr string
	if conn := wechatDeps.GetConn(); conn != nil {
		connected = conn.Healthy()
		needRescan = conn.NeedRescan()
		lastErr = conn.LastError()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"phase":       phase,
		"reason":      reason,
		"connected":   connected,
		"need_rescan": needRescan,
		"last_error":  lastErr,
	})
}

// handleWechatBindVerify 提交 PIN。
func handleWechatBindVerify(w http.ResponseWriter, r *http.Request) {
	if wechatDeps == nil {
		writeErr(w, http.StatusServiceUnavailable, "微信渠道未装配")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Code == "" {
		writeErr(w, http.StatusBadRequest, "code 不能为空")
		return
	}
	if err := wechatDeps.Manager.SubmitVerify("", body.Code); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "submitted"})
}

// handleWechatUnbind 解绑。
func handleWechatUnbind(w http.ResponseWriter, _ *http.Request) {
	if wechatDeps == nil {
		writeErr(w, http.StatusServiceUnavailable, "微信渠道未装配")
		return
	}
	conn := wechatDeps.GetConn()
	if conn == nil {
		writeErr(w, http.StatusServiceUnavailable, "微信渠道未装配")
		return
	}
	conn.Stop()
	// 清凭证（Clearable 哨兵 "-"：bot_token 是 secret 键，空串=保持不变，
	// 传空串清不掉会导致重启后自动重连；ilink ids 非 secret，空串会被校验拒绝）
	if err := wechatDeps.Settings.Update(map[string]string{
		"wechat.bot_token": "-", "wechat.ilink_bot_id": "-", "wechat.ilink_user_id": "-",
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "unbound"})
}

// handleOverview 渠道与待处理概况。
func handleOverview(w http.ResponseWriter, _ *http.Request) {
	if wechatDeps == nil {
		writeJSON(w, http.StatusOK, map[string]any{"channel": "not_assembled"})
		return
	}
	var connected bool
	var needRescan bool
	var lastErr string
	if conn := wechatDeps.GetConn(); conn != nil {
		connected = conn.Healthy()
		needRescan = conn.NeedRescan()
		lastErr = conn.LastError()
	}
	events, drafts, replies, err := wechatDeps.Store.PendingCount()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var lastEventAt any
	if t := wechatDeps.Store.LastEventAt(); t != nil {
		lastEventAt = t.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"wechat": map[string]any{
			"connected":   connected,
			"need_rescan": needRescan,
			"last_error":  lastErr,
		},
		"last_event_at":   lastEventAt,
		"pending_events":  events,
		"pending_drafts":  drafts,
		"pending_replies": replies,
	})
}
