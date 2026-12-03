package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/coder/websocket"
)

// cdpClient is a minimal Chrome DevTools Protocol client over a single browser
// WebSocket connection using flattened target sessions.
type cdpClient struct {
	ws      *websocket.Conn
	ctx     context.Context
	cancel  context.CancelFunc
	onEvent func(sessionID, method string, params json.RawMessage)
	onClose func(error)

	nextID  atomic.Int64
	writeMu sync.Mutex
	mu      sync.Mutex
	pending map[int64]chan cdpResponse
	closed  bool
	err     error
}

type cdpRequest struct {
	ID        int64  `json:"id"`
	SessionID string `json:"sessionId,omitempty"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
}

type cdpMessage struct {
	ID        int64           `json:"id"`
	SessionID string          `json:"sessionId"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	Error     *cdpError       `json:"error"`
}

type cdpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *cdpError) Error() string {
	return fmt.Sprintf("cdp error %d: %s", e.Code, e.Message)
}

type cdpResponse struct {
	result json.RawMessage
	err    error
}

func dialCDP(ctx context.Context, wsURL string, onEvent func(sessionID, method string, params json.RawMessage), onClose func(error)) (*cdpClient, error) {
	ws, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(-1)
	runCtx, cancel := context.WithCancel(context.Background())
	c := &cdpClient{
		ws:      ws,
		ctx:     runCtx,
		cancel:  cancel,
		onEvent: onEvent,
		onClose: onClose,
		pending: make(map[int64]chan cdpResponse),
	}
	go c.readLoop()
	return c, nil
}

func (c *cdpClient) readLoop() {
	var readErr error
	for {
		_, data, err := c.ws.Read(c.ctx)
		if err != nil {
			readErr = err
			break
		}
		var msg cdpMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			readErr = fmt.Errorf("decode cdp message: %w", err)
			break
		}
		if msg.ID != 0 {
			c.mu.Lock()
			ch, ok := c.pending[msg.ID]
			delete(c.pending, msg.ID)
			c.mu.Unlock()
			if ok {
				var res cdpResponse
				if msg.Error != nil {
					res.err = msg.Error
				} else {
					res.result = msg.Result
				}
				ch <- res
			}
			continue
		}
		if msg.Method != "" {
			c.onEvent(msg.SessionID, msg.Method, msg.Params)
		}
	}

	c.mu.Lock()
	c.closed = true
	if c.err == nil {
		c.err = readErr
	}
	finalErr := c.err
	for id, ch := range c.pending {
		delete(c.pending, id)
		ch <- cdpResponse{err: finalErr}
	}
	c.mu.Unlock()
	c.cancel()
	c.ws.CloseNow()
	c.onClose(finalErr)
}

func (c *cdpClient) Call(ctx context.Context, sessionID, method string, params any, out any) error {
	id := c.nextID.Add(1)
	ch := make(chan cdpResponse, 1)

	c.mu.Lock()
	if c.closed {
		err := c.err
		c.mu.Unlock()
		if err == nil {
			err = errors.New("cdp connection closed")
		}
		return err
	}
	c.pending[id] = ch
	c.mu.Unlock()

	payload, err := json.Marshal(cdpRequest{
		ID:        id,
		SessionID: sessionID,
		Method:    method,
		Params:    params,
	})
	if err != nil {
		c.removePending(id)
		return err
	}

	c.writeMu.Lock()
	err = c.ws.Write(ctx, websocket.MessageText, payload)
	c.writeMu.Unlock()
	if err != nil {
		c.removePending(id)
		return err
	}

	select {
	case res := <-ch:
		if res.err != nil {
			return res.err
		}
		if out != nil && len(res.result) > 0 {
			return json.Unmarshal(res.result, out)
		}
		return nil
	case <-ctx.Done():
		c.removePending(id)
		return ctx.Err()
	}
}

func (c *cdpClient) removePending(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// fail closes the CDP connection with err so callers and the actor observe a
// protocol failure instead of silently continuing.
func (c *cdpClient) fail(err error) {
	c.mu.Lock()
	if c.err == nil {
		c.err = err
	}
	c.mu.Unlock()
	c.Close()
}

func (c *cdpClient) Close() {
	c.cancel()
	c.ws.CloseNow()
}
