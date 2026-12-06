// Package web 通过 go:embed 携带前端构建产物并提供 SPA fallback。
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Handler 返回前端静态资源处理器；未命中的路径回退到 index.html（SPA 深链接）。
func Handler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := fs.Stat(sub, path); err != nil {
			// SPA fallback：非文件路径一律回 index.html
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}
