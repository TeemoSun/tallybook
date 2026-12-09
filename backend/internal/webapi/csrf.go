package webapi

import (
	"net/http"
	"strings"
)

// secFetchGuard 是 CSRF 纵深防御（计划 §13.3）：变更类方法校验浏览器自动携带的
// Sec-Fetch-Site，明确 cross-site 一律拒绝。same-origin/same-site/none 放行。
// 部分浏览器内核（含部分国产壳）在非安全上下文或不支持 Fetch Metadata 时不携带该头，
// 按"缺失放行"处理：认证边界在反代，本头是纵深防御而非唯一防线；缺失时的 CSRF
// 风险由"8080 不出公网 + 反代认证"兜底。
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
		// 明确跨站拒绝；缺失（内核不支持/非安全上下文）放行，见函数注释
		if site == "cross-site" {
			writeErr(w, http.StatusForbidden, "跨站写请求被拒绝（Sec-Fetch-Site 校验）")
			return
		}
		next.ServeHTTP(w, r)
	})
}
