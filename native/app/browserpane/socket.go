package browserpane

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/term"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// minBackoff and maxBackoff bound the wait before attaching again, as
	// socket.ts's.
	minBackoff = 500 * time.Millisecond
	maxBackoff = 8 * time.Second
)

// StatusKind is how the connection to a tab stands.
type StatusKind int

const (
	Connecting StatusKind = iota
	Attached
	Reconnecting
	// Closed is given up on, as the hub closed it for good: Reason says why.
	Closed
)

// Status is how the connection stands, and why it closed.
type Status struct {
	Kind   StatusKind
	Reason string
}

// Sink is told what comes of the tab, each from the connection's goroutine.
type Sink struct {
	Frame   func(*nodev1.BrowserFrame)
	State   func(*nodev1.BrowserTab)
	Hit     func(*nodev1.BrowserHitResult)
	OpenURL func(name string)
	Notice  func(msg string)
	Status  func(Status)
}

// Dialer opens a WebSocket to the hub's bridge of the node's
// BrowserService.AttachTab.
type Dialer func(ctx context.Context) (*websocket.Conn, error)

// Socket is the attachment to a node's browser tab, attaching again until
// it ends (attachBrowserTab).
type Socket struct {
	dial   Dialer
	tab    string
	sink   Sink
	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	out      [][]byte
	wake     chan struct{}
	attached bool
}

// Attach attaches to the tab named, and attaches again as the connection
// drops, with backoff, until Close or the hub ends it for good.
func Attach(dial Dialer, tab string, sink Sink) *Socket {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Socket{dial: dial, tab: tab, sink: sink, ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1)}
	go s.loop()
	return s
}

func (s *Socket) loop() {
	backoff, opened := minBackoff, false
	for {
		if opened {
			s.sink.Status(Status{Kind: Reconnecting})
		} else {
			s.sink.Status(Status{Kind: Connecting})
		}
		end, got := s.attach()
		if s.ctx.Err() != nil {
			return
		}
		if end != nil {
			s.sink.Status(*end)
			return
		}
		if got {
			backoff = minBackoff
		}
		opened = true
		s.sink.Status(Status{Kind: Reconnecting})
		select {
		case <-time.After(backoff):
		case <-s.ctx.Done():
			return
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// attach runs one WebSocket until it closes, and returns the end of the
// tab when the hub ended it for good, and whether anything came on it.
func (s *Socket) attach() (end *Status, got bool) {
	ws, err := s.dial(s.ctx)
	if err != nil {
		return nil, false
	}
	ws.SetReadLimit(-1)
	defer ws.CloseNow()
	s.mu.Lock()
	s.out, s.attached = nil, true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.attached = false
		s.mu.Unlock()
	}()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	if write(ctx, ws, &nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_StartTab{StartTab: s.tab}}) != nil {
		return nil, false
	}
	go func() {
		for {
			select {
			case <-s.wake:
			case <-ctx.Done():
				return
			}
			s.mu.Lock()
			out := s.out
			s.out = nil
			s.mu.Unlock()
			for _, b := range out {
				if ws.Write(ctx, websocket.MessageBinary, b) != nil {
					return
				}
			}
		}
	}()
	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			var ce websocket.CloseError
			if errors.As(err, &ce) && term.ClosedForGood(ce.Code) {
				reason := ce.Reason
				if reason == "" {
					reason = "浏览器标签连接已结束"
				}
				return &Status{Kind: Closed, Reason: reason}, got
			}
			return nil, got
		}
		res := new(nodev1.AttachTabResponse)
		if err := proto.Unmarshal(data, res); err != nil {
			return &Status{Kind: Closed, Reason: err.Error()}, got
		}
		switch k := res.Kind.(type) {
		case *nodev1.AttachTabResponse_State:
			got = true
			s.sink.Status(Status{Kind: Attached})
			s.sink.State(k.State)
		case *nodev1.AttachTabResponse_Frame:
			got = true
			s.sink.Status(Status{Kind: Attached})
			s.sink.Frame(k.Frame)
		case *nodev1.AttachTabResponse_Hit:
			s.sink.Hit(k.Hit)
		case *nodev1.AttachTabResponse_OpenUrl:
			s.sink.OpenURL(k.OpenUrl)
		case *nodev1.AttachTabResponse_Notice:
			s.sink.Notice(k.Notice)
		}
	}
}

func write(ctx context.Context, ws *websocket.Conn, m *nodev1.AttachTabRequest) error {
	b, err := proto.Marshal(m)
	if err != nil {
		panic(err)
	}
	return ws.Write(ctx, websocket.MessageBinary, b)
}

// send queues a message for the node, unless the tab is not attached: what
// is typed or clicked while detached is dropped, as the web's.
func (s *Socket) send(m *nodev1.AttachTabRequest) {
	b, err := proto.Marshal(m)
	if err != nil {
		panic(err)
	}
	s.mu.Lock()
	if !s.attached {
		s.mu.Unlock()
		return
	}
	s.out = append(s.out, b)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SetViewport sizes the page.
func (s *Socket) SetViewport(vp *nodev1.BrowserViewport) {
	s.send(&nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_Viewport{Viewport: vp}})
}

// Nav goes back, forward, reloads or goes to a URL.
func (s *Socket) Nav(kind nodev1.BrowserNavKind, url string) {
	s.send(&nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_Nav{Nav: &nodev1.BrowserNavAction{Kind: kind, Url: url}}})
}

// Mouse sends a pointer's move, press, release or wheel, at a point of the page.
func (s *Socket) Mouse(in *nodev1.BrowserMouseInput) {
	s.send(&nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_Mouse{Mouse: in}})
}

// Key sends a key's press or release.
func (s *Socket) Key(in *nodev1.BrowserKeyInput) {
	s.send(&nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_Key{Key: in}})
}

// InsertText types text into what has the focus in the page.
func (s *Socket) InsertText(text string) {
	s.send(&nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_InsertText{InsertText: text}})
}

// HitTest asks what element is at a point of the page.
func (s *Socket) HitTest(x, y float32) {
	s.send(&nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_HitTest{HitTest: &nodev1.BrowserRect{X: x, Y: y}}})
}

// FrameAck tells the node a frame was taken, for it to send the next.
func (s *Socket) FrameAck(seq uint32) {
	s.send(&nodev1.AttachTabRequest{Kind: &nodev1.AttachTabRequest_FrameAck{FrameAck: seq}})
}

// Close detaches for good.
func (s *Socket) Close() { s.cancel() }
