package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// desktopHub returns the hub the Tauri desktop app is signed in to, and
// its ticket: the route its hubs.json makes active (desktop/src-tauri/src/
// store.rs), the endpoint it runs itself or the remote hub chosen.
func desktopHub() (hubURL, token string, err error) {
	dir, err := tauriDataDir()
	if err != nil {
		return "", "", err
	}
	path := filepath.Join(dir, "top.onemolchuan.code.desktop", "hubs.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("读不到 Trizano 桌面端的登录信息（%w），请先在 Trizano 桌面端登录一次", err)
	}
	var cfg struct {
		Mode       string
		Standalone struct {
			Port  int
			Token string
		}
		ActiveID string
		Hubs     []struct{ ID, URL, Token string }
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", "", fmt.Errorf("%s 不是有效的 JSON：%w", path, err)
	}
	switch cfg.Mode {
	case "standalone":
		hubURL, token = fmt.Sprintf("http://127.0.0.1:%d", cfg.Standalone.Port), cfg.Standalone.Token
	case "remote":
		for _, h := range cfg.Hubs {
			if h.ID == cfg.ActiveID {
				hubURL, token = h.URL, h.Token
			}
		}
	}
	if token == "" {
		return "", "", errors.New("Trizano 桌面端当前的 Hub 还没有登录，请先在 Trizano 桌面端登录一次")
	}
	return hubURL, token, nil
}

// tauriDataDir is where Tauri's app_data_dir lies: the data directory of
// the dirs crate, which is the config directory but on Linux.
func tauriDataDir() (string, error) {
	if runtime.GOOS != "linux" {
		return os.UserConfigDir()
	}
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share"), err
}

// hubProxy forwards the window's page to the hub with the desktop app's
// ticket, as the Tauri app's proxy does (desktop/src-tauri/src/proxy.rs):
// the hub sees its own origin and the ticket, never the page's cookies,
// and the ticket it renews is kept in memory for the requests after.
type hubProxy struct {
	host  string // the proxy's own, as "127.0.0.1:port"
	rp    *httputil.ReverseProxy
	mu    sync.Mutex
	token string
}

func newHubProxy(hub *url.URL, token, host string) *hubProxy {
	p := &hubProxy{host: host, token: token}
	origin := hub.Scheme + "://" + hub.Host
	p.rp = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(hub)
			r.Out.Header.Del("Cookie")
			r.Out.Header.Set("Authorization", "Bearer "+p.ticket())
			// The hub accepts WebSockets from its own origin.
			if r.In.Header.Get("Origin") != "" {
				r.Out.Header.Set("Origin", origin)
			}
		},
		ModifyResponse: func(res *http.Response) error {
			if t := res.Header.Get("X-Molchuan-Token"); t != "" {
				p.mu.Lock()
				p.token = t
				p.mu.Unlock()
			}
			res.Header.Del("X-Molchuan-Token")
			res.Header.Del("Set-Cookie")
			return nil
		},
	}
	return p
}

func (p *hubProxy) ticket() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.token
}

// ServeHTTP lets only the window's page through: a request for another
// host name, as a site rebinding its name to 127.0.0.1 sends, or one a page
// of another origin sent, would go out with the ticket.
func (p *hubProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); r.Host != p.host || o != "" && o != "http://"+p.host {
		http.Error(w, "只转发本窗口网页的请求", http.StatusForbidden)
		return
	}
	p.rp.ServeHTTP(w, r)
}

// startHubProxy serves the proxy to the hub on a free port of 127.0.0.1
// and returns its address for the web view.
func startHubProxy(hubURL, token string) (string, error) {
	hub, err := url.Parse(hubURL)
	if err != nil {
		return "", err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	p := newHubProxy(hub, token, ln.Addr().String())
	go func() { log.Fatal(http.Serve(ln, p)) }()
	return "http://" + p.host, nil
}
