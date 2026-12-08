// Package client reaches a hub: where it is, and the HTTP client that is
// signed in to it.
package client

import "net/http"

// Doer sends an HTTP request. A browser build sends them with fetch, with no
// net/http Transport, which would add 5 MB to the page: nothing in it may use
// http.Client, http.DefaultClient or http.DefaultTransport.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Hub is a hub this device can call. Connect clients of the hub's services
// take HTTP and BaseURL; those of a node's services take HTTP and NodeURL.
type Hub struct {
	// BaseURL has no trailing slash.
	BaseURL string
	// HTTP sends requests signed in as this device.
	HTTP Doer
}

// NodeURL is the base URL of a node's services, which the hub proxies.
func (h *Hub) NodeURL(node string) string { return h.BaseURL + "/nodes/" + node }
