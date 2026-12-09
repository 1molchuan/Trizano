// Ported from github.com/Licoy/huncrow internal/lsp/uri.go (v0.6.0, commit
// 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

func fileURI(path string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if runtime.GOOS == "windows" {
		switch {
		case strings.HasPrefix(u.Path, "//"):
			host, tail, _ := strings.Cut(u.Path[2:], "/")
			u.Host, u.Path = host, "/"+tail
		case !strings.HasPrefix(u.Path, "/"):
			u.Path = "/" + u.Path
		}
	}
	return u.String()
}

// uriPath is the absolute local path of a file URI a server sent.
func uriPath(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse file URI %q: %w", raw, err)
	}
	if u.Scheme != "file" || u.Opaque != "" || u.User != nil || u.ForceQuery || u.RawQuery != "" ||
		u.Fragment != "" || !strings.HasPrefix(u.Path, "/") || strings.ContainsRune(u.Path, 0) {
		return "", fmt.Errorf("invalid file URI %q", raw)
	}
	path := u.Path
	if runtime.GOOS == "windows" {
		if len(path) >= 3 && path[2] == ':' && (u.Host == "" || strings.EqualFold(u.Host, "localhost")) {
			path = path[1:]
		} else if u.Host != "" && u.Hostname() == u.Host {
			path = "//" + u.Host + path
		}
	} else if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", fmt.Errorf("unsupported file URI host %q", u.Host)
	}
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("non-absolute file URI %q", raw)
	}
	return filepath.Clean(path), nil
}
