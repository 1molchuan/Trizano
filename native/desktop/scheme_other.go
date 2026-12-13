//go:build !js

package desktop

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/app/browserpane"
	"github.com/1molchuan/trizano/native/app/embed"
	"github.com/1molchuan/trizano/native/client"
	webembed "github.com/1molchuan/trizano/native/web/embed"
)

// current is the hub the window is signed in to, which the pages in web views
// reach through the program's scheme.
var current atomic.Pointer[client.Hub]

func setHub(h *client.Hub) { current.Store(h) }

// registerScheme serves tzn://localhost/ for the web views of the panes of
// embedded pages (the files pane's PDF viewer and Word page, the browser
// pane's forwarded page): its embedded pages at /embed/,
// and the hub's /nodes/ with the device's sign-in, which the pages never
// hold: they ask for relative addresses, and the request goes out as the
// program's own through the hub's client. It must run before the window.
func registerScheme() {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			target, _ := url.Parse(current.Load().BaseURL)
			r.SetURL(target)
		},
		Transport: signedIn{},
		// Streamed responses go out as they come.
		FlushInterval: -1,
	}
	mux := http.NewServeMux()
	mux.Handle("/embed/", http.StripPrefix("/embed/", mygo.FileServer(webembed.Files)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if current.Load() == nil || !strings.HasPrefix(r.URL.Path, "/nodes/") {
			http.NotFound(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
	if err := mygo.Protocol.Handle("tzn", mux); err != nil {
		log.Fatal(err)
	}
	// The forward page tells the program what the page it frames tells.
	mygo.BindAs("Forward", &browserpane.ForwardBridge{})
}

// signedIn sends requests with the transport of the hub being signed in to,
// which adds the device's ticket.
type signedIn struct{}

func (signedIn) RoundTrip(r *http.Request) (*http.Response, error) {
	return current.Load().HTTP.(*http.Client).Transport.RoundTrip(r)
}

// useWindow lets the panes of embedded pages make web views of the window.
func useWindow(w *mygo.Window) {
	embed.NewWebView = func() (*mygo.WebView, error) { return w.NewWebView(mygo.WebViewOptions{}) }
}
