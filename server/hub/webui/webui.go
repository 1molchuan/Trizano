// Package webui serves the built web client. Release builds embed it with
// the embedweb build tag; development builds point the browser at Vite.
//
// The browser build of the native client is served beside it at /native/,
// its WebAssembly kept gzipped only (see gzipped).
package webui

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// dist is the built web client, or nil when it is not embedded.
var dist fs.FS

// Handler serves the web client's files and answers every other path with
// index.html, so client-side routes load the app.
func Handler() http.Handler {
	if dist == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte("这个 hub 没有内嵌 Web 界面：开发时运行 `pnpm --filter @trizano/web dev`，或用 -tags embedweb 构建。\n"))
		})
	}
	files := http.FileServerFS(dist)
	tags := gzipped()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if tag, ok := tags[name]; ok {
			serveGzipped(w, r, name, tag)
			return
		}
		if _, err := fs.Stat(dist, name); name == "" || err != nil {
			index := "index.html"
			if name == "native/" {
				index = "native/index.html"
			}
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, dist, index)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// gzipped finds the files kept only as NAME.gz, as the native client's
// WebAssembly, too big to send or embed as it is, and returns the ETag of
// each by NAME: the hash of what it holds.
func gzipped() map[string]string {
	tags := map[string]string{}
	err := fs.WalkDir(dist, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(name) != ".gz" {
			return err
		}
		f, err := dist.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		sum := sha256.New()
		if _, err := io.Copy(sum, f); err != nil {
			return err
		}
		tags[strings.TrimSuffix(name, ".gz")] = `"` + hex.EncodeToString(sum.Sum(nil)) + `"`
		return nil
	})
	if err != nil {
		panic(err)
	}
	return tags
}

// serveGzipped sends name as its NAME.gz holds it to a client that takes
// gzip, revalidated by its ETag each time it loads, and unzipped to one
// that does not.
func serveGzipped(w http.ResponseWriter, r *http.Request, name, tag string) {
	f, err := dist.Open(name + ".gz")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
	h.Set("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		h.Set("ETag", tag)
		h.Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, name, time.Time{}, f.(io.ReadSeeker))
		return
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	io.Copy(w, z)
}
