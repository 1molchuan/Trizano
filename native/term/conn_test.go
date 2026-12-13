package term

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The tests wait out settleQuiet: 200 ms, well over the gaps of the output
// they send as going on.
func init() { settleQuiet = 200 * time.Millisecond }

// hub is a hub's bridge of AttachTerminal that the test answers and closes:
// each WebSocket opened comes on conns.
type hub struct {
	url   string
	conns chan *peer
}

// peer is the hub's side of one WebSocket, with what the Conn sent on it.
type peer struct {
	ws   *websocket.Conn
	mu   sync.Mutex
	sent []string
}

func newHub(t *testing.T) *hub {
	h := &hub{conns: make(chan *peer, 8)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		p := &peer{ws: ws}
		h.conns <- p
		for {
			_, data, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			req := new(nodev1.AttachTerminalRequest)
			proto.Unmarshal(data, req)
			p.mu.Lock()
			switch k := req.Kind.(type) {
			case *nodev1.AttachTerminalRequest_Input:
				p.sent = append(p.sent, "input:"+string(k.Input))
			case *nodev1.AttachTerminalRequest_Start:
				p.sent = append(p.sent, "start")
			}
			p.mu.Unlock()
		}
	}))
	t.Cleanup(srv.Close)
	h.url = "ws" + strings.TrimPrefix(srv.URL, "http")
	return h
}

func (h *hub) dial(ctx context.Context) (*websocket.Conn, error) {
	ws, _, err := websocket.Dial(ctx, h.url, nil)
	return ws, err
}

// next is the WebSocket the Conn opens next.
func (h *hub) next(t *testing.T) *peer {
	select {
	case p := <-h.conns:
		return p
	case <-time.After(5 * time.Second):
		t.Fatal("no WebSocket opened")
		return nil
	}
}

func (p *peer) answer(res *nodev1.AttachTerminalResponse) {
	b, _ := proto.Marshal(res)
	p.ws.Write(context.Background(), websocket.MessageBinary, b)
}

// got waits for the frames the Conn sent to be want.
func (p *peer) got(t *testing.T, want ...string) {
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		p.mu.Lock()
		sent := slices.Clone(p.sent)
		p.mu.Unlock()
		if slices.Equal(sent, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("sent %q, want %q", sent, want)
		}
	}
}

// statuses records the statuses told.
type statuses struct {
	mu   sync.Mutex
	list []Status
}

func (s *statuses) tell(st Status) { s.mu.Lock(); s.list = append(s.list, st); s.mu.Unlock() }

func (s *statuses) wait(t *testing.T, want ...StatusKind) []Status {
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		list := slices.Clone(s.list)
		s.mu.Unlock()
		var kinds []StatusKind
		for _, st := range list {
			kinds = append(kinds, st.Kind)
		}
		if slices.Equal(kinds, want) {
			return list
		}
		if time.Now().After(deadline) {
			t.Fatalf("statuses %v, want %v", kinds, want)
		}
	}
}

// discard is an emulator's input queue that takes nothing back.
type discard struct{}

func (discard) Send([]byte) {}

func snapshot(s string) *nodev1.AttachTerminalResponse {
	return &nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Snapshot{Snapshot: []byte(s)}}
}

// socket.test.ts: connects once the screen is ready, and sends what was
// typed before right after the start.
func TestConnectsOnceSized(t *testing.T) {
	h := newHub(t)
	c := New("terminals/t1", h.dial, func(Status) {}, func() {})
	defer c.Close()
	c.Write([]byte("npm test\r"))
	select {
	case <-h.conns:
		t.Fatal("attached before the screen had its size")
	case <-time.After(100 * time.Millisecond):
	}
	c.Resize(100, 30)
	c.Write([]byte("ls\r"))
	p := h.next(t)
	c.Write([]byte("pwd\r"))
	p.got(t, "start", "input:npm test\r", "input:ls\r", "input:pwd\r")
}

// socket.test.ts: reattaches after a drop, keeping input for the new
// connection.
func TestReattachesAfterDrop(t *testing.T) {
	h := newHub(t)
	var st statuses
	c := New("terminals/t1", h.dial, st.tell, func() {})
	defer c.Close()
	c.Resize(80, 24)
	p := h.next(t)
	p.answer(snapshot(""))
	st.wait(t, Connecting, Attached)
	p.ws.CloseNow()
	st.wait(t, Connecting, Attached, Reconnecting, Reconnecting)
	c.Write([]byte("echo hi\r"))
	h.next(t).got(t, "start", "input:echo hi\r")
}

// socket.test.ts: stops when the hub closes it for good, and says why.
func TestStopsWhenClosedForGood(t *testing.T) {
	h := newHub(t)
	var st statuses
	c := New("terminals/gone", h.dial, st.tell, func() {})
	defer c.Close()
	c.Term = discard{}
	c.Resize(80, 24)
	h.next(t).ws.Close(4404, "terminals/gone not found")
	if got := st.wait(t, Connecting, Closed); got[1].Reason != "terminals/gone not found" {
		t.Errorf("closed for %q", got[1].Reason)
	}
	if _, err := c.Read(make([]byte, 16)); err != io.EOF {
		t.Errorf("read %v after the end", err)
	}
	select {
	case <-h.conns:
		t.Error("attached again after a close for good")
	case <-time.After(2 * minBackoff):
	}
}

// socket.test.ts: neither reconnects nor writes once closed.
func TestClosedStaysClosed(t *testing.T) {
	h := newHub(t)
	c := New("terminals/t1", h.dial, func(Status) {}, func() {})
	c.Term = discard{}
	c.Resize(80, 24)
	p := h.next(t)
	p.ws.CloseNow()
	c.Close()
	select {
	case <-h.conns:
		t.Error("attached again after Close")
	case <-time.After(2 * minBackoff):
	}
	if _, err := c.Read(make([]byte, 16)); err != io.EOF {
		t.Errorf("read %v after Close", err)
	}
}

// socket.test.ts: tells permanent closes from passing ones.
func TestClosedForGood(t *testing.T) {
	for code, want := range map[websocket.StatusCode]bool{1000: true, 4404: true, 4401: true, 1006: false, 1011: false} {
		if ClosedForGood(code) != want {
			t.Errorf("ClosedForGood(%d) = %v", code, !want)
		}
	}
}

func output(s string) *nodev1.AttachTerminalResponse {
	return &nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Output{Output: []byte(s)}}
}

// attached is a Conn whose emulator reads everything and counts the
// commands told settled, and the hub's side of it.
func attached(t *testing.T) (*Conn, *peer, *atomic.Int32) {
	h := newHub(t)
	settled := new(atomic.Int32)
	c := New("terminals/t1", h.dial, func(Status) {}, func() { settled.Add(1) })
	t.Cleanup(func() { c.Close() })
	c.Term = discard{}
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := c.Read(buf); err != nil {
				return
			}
		}
	}()
	c.Resize(80, 24)
	p := h.next(t)
	p.answer(snapshot("$ "))
	return c, p, settled
}

// A line typed settles once its output was still for settleQuiet; output
// after it, with nothing typed, settles nothing more.
func TestALineTypedSettlesOnce(t *testing.T) {
	c, p, settled := attached(t)
	c.Write([]byte("git checkout main\r"))
	p.answer(output("Switched to branch 'main'\r\n$ "))
	time.Sleep(settleQuiet / 2)
	if n := settled.Load(); n != 0 {
		t.Fatalf("settled %d times before the output was still", n)
	}
	time.Sleep(3 * settleQuiet)
	if n := settled.Load(); n != 1 {
		t.Fatalf("settled %d times", n)
	}
	p.answer(output("[1]+  Done\r\n$ "))
	time.Sleep(3 * settleQuiet)
	if n := settled.Load(); n != 1 {
		t.Fatalf("settled %d times after output with no line typed", n)
	}
}

// Output that goes on, as a server's that runs, does not settle.
func TestOutputGoingOnDoesNotSettle(t *testing.T) {
	c, p, settled := attached(t)
	c.Write([]byte("npm run dev\r"))
	for range 20 {
		p.answer(output("compiling…\r\n"))
		time.Sleep(settleQuiet / 5)
	}
	if n := settled.Load(); n != 0 {
		t.Fatalf("settled %d times while the output went on", n)
	}
}

// Output with no line typed before, and typing with no Enter, settle
// nothing.
func TestOutputWithNoLineTypedDoesNotSettle(t *testing.T) {
	c, p, settled := attached(t)
	p.answer(output("a message from a job\r\n$ "))
	c.Write([]byte("git sta"))
	p.answer(output("git sta"))
	time.Sleep(3 * settleQuiet)
	if n := settled.Load(); n != 0 {
		t.Fatalf("settled %d times", n)
	}
}
