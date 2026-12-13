// Ported from github.com/Licoy/huncrow internal/lsp/rpc.go (v0.6.0, commit
// 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

// rpcClient is a JSON-RPC 2.0 connection to a language server over its stdio.
// Writes keep the order they were queued in, so a request queued after a
// didChange is about the changed text. It is safe for concurrent use.
type rpcClient struct {
	done   chan struct{}
	nextID atomic.Uint64

	mu       sync.Mutex
	ready    *sync.Cond
	closeErr error
	pending  map[uint64]chan rpcMessage
	queue    [][]byte
}

type rpcOptions struct {
	// notify gets the server's notifications and window/showMessageRequest,
	// on the reading goroutine.
	notify func(method string, params json.RawMessage)
	// configuration answers workspace/configuration for a section.
	configuration func(section string) any
	// refresh is called on workspace/diagnostic/refresh.
	refresh func()
	// applyEdit answers workspace/applyEdit, off the reading goroutine.
	applyEdit func(params json.RawMessage) any
}

type rpcRequest struct {
	Version string `json:"jsonrpc"`
	ID      uint64 `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcMessage struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("LSP error %d: %s", e.Code, e.Message)
}

func newRPC(r io.Reader, w io.Writer, options rpcOptions) *rpcClient {
	c := &rpcClient{done: make(chan struct{}), pending: make(map[uint64]chan rpcMessage)}
	c.ready = sync.NewCond(&c.mu)
	go c.readLoop(bufio.NewReader(r), options)
	go c.writeLoop(bufio.NewWriter(w))
	return c
}

func (c *rpcClient) err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeErr
}

func (c *rpcClient) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closeErr == nil {
		c.closeErr = err
		c.pending = nil
		c.queue = nil
		close(c.done)
		c.ready.Signal()
	}
}

func (c *rpcClient) call(ctx context.Context, method string, params, result any) error {
	await, err := c.beginCall(ctx, method, params)
	if err != nil {
		return err
	}
	return await(result)
}

// beginCall queues a request and returns the one-use wait for its response.
// The wait sends $/cancelRequest when ctx ends first.
func (c *rpcClient) beginCall(ctx context.Context, method string, params any) (func(any) error, error) {
	id := c.nextID.Add(1)
	reply := make(chan rpcMessage, 1)
	if err := c.enqueue(rpcRequest{Version: "2.0", ID: id, Method: method, Params: params}, id, reply); err != nil {
		return nil, err
	}
	return func(result any) error {
		select {
		case msg := <-reply:
			return msg.decodeResult(result)
		case <-ctx.Done():
			c.cancel(id)
			return ctx.Err()
		case <-c.done:
			select {
			case msg := <-reply:
				return msg.decodeResult(result)
			default:
				return c.err()
			}
		}
	}, nil
}

func (c *rpcClient) cancel(id uint64) {
	c.mu.Lock()
	_, pending := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if pending {
		c.notify("$/cancelRequest", map[string]uint64{"id": id})
	}
}

func (msg rpcMessage) decodeResult(result any) error {
	if msg.Error != nil {
		return msg.Error
	}
	if msg.Result == nil {
		return fmt.Errorf("missing LSP response result")
	}
	if result != nil {
		return json.Unmarshal(msg.Result, result)
	}
	return nil
}

// notify queues a notification. Once the connection failed it is dropped:
// the server is gone, and its end is reported where the process is waited
// for.
func (c *rpcClient) notify(method string, params any) {
	c.enqueue(rpcRequest{Version: "2.0", Method: method, Params: params}, 0, nil)
}

func (c *rpcClient) enqueue(message any, id uint64, reply chan rpcMessage) error {
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closeErr != nil {
		return c.closeErr
	}
	if reply != nil {
		c.pending[id] = reply
	}
	c.queue = append(c.queue, body)
	c.ready.Signal()
	return nil
}

func (c *rpcClient) nextWrite() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.queue) == 0 && c.closeErr == nil {
		c.ready.Wait()
	}
	if c.closeErr != nil {
		return nil
	}
	body := c.queue[0]
	c.queue[0] = nil
	c.queue = c.queue[1:]
	return body
}

func (c *rpcClient) writeLoop(w *bufio.Writer) {
	for body := c.nextWrite(); body != nil; body = c.nextWrite() {
		if err := writeFrame(w, body); err != nil {
			c.fail(fmt.Errorf("write LSP frame: %w", err))
			return
		}
	}
}

func (c *rpcClient) readLoop(r *bufio.Reader, options rpcOptions) {
	for {
		body, err := readFrame(r)
		if err != nil {
			c.fail(fmt.Errorf("read LSP frame: %w", err))
			return
		}
		var msg rpcMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			c.fail(fmt.Errorf("decode LSP message: %w", err))
			return
		}
		if msg.Version != "2.0" || (msg.Method == "" && msg.ID == nil) {
			c.fail(errors.New("invalid JSON-RPC message"))
			return
		}
		switch {
		case msg.Method == "":
			c.receiveResponse(msg)
		case msg.ID != nil && msg.Method == "workspace/applyEdit":
			// Landing an edit writes files and waits for the manager: not on
			// this goroutine, which the answers the manager may wait for
			// come through.
			go func() { c.answer(msg.ID, options.applyEdit(msg.Params)) }()
		case msg.ID != nil:
			if err := c.replyTo(msg, options); err != nil {
				c.fail(err)
				return
			}
			switch msg.Method {
			case "window/showMessageRequest":
				options.notify(msg.Method, msg.Params)
			case "workspace/diagnostic/refresh":
				options.refresh()
			}
		default:
			options.notify(msg.Method, msg.Params)
		}
	}
}

func (c *rpcClient) receiveResponse(msg rpcMessage) {
	var id uint64
	if err := json.Unmarshal(msg.ID, &id); err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if reply := c.pending[id]; reply != nil {
		delete(c.pending, id)
		reply <- msg
	}
}

// answer answers a request from the server with result.
func (c *rpcClient) answer(id json.RawMessage, result any) {
	raw, err := json.Marshal(result)
	if err != nil {
		c.fail(err)
		return
	}
	c.enqueue(rpcMessage{Version: "2.0", ID: id, Result: raw}, 0, nil)
}

// replyTo answers a request from the server.
func (c *rpcClient) replyTo(msg rpcMessage, options rpcOptions) error {
	reply := rpcMessage{Version: "2.0", ID: msg.ID}
	switch msg.Method {
	case "workspace/configuration":
		var params struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil || params.Items == nil {
			reply.Error = &rpcError{Code: -32602, Message: "Invalid params"}
			break
		}
		result, err := json.Marshal(configurationResults(params.Items, options.configuration))
		if err != nil {
			return err
		}
		reply.Result = result
	case "window/workDoneProgress/create", "client/registerCapability", "client/unregisterCapability",
		"window/showMessageRequest", "workspace/diagnostic/refresh":
		reply.Result = json.RawMessage("null")
	default:
		reply.Error = &rpcError{Code: -32601, Message: "Method not found"}
	}
	return c.enqueue(reply, 0, nil)
}

func configurationResults(items []json.RawMessage, configuration func(string) any) []any {
	results := make([]any, len(items))
	for i, raw := range items {
		var item *struct {
			Section string `json:"section"`
		}
		if err := json.Unmarshal(raw, &item); err == nil && item != nil {
			results[i] = configuration(item.Section)
		}
	}
	return results
}
