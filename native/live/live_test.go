package live

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

var key = state.SessionKey{Node: "n1", Session: "s1"}

// fakeHub is a hub of one node, n1, with one session, s1. The test sends
// the events of its Watch.
type fakeHub struct {
	// watches gets the request of each Watch.
	watches chan *hubv1.WatchRequest
	// events are what the open Watch sends; a nil one ends it.
	events chan *hubv1.Event

	mu    sync.Mutex
	view  *nodev1.GetSessionViewResponse
	views int
}

func (h *fakeHub) send(evs ...*hubv1.Event) {
	for _, ev := range evs {
		h.events <- ev
	}
}

func (h *fakeHub) setView(rev uint64, items ...*nodev1.Item) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.view = &nodev1.GetSessionViewResponse{Session: session("first", 1, rev), Items: items}
}

func (h *fakeHub) handler() http.Handler {
	hub, node := connect.NewServer(), connect.NewServer()
	hubv1connect.RegisterEventServiceHandler(hub, hubEvents{h})
	hubv1connect.RegisterNodeServiceHandler(hub, hubNodes{})
	nodev1connect.RegisterSessionServiceHandler(node, nodeSessions{h: h})
	nodev1connect.RegisterWorkspaceServiceHandler(node, nodeWorkspaces{})
	mux, nodeMux := http.NewServeMux(), http.NewServeMux()
	connecthttp.Mount(mux, hub)
	connecthttp.Mount(nodeMux, node)
	mux.Handle("/nodes/n1/", http.StripPrefix("/nodes/n1", nodeMux))
	return mux
}

type hubEvents struct{ h *fakeHub }

func (e hubEvents) Watch(ctx context.Context, req *hubv1.WatchRequest, stream hubv1connect.EventServiceWatchServerStream) error {
	e.h.watches <- req
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-e.h.events:
			if ev == nil {
				return connect.NewError(connect.CodeUnavailable, "cut")
			}
			if err := stream.Send(&hubv1.WatchResponse{Event: ev}); err != nil {
				return err
			}
		}
	}
}

type hubNodes struct {
	hubv1connect.UnimplementedNodeServiceHandler
}

func (hubNodes) ListNodes(context.Context, *hubv1.ListNodesRequest) (*hubv1.ListNodesResponse, error) {
	return &hubv1.ListNodesResponse{Nodes: []*hubv1.Node{{Name: "nodes/n1", Title: "N1"}}}, nil
}

type nodeWorkspaces struct {
	nodev1connect.UnimplementedWorkspaceServiceHandler
}

func (nodeWorkspaces) ListWorkspaces(context.Context, *nodev1.ListWorkspacesRequest) (*nodev1.ListWorkspacesResponse, error) {
	return &nodev1.ListWorkspacesResponse{Workspaces: []*nodev1.Workspace{{Name: "workspaces/w", Title: "w"}}}, nil
}

type nodeSessions struct {
	nodev1connect.UnimplementedSessionServiceHandler
	h *fakeHub
}

func (nodeSessions) ListSessions(context.Context, *nodev1.ListSessionsRequest) (*nodev1.ListSessionsResponse, error) {
	return &nodev1.ListSessionsResponse{Sessions: []*nodev1.Session{session("first", 1, 5)}}, nil
}

func (s nodeSessions) GetSessionView(context.Context, *nodev1.GetSessionViewRequest) (*nodev1.GetSessionViewResponse, error) {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	s.h.views++
	return s.h.view, nil
}

func (nodeSessions) SendMessage(context.Context, *nodev1.SendMessageRequest) (*nodev1.SendMessageResponse, error) {
	return nil, connect.NewError(connect.CodePermissionDenied, "no")
}

func session(title string, updated int64, rev uint64) *nodev1.Session {
	return &nodev1.Session{Name: "sessions/s1", Workspace: "workspaces/w", Title: title, UpdateTime: &timestamppb.Timestamp{Seconds: updated}, Rev: rev}
}

func entryHello(seq uint64, resumed bool) *hubv1.Event {
	return &hubv1.Event{Seq: seq, Kind: &hubv1.Event_Hello{Hello: &hubv1.Hello{Resumed: resumed, Boot: "hb"}}}
}

func nodeEvent(ev *nodev1.Event) *hubv1.Event {
	return &hubv1.Event{Kind: &hubv1.Event_NodeEvent{NodeEvent: &hubv1.NodeEvent{Node: "nodes/n1", Event: ev}}}
}

func sessionChanged(seq uint64, title string, updated int64) *hubv1.Event {
	return nodeEvent(&nodev1.Event{Seq: seq, Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{Session: session(title, updated, 5)}}})
}

// start follows a fake hub that has said hello, until the model has its
// session.
func start(t *testing.T) (*fakeHub, *ui.Tester, *state.App, state.Actions) {
	h := &fakeHub{watches: make(chan *hubv1.WatchRequest, 4), events: make(chan *hubv1.Event, 16)}
	h.setView(5, item("u1", 1, &nodev1.UserMessage{Text: "hi"}), item("a1", 2, &nodev1.AssistantText{Text: "Hel"}))
	srv := httptest.NewServer(h.handler())
	t.Cleanup(srv.Close)
	var m *state.App
	var act state.Actions
	tt := ui.NewTester(func() {
		m = state.New()
		act = Start(m, &client.Hub{BaseURL: srv.URL, HTTP: srv.Client()})
	}, 400, 300)
	t.Cleanup(tt.Close)
	h.send(entryHello(10, false), nodeEvent(&nodev1.Event{Seq: 100, Kind: &nodev1.Event_Hello{Hello: &nodev1.Hello{Boot: "nb"}}}))
	until(t, tt, func() bool { return held(m) != nil })
	return h, tt, m, act
}

// held is the model's session s1.
func held(m *state.App) *state.Session {
	for _, n := range m.Nodes.Peek() {
		for _, s := range n.Sessions.Peek() {
			if s.Key == key {
				return s
			}
		}
	}
	return nil
}

// until runs frames until ok holds.
func until(t *testing.T, tt *ui.Tester, ok func() bool) {
	t.Helper()
	// Long enough for a reconnect's backoff on a loaded machine.
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
}

func TestFollowsHub(t *testing.T) {
	h, tt, m, act := start(t)
	if m.Stream.Peek() != state.Live || len(m.Nodes.Peek()) != 1 || len(m.Nodes.Peek()[0].Workspaces.Peek()) != 1 {
		t.Fatalf("stream %d, nodes %v", m.Stream.Peek(), m.Nodes.Peek())
	}
	act.Open(key)
	tl := m.Timeline(key)
	until(t, tt, tl.Loaded.Peek)
	if len(tl.Items.Peek()) != 2 {
		t.Fatalf("%d items", len(tl.Items.Peek()))
	}
	reply := tl.Items.Peek()[1]
	h.send(nodeEvent(&nodev1.Event{Seq: 101, Kind: &nodev1.Event_Delta{Delta: &nodev1.ItemDelta{Session: "sessions/s1", Rev: 6, Item: "a1", Text: "lo"}}}))
	until(t, tt, func() bool { return reply.Text.Peek() == "Hello" })
	if tl.Items.Peek()[1] != reply {
		t.Error("the delta replaced the item")
	}
	s := held(m)
	h.send(sessionChanged(102, "renamed", 2))
	until(t, tt, func() bool { return s.Info.Peek().GetTitle() == "renamed" })
	if held(m) != s {
		t.Error("the update replaced the session")
	}
}

func TestGapReloadsSession(t *testing.T) {
	h, tt, m, act := start(t)
	act.Open(key)
	tl := m.Timeline(key)
	until(t, tt, tl.Loaded.Peek)
	want := []*nodev1.Item{
		item("u1", 1, &nodev1.UserMessage{Text: "hi"}),
		item("a1", 2, &nodev1.AssistantText{Text: "Hello"}),
		item("k1", 3, &nodev1.ToolCall{Output: "ok"}),
	}
	h.setView(8, want...)
	h.send(nodeEvent(&nodev1.Event{Seq: 101, Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{Session: "sessions/s1", Rev: 8, Upsert: want[2:]}}}))
	until(t, tt, func() bool { return tl.Rev == 8 })
	h.mu.Lock()
	views := h.views
	h.mu.Unlock()
	got := tl.Items.Peek()
	if views != 2 || len(got) != len(want) {
		t.Fatalf("%d views, %d items", views, len(got))
	}
	for i, it := range got {
		if !proto.Equal(it.Value.Peek(), want[i]) || it.Text.Peek() != state.StreamedText(want[i]) {
			t.Errorf("item %d: %v, text %q", i, it.Value.Peek(), it.Text.Peek())
		}
	}
}

func TestReconnects(t *testing.T) {
	h, tt, m, _ := start(t)
	h.send(sessionChanged(101, "renamed", 2), &hubv1.Event{Seq: 11, Kind: &hubv1.Event_Node{Node: &hubv1.NodeChanged{Node: &hubv1.Node{Name: "nodes/n1", Title: "N1 renamed"}}}})
	until(t, tt, func() bool { return m.Nodes.Peek()[0].Info.Peek().GetTitle() == "N1 renamed" })
	h.send(nil)
	until(t, tt, func() bool { return m.Stream.Peek() == state.Reconnecting })
	h.send(entryHello(11, true))
	until(t, tt, func() bool { return m.Stream.Peek() == state.Live })
	first, again := <-h.watches, <-h.watches
	if first.GetEntry() != nil || len(first.GetNodes()) != 0 {
		t.Errorf("first watch from %v", first)
	}
	if !proto.Equal(again, &hubv1.WatchRequest{
		Entry:      &hubv1.Cursor{Boot: "hb", Seq: 11},
		Nodes:      map[string]*hubv1.Cursor{"nodes/n1": {Boot: "nb", Seq: 101}},
		BriefTools: true,
	}) {
		t.Errorf("watched again from %v", again)
	}
}

func TestSendReportsError(t *testing.T) {
	_, tt, m, act := start(t)
	act.Send(key, "hi")
	until(t, tt, func() bool { return m.Failure.Peek() != nil })
	if connect.CodeOf(m.Failure.Peek()) != connect.CodePermissionDenied {
		t.Errorf("failure %v", m.Failure.Peek())
	}
}
