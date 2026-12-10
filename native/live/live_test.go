package live

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

// fakeHub is a hub of one node, n1, of version v0.9.0, with sessions s1 to
// s9, a terminal, a task, settings and the limits of one agent. The test
// sends the events of its Watch. It lacks the hub's UsageService and the
// node's GitService.
type fakeHub struct {
	// watches gets the request of each Watch.
	watches chan *hubv1.WatchRequest
	// events are what the open Watch sends; a nil one ends it.
	events chan *hubv1.Event

	mu sync.Mutex
	// view is s1's; the other sessions' hold a message.
	view *nodev1.GetSessionViewResponse
	// views counts the views asked for, by session name.
	views map[string]int
	// What the entry's reload answers.
	pairings []*hubv1.Pairing
	channels []*hubv1.NotifyChannel
	update   *hubv1.HubUpdate
	// entries are the roster's.
	entries []*hubv1.Entry
	// summary is the running task's, and tasksErr what listing the tasks
	// fails with.
	summary  string
	tasksErr error
	// ended are tasks that ended long ago, which a list of the active tasks
	// leaves out unless the node is old: older than active_only.
	ended []*nodev1.Task
	old   bool
	// taskLists are the requests of ListTasks.
	taskLists []*nodev1.ListTasksRequest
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

func (h *fakeHub) viewsOf(session string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.views["sessions/"+session]
}

func (h *fakeHub) handler() http.Handler {
	hub, node := connect.NewServer(), connect.NewServer()
	hubv1connect.RegisterEventServiceHandler(hub, hubEvents{h})
	hubv1connect.RegisterNodeServiceHandler(hub, hubNodes{})
	hubv1connect.RegisterDeviceServiceHandler(hub, hubDevices{h: h})
	hubv1connect.RegisterNotifyServiceHandler(hub, hubNotify{h: h})
	hubv1connect.RegisterAuthServiceHandler(hub, hubAuth{})
	hubv1connect.RegisterHubServiceHandler(hub, hubUpdates{h: h})
	nodev1connect.RegisterSessionServiceHandler(node, nodeSessions{h: h})
	nodev1connect.RegisterWorkspaceServiceHandler(node, nodeWorkspaces{})
	nodev1connect.RegisterAgentServiceHandler(node, nodeAgents{})
	nodev1connect.RegisterTerminalServiceHandler(node, nodeTerminals{})
	nodev1connect.RegisterBrowserServiceHandler(node, nodeBrowser{})
	nodev1connect.RegisterSystemServiceHandler(node, nodeSystem{})
	nodev1connect.RegisterUsageServiceHandler(node, nodeUsage{})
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
	return &hubv1.ListNodesResponse{Nodes: []*hubv1.Node{{Name: "nodes/n1", Title: "N1", Info: &nodev1.NodeInfo{Version: "v0.9.0"}}}}, nil
}

func (hubNodes) ListNodeEnrollments(context.Context, *hubv1.ListNodeEnrollmentsRequest) (*hubv1.ListNodeEnrollmentsResponse, error) {
	return &hubv1.ListNodeEnrollmentsResponse{}, nil
}

type hubDevices struct {
	hubv1connect.UnimplementedDeviceServiceHandler
	h *fakeHub
}

func (d hubDevices) ListPairings(context.Context, *hubv1.ListPairingsRequest) (*hubv1.ListPairingsResponse, error) {
	d.h.mu.Lock()
	defer d.h.mu.Unlock()
	return &hubv1.ListPairingsResponse{Pairings: d.h.pairings}, nil
}

func (d hubDevices) ListEntries(context.Context, *hubv1.ListEntriesRequest) (*hubv1.ListEntriesResponse, error) {
	d.h.mu.Lock()
	defer d.h.mu.Unlock()
	return &hubv1.ListEntriesResponse{Entries: d.h.entries}, nil
}

// ListDevices refuses this device, as after a revoke.
func (hubDevices) ListDevices(context.Context, *hubv1.ListDevicesRequest) (*hubv1.ListDevicesResponse, error) {
	return nil, connect.NewError(connect.CodeUnauthenticated, "revoked")
}

type hubNotify struct {
	hubv1connect.UnimplementedNotifyServiceHandler
	h *fakeHub
}

func (n hubNotify) ListChannels(context.Context, *hubv1.ListChannelsRequest) (*hubv1.ListChannelsResponse, error) {
	n.h.mu.Lock()
	defer n.h.mu.Unlock()
	return &hubv1.ListChannelsResponse{Channels: n.h.channels}, nil
}

type hubAuth struct {
	hubv1connect.UnimplementedAuthServiceHandler
}

func (hubAuth) Me(context.Context, *hubv1.MeRequest) (*hubv1.MeResponse, error) {
	return &hubv1.MeResponse{Device: &hubv1.Device{Name: "devices/d1"}}, nil
}

type hubUpdates struct {
	hubv1connect.UnimplementedHubServiceHandler
	h *fakeHub
}

func (u hubUpdates) GetHubUpdate(context.Context, *hubv1.GetHubUpdateRequest) (*hubv1.GetHubUpdateResponse, error) {
	u.h.mu.Lock()
	defer u.h.mu.Unlock()
	return &hubv1.GetHubUpdateResponse{Update: u.h.update}, nil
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
	res := &nodev1.ListSessionsResponse{Sessions: []*nodev1.Session{session("first", 1, 5)}}
	for i := 2; i <= 9; i++ {
		res.Sessions = append(res.Sessions, other(fmt.Sprintf("s%d", i)))
	}
	return res, nil
}

func (s nodeSessions) GetSessionView(_ context.Context, req *nodev1.GetSessionViewRequest) (*nodev1.GetSessionViewResponse, error) {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	s.h.views[req.GetName()]++
	if req.GetName() == "sessions/s1" {
		return s.h.view, nil
	}
	return &nodev1.GetSessionViewResponse{Session: other(req.GetName()[len("sessions/"):]), Items: []*nodev1.Item{item("u", 1, &nodev1.UserMessage{Text: "hi"})}}, nil
}

func (s nodeSessions) ListTasks(_ context.Context, req *nodev1.ListTasksRequest) (*nodev1.ListTasksResponse, error) {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	s.h.taskLists = append(s.h.taskLists, req)
	if s.h.tasksErr != nil {
		return nil, s.h.tasksErr
	}
	res := &nodev1.ListTasksResponse{}
	for _, t := range append([]*nodev1.Task{{Name: "sessions/s1/tasks/k1", State: nodev1.TaskState_TASK_STATE_RUNNING, Summary: s.h.summary}}, s.h.ended...) {
		if strings.HasPrefix(t.GetName(), req.GetSession()) && (!req.GetActiveOnly() || s.h.old || t.GetState() == nodev1.TaskState_TASK_STATE_RUNNING) {
			res.Tasks = append(res.Tasks, t)
		}
	}
	return res, nil
}

// listsOf counts the ListTasks requests of a session.
func (h *fakeHub) listsOf(session string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, req := range h.taskLists {
		if req.GetSession() == "sessions/"+session {
			n++
		}
	}
	return n
}

func (nodeSessions) SendMessage(context.Context, *nodev1.SendMessageRequest) (*nodev1.SendMessageResponse, error) {
	return nil, connect.NewError(connect.CodePermissionDenied, "no")
}

type nodeAgents struct {
	nodev1connect.UnimplementedAgentServiceHandler
}

func (nodeAgents) ListAgents(context.Context, *nodev1.ListAgentsRequest) (*nodev1.ListAgentsResponse, error) {
	return &nodev1.ListAgentsResponse{Agents: []*nodev1.Agent{{Id: "claude"}}}, nil
}

type nodeTerminals struct {
	nodev1connect.UnimplementedTerminalServiceHandler
}

func (nodeTerminals) ListTerminals(context.Context, *nodev1.ListTerminalsRequest) (*nodev1.ListTerminalsResponse, error) {
	return &nodev1.ListTerminalsResponse{Terminals: []*nodev1.Terminal{{Name: "terminals/t1", Title: "zsh"}}}, nil
}

type nodeBrowser struct {
	nodev1connect.UnimplementedBrowserServiceHandler
}

func (nodeBrowser) ListTabs(context.Context, *nodev1.ListTabsRequest) (*nodev1.ListTabsResponse, error) {
	return &nodev1.ListTabsResponse{}, nil
}

type nodeSystem struct {
	nodev1connect.UnimplementedSystemServiceHandler
}

func (nodeSystem) GetSettings(context.Context, *nodev1.GetSettingsRequest) (*nodev1.GetSettingsResponse, error) {
	return &nodev1.GetSettingsResponse{Settings: &nodev1.NodeSettings{TitleInstructions: "短一点"}}, nil
}

type nodeUsage struct {
	nodev1connect.UnimplementedUsageServiceHandler
}

func (nodeUsage) GetRateLimits(context.Context, *nodev1.GetRateLimitsRequest) (*nodev1.GetRateLimitsResponse, error) {
	return &nodev1.GetRateLimitsResponse{Agents: []*nodev1.AgentRateLimits{{Agent: "claude", Plan: "Max"}}}, nil
}

func session(title string, updated int64, rev uint64) *nodev1.Session {
	return &nodev1.Session{Name: "sessions/s1", Workspace: "workspaces/w", Title: title, UpdateTime: &timestamppb.Timestamp{Seconds: updated}, Rev: rev}
}

// other is a session other than s1.
func other(id string) *nodev1.Session {
	return &nodev1.Session{Name: "sessions/" + id, Workspace: "workspaces/w", Title: id, UpdateTime: &timestamppb.Timestamp{Seconds: 1}, Rev: 1}
}

func entryHello(seq uint64, resumed bool) *hubv1.Event {
	return &hubv1.Event{Seq: seq, Kind: &hubv1.Event_Hello{Hello: &hubv1.Hello{Resumed: resumed, Boot: "hb"}}}
}

func nodeEvent(ev *nodev1.Event) *hubv1.Event {
	return &hubv1.Event{Kind: &hubv1.Event_NodeEvent{NodeEvent: &hubv1.NodeEvent{Node: "nodes/n1", Event: ev}}}
}

func nodeHello(seq uint64, resumed bool) *hubv1.Event {
	return nodeEvent(&nodev1.Event{Seq: seq, Kind: &nodev1.Event_Hello{Hello: &nodev1.Hello{Resumed: resumed, Boot: "nb"}}})
}

func sessionChanged(seq uint64, title string, updated int64) *hubv1.Event {
	return nodeEvent(&nodev1.Event{Seq: seq, Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{Session: session(title, updated, 5)}}})
}

// start follows a fake hub that has said hello, until the model has its
// session. view runs in the window, after Start.
func start(t *testing.T, view ...func(state.Actions)) (*fakeHub, *ui.Tester, *state.App, state.Actions) {
	return startWith(t, func(url string, c *http.Client) *client.Hub { return &client.Hub{BaseURL: url, HTTP: c} }, view...)
}

// startWith is start with the hub the window follows made by open, of the
// fake hub's address and a client for it.
func startWith(t *testing.T, open func(string, *http.Client) *client.Hub, view ...func(state.Actions)) (*fakeHub, *ui.Tester, *state.App, state.Actions) {
	h := &fakeHub{
		watches: make(chan *hubv1.WatchRequest, 4), events: make(chan *hubv1.Event, 16), views: map[string]int{},
		pairings: []*hubv1.Pairing{{Pairing: "p0"}}, channels: []*hubv1.NotifyChannel{{Name: "channels/c0"}},
		update: &hubv1.HubUpdate{CurrentVersion: "0.12.0"},
	}
	h.setView(5, item("u1", 1, &nodev1.UserMessage{Text: "hi"}), item("a1", 2, &nodev1.AssistantText{Text: "Hel"}))
	srv := httptest.NewServer(h.handler())
	t.Cleanup(srv.Close)
	var m *state.App
	var act state.Actions
	tt := ui.NewTester(func() {
		m = state.New()
		act = Start(m, open(srv.URL, srv.Client()))
		for _, v := range view {
			v(act)
		}
	}, 400, 300)
	t.Cleanup(tt.Close)
	h.send(entryHello(10, false), nodeHello(100, false))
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

// settle runs frames for a while, for what was posted to have run.
func settle(tt *ui.Tester) {
	for range 50 {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
}

func TestFollowsHub(t *testing.T) {
	h, tt, m, act := start(t)
	if m.Stream.Peek() != state.Live || len(m.Nodes.Peek()) != 1 || len(m.Nodes.Peek()[0].Workspaces.Peek()) != 1 {
		t.Fatalf("stream %d, nodes %v", m.Stream.Peek(), m.Nodes.Peek())
	}
	act.Watch(key)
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
	act.Watch(key)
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
	got := tl.Items.Peek()
	if views := h.viewsOf("s1"); views != 2 || len(got) != len(want) {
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

func TestFollowsNodeExtras(t *testing.T) {
	h, tt, m, _ := start(t)
	n := m.Nodes.Peek()[0]
	if len(n.Agents.Peek()) != 1 || len(n.Terminals.Peek()) != 1 || len(n.Tasks.Peek()) != 1 ||
		n.Settings.Peek().GetTitleInstructions() != "短一点" || n.RateLimits.Peek()["claude"].GetPlan() != "Max" {
		t.Fatalf("agents %v, terminals %v, tasks %v, settings %v, limits %v", n.Agents.Peek(), n.Terminals.Peek(), n.Tasks.Peek(), n.Settings.Peek(), n.RateLimits.Peek())
	}
	term, task := n.Terminals.Peek()[0], n.Tasks.Peek()[0]
	h.send(
		nodeEvent(&nodev1.Event{Seq: 101, Kind: &nodev1.Event_Agents{Agents: &nodev1.AgentsChanged{Agents: []*nodev1.Agent{{Id: "claude"}, {Id: "codex"}}}}}),
		nodeEvent(&nodev1.Event{Seq: 102, Kind: &nodev1.Event_Terminal{Terminal: &nodev1.TerminalChanged{Terminal: &nodev1.Terminal{Name: "terminals/t1", Title: "vim"}}}}),
		nodeEvent(&nodev1.Event{Seq: 103, Kind: &nodev1.Event_Task{Task: &nodev1.TaskChanged{Task: &nodev1.Task{Name: "sessions/s1/tasks/k1", State: nodev1.TaskState_TASK_STATE_COMPLETED}}}}),
		nodeEvent(&nodev1.Event{Seq: 104, Kind: &nodev1.Event_Settings{Settings: &nodev1.SettingsChanged{Settings: &nodev1.NodeSettings{TitleInstructions: "长一点"}}}}),
		nodeEvent(&nodev1.Event{Seq: 105, Kind: &nodev1.Event_RateLimits{RateLimits: &nodev1.RateLimitsChanged{Limits: &nodev1.AgentRateLimits{Agent: "codex", Plan: "Pro"}}}}),
	)
	until(t, tt, func() bool { return len(n.RateLimits.Peek()) == 2 })
	if m.Nodes.Peek()[0] != n || n.Terminals.Peek()[0] != term || n.Tasks.Peek()[0] != task {
		t.Error("an update replaced the node, the terminal or the task")
	}
	if len(n.Agents.Peek()) != 2 || term.Info.Peek().GetTitle() != "vim" || task.Info.Peek().GetState() != nodev1.TaskState_TASK_STATE_COMPLETED ||
		n.Settings.Peek().GetTitleInstructions() != "长一点" || n.RateLimits.Peek()["claude"].GetPlan() != "Max" || n.RateLimits.Peek()["codex"].GetPlan() != "Pro" {
		t.Errorf("agents %v, terminal %v, task %v, settings %v, limits %v", n.Agents.Peek(), term.Info.Peek(), task.Info.Peek(), n.Settings.Peek(), n.RateLimits.Peek())
	}
}

// A node that ran thousands of tasks lists more of them than the 4 MiB the
// transport takes of a message unless told otherwise: its reload takes them.
func TestReloadTakesLargeLists(t *testing.T) {
	h, tt, m, _ := start(t)
	h.mu.Lock()
	h.summary = strings.Repeat("x", 5<<20)
	h.mu.Unlock()
	h.send(nodeHello(200, false))
	n := m.Nodes.Peek()[0]
	until(t, tt, func() bool {
		return len(n.Tasks.Peek()[0].Info.Peek().GetSummary()) == 5<<20 || m.Failure.Peek() != nil
	})
	if err := m.Failure.Peek(); err != nil {
		t.Fatalf("the reload failed: %v", err)
	}
}

// A node whose state cannot be loaded says why until it is: RetryNodes
// watches anew, and the node's hello loads it though it replays its events.
func TestNodeThatFailedToLoadLoadsOnRetry(t *testing.T) {
	h, tt, m, act := start(t)
	n := m.Nodes.Peek()[0]
	h.mu.Lock()
	h.tasksErr = connect.NewError(connect.CodeInternal, "boom")
	h.mu.Unlock()
	h.send(nodeHello(200, false))
	until(t, tt, func() bool { return n.LoadError.Peek() != nil })
	if connect.CodeOf(m.Failure.Peek()) != connect.CodeInternal {
		t.Errorf("reported %v", m.Failure.Peek())
	}
	h.mu.Lock()
	h.tasksErr, h.summary = nil, "loaded"
	h.mu.Unlock()
	act.RetryNodes()
	<-h.watches
	<-h.watches
	h.send(entryHello(11, true), nodeHello(201, true))
	until(t, tt, func() bool { return n.LoadError.Peek() == nil })
	if got := n.Tasks.Peek()[0].Info.Peek().GetSummary(); got != "loaded" || m.Stream.Peek() != state.Live {
		t.Errorf("the task says %q, the stream is %v", got, m.Stream.Peek())
	}
}

func TestFollowsEntryExtras(t *testing.T) {
	h, tt, m, _ := start(t)
	if m.Pairings.Peek()[0].GetPairing() != "p0" || m.NotifyChannels.Peek()[0].GetName() != "channels/c0" || m.HubUpdate.Peek().GetCurrentVersion() != "0.12.0" {
		t.Fatalf("pairings %v, channels %v, update %v", m.Pairings.Peek(), m.NotifyChannels.Peek(), m.HubUpdate.Peek())
	}
	h.send(
		&hubv1.Event{Seq: 11, Kind: &hubv1.Event_Pairings{Pairings: &hubv1.PairingsChanged{Pairings: []*hubv1.Pairing{{Pairing: "p1"}}}}},
		&hubv1.Event{Seq: 12, Kind: &hubv1.Event_NotifyChannels{NotifyChannels: &hubv1.NotifyChannelsChanged{Channels: []*hubv1.NotifyChannel{{Name: "channels/c1"}}}}},
		&hubv1.Event{Seq: 13, Kind: &hubv1.Event_HubUpdate{HubUpdate: &hubv1.HubUpdateChanged{Update: &hubv1.HubUpdate{CurrentVersion: "0.12.0", AvailableVersion: "0.13.0"}}}},
	)
	until(t, tt, func() bool { return m.HubUpdate.Peek().GetAvailableVersion() == "0.13.0" })
	if m.Pairings.Peek()[0].GetPairing() != "p1" || m.NotifyChannels.Peek()[0].GetName() != "channels/c1" {
		t.Errorf("pairings %v, channels %v", m.Pairings.Peek(), m.NotifyChannels.Peek())
	}
	h.mu.Lock()
	h.pairings, h.channels, h.update = []*hubv1.Pairing{{Pairing: "p2"}}, []*hubv1.NotifyChannel{{Name: "channels/c2"}}, &hubv1.HubUpdate{CurrentVersion: "0.13.0"}
	h.mu.Unlock()
	h.send(nil, entryHello(20, false))
	until(t, tt, func() bool { return m.HubUpdate.Peek().GetCurrentVersion() == "0.13.0" })
	if m.Pairings.Peek()[0].GetPairing() != "p2" || m.NotifyChannels.Peek()[0].GetName() != "channels/c2" {
		t.Errorf("reloaded pairings %v, channels %v", m.Pairings.Peek(), m.NotifyChannels.Peek())
	}
}

func TestDoReportsAndCompletes(t *testing.T) {
	var sc, inner state.Scope
	var shown *ui.Signal[bool]
	_, tt, m, act := start(t, func(act state.Actions) {
		sc = act.Scope()
		shown = ui.NewSignal(true)
		ui.Show(shown.Get, func() { inner = act.Scope() })
	})
	list := func(ctx context.Context) error {
		_, err := act.Node("n1").Sessions.ListSessions(ctx, &nodev1.ListSessionsRequest{})
		return err
	}
	refused := func(ctx context.Context) error {
		_, err := act.Node("n1").Sessions.SendMessage(ctx, &nodev1.SendMessageRequest{Session: "sessions/s1"})
		return err
	}

	calls, failed := 0, error(nil)
	sc.Do(list, func(err error) { calls++; failed = err })
	until(t, tt, func() bool { return calls > 0 })
	settle(tt)
	if calls != 1 || failed != nil {
		t.Errorf("done called %d times, with %v", calls, failed)
	}

	sc.Do(refused, func(err error) { failed = err })
	until(t, tt, func() bool { return failed != nil })
	if connect.CodeOf(failed) != connect.CodePermissionDenied || m.Failure.Peek() != nil {
		t.Errorf("done got %v, failure %v", failed, m.Failure.Peek())
	}

	sc.Do(refused, nil)
	until(t, tt, func() bool { return m.Failure.Peek() != nil })
	if connect.CodeOf(m.Failure.Peek()) != connect.CodePermissionDenied {
		t.Errorf("failure %v", m.Failure.Peek())
	}

	// What returns after its component went, or after it was cancelled,
	// is not told.
	gone := false
	proceed, ended := make(chan struct{}), make(chan error, 2)
	wait := func(ctx context.Context) error {
		<-proceed
		ended <- ctx.Err()
		return nil
	}
	inner.Do(wait, func(error) { gone = true })
	cancel := sc.Do(wait, func(error) { gone = true })
	shown.Set(false)
	tt.Frame()
	cancel()
	close(proceed)
	if a, b := <-ended, <-ended; !errors.Is(a, context.Canceled) || !errors.Is(b, context.Canceled) {
		t.Errorf("contexts %v, %v", a, b)
	}
	settle(tt)
	if gone {
		t.Error("done ran after its component went or it was cancelled")
	}
}

func TestUnauthenticatedSignsOut(t *testing.T) {
	var sc state.Scope
	_, tt, m, act := start(t, func(act state.Actions) { sc = act.Scope() })
	act.Watch(key)
	tl := m.Timeline(key)
	until(t, tt, tl.Loaded.Peek)
	sc.Do(func(ctx context.Context) error {
		_, err := act.Hub().Devices.ListDevices(ctx, &hubv1.ListDevicesRequest{})
		return err
	}, nil)
	until(t, tt, func() bool { return !m.SignedIn.Peek() })
	if len(m.Nodes.Peek()) != 0 || m.Me.Peek() != nil || len(m.Pairings.Peek()) != 0 || m.HubUpdate.Peek() != nil ||
		tl.Loaded.Peek() || len(tl.Items.Peek()) != 0 || m.Stream.Peek() != state.Connecting || m.Epoch.Peek() != 1 {
		t.Errorf("nodes %v, me %v, pairings %v, update %v, timeline loaded %v, stream %d, epoch %d",
			m.Nodes.Peek(), m.Me.Peek(), m.Pairings.Peek(), m.HubUpdate.Peek(), tl.Loaded.Peek(), m.Stream.Peek(), m.Epoch.Peek())
	}
}

func TestUnimplementedIsExplained(t *testing.T) {
	var sc state.Scope
	_, tt, _, act := start(t, func(act state.Actions) { sc = act.Scope() })
	var ofHub, ofNode error
	sc.Do(func(ctx context.Context) error {
		_, err := act.Hub().Usage.GetPricing(ctx, &hubv1.GetPricingRequest{})
		return err
	}, func(err error) { ofHub = err })
	sc.Do(func(ctx context.Context) error {
		_, err := act.Node("n1").Git.GetGitStatus(ctx, &nodev1.GetGitStatusRequest{})
		return err
	}, func(err error) { ofNode = err })
	until(t, tt, func() bool { return ofHub != nil && ofNode != nil })
	for err, want := range map[error]string{ofHub: "Hub 版本过旧，还不支持这个功能", ofNode: "N1 上的节点版本过旧（v0.9.0），还不支持这个功能"} {
		if e, ok := errors.AsType[*connect.Error](err); !ok || e.Code() != connect.CodeUnimplemented || e.Message() != want {
			t.Errorf("%v, want %q", err, want)
		}
	}
}

func TestWatchedTimelinesSurvive(t *testing.T) {
	h, tt, m, act := start(t)
	k := func(i int) state.SessionKey { return state.SessionKey{Node: "n1", Session: fmt.Sprintf("s%d", i)} }
	loaded := func(i int) bool { return m.Timeline(k(i)).Loaded.Peek() }
	releases := map[int]func(){}
	for i := 1; i <= 5; i++ {
		releases[i] = act.Watch(k(i))
	}
	until(t, tt, func() bool { return loaded(1) && loaded(2) && loaded(3) && loaded(4) && loaded(5) })
	releases[1]()
	releases[2]()
	for i := 6; i <= 9; i++ {
		release := act.Watch(k(i))
		until(t, tt, func() bool { return loaded(i) })
		release()
	}
	for i, want := range []bool{1: false, 2: false, 3: true, 4: true, 5: true, 6: false, 7: true, 8: true, 9: true} {
		if i > 0 && loaded(i) != want {
			t.Errorf("s%d loaded %v, want %v", i, loaded(i), want)
		}
	}
	before := []int{h.viewsOf("s3"), h.viewsOf("s4"), h.viewsOf("s5")}
	h.send(nodeHello(101, false))
	until(t, tt, func() bool {
		return h.viewsOf("s3") > before[0] && h.viewsOf("s4") > before[1] && h.viewsOf("s5") > before[2] && loaded(3) && loaded(4) && loaded(5)
	})
}

func TestTrimForgetsKeptTimelinesAndWatchingLoadsThemAgain(t *testing.T) {
	_, tt, m, act := start(t)
	k := func(i int) state.SessionKey { return state.SessionKey{Node: "n1", Session: fmt.Sprintf("s%d", i)} }
	loaded := func(i int) bool { return m.Timeline(k(i)).Loaded.Peek() }
	ids := func(i int) (out []string) {
		for _, it := range m.Timeline(k(i)).Items.Peek() {
			out = append(out, it.ID)
		}
		return out
	}
	release := act.Watch(k(1))
	defer act.Watch(k(2))()
	until(t, tt, func() bool { return loaded(1) && loaded(2) })
	before := ids(1)
	release()
	act.(Trimmer).Trim()
	if loaded(1) || !loaded(2) {
		t.Fatalf("after Trim s1 loaded %v, s2 %v; want the kept one gone and the watched one kept", loaded(1), loaded(2))
	}
	defer act.Watch(k(1))()
	until(t, tt, func() bool { return loaded(1) })
	if after := ids(1); !slices.Equal(after, before) {
		t.Errorf("items after loading again %v, before %v", after, before)
	}
}

// tasksOf are the tasks of a session's that the model holds, by name, as the
// timeline and the tasks pane pick them.
func tasksOf(n *state.Node, session string) map[string]*state.Task {
	out := map[string]*state.Task{}
	for _, t := range n.Tasks.Peek() {
		if strings.HasPrefix(t.Name, "sessions/"+session+"/tasks/") {
			out[t.Name] = t
		}
	}
	return out
}

// reloadWithEnded has the node hold ended tasks, one of s1's and one of
// s2's, being older than active_only when old, and say hello anew, until
// the model loaded it again.
func reloadWithEnded(t *testing.T, h *fakeHub, tt *ui.Tester, act state.Actions, old bool) {
	h.mu.Lock()
	h.old = old
	h.ended = []*nodev1.Task{
		{Name: "sessions/s1/tasks/k0", State: nodev1.TaskState_TASK_STATE_COMPLETED, ToolItem: "a0", Summary: "done long ago"},
		{Name: "sessions/s2/tasks/k0", State: nodev1.TaskState_TASK_STATE_FAILED},
	}
	h.mu.Unlock()
	reloaded := false
	defer act.OnNodeReloaded(func(string, bool) { reloaded = true })()
	h.send(nodeHello(200, false))
	until(t, tt, func() bool { return reloaded })
}

// A node loads with its active tasks; watching a session's timeline loads
// the rest of its tasks, once, which the events then keep current.
func TestWatchLoadsSessionTasks(t *testing.T) {
	h, tt, m, act := start(t)
	reloadWithEnded(t, h, tt, act, false)
	n := m.Nodes.Peek()[0]
	h.mu.Lock()
	for _, req := range h.taskLists {
		if !req.GetActiveOnly() || req.GetSession() != "" {
			t.Errorf("the node loaded its tasks with %v", req)
		}
	}
	h.mu.Unlock()
	if got := len(n.Tasks.Peek()); got != 1 {
		t.Fatalf("the node loaded %d tasks", got)
	}

	release := act.Watch(key)
	until(t, tt, func() bool { return len(tasksOf(n, "s1")) == 2 })
	old := tasksOf(n, "s1")["sessions/s1/tasks/k0"]
	if old.Info.Peek().GetSummary() != "done long ago" || len(tasksOf(n, "s2")) != 0 {
		t.Errorf("s1's ended task %v, s2's tasks %v", old.Info.Peek(), tasksOf(n, "s2"))
	}
	again := act.Watch(key)
	release()
	again()
	defer act.Watch(key)()
	act.LoadEarlier(key)
	until(t, tt, func() bool { return h.viewsOf("s1") >= 2 })
	settle(tt)
	if lists := h.listsOf("s1"); lists != 1 {
		t.Errorf("s1's tasks listed %d times", lists)
	}

	h.send(
		nodeEvent(&nodev1.Event{Seq: 201, Kind: &nodev1.Event_Task{Task: &nodev1.TaskChanged{Task: &nodev1.Task{Name: "sessions/s1/tasks/k0", State: nodev1.TaskState_TASK_STATE_COMPLETED, Summary: "said again"}}}}),
		nodeEvent(&nodev1.Event{Seq: 202, Kind: &nodev1.Event_Task{Task: &nodev1.TaskChanged{Task: &nodev1.Task{Name: "sessions/s1/tasks/k2", State: nodev1.TaskState_TASK_STATE_RUNNING}}}}),
	)
	until(t, tt, func() bool { return len(tasksOf(n, "s1")) == 3 })
	if tasksOf(n, "s1")["sessions/s1/tasks/k0"] != old || old.Info.Peek().GetSummary() != "said again" {
		t.Errorf("the event replaced the task or left it: %v", old.Info.Peek())
	}
}

// A node older than active_only lists all its tasks as it loads: watching a
// session's timeline adds none twice.
func TestOldNodeListsAllTasks(t *testing.T) {
	h, tt, m, act := start(t)
	reloadWithEnded(t, h, tt, act, true)
	n := m.Nodes.Peek()[0]
	if len(tasksOf(n, "s1")) != 2 || len(tasksOf(n, "s2")) != 1 {
		t.Fatalf("the node loaded %v", n.Tasks.Peek())
	}
	defer act.Watch(key)()
	until(t, tt, func() bool { return h.listsOf("s1") == 1 })
	settle(tt)
	if len(n.Tasks.Peek()) != 3 || m.Failure.Peek() != nil {
		t.Errorf("tasks %v, failure %v", n.Tasks.Peek(), m.Failure.Peek())
	}
}
