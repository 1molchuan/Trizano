package nodes

import (
	"context"
	"errors"
	"io"
	"net/http"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// attachProcedure is where browsers open a terminal's WebSocket, under the
// node's prefix: the path of the RPC it stands in for.
const attachProcedure = "/" + nodev1connect.TerminalServiceName + "/AttachTerminal"

// attachTerminal bridges a WebSocket to the node's AttachTerminal stream,
// which browsers cannot open themselves: each binary message is one request
// or response in the protobuf encoding.
func (n *Node) attachTerminal(w http.ResponseWriter, r *http.Request, originPatterns []string) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: originPatterns})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	// A paste is one message, however long; the default limit is 32 KiB.
	ws.SetReadLimit(-1)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	client := connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: n}, "http://node"))
	stream, err := nodev1connect.NewTerminalServiceClient(client).AttachTerminal(ctx)
	if err != nil {
		ws.Close(websocket.StatusInternalError, closeReason(err))
		return
	}
	defer stream.Close()

	go func() {
		defer cancel()
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			req := new(nodev1.AttachTerminalRequest)
			if err := proto.Unmarshal(data, req); err != nil {
				ws.Close(websocket.StatusUnsupportedData, "not an AttachTerminalRequest")
				return
			}
			if err := stream.Send(req); err != nil {
				return
			}
		}
	}()
	for {
		res, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			ws.Close(websocket.StatusNormalClosure, "")
			return
		}
		if err != nil {
			ws.Close(websocket.StatusInternalError, closeReason(err))
			return
		}
		data, err := proto.Marshal(res)
		if err != nil {
			ws.Close(websocket.StatusInternalError, closeReason(err))
			return
		}
		if err := ws.Write(ctx, websocket.MessageBinary, data); err != nil {
			return
		}
	}
}

// closeReason fits an error into the 123 bytes a close frame has for it.
func closeReason(err error) string {
	msg := err.Error()
	var ce *connect.Error
	if errors.As(err, &ce) {
		msg = ce.Message()
	}
	for len(msg) > 123 {
		_, size := utf8.DecodeLastRuneInString(msg)
		msg = msg[:len(msg)-size]
	}
	return msg
}
