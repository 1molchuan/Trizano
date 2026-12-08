//go:build !js

package client

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// WebHandler serves the browser build in dir, and forwards what its page
// calls, the hub's services and the nodes', to the hub signed in as this
// device. The page never sees the ticket.
func WebHandler(h *Hub, dir string) (http.Handler, error) {
	target, err := url.Parse(h.BaseURL)
	if err != nil {
		return nil, err
	}
	proxy := &httputil.ReverseProxy{
		Rewrite:   func(r *httputil.ProxyRequest) { r.SetURL(target) },
		Transport: h.HTTP.Transport,
		// Streamed responses, as the event stream, go out as they come.
		FlushInterval: -1,
	}
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/trizano.hub.v1.") || strings.HasPrefix(r.URL.Path, "/nodes/") {
			proxy.ServeHTTP(w, r)
			return
		}
		files.ServeHTTP(w, r)
	}), nil
}
