//go:build !js

package client

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
)

// WebHandler serves the browser build in dir, and forwards what its page
// calls, the hub's services and the nodes', to the hub signed in as this
// device. The page never sees the ticket.
//
// Nothing signs the page's user in, so the handler answers only requests
// addressed to this machine by an IP address, as localhost, or by one of
// hosts: a page of another site whose name was pointed here (DNS rebinding)
// would otherwise call the hub as this device.
func WebHandler(h *Hub, dir string, hosts []string) (http.Handler, error) {
	target, err := url.Parse(h.BaseURL)
	if err != nil {
		return nil, err
	}
	proxy := &httputil.ReverseProxy{
		Rewrite:   func(r *httputil.ProxyRequest) { r.SetURL(target) },
		Transport: h.HTTP.(*http.Client).Transport,
		// Streamed responses, as the event stream, go out as they come.
		FlushInterval: -1,
	}
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if net.ParseIP(host) == nil && host != "localhost" && !slices.Contains(hosts, host) {
			http.Error(w, "这个主机名不在 --host 允许的范围内", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/trizano.hub.v1.") || strings.HasPrefix(r.URL.Path, "/nodes/") {
			proxy.ServeHTTP(w, r)
			return
		}
		files.ServeHTTP(w, r)
	}), nil
}
