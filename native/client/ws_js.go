package client

import (
	"context"
	"strings"

	"github.com/coder/websocket"
)

// DialWS opens a WebSocket of the hub at path, as the hub bridges the
// bidirectional streams of a node's (/nodes/<id>/<procedure>): the page's
// origin, whose cookie signs it in, or a proxy as serve-web does.
func (h *Hub) DialWS(ctx context.Context, path string) (*websocket.Conn, error) {
	ws, _, err := websocket.Dial(ctx, strings.Replace(h.BaseURL, "http", "ws", 1)+path, nil)
	return ws, err
}
