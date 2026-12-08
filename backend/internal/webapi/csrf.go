package webapi

import (
	"net/http"
	"strings"
)

// secFetchGuard 是 CSRF 纵深防御（计划 §13.3）：变更类方法要求浏览器自动携带的
// Sec-Fetch-Site: same-origin。反代认证场景下无 session token，这是第二道防线。
// 非浏览器客户端（curl/CI）没有该头，按计划"缺失时拒绝写操作"处理，
// 但本机健康检查与 GET/HEAD/OPTIONS 不受影响。
func secFetchGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		// 健康检查类无副作用路径放行
		if strings.HasPrefix(r.URL.Path, "/healthz") || strings.HasPrefix(r.URL.Path, "/readyz") {
			next.ServeHTTP(w, r)
			return
		}
		site := r.Header.Get("Sec-Fetch-Site")
		if site != "same-origin" && site != "none" {
			// same-site 允许（同站不同子域的部署形态）；cross-site / 缺失拒绝
			writeErr(w, http.StatusForbidden, "跨站写请求被拒绝（Sec-Fetch-Site 校验）")
			return
		}
		next.ServeHTTP(w, r)
	})
}
