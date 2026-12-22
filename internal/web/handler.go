package web

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed dist/* assets/favicon.svg
var files embed.FS

func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-cache")
		if r.URL.Path == "/favicon.svg" {
			content, err := files.ReadFile("assets/favicon.svg")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Header().Set("Cache-Control", "public, max-age=86400")
			w.Header().Set("Content-Security-Policy", "default-src 'none'")
			_, _ = w.Write(content)
			return
		}
		// 同一 URL 会根据 Accept-Encoding 返回压缩或未压缩版本，两种分支都要声明 Vary；
		// 否则中间缓存可能把 gzip 响应发给不支持压缩的客户端。
		w.Header().Add("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			if compressed, err := files.ReadFile("dist/index.html.gz"); err == nil {
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = w.Write(compressed)
				return
			}
		}
		content, err := files.ReadFile("dist/index.html")
		if err != nil {
			content, _ = files.ReadFile("dist/placeholder.html")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(content)
	})
}
