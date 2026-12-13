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
// this device. A hub with a vault dials the entry that is current, failing
// over as any call does, with the ticket sent only to an entry that proved
// itself first.
func (h *Hub) DialWS(ctx context.Context, path string) (*websocket.Conn, error) {
	c := h.HTTP.(*http.Client)
	if g, ok := c.Transport.(*group); ok {
		return g.dialWS(ctx, path)
	}
	ws, _, err := websocket.Dial(ctx, strings.Replace(h.BaseURL, "http", "ws", 1)+path, &websocket.DialOptions{HTTPClient: c})
	return ws, err
}
