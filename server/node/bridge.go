package node

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
)

// controlBridge manages the active bidirectional stream from the hub so local
// sessions can route cross-node orchestration requests through the hub.
type controlBridge struct {
	mu      sync.Mutex
	active  *bridgeLink
	pending map[string]chan *nodev1.BridgeReply
}

type bridgeLink struct {
	mu     sync.Mutex
	stream nodev1connect.SystemServiceOpenControlBridgeServerStream
}

func (l *bridgeLink) send(msg *nodev1.OpenControlBridgeResponse) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stream.Send(msg)
}

func newControlBridge() *controlBridge {
	return &controlBridge{
		pending: make(map[string]chan *nodev1.BridgeReply),
	}
}

// Serve runs the lifetime of one hub control bridge stream.
func (b *controlBridge) Serve(ctx context.Context, stream nodev1connect.SystemServiceOpenControlBridgeServerStream, onNodeID func(string)) error {
	first, err := stream.Receive()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	if hello := first.GetHello(); hello != nil && hello.NodeId != "" {
		onNodeID(hello.NodeId)
	}

	link := &bridgeLink{stream: stream}
	b.mu.Lock()
	b.active = link
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		if b.active == link {
			b.active = nil
		}
		for id, ch := range b.pending {
			ch <- &nodev1.BridgeReply{CallId: id, ErrorCode: "unavailable", ErrorMessage: "hub 控制桥已断开"}
			delete(b.pending, id)
		}
		b.mu.Unlock()
	}()

	for {
		msg, err := stream.Receive()
		if err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		}
		if reply := msg.GetReply(); reply != nil {
			b.mu.Lock()
			ch := b.pending[reply.CallId]
			delete(b.pending, reply.CallId)
			b.mu.Unlock()
			if ch != nil {
				ch <- reply
			}
		}
	}
}

// Call invokes a hub-side orchestration method over the active control bridge.
func (b *controlBridge) Call(ctx context.Context, method string, req any, resp any) error {
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	callID := ids.New()
	ch := make(chan *nodev1.BridgeReply, 1)

	b.mu.Lock()
	link := b.active
	if link == nil {
		b.mu.Unlock()
		return connect.NewError(connect.CodeUnavailable, "节点尚未连接到 hub，无法执行跨节点操作")
	}
	b.pending[callID] = ch
	b.mu.Unlock()

	if sendErr := link.send(&nodev1.OpenControlBridgeResponse{
		CallId:  callID,
		Method:  method,
		Payload: payload,
	}); sendErr != nil {
		b.mu.Lock()
		delete(b.pending, callID)
		b.mu.Unlock()
		return connect.NewError(connect.CodeUnavailable, sendErr.Error())
	}

	select {
	case reply := <-ch:
		if reply.ErrorMessage != "" {
			return connect.NewError(codeFromString(reply.ErrorCode), reply.ErrorMessage)
		}
		if resp != nil && len(reply.Payload) > 0 {
			if err := json.Unmarshal(reply.Payload, resp); err != nil {
				return connect.Errorf(connect.CodeInternal, "解析 hub 返回失败：%v", err)
			}
		}
		return nil
	case <-ctx.Done():
		b.mu.Lock()
		delete(b.pending, callID)
		b.mu.Unlock()
		return ctx.Err()
	}
}

func codeFromString(code string) connect.Code {
	switch code {
	case "invalid_argument":
		return connect.CodeInvalidArgument
	case "not_found":
		return connect.CodeNotFound
	case "already_exists":
		return connect.CodeAlreadyExists
	case "permission_denied":
		return connect.CodePermissionDenied
	case "failed_precondition":
		return connect.CodeFailedPrecondition
	case "unavailable":
		return connect.CodeUnavailable
	default:
		return connect.CodeInternal
	}
}
