// Package webapi 提供 /healthz 健康检查与 /api 管理路由的装配点。
package webapi

import (
	"encoding/json"
	"net/http"

	"github.com/TeemoSun/tallybook/backend/internal/ledger"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
	"github.com/TeemoSun/tallybook/backend/internal/web"
)

// Deps 汇总路由依赖。
type Deps struct {
	Settings *settings.Store
	Ledger   *ledger.Service
}

func NewRouter(store *settings.Store, ledgerSvc *ledger.Service) http.Handler {
	d := &Deps{Settings: store, Ledger: ledgerSvc}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", d.handleReadyz)

	mux.HandleFunc("GET /api/settings", d.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", d.handleUpdateSettings)

	mux.HandleFunc("GET /api/transactions", d.handleListTx)
	mux.HandleFunc("POST /api/transactions", d.handleCreateTx)
	mux.HandleFunc("PUT /api/transactions/{id}", d.handleUpdateTx)
	mux.HandleFunc("POST /api/transactions/{id}/void", d.handleVoidTx)

	mux.HandleFunc("GET /api/stats", d.handleStats)
	mux.HandleFunc("GET /api/export.csv", d.handleExportCSV)

	mux.HandleFunc("GET /api/categories", d.handleListCategories)
	mux.HandleFunc("POST /api/categories", d.handleCreateCategory)
	mux.HandleFunc("PUT /api/categories/{id}", d.handleUpdateCategory)
	mux.HandleFunc("DELETE /api/categories/{id}", d.handleDeleteCategory)

	// 未知 API 路径返回 JSON 404（不落入 SPA fallback）
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "接口不存在")
	})

	// 解析试金石与模型测试（M2）
	mux.HandleFunc("POST /api/parse-try", d.handleParseTry)
	mux.HandleFunc("POST /api/settings/test-llm", d.handleTestLLM)

	// 待确认草稿（M3 评审修复：补全读侧闭环）
	mux.HandleFunc("GET /api/drafts", d.listOpenDrafts)
	mux.HandleFunc("GET /api/failed-events", d.listFailedEvents)
	mux.HandleFunc("POST /api/failed-events/{id}/retry", d.retryFailedEvent)
	mux.HandleFunc("POST /api/drafts/{id}/resolve", d.resolveDraft)
	mux.HandleFunc("POST /api/drafts/{id}/cancel", d.cancelDraft)

	// 微信渠道（M3）
	mux.HandleFunc("POST /api/wechat/bind/start", handleWechatBindStart)
	mux.HandleFunc("GET /api/wechat/bind/status", handleWechatBindStatus)
	mux.HandleFunc("POST /api/wechat/bind/verify", handleWechatBindVerify)
	mux.HandleFunc("POST /api/wechat/unbind", handleWechatUnbind)
	mux.HandleFunc("GET /api/overview", handleOverview)

	// 前端静态资源 + SPA fallback（go:embed）。
	// 不带方法限定，让 /api/ 前缀路由（更具体）自然优先。
	mux.Handle("/", web.Handler())

	// TODO(M2): /api/drafts /api/parse-try；TODO(M3): /api/bind-codes /api/overview
	// TODO(M3.5): /qq/callback（验签保护）

	// CSRF 纵深防御（§13.3）：变更类请求校验 Sec-Fetch-Site
	return logMiddleware(secFetchGuard(mux))
}

func (d *Deps) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	// TODO(M3): 汇报 QQ 连接器健康状态。
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (d *Deps) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": d.Settings.View()})
}

func (d *Deps) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	// 拒绝把 secret 键保存为字面占位（如打码值回传）
	if err := d.Settings.Update(body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// 模型客户端热更新
	ReplaceClient(BuildClientFromSettings(d.Settings.Get))
	// 微信渠道配置变化 → 热重建连接器（channel_version/baseurl/token 等）
	if wechatDeps != nil && wechatDeps.onConnRebuild != nil {
		wechatKeys := []string{"wechat.bot_token", "wechat.baseurl", "wechat.channel_version"}
		for _, k := range wechatKeys {
			if _, changed := body[k]; changed {
				wechatDeps.onConnRebuild()
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": d.Settings.View()})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
