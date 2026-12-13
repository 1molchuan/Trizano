//go:build !js

package browserpane

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"sync"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// desktop says a node's port can be forwarded to this device, where a
// forwarded page shows in a web view; a browser has no such tabs.
const desktop = true

// forward is a loopback listener whose connections go to a port of a node,
// through the hub's PreviewService.Dial.
type forward struct {
	node   string
	ln     net.Listener
	cancel context.CancelFunc
}

var (
	forwardsMu sync.Mutex
	active     = map[int]*forward{}
)

// startForward makes 127.0.0.1:<port> here reach the same port of the node,
// annotation enabled (desktopStartForward). It fails if another process or
// another node holds the port. A desktop app that keeps the forwards itself
// sets its own with UseForwarder.
var startForward = ownStartForward

// stopForward closes the listener of a port and ends its connections.
var stopForward = ownStopForward

// UseForwarder has the pane start and stop its forwards with the program's.
func UseForwarder(start func(act state.Actions, node string, port int) error, stop func(port int)) {
	startForward, stopForward = start, stop
}

func ownStartForward(act state.Actions, node string, port int) error {
	forwardsMu.Lock()
	defer forwardsMu.Unlock()
	if f, ok := active[port]; ok {
		if f.node == node {
			return nil
		}
		return fmt.Errorf("本机端口 %d 已被占用", port)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return fmt.Errorf("监听本机端口 %d 失败：%w", port, err)
	}
	hub := act.Hub()
	h := &client.Hub{BaseURL: hub.URL, HTTP: hub.HTTP}
	ctx, cancel := context.WithCancel(context.Background())
	active[port] = &forward{node: node, ln: ln, cancel: cancel}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go relay(ctx, h, conn.(*net.TCPConn), node, port)
		}
	}()
	return nil
}

func ownStopForward(port int) {
	forwardsMu.Lock()
	f, ok := active[port]
	delete(active, port)
	forwardsMu.Unlock()
	if ok {
		f.cancel()
		f.ln.Close()
	}
}

// relay carries one connection to the node's port and back, each side
// half-closing as the other's end does.
func relay(parent context.Context, h *client.Hub, tcp *net.TCPConn, node string, port int) {
	defer tcp.Close()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	ws, err := h.DialWS(ctx, "/nodes/"+node+"/trizano.node.v1.PreviewService/Dial")
	if err != nil {
		io.WriteString(tcp, refused(err.Error()))
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(-1)
	send := func(r *nodev1.DialRequest) error {
		b, err := proto.Marshal(r)
		if err != nil {
			panic(err)
		}
		return ws.Write(ctx, websocket.MessageBinary, b)
	}
	if send(&nodev1.DialRequest{Kind: &nodev1.DialRequest_Open{Open: &nodev1.DialOpen{Port: uint32(port), Annotate: true}}}) != nil {
		return
	}
	stop := context.AfterFunc(ctx, func() { tcp.Close() })
	defer stop()
	var wg sync.WaitGroup
	wg.Go(func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := tcp.Read(buf)
			if n > 0 && send(&nodev1.DialRequest{Kind: &nodev1.DialRequest_Data{Data: buf[:n]}}) != nil {
				cancel()
				return
			}
			if errors.Is(err, io.EOF) {
				send(&nodev1.DialRequest{Kind: &nodev1.DialRequest_CloseWrite{CloseWrite: &nodev1.DialClose{}}})
				return
			}
			if err != nil {
				cancel()
				return
			}
		}
	})
	for {
		typ, data, err := ws.Read(ctx)
		if err != nil || typ != websocket.MessageBinary {
			tcp.CloseWrite()
			cancel()
			break
		}
		res := new(nodev1.DialResponse)
		if proto.Unmarshal(data, res) != nil {
			cancel()
			break
		}
		if d, ok := res.Kind.(*nodev1.DialResponse_Data); ok {
			if _, err := tcp.Write(d.Data); err != nil {
				cancel()
				break
			}
		} else if _, ok := res.Kind.(*nodev1.DialResponse_CloseWrite); ok {
			tcp.CloseWrite()
		} else {
			cancel()
			break
		}
	}
	wg.Wait()
}

// refused is the page a connection gets when the node cannot be reached.
func refused(why string) string {
	body := "<!doctype html><meta charset=\"utf-8\"><title>预览连接失败</title><body style=\"font-family:system-ui,sans-serif;padding:24px;color:#334155\"><h3 style=\"margin:0 0 8px;font-size:15px\">无法连接预览服务</h3><p style=\"margin:0;font-size:13px\">" + html.EscapeString(why) + "</p></body>"
	return fmt.Sprintf("HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
}
