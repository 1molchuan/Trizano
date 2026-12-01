// Package rpc speaks JSON-RPC 2.0 over a process's stdio, one message per
// line, in both directions: the agent answers our requests and sends its own.
package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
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
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string {
	detail := errorDataSummary(e.Data)
	if detail != "" && !strings.Contains(e.Message, detail) {
		if e.Message == "" {
			return detail
		}
		return e.Message + ": " + detail
	}
	return e.Message
}

func errorDataSummary(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var s string
	if json.Unmarshal(trimmed, &s) == nil {
		return strings.TrimSpace(s)
	}
	var obj map[string]any
	if json.Unmarshal(trimmed, &obj) == nil {
		for _, k := range []string{"details", "message", "error", "reason"} {
			if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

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

// ErrExited fails the calls the agent process ended before answering.
var ErrExited = errors.New("agent exited")

// CallContext is Call that gives up once ctx is done. The call stays
// registered so that a late response is still taken, and dropped.
func (p *Peer) CallContext(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := p.nextID.Add(1)
	reply := make(chan result, 1)
	p.mu.Lock()
	p.calls[id] = reply
	p.mu.Unlock()
	if err := p.w.WriteJSON(message{Version: p.version, ID: json.RawMessage(strconv.FormatInt(id, 10)), Method: method, Params: params}); err != nil {
		p.mu.Lock()
		delete(p.calls, id)
		p.mu.Unlock()
		return nil, err
	}
	select {
	case r := <-reply:
		return r.value, r.err
	case <-p.exited:
		return nil, fmt.Errorf("%w before answering %s", ErrExited, method)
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
// notifications go to h. Non-JSON stdout noise and late/unknown responses are
// logged and skipped rather than terminating live agent processes.
func (p *Peer) Dispatch(line []byte, h Handler) error {
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if err := json.Unmarshal(line, &m); err != nil {
		slog.Debug("rpc ignoring non-JSON stdout line", "err", err)
		return nil
	}
	hasID := len(bytes.TrimSpace(m.ID)) > 0 && !bytes.Equal(bytes.TrimSpace(m.ID), []byte("null"))
	switch {
	case m.Method != "" && hasID:
		return h.Request(m.ID, m.Method, m.Params)
	case m.Method != "":
		return h.Notification(m.Method, m.Params)
	}
	if !hasID {
		slog.Debug("rpc ignoring response without id")
		return nil
	}
	id, err := parseCallID(m.ID)
	if err != nil {
		slog.Debug("rpc ignoring response with non-numeric id", "id", string(m.ID))
		return nil
	}
	p.mu.Lock()
	reply, ok := p.calls[id]
	delete(p.calls, id)
	p.mu.Unlock()
	if !ok {
		slog.Debug("rpc ignoring unknown or late response", "id", id)
		return nil
	}
	if m.Error != nil {
		reply <- result{err: m.Error}
	} else {
		reply <- result{value: m.Result}
	}
	return nil
}

func parseCallID(raw json.RawMessage) (int64, error) {
	trimmed := bytes.TrimSpace(raw)
	if id, err := strconv.ParseInt(string(trimmed), 10, 64); err == nil {
		return id, nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		return strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	}
	return 0, fmt.Errorf("invalid call id %s", trimmed)
}

// Key turns a request id into a string usable in item ids.
func Key(id json.RawMessage) string {
	var s string
	if json.Unmarshal(id, &s) == nil {
		return s
	}
	return string(id)
}
