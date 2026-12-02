package hub

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"golang.org/x/net/http2"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub/nodes"
	"github.com/1molchuan/1molchuan-code/server/internal/orch"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/session"
	nodestore "github.com/1molchuan/1molchuan-code/server/node/store"
)

type fakeBridgeNode struct {
	nodev1connect.UnimplementedSessionServiceHandler
	nodev1connect.UnimplementedWorkspaceServiceHandler
	nodev1connect.UnimplementedAgentServiceHandler
	nodev1connect.UnimplementedSystemServiceHandler
	nodev1connect.UnimplementedEventServiceHandler

	mu            sync.Mutex
	calls         []string
	nextTurnSeq   int64
	lastWatchReq  *nodev1.WatchSessionRequest
	lastUnwatch   *nodev1.UnwatchSessionRequest
	lastDelivered *nodev1.DeliverWatchNoticeRequest
	deliverErr    error
	watches       []*nodev1.SessionWatch
}

func (f *fakeBridgeNode) GetInfo(context.Context, *nodev1.GetInfoRequest) (*nodev1.GetInfoResponse, error) {
	return &nodev1.GetInfoResponse{Info: &nodev1.NodeInfo{Hostname: "peer-1", Build: "test-build"}}, nil
}

func (f *fakeBridgeNode) GetSettings(context.Context, *nodev1.GetSettingsRequest) (*nodev1.GetSettingsResponse, error) {
	return &nodev1.GetSettingsResponse{Settings: &nodev1.NodeSettings{}}, nil
}

func (f *fakeBridgeNode) OpenControlBridge(ctx context.Context, stream nodev1connect.SystemServiceOpenControlBridgeServerStream) error {
	<-ctx.Done()
	return nil
}

func (f *fakeBridgeNode) Watch(ctx context.Context, _ *nodev1.WatchRequest, stream nodev1connect.EventServiceWatchServerStream) error {
	if err := stream.Send(&nodev1.WatchResponse{Event: &nodev1.Event{Kind: &nodev1.Event_Hello{Hello: &nodev1.Hello{Resumed: true}}}}); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

func (f *fakeBridgeNode) ListWorkspaces(context.Context, *nodev1.ListWorkspacesRequest) (*nodev1.ListWorkspacesResponse, error) {
	return &nodev1.ListWorkspacesResponse{
		Workspaces: []*nodev1.Workspace{{Name: "workspaces/w1", Title: "app", Path: "/tmp/app"}},
	}, nil
}

func (f *fakeBridgeNode) ListAgents(context.Context, *nodev1.ListAgentsRequest) (*nodev1.ListAgentsResponse, error) {
	return &nodev1.ListAgentsResponse{
		Agents: []*nodev1.Agent{{Id: "claude", Title: "Claude", DefaultModel: "default", DefaultMode: "default"}},
	}, nil
}

func (f *fakeBridgeNode) CreateSession(_ context.Context, req *nodev1.CreateSessionRequest) (*nodev1.CreateSessionResponse, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "CreateSession:"+req.Text)
	f.mu.Unlock()
	return &nodev1.CreateSessionResponse{
		Session: &nodev1.Session{
			Name:      "sessions/child-remote",
			Workspace: req.Workspace,
			Agent:     req.Agent,
			Title:     req.Title,
		},
	}, nil
}

func (f *fakeBridgeNode) SendMessage(_ context.Context, req *nodev1.SendMessageRequest) (*nodev1.SendMessageResponse, error) {
	f.mu.Lock()
	f.nextTurnSeq++
	seq := f.nextTurnSeq
	f.calls = append(f.calls, "SendMessage:"+req.Session)
	f.mu.Unlock()
	return &nodev1.SendMessageResponse{TurnSeq: seq}, nil
}

func (f *fakeBridgeNode) WatchSession(_ context.Context, req *nodev1.WatchSessionRequest) (*nodev1.WatchSessionResponse, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "WatchSession:"+req.Session)
	f.lastWatchReq = req
	f.mu.Unlock()
	return &nodev1.WatchSessionResponse{
		WatchId: "w-remote-1",
		State:   nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_WATCHING,
	}, nil
}

func (f *fakeBridgeNode) UnwatchSession(_ context.Context, req *nodev1.UnwatchSessionRequest) (*nodev1.UnwatchSessionResponse, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "UnwatchSession:"+req.Session)
	f.lastUnwatch = req
	f.mu.Unlock()
	return &nodev1.UnwatchSessionResponse{Removed: true}, nil
}

func (f *fakeBridgeNode) ListWatches(_ context.Context, _ *nodev1.ListWatchesRequest) (*nodev1.ListWatchesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &nodev1.ListWatchesResponse{Watches: f.watches}, nil
}

func (f *fakeBridgeNode) DeliverWatchNotice(_ context.Context, req *nodev1.DeliverWatchNoticeRequest) (*nodev1.DeliverWatchNoticeResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deliverErr != nil {
		return nil, f.deliverErr
	}
	f.lastDelivered = req
	return &nodev1.DeliverWatchNoticeResponse{Busy: false}, nil
}

type pipeDialer struct{ handler http.Handler }

func (d pipeDialer) Transport() string { return "pipe" }
func (d pipeDialer) Reset()            {}

func (d pipeDialer) Dial(_ context.Context, _ func(string)) (*nodes.Link, error) {
	clientConn, serverConn := net.Pipe()
	h2s := &http2.Server{}
	go h2s.ServeConn(serverConn, &http2.ServeConnOpts{Handler: d.handler})
	return &nodes.Link{Conn: clientConn, Build: "test-build"}, nil
}

func TestHandleBridgeCallCrossNodeWatchFlow(t *testing.T) {
	fake := &fakeBridgeNode{}
	srv := connect.NewServer()
	nodev1connect.RegisterSessionServiceHandler(srv, fake)
	nodev1connect.RegisterWorkspaceServiceHandler(srv, fake)
	nodev1connect.RegisterAgentServiceHandler(srv, fake)
	nodev1connect.RegisterSystemServiceHandler(srv, fake)
	nodev1connect.RegisterEventServiceHandler(srv, fake)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, srv)

	onlineCh := make(chan struct{}, 1)
	reg := nodes.NewRegistry(func(ev *hubv1.Event) {
		if n := ev.GetNode().GetNode(); n != nil && n.State == hubv1.NodeState_NODE_STATE_ONLINE {
			select {
			case onlineCh <- struct{}{}:
			default:
			}
		}
	}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reg.Add(ctx, "peer", "Peer", pipeDialer{handler: mux})
	t.Cleanup(reg.Close)

	select {
	case <-onlineCh:
	case <-time.After(5 * time.Second):
		t.Fatal("fake peer node did not come online")
	}

	h := &Hub{nodes: reg}

	// 1. Cross-node delegate.start --watch MUST SendMessage before WatchSession with armed_turn = turn_seq.
	delPayload, _ := json.Marshal(orch.DelegateStartRequest{
		TargetNode:    "peer",
		Agent:         "claude",
		Task:          "audit code",
		Watch:         true,
		Note:          "remote-note",
		CallerNodeID:  "local",
		CallerSession: "sessions/parent-1",
	})
	raw, err := h.handleBridgeCall(ctx, "local", orch.MethodDelegateStart, delPayload)
	if err != nil {
		t.Fatalf("delegate.start: %v", err)
	}
	var delRes orch.DelegateStartResponse
	if err := json.Unmarshal(raw, &delRes); err != nil {
		t.Fatal(err)
	}
	if delRes.WatchID != "w-remote-1" || delRes.WatchState != "watching" {
		t.Fatalf("delegate response = %+v", delRes)
	}
	fake.mu.Lock()
	wantOrder := []string{"CreateSession:", "SendMessage:sessions/child-remote", "WatchSession:sessions/child-remote"}
	if len(fake.calls) != len(wantOrder) || fake.calls[0] != wantOrder[0] || fake.calls[1] != wantOrder[1] || fake.calls[2] != wantOrder[2] {
		t.Fatalf("delegate call order = %v, want %v", fake.calls, wantOrder)
	}
	if fake.lastWatchReq.ArmedTurn != 1 || fake.lastWatchReq.NotifyNodeId != "local" || fake.lastWatchReq.Note != "remote-note" {
		t.Fatalf("delegate watch req = %+v", fake.lastWatchReq)
	}
	fake.calls = nil
	fake.mu.Unlock()

	// 2. Cross-node thread.send --watch passes SendMessageResponse.TurnSeq into WatchSession.ArmedTurn.
	sendPayload, _ := json.Marshal(orch.ThreadSendRequest{
		TargetNode:    "peer",
		Session:       "sessions/child-remote",
		Text:          "follow up",
		Watch:         true,
		Note:          "step-2",
		CallerSession: "sessions/parent-1",
	})
	if _, err := h.handleBridgeCall(ctx, "local", orch.MethodThreadSend, sendPayload); err != nil {
		t.Fatalf("thread.send: %v", err)
	}
	fake.mu.Lock()
	if len(fake.calls) != 2 || fake.calls[0] != "SendMessage:sessions/child-remote" || fake.calls[1] != "WatchSession:sessions/child-remote" {
		t.Fatalf("send call order = %v", fake.calls)
	}
	if fake.lastWatchReq.ArmedTurn != 2 || fake.lastWatchReq.Note != "step-2" {
		t.Fatalf("send watch req = %+v, want armed_turn=2", fake.lastWatchReq)
	}
	fake.mu.Unlock()

	// 3. Cross-node thread.watches maps armedTurn, delivered, undeliveredSince.
	ts := time.Date(2026, 12, 2, 13, 0, 0, 0, time.UTC)
	fake.mu.Lock()
	fake.watches = []*nodev1.SessionWatch{{
		Id:               "w-remote-1",
		Session:          "sessions/child-remote",
		NotifyNodeId:     "local",
		NotifySession:    "sessions/parent-1",
		Status:           "watching",
		ArmedTurn:        2,
		Delivered:        "needs_input:p1",
		UndeliveredSince: timestamppb.New(ts),
	}}
	fake.mu.Unlock()
	watchesPayload, _ := json.Marshal(orch.ThreadWatchesRequest{CallerNodeID: "local", CallerSession: "sessions/parent-1"})
	raw, err = h.handleBridgeCall(ctx, "local", orch.MethodThreadWatches, watchesPayload)
	if err != nil {
		t.Fatalf("thread.watches: %v", err)
	}
	var watchesRes orch.ThreadWatchesResponse
	if err := json.Unmarshal(raw, &watchesRes); err != nil {
		t.Fatal(err)
	}
	if len(watchesRes.Watches) != 1 || watchesRes.Watches[0].ArmedTurn != 2 || watchesRes.Watches[0].Delivered != "needs_input:p1" || watchesRes.Watches[0].UndeliveredSince != "2026-12-02T13:00:00Z" {
		t.Fatalf("watchesRes = %+v", watchesRes.Watches)
	}

	// 4. Cross-node watch.deliver forwards Detail and WATCH_OUTCOME_STALLED.
	deliverPayload, _ := json.Marshal(orch.WatchDeliverRequest{
		TargetNode:    "peer",
		TargetSession: "sessions/parent-1",
		Callbacks: []orch.WatchCallback{{
			NodeID:  "local",
			Session: "sessions/child-1",
			Title:   "Long task",
			Agent:   "claude",
			Outcome: int32(nodev1.WatchOutcome_WATCH_OUTCOME_STALLED),
			Note:    "user-note",
			Detail:  "15 分钟没有新进展",
		}},
	})
	if _, err := h.handleBridgeCall(ctx, "local", orch.MethodWatchDeliver, deliverPayload); err != nil {
		t.Fatalf("watch.deliver: %v", err)
	}
	fake.mu.Lock()
	if fake.lastDelivered == nil || len(fake.lastDelivered.Callbacks) != 1 {
		t.Fatalf("lastDelivered = %+v", fake.lastDelivered)
	}
	gotCB := fake.lastDelivered.Callbacks[0]
	if gotCB.Outcome != nodev1.WatchOutcome_WATCH_OUTCOME_STALLED || gotCB.Note != "user-note" || gotCB.Detail != "15 分钟没有新进展" {
		t.Fatalf("forwarded callback = %+v", gotCB)
	}
	fake.mu.Unlock()

	// 5. Cross-node thread.unwatch forwards to UnwatchSession.
	unwatchPayload, _ := json.Marshal(orch.ThreadUnwatchRequest{
		TargetNode:    "peer",
		Session:       "sessions/child-remote",
		CallerSession: "sessions/parent-1",
	})
	raw, err = h.handleBridgeCall(ctx, "local", orch.MethodThreadUnwatch, unwatchPayload)
	if err != nil {
		t.Fatalf("thread.unwatch: %v", err)
	}
	var unwatchRes orch.ThreadUnwatchResponse
	if err := json.Unmarshal(raw, &unwatchRes); err != nil || !unwatchRes.Removed {
		t.Fatalf("unwatchRes = %+v err=%v", unwatchRes, err)
	}
	fake.mu.Lock()
	if fake.lastUnwatch == nil || fake.lastUnwatch.Session != "sessions/child-remote" || fake.lastUnwatch.NotifyNodeId != "local" || fake.lastUnwatch.NotifySession != "sessions/parent-1" {
		t.Fatalf("lastUnwatch = %+v", fake.lastUnwatch)
	}
	fake.mu.Unlock()
}

func TestHandleBridgeCallUnknownNodeReturnsUnavailable(t *testing.T) {
	reg := nodes.NewRegistry(func(*hubv1.Event) {}, nil)
	h := &Hub{nodes: reg}

	deliverPayload, _ := json.Marshal(orch.WatchDeliverRequest{
		TargetNode:    "missing-node",
		TargetSession: "sessions/parent-1",
	})
	if _, err := h.handleBridgeCall(t.Context(), "worker", orch.MethodWatchDeliver, deliverPayload); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("watch.deliver to unknown node: err = %v (code %v), want Unavailable", err, connect.CodeOf(err))
	}

	listPayload, _ := json.Marshal(orch.ThreadListRequest{TargetNode: "missing-node"})
	if _, err := h.handleBridgeCall(t.Context(), "worker", orch.MethodThreadList, listPayload); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("thread.list to unknown node: err = %v (code %v), want Unavailable", err, connect.CodeOf(err))
	}

	// Unknown bridge method must still return NotFound.
	if _, err := h.handleBridgeCall(t.Context(), "worker", "no.such.method", []byte("{}")); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("unknown bridge method: err = %v (code %v), want NotFound", err, connect.CodeOf(err))
	}
}

type staticWorkspace string

func (w staticWorkspace) Path(string) (string, error) { return string(w), nil }

type bridgeTestDriver struct{}

func (bridgeTestDriver) Agent(context.Context) *nodev1.Agent {
	return &nodev1.Agent{Id: "fake", Title: "Fake", DefaultModel: "m1", DefaultMode: "default"}
}
func (bridgeTestDriver) Probe(context.Context) (*nodev1.Agent, error) {
	return &nodev1.Agent{
		Id: "fake", Title: "Fake", DefaultModel: "m1", DefaultMode: "default",
		Models: []*nodev1.AgentModel{{Id: "m1", Title: "M1"}},
		Modes:  []*nodev1.AgentMode{{Id: "default", Title: "Default"}},
	}, nil
}
func (bridgeTestDriver) Interactive() []string { return nil }
func (bridgeTestDriver) Start(context.Context, driver.Spec) (driver.Conn, error) {
	return &bridgeTestConn{events: make(chan driver.Event, 16)}, nil
}

type bridgeTestConn struct {
	events chan driver.Event
	once   sync.Once
}

func (c *bridgeTestConn) Events() <-chan driver.Event { return c.events }
func (c *bridgeTestConn) Err() error                  { return nil }
func (c *bridgeTestConn) Send(driver.Input) error {
	c.events <- driver.Upsert{Item: &nodev1.Item{
		Id:   "msg-1",
		Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "done"}},
	}}
	c.events <- driver.TurnEnded{}
	return nil
}
func (c *bridgeTestConn) Interrupt() error                            { return nil }
func (c *bridgeTestConn) Answer(*nodev1.Item, string, string) error   { return nil }
func (c *bridgeTestConn) Apply(driver.Settings) <-chan error          { ch := make(chan error, 1); ch <- nil; return ch }
func (c *bridgeTestConn) Close() error                                { c.once.Do(func() { close(c.events) }); return nil }

func TestWatchDeliveryRetriesAbsentTargetNode(t *testing.T) {
	fake := &fakeBridgeNode{}
	srv := connect.NewServer()
	nodev1connect.RegisterSessionServiceHandler(srv, fake)
	nodev1connect.RegisterWorkspaceServiceHandler(srv, fake)
	nodev1connect.RegisterAgentServiceHandler(srv, fake)
	nodev1connect.RegisterSystemServiceHandler(srv, fake)
	nodev1connect.RegisterEventServiceHandler(srv, fake)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, srv)

	onlineCh := make(chan struct{}, 2)
	reg := nodes.NewRegistry(func(ev *hubv1.Event) {
		if n := ev.GetNode().GetNode(); n != nil && n.State == hubv1.NodeState_NODE_STATE_ONLINE {
			select {
			case onlineCh <- struct{}{}:
			default:
			}
		}
	}, nil)
	t.Cleanup(reg.Close)
	h := &Hub{nodes: reg}

	st, err := nodestore.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	mgr, err := session.NewManager(t.Context(), st, func(*nodev1.Event) {}, staticWorkspace(t.TempDir()), nil, map[string]driver.Driver{"fake": bridgeTestDriver{}}, []string{"fake"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Close)
	mgr.SetLocalNodeID("worker")
	mgr.SetRemoteWatchDeliverer(func(ctx context.Context, targetNodeID, targetSession string, callbacks []*nodev1.WatchCallback) (bool, error) {
		req := orch.WatchDeliverRequest{TargetNode: targetNodeID, TargetSession: targetSession}
		for _, cb := range callbacks {
			req.Callbacks = append(req.Callbacks, orch.WatchCallback{
				NodeID:  cb.NodeId,
				Session: cb.Session,
				Title:   cb.Title,
				Agent:   cb.Agent,
				Outcome: int32(cb.Outcome),
				Note:    cb.Note,
				Detail:  cb.Detail,
			})
		}
		payload, err := json.Marshal(req)
		if err != nil {
			return true, err
		}
		raw, err := h.handleBridgeCall(ctx, "worker", orch.MethodWatchDeliver, payload)
		if err != nil {
			return true, err
		}
		var res orch.WatchDeliverResponse
		if err := json.Unmarshal(raw, &res); err != nil {
			return true, err
		}
		return res.Busy, nil
	})

	// 1. Create a session and arm a cross-node watch while target node "peer" is absent from the registry.
	child, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake"})
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mgr.Get(child.Name)
	if err != nil {
		t.Fatal(err)
	}
	if err := cs.Send(t.Context(), "do work", nil); err != nil {
		t.Fatal(err)
	}
	wres, err := mgr.Watch(t.Context(), &nodev1.WatchSessionRequest{
		Session:       child.Name,
		NotifyNodeId:  "peer",
		NotifySession: "sessions/parent-1",
		Note:          "temp-absent",
		ArmedTurn:     1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if wres.State != nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_WATCHING {
		t.Fatalf("watch state = %v, want WATCHING", wres.State)
	}

	// Wait for the first delivery attempt while "peer" is absent; watch must stay watching with UndeliveredSince set.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ws := mgr.ListWatches("sessions/parent-1")
		if len(ws) == 1 && ws[0].UndeliveredSince != nil {
			if ws[0].Status != "watching" {
				t.Fatalf("watch marked %q while target node was temporarily absent", ws[0].Status)
			}
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if ws := mgr.ListWatches("sessions/parent-1"); len(ws) != 1 || ws[0].Status != "watching" || ws[0].UndeliveredSince == nil {
		t.Fatalf("expected retrying watch while peer absent, got %+v", ws)
	}

	// Register "peer" back into the registry; watch must retry and deliver.
	peerCtx, peerCancel := context.WithCancel(t.Context())
	defer peerCancel()
	reg.Add(peerCtx, "peer", "Peer", pipeDialer{handler: mux})
	select {
	case <-onlineCh:
	case <-time.After(5 * time.Second):
		t.Fatal("peer did not come online")
	}

	deadline = time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		fake.mu.Lock()
		delivered := fake.lastDelivered
		fake.mu.Unlock()
		if delivered != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	fake.mu.Lock()
	if fake.lastDelivered == nil || fake.lastDelivered.Session != "sessions/parent-1" {
		fake.mu.Unlock()
		t.Fatalf("watch notice was not delivered after target node returned")
	}
	fake.mu.Unlock()

	// 2. When the target session itself is gone (NotFound from DeliverWatchNotice), watch becomes undeliverable immediately.
	fake.mu.Lock()
	fake.deliverErr = connect.NewError(connect.CodeNotFound, "session deleted")
	fake.mu.Unlock()

	if err := cs.Send(t.Context(), "second turn", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Watch(t.Context(), &nodev1.WatchSessionRequest{
		Session:       child.Name,
		NotifyNodeId:  "peer",
		NotifySession: "sessions/deleted-parent",
		Note:          "gone",
		ArmedTurn:     2,
	}); err != nil {
		t.Fatal(err)
	}

	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ws := mgr.ListWatches("sessions/deleted-parent")
		if len(ws) == 1 && ws[0].Status == "undeliverable" {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("watch was not marked undeliverable for deleted session: %+v", mgr.ListWatches("sessions/deleted-parent"))
}
