package client

import (
	"context"
	"strings"

	"github.com/coder/websocket"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// DialWS opens a WebSocket of the hub at path, as the hub bridges the
// bidirectional streams of a node's (/nodes/<id>/<procedure>): the page's
// origin, whose cookie signs it in, or a proxy as serve-web does.
func (h *Hub) DialWS(ctx context.Context, path string) (*websocket.Conn, error) {
	ws, _, err := websocket.Dial(ctx, strings.Replace(h.BaseURL, "http", "ws", 1)+path, nil)
	return ws, err
}

// SetEntries is nothing in a browser, which reaches the hub at the address of
// its page, whatever entries the roster lists.
func (h *Hub) SetEntries([]*hubv1.Entry) error { return nil }
