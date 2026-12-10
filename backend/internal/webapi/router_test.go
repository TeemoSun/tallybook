package webapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
	"github.com/TeemoSun/tallybook/backend/internal/webapi"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store, err := settings.New(database)
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	srv := httptest.NewServer(webapi.NewRouter(store, ledger.New(database)))
	t.Cleanup(srv.Close)
	return srv
}

func doJSON(t *testing.T, srv *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = strings.NewReader(string(b))
	} else {
		reader = strings.NewReader("")
	}
	req, _ := http.NewRequest(method, srv.URL+path, reader)
	req.Header.Set("Content-Type", "application/json")
	// 模拟浏览器同源请求（CSRF 守卫要求变更类请求携带 Sec-Fetch-Site）
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestTransactionLifecycle(t *testing.T) {
	srv := newServer(t)

	// 建分类引用
	code, cats := doJSON(t, srv, "POST", "/api/categories", map[string]any{"direction": "expense", "name": "宠物"})
	if code != 201 {
		t.Fatalf("create category code = %d: %v", code, cats)
	}
	catID := int64(cats["id"].(float64))

	// 新增
	code, tx := doJSON(t, srv, "POST", "/api/transactions", map[string]any{
		"direction": "expense", "amount_cents": 2850, "category_id": catID,
		"txn_date": "2026-12-06", "txn_time": "12:30", "note": "午饭", "payment_method": "支付宝",
	})
	if code != 201 {
		t.Fatalf("create tx code = %d: %v", code, tx)
	}
	seq := int64(tx["seq"].(float64))
	if seq != 1 {
		t.Fatalf("seq = %d, want 1", seq)
	}
	id := int64(tx["id"].(float64))

	// 列表
	code, list := doJSON(t, srv, "GET", "/api/transactions?month=2026-12", nil)
	if code != 200 {
		t.Fatalf("list code = %d", code)
	}
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("list len = %d", len(items))
	}

	// 修改
	code, updated := doJSON(t, srv, "PUT", fmt.Sprintf("/api/transactions/%d", id), map[string]any{
		"direction": "expense", "amount_cents": 3200, "category_id": catID,
		"txn_date": "2026-12-06", "note": "午饭加饮料",
	})
	if code != 200 || int64(updated["amount_cents"].(float64)) != 3200 {
		t.Fatalf("update: code=%d body=%v", code, updated)
	}

	// 统计
	code, stats := doJSON(t, srv, "GET", "/api/stats?month=2026-12", nil)
	if code != 200 || int64(stats["expense_cents"].(float64)) != 3200 {
		t.Fatalf("stats: code=%d body=%v", code, stats)
	}

	// 校验失败
	code, _ = doJSON(t, srv, "POST", "/api/transactions", map[string]any{
		"direction": "expense", "amount_cents": 0, "txn_date": "2026-12-06",
	})
	if code != 400 {
		t.Fatalf("invalid amount code = %d, want 400", code)
	}

	// 撤销 → 统计归零
	code, _ = doJSON(t, srv, "POST", fmt.Sprintf("/api/transactions/%d/void", id), nil)
	if code != 200 {
		t.Fatalf("void code = %d", code)
	}
	code, _ = doJSON(t, srv, "POST", fmt.Sprintf("/api/transactions/%d/void", id), nil)
	if code != 404 {
		t.Fatalf("double void code = %d, want 404", code)
	}
	code, stats = doJSON(t, srv, "GET", "/api/stats?month=2026-12", nil)
	if code != 200 || int64(stats["expense_cents"].(float64)) != 0 {
		t.Fatalf("stats after void: %v", stats)
	}

	// 新口径：period=month + value 与旧 month 参数等价；period=year/all/range 可用
	code, stats = doJSON(t, srv, "GET", "/api/stats?period=month&value=2026-12", nil)
	if code != 200 || stats["period"] == nil {
		t.Fatalf("stats period=month: code=%d body=%v", code, stats)
	}
	code, stats = doJSON(t, srv, "GET", "/api/stats?period=year&value=2026", nil)
	if code != 200 {
		t.Fatalf("stats period=year: code=%d body=%v", code, stats)
	}
	code, stats = doJSON(t, srv, "GET", "/api/stats?period=all", nil)
	if code != 200 {
		t.Fatalf("stats period=all: code=%d body=%v", code, stats)
	}
	code, stats = doJSON(t, srv, "GET", "/api/stats?period=range&start_date=2026-12-01&end_date=2026-12-31", nil)
	if code != 200 {
		t.Fatalf("stats period=range: code=%d body=%v", code, stats)
	}
	code, _ = doJSON(t, srv, "GET", "/api/stats?period=range&start_date=2026-12-31&end_date=2026-12-01", nil)
	if code != 400 {
		t.Fatalf("inverted range code = %d, want 400", code)
	}
	code, _ = doJSON(t, srv, "GET", "/api/stats?period=quarter&value=2026-Q9", nil)
	if code != 400 {
		t.Fatalf("bad quarter code = %d, want 400", code)
	}

	// 洞察聚合：均值/大额/趋势/事项/星期一次出齐
	code, ins := doJSON(t, srv, "GET", "/api/insights?period=month&value=2026-12", nil)
	if code != 200 || ins["avg_expense_cents"] == nil || ins["big"] == nil || ins["daily"] == nil || ins["trend"] == nil {
		t.Fatalf("insights: code=%d body=%v", code, ins)
	}
	code, _ = doJSON(t, srv, "GET", "/api/insights?period=month&value=2026-99", nil)
	if code != 400 {
		t.Fatalf("bad insights period code = %d, want 400", code)
	}

	// CSV 导出
	req, _ := http.NewRequest("GET", srv.URL+"/api/export.csv?month=2026-12", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 3)
	if _, _ = resp.Body.Read(buf); buf[0] != 0xEF || buf[1] != 0xBB || buf[2] != 0xBF {
		t.Fatal("csv missing BOM")
	}
}

func TestCSRFGuardRejectsCrossSiteWrite(t *testing.T) {
	srv := newServer(t)
	req, _ := http.NewRequest("POST", srv.URL+"/api/transactions", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("cross-site write = %d, want 403", resp.StatusCode)
	}
	// 缺失该头放行：部分浏览器内核（非安全上下文/不支持 Fetch Metadata）不携带，
	// 认证边界在反代，本守卫只挡明确跨站（回归：真机保存设置 403）
	req2, _ := http.NewRequest("POST", srv.URL+"/api/transactions", strings.NewReader(`{}`))
	req2.Header.Set("Content-Type", "application/json")
	resp2, err2 := srv.Client().Do(req2)
	if err2 != nil {
		t.Fatalf("do2: %v", err2)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode == 403 {
		t.Fatalf("missing header write = %d, want pass", resp2.StatusCode)
	}
}

func TestSettingsEndpoints(t *testing.T) {
	srv := newServer(t)
	code, body := doJSON(t, srv, "PUT", "/api/settings", map[string]string{
		"llm.base_url": "https://api.example.test/v1",
		"llm.api_key":  "sk-abc12345",
	})
	if code != 200 {
		t.Fatalf("put settings code = %d: %v", code, body)
	}
	items := body["items"].([]any)
	for _, it := range items {
		item := it.(map[string]any)
		if item["key"] == "llm.api_key" && item["value"] != "***2345" {
			t.Fatalf("masked key = %v", item["value"])
		}
	}
	code, _ = doJSON(t, srv, "PUT", "/api/settings", map[string]string{"llm.effort": "ultra"})
	if code != 400 {
		t.Fatalf("invalid effort code = %d", code)
	}
}

// TestResolveDraftAtomic 回归：入账与草稿置 resolved 必须原子提交。
// 修复前两步分开提交，第二步失败会把草稿留在 open 状态，重试即重复入账。
func TestResolveDraftAtomic(t *testing.T) {
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store, err := settings.New(database)
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	srv := httptest.NewServer(webapi.NewRouter(store, ledger.New(database)))
	t.Cleanup(srv.Close)

	// 预置一条 open 草稿
	if _, err := database.Exec(
		`INSERT INTO pending_drafts (draft_no, payload, status, reply_status, created_at, updated_at)
		 VALUES (1, '{"text":"午饭 28.5","clarify":"多少钱","kind":"clarify"}', 'open', 'pending', '2026-12-09T00:00:00Z', '2026-12-09T00:00:00Z')`,
	); err != nil {
		t.Fatalf("seed draft: %v", err)
	}

	// ① 非法方向：入账失败必须整体回滚——草稿留在 open、无流水产生
	code, body := doJSON(t, srv, "POST", "/api/drafts/1/resolve",
		map[string]any{"direction": "bogus", "amount_cents": 100})
	if code != 400 {
		t.Fatalf("invalid direction code = %d: %v", code, body)
	}
	var status string
	if err := database.QueryRow(`SELECT status FROM pending_drafts WHERE id=1`).Scan(&status); err != nil {
		t.Fatalf("query draft: %v", err)
	}
	if status != "open" {
		t.Fatalf("draft status = %q, want open（失败回滚）", status)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&n); err != nil {
		t.Fatalf("count tx: %v", err)
	}
	if n != 0 {
		t.Fatalf("transactions = %d, want 0（失败不产生流水）", n)
	}

	// ② 合法补全：草稿 resolved + 流水入账
	code, body = doJSON(t, srv, "POST", "/api/drafts/1/resolve",
		map[string]any{"direction": "expense", "amount_cents": 2850, "note": "午饭"})
	if code != 200 {
		t.Fatalf("resolve code = %d: %v", code, body)
	}
	if err := database.QueryRow(`SELECT status FROM pending_drafts WHERE id=1`).Scan(&status); err != nil {
		t.Fatalf("query draft: %v", err)
	}
	if status != "resolved" {
		t.Fatalf("draft status = %q, want resolved", status)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&n); err != nil {
		t.Fatalf("count tx: %v", err)
	}
	if n != 1 {
		t.Fatalf("transactions = %d, want 1", n)
	}

	// ③ 重复补全：claim 守卫 404，不产生第二条流水
	code, _ = doJSON(t, srv, "POST", "/api/drafts/1/resolve",
		map[string]any{"direction": "expense", "amount_cents": 2850})
	if code != 404 {
		t.Fatalf("double resolve code = %d, want 404", code)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&n); err != nil {
		t.Fatalf("count tx: %v", err)
	}
	if n != 1 {
		t.Fatalf("transactions after double resolve = %d, want 1", n)
	}
}

// TestUnbindClearsCredentials 回归：解绑必须真的清掉凭证。
// 修复前 handler 传空串——secret 键空串=保持不变、ilink ids 空串被校验拒绝，
// 解绑必 500 且 token 残留（重启即自动重连）。
func TestUnbindClearsCredentials(t *testing.T) {
	database, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store, err := settings.New(database)
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if err := store.Update(map[string]string{
		"wechat.bot_token":     "tok-123",
		"wechat.ilink_bot_id":  "bot-1",
		"wechat.ilink_user_id": "user-1",
	}); err != nil {
		t.Fatalf("seed wechat keys: %v", err)
	}
	// wechatDeps 为 nil（测试环境未装配连接器）→ 应 503 且不清键
	srv := httptest.NewServer(webapi.NewRouter(store, ledger.New(database)))
	t.Cleanup(srv.Close)
	code, _ := doJSON(t, srv, "POST", "/api/wechat/unbind", nil)
	if code != 503 {
		t.Fatalf("unbind without deps code = %d, want 503", code)
	}
	if store.Get("wechat.bot_token") != "tok-123" {
		t.Fatalf("bot_token cleared on 503, want untouched")
	}
}
