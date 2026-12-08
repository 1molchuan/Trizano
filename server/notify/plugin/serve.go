package plugin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"

	"github.com/1molchuan/trizano/server/node/driver/rpc"
)

// Serve runs the plugin on stdin and stdout until the hub closes stdin, then
// exits the process. Everything else the plugin prints goes to stderr, which
// the hub keeps as the plugin's log.
func Serve(info Info, open Open) {
	out := os.Stdout
	os.Stdout = os.Stderr
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := serve(os.Stdin, out, info, open); err != nil {
		slog.Error("plugin stopped", "err", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// server is the plugin side of the connection.
type server struct {
	info Info
	open Open
	peer *rpc.Peer
	// ctx ends with stdin.
	ctx context.Context

	mu      sync.Mutex
	ch      Channel
	cancels map[string]context.CancelFunc
}

func serve(r io.Reader, w io.Writer, info Info, open Open) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Calls to the hub fail once stdin is gone.
	gone := make(chan struct{})
	defer close(gone)
	s := &server{
		info:    info,
		open:    open,
		peer:    rpc.New(&lineWriter{w: w}, gone, "2.0"),
		ctx:     ctx,
		cancels: make(map[string]context.CancelFunc),
	}
	in := bufio.NewReaderSize(r, 64<<10)
	for {
		line, err := in.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			if derr := s.peer.Dispatch(line, s); derr != nil {
				return derr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Request runs each call of the hub on its own goroutine: calls may call
// back into the hub, whose answers come through the same reader.
func (s *server) Request(id json.RawMessage, method string, params json.RawMessage) error {
	go func() {
		result, err := s.call(method, params)
		switch {
		case errors.Is(err, ErrWindowClosed):
			s.peer.ReplyError(id, codeWindowClosed, err.Error())
		case errors.Is(err, errNoMethod):
			s.peer.ReplyError(id, codeNoMethod, err.Error())
		case err != nil:
			s.peer.ReplyError(id, codeFailed, err.Error())
		default:
			s.peer.Reply(id, result)
		}
	}()
	return nil
}

func (s *server) Notification(method string, params json.RawMessage) error {
	if method != methodCancel {
		return nil
	}
	var p cancelParams
	if err := json.Unmarshal(params, &p); err != nil {
		return err
	}
	s.mu.Lock()
	if cancel := s.cancels[p.Method]; cancel != nil {
		cancel()
	}
	s.mu.Unlock()
	return nil
}

var errNoMethod = errors.New("no such method")

func (s *server) call(method string, params json.RawMessage) (any, error) {
	if method == methodInitialize {
		var p initializeParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if p.Protocol != Protocol {
			return nil, fmt.Errorf("插件协议版本是 %d，hub 用的是 %d", Protocol, p.Protocol)
		}
		return initializeResult{Protocol: Protocol, Info: s.info}, nil
	}
	if method == methodOpen {
		var p openParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		ch, err := s.open(p.Values, p.State)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.ch = ch
		s.mu.Unlock()
		return nil, nil
	}
	s.mu.Lock()
	ch := s.ch
	s.mu.Unlock()
	if ch == nil {
		return nil, fmt.Errorf("%s before open", method)
	}
	switch method {
	case methodCheck:
		bot, err := ch.Check(s.ctx)
		return checkResult{Bot: bot}, err
	case methodSend:
		var p sendParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return ch.Send(s.ctx, p.To, p.Notice, p.Route)
	case methodEdit:
		e, ok := ch.(Editor)
		if !ok {
			return nil, fmt.Errorf("%s: %w", method, errNoMethod)
		}
		var p editParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return nil, e.Edit(s.ctx, p.Ref, p.Notice)
	case methodReceive:
		r, ok := ch.(Receiver)
		if !ok {
			return nil, fmt.Errorf("%s: %w", method, errNoMethod)
		}
		return nil, s.cancelable(method, func(ctx context.Context) error { return r.Receive(ctx, hostClient{s}) })
	case methodBindQR:
		b, ok := ch.(QRBinder)
		if !ok {
			return nil, fmt.Errorf("%s: %w", method, errNoMethod)
		}
		return nil, s.cancelable(method, func(ctx context.Context) error { return b.BindQR(ctx, hostClient{s}) })
	case methodSubmitCode:
		b, ok := ch.(QRBinder)
		if !ok {
			return nil, fmt.Errorf("%s: %w", method, errNoMethod)
		}
		var p submitCodeParams
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return nil, b.SubmitCode(s.ctx, p.Code)
	}
	return nil, fmt.Errorf("%s: %w", method, errNoMethod)
}

// cancelable runs fn with a context a cancel notification for method ends.
func (s *server) cancelable(method string, fn func(context.Context) error) error {
	ctx, cancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.cancels[method] = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.cancels, method)
		s.mu.Unlock()
		cancel()
	}()
	return fn(ctx)
}

// hostClient is Host over the connection.
type hostClient struct{ s *server }

func (h hostClient) call(ctx context.Context, method string, params, out any) error {
	raw, err := h.s.peer.CallContext(ctx, method, params)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (h hostClient) State(st State, err error) {
	h.s.peer.Notify(methodState, stateParams{State: st, Error: errText(err)})
}

func (h hostClient) Text(ctx context.Context, from From, quoted, text string) string {
	var r replyResult
	if err := h.call(ctx, methodText, textParams{From: from, Quoted: quoted, Text: text}, &r); err != nil {
		slog.Warn("hub text", "err", err)
	}
	return r.Reply
}

func (h hostClient) Press(ctx context.Context, from From, route int64, idx int) string {
	var r replyResult
	if err := h.call(ctx, methodPress, pressParams{From: from, Route: route, Index: idx}, &r); err != nil {
		slog.Warn("hub press", "err", err)
	}
	return r.Reply
}

func (h hostClient) SaveState(ctx context.Context, state json.RawMessage) error {
	return h.call(ctx, methodSaveState, saveStateParams{State: state}, nil)
}

func (h hostClient) Window(w Window) { h.s.peer.Notify(methodWindow, w) }

func (h hostClient) BindProgress(p BindProgress) { h.s.peer.Notify(methodProgress, p) }

func (h hostClient) Bound(ctx context.Context, secrets map[string]string, b Binding) error {
	return h.call(ctx, methodBound, boundParams{Secrets: secrets, Binding: b}, nil)
}
