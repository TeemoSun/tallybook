package wechat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// newStubServer 构建可编排状态的 iLink 服务器桩。
func newStubServer(t *testing.T, statuses []string) (*httptest.Server, *[]*http.Request) {
	t.Helper()
	i := 0
	var reqs []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs = append(reqs, r)
		switch {
		case r.URL.Path == "/ilink/bot/get_bot_qrcode":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"qrcode":             "qrkey-1",
				"qrcode_img_content": "https://example.test/qr/abc",
			})
		case r.URL.Path == "/ilink/bot/get_qrcode_status":
			st := "wait"
			if i < len(statuses) {
				st = statuses[i]
			}
			i++
			resp := map[string]any{"status": st}
			if st == "confirmed" {
				resp["bot_token"] = "tok-xyz"
				resp["ilink_bot_id"] = "bot-1"
				resp["baseurl"] = "https://stub.test"
				resp["ilink_user_id"] = "user-9"
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0})
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &reqs
}

func TestBindSessionConfirmFlow(t *testing.T) {
	srv, _ := newStubServer(t, []string{"wait", "scaned", "confirmed"})
	// OnConfirmed 在会话 goroutine 里执行：回调侧用 channel 传递，
	// 主 goroutine 只在收到信号后读取（-race 干净）。
	confirmedCh := make(chan QRStatus, 1)
	mgr := &Manager{
		OnConfirmed: func(_ context.Context, res QRStatus) error {
			confirmedCh <- res
			return nil
		},
		NewClient: func(baseURL, token, cv string) *Client { return New(srv.URL, token, cv) },
	}
	id, png, err := mgr.StartBind(context.Background(), "3.0.1")
	if err != nil {
		t.Fatalf("start bind: %v", err)
	}
	if id == "" || len(png) < 100 {
		t.Fatalf("id=%q pnglen=%d", id, len(png))
	}
	// 轮询状态机至 confirmed
	for tick := 0; tick < 40; tick++ {
		phase, _ := mgr.Status()
		if phase == BindConfirmed {
			break
		}
		if phase == BindFailed {
			t.Fatalf("unexpected failed: %v", mgr.session.Reason)
		}
		sleepMs(50)
	}
	phase, _ := mgr.Status()
	if phase != BindConfirmed {
		t.Fatalf("phase = %s, want confirmed", phase)
	}
	select {
	case res := <-confirmedCh:
		if res.BotToken != "tok-xyz" || res.UserID != "user-9" || res.BotID != "bot-1" {
			t.Fatalf("confirmed = %+v", res)
		}
	case <-time.After(time.Second):
		t.Fatal("OnConfirmed not called")
	}
}

func TestBindSessionPinFlow(t *testing.T) {
	srv, reqs := newStubServer(t, []string{"wait", "confirmed_but_need_verifycode", "scaned", "confirmed"})
	mgr := &Manager{
		OnConfirmed: func(_ context.Context, _ QRStatus) error { return nil },
		NewClient:   func(baseURL, token, cv string) *Client { return New(srv.URL, token, cv) },
	}
	if _, _, err := mgr.StartBind(context.Background(), "3.0.1"); err != nil {
		t.Fatalf("start: %v", err)
	}
	// 等 need_verifycode 出现
	for tick := 0; tick < 40; tick++ {
		phase, _ := mgr.Status()
		if phase == BindNeedPin {
			break
		}
		sleepMs(50)
	}
	phase, _ := mgr.Status()
	if phase != BindNeedPin {
		t.Fatalf("phase = %s, want need_verifycode", phase)
	}
	if err := mgr.SubmitVerify("", "123456"); err != nil {
		t.Fatalf("submit: %v", err)
	}
	for tick := 0; tick < 40; tick++ {
		phase, _ := mgr.Status()
		if phase == BindConfirmed {
			break
		}
		sleepMs(50)
	}
	if phase, _ := mgr.Status(); phase != BindConfirmed {
		t.Fatalf("phase = %s, want confirmed", phase)
	}
	// 验证 verify_code 出现在请求里
	found := false
	for _, r := range *reqs {
		if r.URL.Query().Get("verify_code") == "123456" {
			found = true
		}
	}
	if !found {
		t.Fatal("verify_code not sent")
	}
}

func TestClientHeaders(t *testing.T) {
	var authType, appID, version string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authType = r.Header.Get("AuthorizationType")
		appID = r.Header.Get("iLink-App-Id")
		version = r.Header.Get("iLink-App-ClientVersion")
		_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0, "msgs": []any{}, "get_updates_buf": ""})
	}))
	defer srv.Close()
	c := New(srv.URL, "tok-1", "3.0.1")
	if _, err := c.GetUpdates(context.Background(), ""); err != nil {
		t.Fatalf("getupdates: %v", err)
	}
	if authType != "ilink_bot_token" || appID != "bot" {
		t.Fatalf("headers: authType=%s appID=%s", authType, appID)
	}
	// 0x00030001 = 196609
	if version != "196609" {
		t.Fatalf("version code = %s, want 196609", version)
	}
}

func sleepMs(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }
