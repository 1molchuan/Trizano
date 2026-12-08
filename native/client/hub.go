// Package client reaches a hub: where it is, and the HTTP client that is
// signed in to it.
package client

import "net/http"

// Hub is a hub this device can call. Connect clients of the hub's services
// take HTTP and BaseURL; those of a node's services take HTTP and NodeURL.
type Hub struct {
	// BaseURL has no trailing slash.
	BaseURL string
	// HTTP sends requests signed in as this device.
	HTTP *http.Client
}

// NodeURL is the base URL of a node's services, which the hub proxies.
func (h *Hub) NodeURL(node string) string { return h.BaseURL + "/nodes/" + node }
