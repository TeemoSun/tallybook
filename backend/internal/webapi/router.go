// Package webapi 提供 /healthz 健康检查与 /api 管理路由的装配点。
// 各业务 handler 随里程碑逐步挂入。
package webapi

import (
	"encoding/json"
	"net/http"

	"github.com/TeemoSun/tallybook/backend/internal/settings"
)

// Deps 汇总路由依赖；ledger 在 M1 加入。
type Deps struct {
	Settings *settings.Store
	// Ledger *ledger.Service — M1
}

func NewRouter(store *settings.Store, _ any) http.Handler {
	d := &Deps{Settings: store}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", d.handleReadyz)
	mux.HandleFunc("GET /api/settings", d.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", d.handleUpdateSettings)

	// TODO(M1-M3): /api/transactions /api/stats /api/categories /api/overview
	//               /api/drafts /api/bind-codes /api/parse-try /api/export.csv
	//               /qq/callback（M3.5，验签保护）

	return logMiddleware(mux)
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
	if err := d.Settings.Update(body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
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
