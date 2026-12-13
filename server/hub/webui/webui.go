// Package webui serves the built web client. Release builds embed it with
// the embedweb build tag; development builds point the browser at Vite.
//
// The browser build of the native client is served beside it at /native/,
// its WebAssembly kept compressed only (see compressed).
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
	tags := compressed()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if tag, ok := tags[name]; ok {
			serveCompressed(w, r, name, tag)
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

// tags are the ETags of a file kept compressed, by the extension of the
// compressed file: the hash of what it holds.
type tags map[string]string

// compressed finds the files kept only as NAME.gz and NAME.br, as the native
// client's WebAssembly, too big to send or embed as it is, and returns the
// ETags of each by NAME. The .br is optional, and smaller by a third.
func compressed() map[string]tags {
	found := map[string]tags{}
	err := fs.WalkDir(dist, ".", func(name string, d fs.DirEntry, err error) error {
		ext := path.Ext(name)
		if err != nil || d.IsDir() || (ext != ".gz" && ext != ".br") {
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
		base := strings.TrimSuffix(name, ext)
		if found[base] == nil {
			found[base] = tags{}
		}
		found[base][ext] = `"` + hex.EncodeToString(sum.Sum(nil)) + `"`
		return nil
	})
	if err != nil {
		panic(err)
	}
	return found
}

// serveCompressed sends name as its NAME.br holds it to a client that takes
// brotli, or as its NAME.gz holds it to one that takes gzip, revalidated by
// its ETag each time it loads, and unzipped to one that takes neither.
func serveCompressed(w http.ResponseWriter, r *http.Request, name string, tags tags) {
	accepted := r.Header.Get("Accept-Encoding")
	encoding, ext := "", ".gz"
	switch {
	case tags[".br"] != "" && strings.Contains(accepted, "br"):
		encoding, ext = "br", ".br"
	case strings.Contains(accepted, "gzip"):
		encoding = "gzip"
	}
	f, err := dist.Open(name + ext)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
	h.Set("Vary", "Accept-Encoding")
	if encoding != "" {
		h.Set("Content-Encoding", encoding)
		h.Set("ETag", tags[ext])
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
