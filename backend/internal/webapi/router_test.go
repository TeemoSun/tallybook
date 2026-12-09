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
		"llm.base_url": "https://llm.example.com/v1",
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
