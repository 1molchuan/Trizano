// Package rpc speaks JSON-RPC 2.0 over a process's stdio, one message per
// line, in both directions: the agent answers our requests and sends its own.
package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
)

// Writer sends one message as a line; proc.Process implements it.
type Writer interface {
	WriteJSON(v any) error
}

// Peer is one side of a JSON-RPC connection.
type Peer struct {
	w      Writer
	exited <-chan struct{}
	// version is the "jsonrpc" member; Codex leaves it out, ACP requires "2.0".
	version string
	nextID  atomic.Int64

	mu    sync.Mutex
	calls map[int64]chan result
}

type result struct {
	value json.RawMessage
	err   error
}

// New returns a peer writing to w. Calls fail once exited is closed.
func New(w Writer, exited <-chan struct{}, version string) *Peer {
	return &Peer{w: w, exited: exited, version: version, calls: make(map[int64]chan result)}
}

// Error is an error response from the other side.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// Method not found, the answer to requests a client does not handle.
const MethodNotFound = -32601

type message struct {
	Version string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  any             `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Call sends a request and waits for its response.
func (p *Peer) Call(method string, params any) (json.RawMessage, error) {
	return p.CallContext(context.Background(), method, params)
}

// CallContext is Call that gives up once ctx is done. The call stays
// registered so that a late response is still taken, and dropped.
func (p *Peer) CallContext(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := p.nextID.Add(1)
	reply := make(chan result, 1)
	p.mu.Lock()
	p.calls[id] = reply
	p.mu.Unlock()
	if err := p.w.WriteJSON(message{Version: p.version, ID: json.RawMessage(strconv.FormatInt(id, 10)), Method: method, Params: params}); err != nil {
		return nil, err
	}
	select {
	case r := <-reply:
		return r.value, r.err
	case <-p.exited:
		return nil, fmt.Errorf("agent exited before answering %s", method)
	case <-ctx.Done():
		return nil, fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

// Notify sends a notification, which has no response.
func (p *Peer) Notify(method string, params any) error {
	return p.w.WriteJSON(message{Version: p.version, Method: method, Params: params})
}

// Reply answers a request of the other side. A nil result is sent as null.
func (p *Peer) Reply(id json.RawMessage, value any) error {
	if value == nil {
		value = json.RawMessage("null")
	}
	return p.w.WriteJSON(message{Version: p.version, ID: id, Result: value})
}

// ReplyError answers a request of the other side with an error.
func (p *Peer) ReplyError(id json.RawMessage, code int, msg string) error {
	return p.w.WriteJSON(message{Version: p.version, ID: id, Error: &Error{Code: code, Message: msg}})
}

// Handler receives what the other side sends besides responses.
type Handler interface {
	Request(id json.RawMessage, method string, params json.RawMessage) error
	Notification(method string, params json.RawMessage) error
}

// Dispatch handles one incoming line: responses complete calls, requests and
// notifications go to h.
func (p *Peer) Dispatch(line []byte, h Handler) error {
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if err := json.Unmarshal(line, &m); err != nil {
		return fmt.Errorf("agent wrote invalid JSON: %w", err)
	}
	switch {
	case m.Method != "" && m.ID != nil:
		return h.Request(m.ID, m.Method, m.Params)
	case m.Method != "":
		return h.Notification(m.Method, m.Params)
	}
	id, err := strconv.ParseInt(string(m.ID), 10, 64)
	if err != nil {
		return fmt.Errorf("agent answered unknown request %s", m.ID)
	}
	p.mu.Lock()
	reply, ok := p.calls[id]
	delete(p.calls, id)
	p.mu.Unlock()
	if !ok {
		return fmt.Errorf("agent answered unknown request %d", id)
	}
	if m.Error != nil {
		reply <- result{err: m.Error}
	} else {
		reply <- result{value: m.Result}
	}
	return nil
}

// Key turns a request id into a string usable in item ids.
func Key(id json.RawMessage) string {
	var s string
	if json.Unmarshal(id, &s) == nil {
		return s
	}
	return string(id)
}
