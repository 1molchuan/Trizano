package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// The proxy sends the hub the desktop app's ticket, and the ticket the hub
// renews from the next request on.
func TestProxyRenewsTicket(t *testing.T) {
	auth := make(chan string, 2)
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth <- r.Header.Get("Authorization")
		w.Header().Set("X-Molchuan-Token", "mt1.renewed")
	}))
	defer hub.Close()
	hubURL, err := url.Parse(hub.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewUnstartedServer(nil)
	proxy.Config.Handler = newHubProxy(hubURL, "mt1.first", proxy.Listener.Addr().String())
	proxy.Start()
	defer proxy.Close()
	for _, want := range []string{"Bearer mt1.first", "Bearer mt1.renewed"} {
		res, err := http.Post(proxy.URL+"/molchuan.hub.v1.AuthService/Me", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := <-auth; got != want || res.StatusCode != http.StatusOK {
			t.Fatalf("hub got %q with status %d, want %q", got, res.StatusCode, want)
		}
	}
}
