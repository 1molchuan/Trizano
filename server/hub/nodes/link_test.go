package nodes

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"golang.org/x/net/http2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

type fakeSystem struct {
	nodev1connect.UnimplementedSystemServiceHandler
}

func (fakeSystem) GetInfo(context.Context, *nodev1.GetInfoRequest) (*nodev1.GetInfoResponse, error) {
	return &nodev1.GetInfoResponse{Info: &nodev1.NodeInfo{Build: "b"}}, nil
}

type fakeEvents struct{}

func (fakeEvents) Watch(ctx context.Context, _ *nodev1.WatchRequest, stream nodev1connect.EventServiceWatchServerStream) error {
	if err := stream.Send(&nodev1.WatchResponse{Event: &nodev1.Event{Seq: 1, Kind: &nodev1.Event_Hello{Hello: &nodev1.Hello{Boot: "b"}}}}); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

// holeDialer connects to an in-process node over links that can go silent:
// once frozen, a link delivers nothing either way and stays open, as when the
// network under ssh goes away.
type holeDialer struct {
	handler http.Handler

	mu     sync.Mutex
	dials  int
	resets int
	freeze func()
}

func (d *holeDialer) Transport() string { return "hole" }

func (d *holeDialer) Reset() {
	d.mu.Lock()
	d.resets++
	d.mu.Unlock()
}

func (d *holeDialer) Dial(context.Context, func(string)) (*Link, error) {
	hubEnd, a := net.Pipe()
	b, nodeEnd := net.Pipe()
	frozen := make(chan struct{})
	go relay(a, b, frozen)
	go relay(b, a, frozen)
	go (&http2.Server{}).ServeConn(nodeEnd, &http2.ServeConnOpts{Handler: d.handler})
	d.mu.Lock()
	d.dials++
	d.freeze = sync.OnceFunc(func() { close(frozen) })
	d.mu.Unlock()
	return &Link{Conn: hubEnd, Build: "b"}, nil
}

func (d *holeDialer) counts() (dials, resets int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dials, d.resets
}

// relay copies src to dst until frozen, then stops reading and writing.
func relay(dst, src net.Conn, frozen <-chan struct{}) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if err != nil {
			return
		}
		select {
		case <-frozen:
			return
		default:
		}
		if _, err := dst.Write(buf[:n]); err != nil {
			return
		}
	}
}

// A link that goes silent is given up within the ping timeouts: requests on
// it fail rather than hang, and the hub resets the dialer and dials again.
func TestSilentLinkIsDropped(t *testing.T) {
	linkIdle, linkTimeout = 100*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { linkIdle, linkTimeout = 10*time.Second, 5*time.Second })

	server := connect.NewServer()
	nodev1connect.RegisterSystemServiceHandler(server, fakeSystem{})
	nodev1connect.RegisterEventServiceHandler(server, fakeEvents{})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	d := &holeDialer{handler: mux}

	r := NewRegistry(func(*hubv1.Event) {}, nil)
	r.Add(t.Context(), "n", "n", d)
	t.Cleanup(r.Close)
	n := r.nodes["n"]
	waitUntil(t, "online", n.online)

	d.mu.Lock()
	d.freeze()
	d.mu.Unlock()
	start := time.Now()
	client, err := r.Client("n")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err := nodev1connect.NewSystemServiceClient(client).GetInfo(ctx, &nodev1.GetInfoRequest{}); err == nil {
		t.Fatal("a request over a silent link succeeded")
	}
	if waited := time.Since(start); waited > 3*time.Second {
		t.Errorf("the request failed after %v", waited)
	}
	waitUntil(t, "a second dial", func() bool {
		dials, resets := d.counts()
		return dials >= 2 && resets >= 1
	})
	waitUntil(t, "online again", n.online)
}

// A link that worked is dialed again at once each time it is lost, however
// often it is: the wait grows only for links that do not come up.
func TestWorkingLinkIsRedialedAtOnce(t *testing.T) {
	linkIdle, linkTimeout = 50*time.Millisecond, 50*time.Millisecond
	heldFor, redialAfter = 0, 20*time.Millisecond
	t.Cleanup(func() {
		linkIdle, linkTimeout = 10*time.Second, 5*time.Second
		heldFor, redialAfter = 5*time.Second, minBackoff
	})

	server := connect.NewServer()
	nodev1connect.RegisterSystemServiceHandler(server, fakeSystem{})
	nodev1connect.RegisterEventServiceHandler(server, fakeEvents{})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	d := &holeDialer{handler: mux}

	r := NewRegistry(func(*hubv1.Event) {}, nil)
	r.Add(t.Context(), "n", "n", d)
	t.Cleanup(r.Close)
	n := r.nodes["n"]
	waitUntil(t, "online", n.online)

	// Waits that doubled would have the eighth loss wait over two seconds.
	for range 8 {
		before, _ := d.counts()
		d.mu.Lock()
		d.freeze()
		d.mu.Unlock()
		lost := time.Now()
		waitUntil(t, "the next dial", func() bool {
			dials, _ := d.counts()
			return dials > before
		})
		if waited := time.Since(lost); waited > 1500*time.Millisecond {
			t.Fatalf("dialed again %v after the link was lost", waited)
		}
		waitUntil(t, "online again", n.online)
	}
}

type bigSessions struct {
	nodev1connect.UnimplementedSessionServiceHandler
}

// ListSessions answers with more than the 4 MiB a client takes by default.
func (bigSessions) ListSessions(context.Context, *nodev1.ListSessionsRequest) (*nodev1.ListSessionsResponse, error) {
	return &nodev1.ListSessionsResponse{Sessions: []*nodev1.Session{{Name: "sessions/s1", Title: strings.Repeat("x", 5<<20)}}}, nil
}

// The hub's clients of a node take answers of any size: the notifications,
// the delegations across nodes and the check before replacing a node's
// build list its sessions, which outgrow 4 MiB.
func TestNodeClientTakesLargeAnswers(t *testing.T) {
	server := connect.NewServer()
	nodev1connect.RegisterSystemServiceHandler(server, fakeSystem{})
	nodev1connect.RegisterEventServiceHandler(server, fakeEvents{})
	nodev1connect.RegisterSessionServiceHandler(server, bigSessions{})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	r := NewRegistry(func(*hubv1.Event) {}, nil)
	r.Add(t.Context(), "n", "n", &holeDialer{handler: mux})
	t.Cleanup(r.Close)
	waitUntil(t, "online", r.nodes["n"].online)

	client, err := r.Client("n")
	if err != nil {
		t.Fatal(err)
	}
	res, err := nodev1connect.NewSessionServiceClient(client).ListSessions(t.Context(), &nodev1.ListSessionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(res.Sessions[0].Title); got != 5<<20 {
		t.Errorf("title of %d bytes", got)
	}
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}
