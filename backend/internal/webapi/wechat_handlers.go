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
type WechatDeps struct {
	mu       sync.Mutex
	Manager  *wechat.Manager
	Conn     *wechat.Connector
	Store    *inbox.Store
	Settings *settings.Store
}

var wechatDeps *WechatDeps

// SetWechatDeps 由 main 装配。
func SetWechatDeps(d *WechatDeps) { wechatDeps = d }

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

	id, png, err := mgr.StartBind(r.Context(), d.Settings.Get("wechat.channel_version"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// 返回 PNG 二进制 + session id（header）
	w.Header().Set("X-Bind-Session", id)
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
	if wechatDeps.Conn != nil {
		connected = wechatDeps.Conn.Healthy()
		needRescan = wechatDeps.Conn.NeedRescan()
		lastErr = wechatDeps.Conn.LastError()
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
	if wechatDeps == nil || wechatDeps.Conn == nil {
		writeErr(w, http.StatusServiceUnavailable, "微信渠道未装配")
		return
	}
	wechatDeps.Conn.Stop()
	// 清 token（保留 channel_version）
	if err := wechatDeps.Settings.Update(map[string]string{
		"wechat.bot_token": "", "wechat.ilink_bot_id": "", "wechat.ilink_user_id": "",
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
	if wechatDeps.Conn != nil {
		connected = wechatDeps.Conn.Healthy()
		needRescan = wechatDeps.Conn.NeedRescan()
		lastErr = wechatDeps.Conn.LastError()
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
