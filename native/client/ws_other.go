//go:build !js

package client

import (
	"context"
	"net/http"
	"strings"

	"github.com/coder/websocket"
)

// DialWS opens a WebSocket of the hub at path, as the hub bridges the
// bidirectional streams of a node's (/nodes/<id>/<procedure>), signed in as
// this device: HTTP carries the ticket and proves the hub first, as for any
// call.
func (h *Hub) DialWS(ctx context.Context, path string) (*websocket.Conn, error) {
	ws, _, err := websocket.Dial(ctx, strings.Replace(h.BaseURL, "http", "ws", 1)+path, &websocket.DialOptions{HTTPClient: h.HTTP.(*http.Client)})
	return ws, err
}
