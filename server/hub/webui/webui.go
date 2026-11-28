// Package webui serves the built web client. Release builds embed it with
// the embedweb build tag; development builds point the browser at Vite.
package webui

import (
	"io/fs"
	"net/http"
	"strings"
)

// dist is the built web client, or nil when it is not embedded.
var dist fs.FS

// Handler serves the web client's files and answers every other path with
// index.html, so client-side routes load the app.
func Handler() http.Handler {
	if dist == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte("这个 hub 没有内嵌 Web 界面：开发时运行 `pnpm --filter @molchuan/web dev`，或用 -tags embedweb 构建。\n"))
		})
	}
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if _, err := fs.Stat(dist, path); path == "" || err != nil {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, dist, "index.html")
			return
		}
		if strings.HasPrefix(path, "assets/") {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}
