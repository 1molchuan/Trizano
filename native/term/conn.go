// Package term reaches a node's terminal through the hub's WebSocket bridge
// of TerminalService.AttachTerminal, as the io.ReadWriteCloser with Resize
// that a terminal emulator reads and writes: MyGo's terminal plugin on
// desktops, xterm.js in browsers. It does what the web client's socket.ts
// and XtermView.tsx do: start with the screen's size and flow control,
// replace the screen on a snapshot or a resync, ack the bytes the emulator
// processed, drop its answers to the queries a snapshot replays, reattach
// with backoff, and end as the shell exits or the hub closes it for good.
//
// The emulator processed what a Read returned once it calls Read again, as
// both read: one piece at a time, the next asked for once the last is
// shown.
package term

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// minBackoff and maxBackoff bound the wait before reattaching, as
	// socket.ts's.
	minBackoff = 500 * time.Millisecond
	maxBackoff = 8 * time.Second
	// ackBatch is how many processed bytes an ack waits for: 1/16 of the
	// node's 1 MiB flow window, so a burst is not one frame a chunk.
	ackBatch = 64 << 10
	// ackIdle flushes what is left once the emulator is through a burst,
	// about three frames at 60 Hz.
	ackIdle = 50 * time.Millisecond
	// resizeEvery is how often at most a resize goes to the node while the
	// view is dragged: a tmux resize takes over 100 ms, and the node
	// handles input and resizes in turn.
	resizeEvery = 150 * time.Millisecond
	// sizeWait is how long the first attach waits for the view's size, as
	// MyGo's terminal starts a program no view shows after half a second.
	sizeWait = 500 * time.Millisecond
	// insertGrace is how long after the first output a shell that never
	// turns bracketed paste on is waited for before inserting (XtermView's
	// INSERT_GRACE_MS).
	insertGrace = 1200 * time.Millisecond
	// reset is what xterm.js's reset() does before a snapshot: a full reset
	// (RIS), which clears the screen and the scrollback.
	reset = "\x1bc"
)

// settleQuiet is how long the output stays still after a line was typed
// before the command counts as done: 1 s, past the pauses of a command
// that prints as it works, and soon enough to follow one that ends. Tests
// make it shorter.
var settleQuiet = time.Second

// replayEnd goes through the emulator's input queue once a snapshot was
// processed: the answers to the queries it replayed were queued before it.
var replayEnd = []byte("\x00trizano-replay-end\x00")

// StatusKind is how the connection stands.
type StatusKind int

const (
	Connecting StatusKind = iota
	Attached
	Reconnecting
	// Closed is given up on, as the hub closed it for good: Reason says why.
	Closed
	// Exited is the shell gone, which the screen tells.
	Exited
)

// Status is how the connection stands, and why it closed.
type Status struct {
	Kind   StatusKind
	Reason string
}

// Dialer opens a WebSocket to the hub's bridge of the node's
// TerminalService.AttachTerminal.
type Dialer func(ctx context.Context) (*websocket.Conn, error)

// Sender is the emulator's input queue, in which what Conn sends keeps its
// place among the keys typed.
type Sender interface{ Send([]byte) }

// Conn is one attachment to a node's terminal, reattaching until it ends.
type Conn struct {
	// Term is the emulator's input queue, set before it first reads.
	Term Sender

	dial   Dialer
	name   string
	status func(Status)
	ctx    context.Context
	cancel context.CancelFunc
	frames chan frame
	sized  chan struct{}
	ready  chan struct{}
	once   sync.Once

	mu        sync.Mutex
	size      nodev1.TerminalSize
	hasSize   bool
	cur       *link
	waiting   [][]byte
	resizing  *time.Timer
	replaying int
	bracketed bool
	grace     *time.Timer

	// settled is told as a line typed was followed by settleQuiet without
	// output (settle): line says one waits, heard is when it was typed or
	// output came after it, and quiet is the timer that looks.
	settled func()
	line    bool
	heard   time.Time
	quiet   *time.Timer

	// What Read keeps between calls, on the emulator's reader goroutine:
	// the rest of the frame being read, and what the last call returned.
	rest      frame
	delivered int
	deliLink  *link
	deliEnd   bool
	deliReply bool
}

// frame is a piece of what the terminal shows: its bytes, of which the last
// count are the node's (what goes before is the reset of a snapshot), the
// WebSocket they came on, and whether it replays a snapshot.
type frame struct {
	data   []byte
	count  int
	link   *link
	replay bool
}

// link is one WebSocket, with the bytes acked on it.
type link struct {
	ws    *websocket.Conn
	mu    sync.Mutex
	acked uint64
	sent  uint64
	timer *time.Timer
}

// New attaches to the terminal named once the first Resize tells the
// screen's size, or after sizeWait at 80×24. status is told how the
// connection stands, from a goroutine of its own; settled, from another,
// once each line typed (a carriage return, as Enter sends) was followed by
// settleQuiet without output: the command it ran likely ended, or waits.
// Output that goes on puts it off; output with no line typed before tells
// it nothing.
func New(name string, dial Dialer, status func(Status), settled func()) *Conn {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Conn{dial: dial, name: name, status: status, settled: settled, ctx: ctx, cancel: cancel,
		frames: make(chan frame, 16), sized: make(chan struct{}), ready: make(chan struct{})}
	c.size.Cols, c.size.Rows = 80, 24
	go c.loop()
	return c
}

// Ready is closed once the screen shows the terminal and its shell can take
// text inserted: a snapshot or output was processed, and bracketed paste is
// on or insertGrace passed without it (XtermView's onReady).
func (c *Conn) Ready() <-chan struct{} { return c.ready }

// Bracketed reports whether the program asked for bracketed pastes, as of
// what the emulator was given.
func (c *Conn) Bracketed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bracketed
}

func (c *Conn) loop() {
	defer close(c.frames)
	select {
	case <-c.sized:
	case <-time.After(sizeWait):
	case <-c.ctx.Done():
		return
	}
	backoff, opened := minBackoff, false
	for {
		if opened {
			c.status(Status{Kind: Reconnecting})
		} else {
			c.status(Status{Kind: Connecting})
		}
		end, attached := c.attach()
		if c.ctx.Err() != nil {
			return
		}
		if end != nil {
			c.status(*end)
			return
		}
		if attached {
			backoff = minBackoff
		}
		opened = true
		c.status(Status{Kind: Reconnecting})
		select {
		case <-time.After(backoff):
		case <-c.ctx.Done():
			return
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func request(req *nodev1.AttachTerminalRequest) []byte {
	b, err := proto.Marshal(req)
	if err != nil {
		panic(err)
	}
	return b
}

func input(p []byte) []byte {
	return request(&nodev1.AttachTerminalRequest{Kind: &nodev1.AttachTerminalRequest_Input{Input: p}})
}

// attach runs one WebSocket until it closes, and returns the end of the
// terminal when it ended for good, and whether a snapshot came.
func (c *Conn) attach() (end *Status, attached bool) {
	ws, err := c.dial(c.ctx)
	if err != nil {
		return nil, false
	}
	ws.SetReadLimit(-1)
	l := &link{ws: ws}
	c.mu.Lock()
	start := request(&nodev1.AttachTerminalRequest{Kind: &nodev1.AttachTerminalRequest_Start{Start: &nodev1.AttachTerminalStart{
		Name: c.name, Size: &nodev1.TerminalSize{Cols: c.size.Cols, Rows: c.size.Rows}, FlowControl: true}}})
	err = ws.Write(c.ctx, websocket.MessageBinary, start)
	for _, data := range c.waiting {
		if err == nil {
			err = ws.Write(c.ctx, websocket.MessageBinary, input(data))
		}
	}
	c.waiting = nil
	if err == nil {
		c.cur = l
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.cur == l {
			c.cur = nil
		}
		c.mu.Unlock()
		l.stop()
		ws.CloseNow()
	}()
	for err == nil {
		var data []byte
		if _, data, err = ws.Read(c.ctx); err != nil {
			break
		}
		res := new(nodev1.AttachTerminalResponse)
		if err := proto.Unmarshal(data, res); err != nil {
			return &Status{Kind: Closed, Reason: err.Error()}, attached
		}
		var f frame
		switch k := res.Kind.(type) {
		case *nodev1.AttachTerminalResponse_Snapshot:
			attached = true
			c.status(Status{Kind: Attached})
			f = frame{data: append([]byte(reset), k.Snapshot...), count: len(k.Snapshot), link: l, replay: true}
		case *nodev1.AttachTerminalResponse_Resync:
			f = frame{data: append([]byte(reset), k.Resync...), count: len(k.Resync), link: l, replay: true}
		case *nodev1.AttachTerminalResponse_Output:
			f = frame{data: k.Output, count: len(k.Output), link: l}
			c.mu.Lock()
			c.heard = time.Now()
			c.mu.Unlock()
		case *nodev1.AttachTerminalResponse_Exited:
			// The exit is told on the screen, and nothing reattaches.
			c.put(frame{data: fmt.Appendf(nil, "\r\n\x1b[2m[进程已退出，退出码 %d]\x1b[0m", k.Exited.ExitCode)})
			return &Status{Kind: Exited}, attached
		}
		if !c.put(f) {
			return nil, attached
		}
	}
	var ce websocket.CloseError
	if errors.As(err, &ce) && ClosedForGood(ce.Code) {
		reason := ce.Reason
		if reason == "" {
			reason = "终端连接已结束"
		}
		return &Status{Kind: Closed, Reason: reason}, attached
	}
	return nil, attached
}

// put hands a frame to Read, and reports false once the Conn closed.
func (c *Conn) put(f frame) bool {
	select {
	case c.frames <- f:
		return true
	case <-c.ctx.Done():
		return false
	}
}

// ClosedForGood reports whether the hub closed the WebSocket for good: the
// stream ended (1000), or the request fails the same way each time (4400
// plus the HTTP status, as no such terminal).
func ClosedForGood(code websocket.StatusCode) bool {
	return code == websocket.StatusNormalClosure || code >= 4400 && code <= 4499
}

// Read returns what the terminal shows next. Being called again means the
// emulator processed what the last call returned.
func (c *Conn) Read(p []byte) (int, error) {
	c.processed()
	if len(c.rest.data) == 0 {
		f, ok := <-c.frames
		if !ok {
			return 0, io.EOF
		}
		c.rest = f
		c.mu.Lock()
		if f.replay {
			c.replaying++
		}
		c.bracketed = bracketedAfter(c.bracketed, f.data)
		c.mu.Unlock()
	}
	n := copy(p, c.rest.data)
	// The node's bytes are the tail of the frame, after a snapshot's reset.
	counted := max(0, n-(len(c.rest.data)-c.rest.count))
	c.rest.count -= counted
	c.rest.data = c.rest.data[n:]
	c.delivered, c.deliLink = counted, c.rest.link
	c.deliEnd = len(c.rest.data) == 0
	c.deliReply = c.rest.replay && c.deliEnd
	return n, nil
}

// processed acks what the last Read returned, ends the replay filter after
// the last piece of a snapshot, and sees whether the screen is ready.
func (c *Conn) processed() {
	if c.delivered > 0 {
		c.deliLink.ack(uint64(c.delivered), c.ctx)
		if c.deliEnd {
			c.shown()
		}
	}
	if c.deliReply {
		c.Term.Send(replayEnd)
	}
	c.delivered, c.deliLink, c.deliEnd, c.deliReply = 0, nil, false, false
}

// shown sees, as output was processed, whether the shell can take text
// inserted: at once in bracketed paste, else after insertGrace.
func (c *Conn) shown() {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.bracketed:
		c.once.Do(func() { close(c.ready) })
	case c.grace == nil:
		c.grace = time.AfterFunc(insertGrace, func() { c.once.Do(func() { close(c.ready) }) })
	}
}

// bracketedAfter is whether bracketed paste is on after data, from on
// before: DECSET 2004 turns it on, DECRST 2004 and a full reset off.
func bracketedAfter(on bool, data []byte) bool {
	for {
		i := bytes.IndexByte(data, 0x1b)
		if i < 0 {
			return on
		}
		data = data[i:]
		switch {
		case bytes.HasPrefix(data, []byte("\x1b[?2004h")):
			on = true
		case bytes.HasPrefix(data, []byte("\x1b[?2004l")), bytes.HasPrefix(data, []byte(reset)):
			on = false
		}
		data = data[1:]
	}
}

func (l *link) ack(n uint64, ctx context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.acked += n
	if l.acked-l.sent >= ackBatch {
		l.flush(ctx)
		return
	}
	if l.timer == nil {
		l.timer = time.AfterFunc(ackIdle, func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.timer = nil
			l.flush(ctx)
		})
	}
}

// flush sends the acks not sent, with l.mu held.
func (l *link) flush(ctx context.Context) {
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	if l.acked == l.sent {
		return
	}
	l.sent = l.acked
	l.ws.Write(ctx, websocket.MessageBinary, request(&nodev1.AttachTerminalRequest{Kind: &nodev1.AttachTerminalRequest_Acked{Acked: l.sent}}))
}

func (l *link) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
}

// Write sends what is typed. It fails only once the Conn closed: an
// emulator's input queue stops for good on an error. What is typed while
// detached goes right after the next start.
func (c *Conn) Write(p []byte) (int, error) {
	if c.ctx.Err() != nil {
		return 0, io.ErrClosedPipe
	}
	c.mu.Lock()
	switch {
	case bytes.Equal(p, replayEnd):
		c.replaying--
		c.mu.Unlock()
		return len(p), nil
	case c.replaying > 0 && IsTerminalResponse(p):
		c.mu.Unlock()
		return len(p), nil
	}
	if bytes.IndexByte(p, '\r') >= 0 {
		c.typedLine()
	}
	if c.cur == nil {
		c.waiting = append(c.waiting, bytes.Clone(p))
		c.mu.Unlock()
		return len(p), nil
	}
	l := c.cur
	c.mu.Unlock()
	l.ws.Write(c.ctx, websocket.MessageBinary, input(p))
	return len(p), nil
}

// typedLine waits for the output to be still for settleQuiet, as a line was
// typed. c.mu is held.
func (c *Conn) typedLine() {
	c.line, c.heard = true, time.Now()
	if c.quiet == nil {
		c.quiet = time.AfterFunc(settleQuiet, c.settle)
		return
	}
	c.quiet.Reset(settleQuiet)
}

// settle tells settled once the output after the line typed was still for
// settleQuiet, and looks again later while it was not.
func (c *Conn) settle() {
	c.mu.Lock()
	if !c.line {
		c.mu.Unlock()
		return
	}
	if wait := settleQuiet - time.Since(c.heard); wait > 0 {
		c.quiet.Reset(wait)
		c.mu.Unlock()
		return
	}
	c.line = false
	c.mu.Unlock()
	c.settled()
}

// Resize is told the screen's size by the emulator's view. The first one
// starts attaching, unless sizeWait started it already; each reaches the
// node at most every resizeEvery. A resize while detached goes with the
// next start.
func (c *Conn) Resize(cols, rows int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.size.Cols, c.size.Rows = uint32(cols), uint32(rows)
	if !c.hasSize {
		c.hasSize = true
		close(c.sized)
	}
	if c.resizing == nil {
		c.resizing = time.AfterFunc(resizeEvery, func() {
			c.mu.Lock()
			c.resizing = nil
			l, size := c.cur, &nodev1.TerminalSize{Cols: c.size.Cols, Rows: c.size.Rows}
			c.mu.Unlock()
			if l != nil {
				l.ws.Write(c.ctx, websocket.MessageBinary, request(&nodev1.AttachTerminalRequest{Kind: &nodev1.AttachTerminalRequest_Resize{Resize: size}}))
			}
		})
	}
	return nil
}

// Size is the screen's size as the view last told it, or 80×24 before.
func (c *Conn) Size() *nodev1.TerminalSize {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &nodev1.TerminalSize{Cols: c.size.Cols, Rows: c.size.Rows}
}

// Close detaches for good.
func (c *Conn) Close() error {
	c.cancel()
	c.mu.Lock()
	c.line = false
	c.mu.Unlock()
	return nil
}
