// Package notify owns desktop system notifications, badge counts, and the
// waiting-session list for the tray menu by running a lightweight
// EventService.Watch stream against the active hub.
package notify

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/1molchuan/trizano/desktop-go/internal/store"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

const (
	// Hub sends a heartbeat every 10s; a stream silent this long is dead (matches web/src/state/sync.ts).
	watchStallTimeout = 25 * time.Second
	// Exponential reconnect backoff bounds matching web/src/state/sync.ts.
	watchMinBackoff = 1 * time.Second
	watchMaxBackoff = 10 * time.Second
	// Bound on-demand GetSessionView(lastTurns=1) so a slow node cannot stall Watch processing.
	promptFetchTimeout = 3 * time.Second
	// Synthetic origin replaced by proxy.Server's UpstreamClient from the active route.
	upstreamBaseURL = "http://hub.invalid"
)

// WaitingItem describes one session waiting for user input, displayed in the tray menu.
type WaitingItem struct {
	NodeID      string
	NodeTitle   string
	SessionName string
	Title       string
	UpdateTime  time.Time
}

// Notification is a desktop system notification emitted by the observer.
type Notification struct {
	Title  string
	Body   string
	Tag    string
	Silent bool
}

// Sink receives notifications, dismissals, and badge/tray status updates from Tracker.
type Sink interface {
	WindowFocused() bool
	NotifyMode() store.NotifyMode
	Notify(Notification)
	Dismiss(tag string)
	UpdateStatus(waiting, running uint32, items []WaitingItem)
}

// PromptFetcher fetches the latest pending prompt for a session on demand.
type PromptFetcher func(ctx context.Context, nodeID, sessionName string) (*nodev1.Prompt, error)

type noticeKind int

const (
	noticeNone noticeKind = iota
	noticeInput
	noticeCompleted
	noticeFailed
)

type nodeMeta struct {
	title      string
	workspaces map[string]string
	sessions   map[string]sessionMeta
}

type sessionMeta struct {
	name            string
	workspace       string
	title           string
	state           nodev1.SessionState
	errMsg          string
	attention       bool
	archived        bool
	parentNodeID    string
	parentSession   string
	lastTurnOutcome nodev1.TurnOutcome
	updateTime      time.Time
}

// Tracker maintains the minimal node/workspace/session metadata needed to
// produce desktop notifications and badge counts matching web/src/lib/notifications.ts.
type Tracker struct {
	sink        Sink
	fetchPrompt PromptFetcher

	live       bool
	nodes      map[string]*nodeMeta
	statusSent bool
	lastWait   uint32
	lastRun    uint32
	lastItems  []WaitingItem
}

// NewTracker constructs a notification state machine.
func NewTracker(sink Sink, fetchPrompt PromptFetcher) *Tracker {
	return &Tracker{
		sink:        sink,
		fetchPrompt: fetchPrompt,
		nodes:       make(map[string]*nodeMeta),
	}
}

// Reset drops all cached metadata and clears the badge and tray waiting list.
func (t *Tracker) Reset() {
	t.live = false
	clear(t.nodes)
	t.emitStatus()
}

// SetNodes replaces the known node set after a non-resumed entry Hello.
func (t *Tracker) SetNodes(list []*hubv1.Node) {
	next := make(map[string]*nodeMeta, len(list))
	for _, n := range list {
		id := nodeIDOf(n.Name)
		if prev := t.nodes[id]; prev != nil {
			prev.title = n.Title
			next[id] = prev
		} else {
			next[id] = &nodeMeta{
				title:      n.Title,
				workspaces: make(map[string]string),
				sessions:   make(map[string]sessionMeta),
			}
		}
	}
	t.nodes = next
	t.emitStatus()
}

// SetNodeState replaces one node's workspaces and sessions after a non-resumed node Hello.
func (t *Tracker) SetNodeState(nodeID string, workspaces []*nodev1.Workspace, sessions []*nodev1.Session) {
	n := t.ensureNode(nodeID)
	n.workspaces = make(map[string]string, len(workspaces))
	for _, ws := range workspaces {
		n.workspaces[ws.Name] = ws.Title
	}
	n.sessions = make(map[string]sessionMeta, len(sessions))
	for _, s := range sessions {
		n.sessions[s.Name] = sessionFromProto(s)
	}
	t.emitStatus()
}

// ApplyEvent applies one hub event to the tracker and emits notifications or status updates.
func (t *Tracker) ApplyEvent(ctx context.Context, ev *hubv1.Event) {
	switch k := ev.Kind.(type) {
	case *hubv1.Event_Hello:
		t.live = true
	case *hubv1.Event_Node:
		id := nodeIDOf(k.Node.Node.Name)
		t.ensureNode(id).title = k.Node.Node.Title
	case *hubv1.Event_NodeRemoved:
		delete(t.nodes, nodeIDOf(k.NodeRemoved.Name))
		t.emitStatus()
	case *hubv1.Event_NodeEvent:
		t.applyNodeEvent(ctx, nodeIDOf(k.NodeEvent.Node), k.NodeEvent.Event)
	}
}

func (t *Tracker) applyNodeEvent(ctx context.Context, nodeID string, ev *nodev1.Event) {
	n := t.ensureNode(nodeID)
	switch k := ev.Kind.(type) {
	case *nodev1.Event_Workspace:
		n.workspaces[k.Workspace.Workspace.Name] = k.Workspace.Workspace.Title
	case *nodev1.Event_WorkspaceRemoved:
		delete(n.workspaces, k.WorkspaceRemoved.Name)
	case *nodev1.Event_Session:
		next := sessionFromProto(k.Session.Session)
		prev, hadPrev := n.sessions[next.name]
		n.sessions[next.name] = next
		if t.live && hadPrev {
			tag := nodeID + "/" + next.name
			if prev.attention && !next.attention {
				t.sink.Dismiss(tag)
			}
			if kind := noticeOf(prev, next); kind != noticeNone {
				t.deliver(ctx, nodeID, n, next, kind, tag)
			}
		}
		t.emitStatus()
	case *nodev1.Event_SessionRemoved:
		delete(n.sessions, k.SessionRemoved.Name)
		t.sink.Dismiss(nodeID + "/" + k.SessionRemoved.Name)
		t.emitStatus()
	}
}

func (t *Tracker) ensureNode(nodeID string) *nodeMeta {
	n := t.nodes[nodeID]
	if n == nil {
		n = &nodeMeta{
			workspaces: make(map[string]string),
			sessions:   make(map[string]sessionMeta),
		}
		t.nodes[nodeID] = n
	}
	return n
}

func sessionFromProto(s *nodev1.Session) sessionMeta {
	m := sessionMeta{
		name:            s.Name,
		workspace:       s.Workspace,
		title:           s.Title,
		state:           s.State,
		errMsg:          s.Error,
		attention:       s.Attention,
		archived:        s.ArchiveTime != nil,
		lastTurnOutcome: s.LastTurnOutcome,
	}
	if s.Parent != nil {
		m.parentNodeID = s.Parent.NodeId
		m.parentSession = s.Parent.Session
	}
	if s.UpdateTime != nil {
		m.updateTime = s.UpdateTime.AsTime()
	}
	return m
}

func isDelegated(s sessionMeta) bool {
	return s.parentSession != ""
}

func (t *Tracker) hasActiveParent(nodeID string, s sessionMeta) bool {
	if !isDelegated(s) {
		return false
	}
	parentNodeID := s.parentNodeID
	if parentNodeID == "" {
		parentNodeID = nodeID
	}
	pn := t.nodes[parentNodeID]
	if pn == nil {
		return false
	}
	parent, ok := pn.sessions[s.parentSession]
	return ok && !parent.archived && parent.state != nodev1.SessionState_SESSION_STATE_FAILED
}

// noticeOf mirrors noticeOf in web/src/lib/notifications.ts.
func noticeOf(prev, next sessionMeta) noticeKind {
	if next.archived {
		return noticeNone
	}
	if next.attention && !prev.attention && !isDelegated(next) {
		return noticeInput
	}
	if next.state == nodev1.SessionState_SESSION_STATE_FAILED && prev.state != nodev1.SessionState_SESSION_STATE_FAILED {
		return noticeFailed
	}
	if prev.state == nodev1.SessionState_SESSION_STATE_RUNNING &&
		next.state == nodev1.SessionState_SESSION_STATE_IDLE &&
		next.lastTurnOutcome != nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED {
		return noticeCompleted
	}
	return noticeNone
}

func (t *Tracker) deliver(ctx context.Context, nodeID string, node *nodeMeta, s sessionMeta, kind noticeKind, tag string) {
	if t.sink.WindowFocused() {
		return
	}
	mode := t.sink.NotifyMode()
	if mode == store.NotifyOff {
		return
	}
	var prompt *nodev1.Prompt
	if kind == noticeInput && t.fetchPrompt != nil {
		if p, err := t.fetchPrompt(ctx, nodeID, s.name); err == nil {
			prompt = p
		}
	}
	nodeTitle := node.title
	if nodeTitle == "" {
		nodeTitle = nodeID
	}
	wsTitle := node.workspaces[s.workspace]
	if wsTitle == "" {
		wsTitle = s.workspace
	}
	location := nodeTitle + " / " + wsTitle
	t.sink.Notify(Notification{
		Title:  noticeText(kind, s.title, prompt),
		Body:   noticeBody(kind, s.errMsg, prompt, location),
		Tag:    tag,
		Silent: mode == store.NotifySystem,
	})
}

func noticeText(kind noticeKind, title string, prompt *nodev1.Prompt) string {
	switch kind {
	case noticeCompleted:
		return title + " 已完成"
	case noticeFailed:
		return title + " 失败了"
	default:
		if prompt != nil {
			switch prompt.Kind {
			case nodev1.PromptKind_PROMPT_KIND_QUESTION:
				return title + " 有问题要问你"
			case nodev1.PromptKind_PROMPT_KIND_PLAN:
				return title + " 提出了计划，等你确认"
			}
		}
		return title + " 需要权限确认"
	}
}

func noticeBody(kind noticeKind, errMsg string, prompt *nodev1.Prompt, location string) string {
	if kind == noticeFailed {
		if errMsg != "" {
			return errMsg
		}
		return location
	}
	if kind == noticeInput && prompt != nil {
		var detail string
		if prompt.Kind == nodev1.PromptKind_PROMPT_KIND_QUESTION && len(prompt.Questions) > 0 && prompt.Questions[0].Question != "" {
			detail = prompt.Questions[0].Question
		} else {
			detail = prompt.Title
		}
		if detail != "" {
			return detail + " · " + location
		}
	}
	return location
}

func (t *Tracker) emitStatus() {
	var waiting, running uint32
	var items []WaitingItem
	for nodeID, n := range t.nodes {
		nodeTitle := n.title
		if nodeTitle == "" {
			nodeTitle = nodeID
		}
		for _, s := range n.sessions {
			if s.archived {
				continue
			}
			if s.state == nodev1.SessionState_SESSION_STATE_RUNNING {
				running++
			}
			if s.attention && !t.hasActiveParent(nodeID, s) {
				waiting++
				items = append(items, WaitingItem{
					NodeID:      nodeID,
					NodeTitle:   nodeTitle,
					SessionName: s.name,
					Title:       s.title,
					UpdateTime:  s.updateTime,
				})
			}
		}
	}
	slices.SortFunc(items, func(a, b WaitingItem) int {
		if !a.UpdateTime.Equal(b.UpdateTime) {
			if a.UpdateTime.After(b.UpdateTime) {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.NodeID, b.NodeID); c != 0 {
			return c
		}
		return strings.Compare(a.SessionName, b.SessionName)
	})
	if t.statusSent && t.lastWait == waiting && t.lastRun == running && slices.Equal(t.lastItems, items) {
		return
	}
	t.statusSent = true
	t.lastWait = waiting
	t.lastRun = running
	t.lastItems = items
	t.sink.UpdateStatus(waiting, running, items)
}

// PendingPromptOf returns the last pending Prompt item in items, or nil.
func PendingPromptOf(items []*nodev1.Item) *nodev1.Prompt {
	for i := len(items) - 1; i >= 0; i-- {
		if p := items[i].GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
			return p
		}
	}
	return nil
}

func nodeIDOf(name string) string {
	return strings.TrimPrefix(name, "nodes/")
}

// Watcher runs the background EventService.Watch loop against the active hub.
type Watcher struct {
	hubs           *store.HubStore
	httpClient     *http.Client
	refreshEntries func(hubID string)
	tracker        *Tracker

	ctx     context.Context
	cancel  context.CancelFunc
	routeCh chan struct{}
	wg      sync.WaitGroup
}

// StartWatcher creates and starts the background EventService.Watch loop.
func StartWatcher(hubs *store.HubStore, httpClient *http.Client, refreshEntries func(hubID string), sink Sink) *Watcher {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Watcher{
		hubs:           hubs,
		httpClient:     httpClient,
		refreshEntries: refreshEntries,
		ctx:            ctx,
		cancel:         cancel,
		routeCh:        make(chan struct{}, 1),
	}
	w.tracker = NewTracker(sink, w.fetchPrompt)
	w.wg.Go(w.run)
	return w
}

// NotifyRouteChanged signals the watcher to drop its current stream and reconnect
// using the updated hub route or token.
func (w *Watcher) NotifyRouteChanged() {
	select {
	case w.routeCh <- struct{}{}:
	default:
	}
}

// Close stops the watcher and waits for its goroutine to exit.
func (w *Watcher) Close() {
	w.cancel()
	w.wg.Wait()
}

func (w *Watcher) hubClient() *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(w.httpClient, upstreamBaseURL))
}

func (w *Watcher) nodeClient(nodeID string) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(w.httpClient, upstreamBaseURL+"/nodes/"+url.PathEscape(nodeID)))
}

func (w *Watcher) fetchPrompt(ctx context.Context, nodeID, sessionName string) (*nodev1.Prompt, error) {
	cctx, cancel := context.WithTimeout(ctx, promptFetchTimeout)
	defer cancel()
	sessions := nodev1connect.NewSessionServiceClient(w.nodeClient(nodeID))
	res, err := sessions.GetSessionView(cctx, &nodev1.GetSessionViewRequest{
		Name:      sessionName,
		LastTurns: 1,
	})
	if err != nil {
		return nil, err
	}
	return PendingPromptOf(res.Items), nil
}

func (w *Watcher) run() {
	var entryCursor *hubv1.Cursor
	nodeCursors := make(map[string]*hubv1.Cursor)
	backoff := watchMinBackoff

	for {
		if w.ctx.Err() != nil {
			return
		}
		route, ok := w.hubs.ActiveRoute()
		if !ok || route.Token == "" {
			entryCursor = nil
			clear(nodeCursors)
			w.tracker.Reset()
			backoff = watchMinBackoff
			select {
			case <-w.ctx.Done():
				return
			case <-w.routeCh:
				continue
			}
		}

		reconfigured, unauth, err := w.watchOnce(route, &entryCursor, nodeCursors)
		if w.ctx.Err() != nil {
			return
		}
		if reconfigured {
			entryCursor = nil
			clear(nodeCursors)
			w.tracker.Reset()
			backoff = watchMinBackoff
			continue
		}
		if unauth {
			entryCursor = nil
			clear(nodeCursors)
			w.tracker.Reset()
			backoff = watchMinBackoff
			select {
			case <-w.ctx.Done():
				return
			case <-w.routeCh:
				continue
			}
		}
		if err != nil {
			log.Printf("desktop notify watch ended: %v", err)
		}
		timer := time.NewTimer(backoff)
		select {
		case <-w.ctx.Done():
			timer.Stop()
			return
		case <-w.routeCh:
			timer.Stop()
			entryCursor = nil
			clear(nodeCursors)
			w.tracker.Reset()
			backoff = watchMinBackoff
		case <-timer.C:
			backoff = min(backoff*2, watchMaxBackoff)
		}
	}
}

func (w *Watcher) watchOnce(
	route store.Route,
	entryCursor **hubv1.Cursor,
	nodeCursors map[string]*hubv1.Cursor,
) (reconfigured, unauth bool, err error) {
	watchCtx, cancelWatch := context.WithCancel(w.ctx)
	defer cancelWatch()

	var routeChanged atomic.Bool
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-w.routeCh:
			routeChanged.Store(true)
			cancelWatch()
		case <-done:
		case <-watchCtx.Done():
		}
	}()

	stall := time.AfterFunc(watchStallTimeout, cancelWatch)
	defer stall.Stop()

	hc := w.hubClient()
	events := hubv1connect.NewEventServiceClient(hc)
	nodes := hubv1connect.NewNodeServiceClient(hc)

	req := &hubv1.WatchRequest{
		Entry: *entryCursor,
		Nodes: make(map[string]*hubv1.Cursor, len(nodeCursors)),
	}
	for k, v := range nodeCursors {
		req.Nodes[k] = &hubv1.Cursor{Boot: v.Boot, Seq: v.Seq}
	}

	stream, err := events.Watch(watchCtx, req)
	if err != nil {
		return routeChanged.Load(), connect.CodeOf(err) == connect.CodeUnauthenticated, err
	}
	defer stream.Close()

	for {
		res, err := stream.Receive()
		if err != nil {
			return routeChanged.Load(), connect.CodeOf(err) == connect.CodeUnauthenticated, err
		}
		stall.Reset(watchStallTimeout)
		ev := res.Event
		if ev == nil {
			continue
		}
		switch k := ev.Kind.(type) {
		case *hubv1.Event_Heartbeat:
			continue
		case *hubv1.Event_Hello:
			if !k.Hello.Resumed {
				listed, err := nodes.ListNodes(watchCtx, &hubv1.ListNodesRequest{})
				if err != nil {
					return routeChanged.Load(), connect.CodeOf(err) == connect.CodeUnauthenticated, fmt.Errorf("list nodes: %w", err)
				}
				w.tracker.SetNodes(listed.Nodes)
				keep := make(map[string]struct{}, len(listed.Nodes))
				for _, n := range listed.Nodes {
					keep[n.Name] = struct{}{}
				}
				for name := range nodeCursors {
					if _, ok := keep[name]; !ok {
						delete(nodeCursors, name)
					}
				}
			}
			*entryCursor = &hubv1.Cursor{Boot: k.Hello.Boot, Seq: ev.Seq}
			w.tracker.ApplyEvent(watchCtx, ev)
		case *hubv1.Event_NodeEvent:
			ne := k.NodeEvent
			if ne.Event == nil {
				continue
			}
			if nh := ne.Event.GetHello(); nh != nil {
				if !nh.Resumed {
					nodeID := nodeIDOf(ne.Node)
					ws, sess, err := w.reloadNode(watchCtx, nodeID)
					if err != nil {
						log.Printf("desktop notify reload node %s: %v", nodeID, err)
						continue
					}
					w.tracker.SetNodeState(nodeID, ws, sess)
				}
				nodeCursors[ne.Node] = &hubv1.Cursor{Boot: nh.Boot, Seq: ne.Event.Seq}
				continue
			}
			w.tracker.ApplyEvent(watchCtx, ev)
			if c := nodeCursors[ne.Node]; c != nil {
				c.Seq = ne.Event.Seq
			}
		case *hubv1.Event_NodeRemoved:
			delete(nodeCursors, k.NodeRemoved.Name)
			w.tracker.ApplyEvent(watchCtx, ev)
			if *entryCursor != nil {
				(*entryCursor).Seq = ev.Seq
			}
		case *hubv1.Event_Roster:
			if route.IsRemote() && w.refreshEntries != nil {
				w.refreshEntries(route.HubID)
			}
			if *entryCursor != nil {
				(*entryCursor).Seq = ev.Seq
			}
		default:
			w.tracker.ApplyEvent(watchCtx, ev)
			if *entryCursor != nil {
				(*entryCursor).Seq = ev.Seq
			}
		}
	}
}

func (w *Watcher) reloadNode(ctx context.Context, nodeID string) ([]*nodev1.Workspace, []*nodev1.Session, error) {
	nc := w.nodeClient(nodeID)
	wsRes, err := nodev1connect.NewWorkspaceServiceClient(nc).ListWorkspaces(ctx, &nodev1.ListWorkspacesRequest{})
	if err != nil {
		return nil, nil, err
	}
	sessRes, err := nodev1connect.NewSessionServiceClient(nc).ListSessions(ctx, &nodev1.ListSessionsRequest{})
	if err != nil {
		return nil, nil, err
	}
	return wsRes.Workspaces, sessRes.Sessions, nil
}
