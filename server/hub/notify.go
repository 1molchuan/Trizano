package hub

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub/nodes"
	"github.com/1molchuan/trizano/server/hub/notify"
	"github.com/1molchuan/trizano/server/internal/eventlog"
)

const notifyRPCTimeout = 10 * time.Second

type sessionKey struct {
	node    string
	session string
}

type pendingInput struct {
	gen    uint64
	timers []*time.Timer
}

type inputRecheck struct {
	key      sessionKey
	gen      uint64
	maxDelay time.Duration
}

// notifyWatcher follows every online node's events on a single goroutine,
// maintains session snapshots, workspace titles and INPUT delay timers, and
// hands notices to notify.Manager.
type notifyWatcher struct {
	ctx    context.Context
	cancel context.CancelFunc
	events *eventlog.Log[*hubv1.Event]
	nodes  *nodes.Registry
	mgr    *notify.Manager
	origin string

	sessions   map[string]map[string]*nodev1.Session
	workspaces map[string]map[string]string
	nodeTitles map[string]string
	pending    map[sessionKey]*pendingInput
	nextGen    uint64
	rechecks   chan inputRecheck
	wg         sync.WaitGroup
}

func startNotifyWatcher(ctx context.Context, events *eventlog.Log[*hubv1.Event], reg *nodes.Registry, mgr *notify.Manager, origin string) *notifyWatcher {
	ctx, cancel := context.WithCancel(ctx)
	w := &notifyWatcher{
		ctx:        ctx,
		cancel:     cancel,
		events:     events,
		nodes:      reg,
		mgr:        mgr,
		origin:     origin,
		sessions:   make(map[string]map[string]*nodev1.Session),
		workspaces: make(map[string]map[string]string),
		nodeTitles: make(map[string]string),
		pending:    make(map[sessionKey]*pendingInput),
		rechecks:   make(chan inputRecheck, 64),
	}
	w.wg.Go(w.run)
	return w
}

func (w *notifyWatcher) Close() {
	w.cancel()
	w.wg.Wait()
}

func (w *notifyWatcher) run() {
	sub := w.events.Subscribe(0, "")
	defer func() {
		sub.Close()
		for k := range w.pending {
			w.cancelInput(k)
		}
	}()
	fs := newFollowers(w.ctx, w.nodes, nil, true)
	for _, n := range w.nodes.List() {
		w.nodeTitles[n.Name] = n.Title
	}
	fs.followOnline()

	for {
		select {
		case ev := <-sub.C():
			w.handleEntryEvent(fs, ev)
		case ev := <-fs.events:
			if fs.running[ev.from.node] != ev.from {
				continue
			}
			w.handleNodeEvent(ev.from.node, ev.event)
		case f := <-fs.ended:
			fs.end(f)
		case rc := <-w.rechecks:
			w.handleRecheck(rc)
		case <-sub.Done():
			sub.Close()
			sub = w.events.Subscribe(0, "")
			for _, n := range w.nodes.List() {
				w.nodeTitles[n.Name] = n.Title
			}
			fs.followOnline()
		case <-w.ctx.Done():
			return
		}
	}
}

func (w *notifyWatcher) handleEntryEvent(fs *followers, ev *hubv1.Event) {
	fs.entryEvent(ev)
	switch k := ev.Kind.(type) {
	case *hubv1.Event_Node:
		w.nodeTitles[k.Node.Node.Name] = k.Node.Node.Title
	case *hubv1.Event_NodeRemoved:
		name := k.NodeRemoved.Name
		delete(w.nodeTitles, name)
		delete(w.sessions, name)
		delete(w.workspaces, name)
		for key := range w.pending {
			if key.node == name {
				w.cancelInput(key)
			}
		}
	}
}

func (w *notifyWatcher) handleNodeEvent(nodeName string, ev *nodev1.Event) {
	switch k := ev.Kind.(type) {
	case *nodev1.Event_Hello:
		if !k.Hello.Resumed {
			w.syncNode(nodeName)
		}
	case *nodev1.Event_Workspace:
		ws := w.workspaces[nodeName]
		if ws == nil {
			ws = make(map[string]string)
			w.workspaces[nodeName] = ws
		}
		ws[k.Workspace.Workspace.Name] = k.Workspace.Workspace.Title
	case *nodev1.Event_WorkspaceRemoved:
		delete(w.workspaces[nodeName], k.WorkspaceRemoved.Name)
	case *nodev1.Event_Session:
		w.handleSession(nodeName, k.Session.Session)
	case *nodev1.Event_SessionRemoved:
		delete(w.sessions[nodeName], k.SessionRemoved.Name)
		w.cancelInput(sessionKey{node: nodeName, session: k.SessionRemoved.Name})
	}
}

func (w *notifyWatcher) syncNode(nodeName string) {
	client, err := w.nodes.Client(nodeID(nodeName))
	if err != nil {
		return
	}
	rpcCtx, cancel := context.WithTimeout(w.ctx, notifyRPCTimeout)
	defer cancel()

	if wsRes, err := nodev1connect.NewWorkspaceServiceClient(client).ListWorkspaces(rpcCtx, &nodev1.ListWorkspacesRequest{}); err == nil {
		ws := make(map[string]string, len(wsRes.Workspaces))
		for _, item := range wsRes.Workspaces {
			ws[item.Name] = item.Title
		}
		w.workspaces[nodeName] = ws
	}
	sessRes, err := nodev1connect.NewSessionServiceClient(client).ListSessions(rpcCtx, &nodev1.ListSessionsRequest{})
	if err != nil {
		slog.Warn("notify watcher list sessions", "node", nodeName, "err", err)
		return
	}
	oldSnap, hasBaseline := w.sessions[nodeName]
	newSnap := make(map[string]*nodev1.Session, len(sessRes.Sessions))
	for _, s := range sessRes.Sessions {
		newSnap[s.Name] = s
	}
	w.sessions[nodeName] = newSnap

	if !hasBaseline {
		// Baseline never pushes COMPLETED or FAILED; unanswered prompts still
		// go through delay and route deduplication so prompts created during a
		// hub restart are not missed.
		for _, s := range sessRes.Sessions {
			if notify.NeedsBaselineInput(s) {
				w.scheduleInput(nodeName, s.Name)
			}
		}
		return
	}
	for _, tr := range notify.DiffSnapshots(oldSnap, sessRes.Sessions) {
		if tr.AttentionCleared {
			w.cancelInput(sessionKey{node: nodeName, session: tr.Session.Name})
			w.mgr.PromptHandled(nodeID(nodeName), tr.Session.Name)
		}
		w.handleNoticeKind(nodeName, tr.Session, tr.Kind)
	}
}

func (w *notifyWatcher) handleSession(nodeName string, next *nodev1.Session) {
	snap := w.sessions[nodeName]
	if snap == nil {
		snap = make(map[string]*nodev1.Session)
		w.sessions[nodeName] = snap
	}
	prev := snap[next.Name]
	snap[next.Name] = next
	if prev != nil && prev.Attention && !next.Attention {
		w.cancelInput(sessionKey{node: nodeName, session: next.Name})
		w.mgr.PromptHandled(nodeID(nodeName), next.Name)
	}
	w.handleNoticeKind(nodeName, next, notify.NoticeOf(prev, next))
}

func (w *notifyWatcher) handleNoticeKind(nodeName string, s *nodev1.Session, kind hubv1.NoticeKind) {
	switch kind {
	case hubv1.NoticeKind_NOTICE_KIND_INPUT:
		w.scheduleInput(nodeName, s.Name)
	case hubv1.NoticeKind_NOTICE_KIND_COMPLETED:
		w.dispatchCompleted(nodeName, s)
	case hubv1.NoticeKind_NOTICE_KIND_FAILED:
		w.dispatchFailed(nodeName, s)
	}
}

func (w *notifyWatcher) scheduleInput(nodeName, sessionName string) {
	key := sessionKey{node: nodeName, session: sessionName}
	w.cancelInput(key)
	delays := w.mgr.InputDelays()
	if len(delays) == 0 {
		return
	}
	w.nextGen++
	gen := w.nextGen
	pi := &pendingInput{gen: gen}
	w.pending[key] = pi
	for _, d := range delays {
		maxDelay := d
		t := time.AfterFunc(d, func() {
			select {
			case w.rechecks <- inputRecheck{key: key, gen: gen, maxDelay: maxDelay}:
			case <-w.ctx.Done():
			}
		})
		pi.timers = append(pi.timers, t)
	}
}

func (w *notifyWatcher) cancelInput(key sessionKey) {
	pi := w.pending[key]
	if pi == nil {
		return
	}
	for _, t := range pi.timers {
		t.Stop()
	}
	delete(w.pending, key)
}

func (w *notifyWatcher) handleRecheck(rc inputRecheck) {
	pi := w.pending[rc.key]
	if pi == nil || pi.gen != rc.gen {
		return
	}
	s := w.sessions[rc.key.node][rc.key.session]
	if s == nil || !notify.NeedsBaselineInput(s) {
		return
	}
	sessName := s.Name
	nID := nodeID(rc.key.node)
	nTitle := w.nodeTitles[rc.key.node]
	wsTitle := w.workspaces[rc.key.node][s.Workspace]
	maxDelay := rc.maxDelay
	w.wg.Go(func() {
		client, err := w.nodes.Client(nID)
		if err != nil {
			return
		}
		rpcCtx, cancel := context.WithTimeout(w.ctx, notifyRPCTimeout)
		defer cancel()
		view, err := nodev1connect.NewSessionServiceClient(client).GetSessionView(rpcCtx, &nodev1.GetSessionViewRequest{
			Name:      sessName,
			LastTurns: 1,
		})
		if err != nil {
			slog.Warn("notify watcher get session view for input", "node", nID, "session", sessName, "err", err)
			return
		}
		if !notify.NeedsBaselineInput(view.Session) {
			return
		}
		notice, itemID, answers := notify.BuildNotice(hubv1.NoticeKind_NOTICE_KIND_INPUT, view.Session, view.Items, nID, nTitle, wsTitle, w.origin)
		if itemID == "" {
			return
		}
		w.mgr.Deliver(notify.Delivery{
			NodeID:   nID,
			Session:  view.Session.Name,
			Item:     itemID,
			Notice:   notice,
			Answers:  answers,
			MaxDelay: maxDelay,
		})
	})
}

func (w *notifyWatcher) dispatchCompleted(nodeName string, s *nodev1.Session) {
	if !w.mgr.HasSubscribers(hubv1.NoticeKind_NOTICE_KIND_COMPLETED) {
		return
	}
	sessSnap := proto.Clone(s).(*nodev1.Session)
	nID := nodeID(nodeName)
	nTitle := w.nodeTitles[nodeName]
	wsTitle := w.workspaces[nodeName][s.Workspace]
	w.wg.Go(func() {
		var items []*nodev1.Item
		if client, err := w.nodes.Client(nID); err == nil {
			rpcCtx, cancel := context.WithTimeout(w.ctx, notifyRPCTimeout)
			defer cancel()
			if view, err := nodev1connect.NewSessionServiceClient(client).GetSessionView(rpcCtx, &nodev1.GetSessionViewRequest{
				Name:      sessSnap.Name,
				LastTurns: 1,
			}); err == nil {
				items = view.Items
			}
		}
		notice, _, _ := notify.BuildNotice(hubv1.NoticeKind_NOTICE_KIND_COMPLETED, sessSnap, items, nID, nTitle, wsTitle, w.origin)
		w.mgr.Deliver(notify.Delivery{
			NodeID:  nID,
			Session: sessSnap.Name,
			Notice:  notice,
		})
	})
}

func (w *notifyWatcher) dispatchFailed(nodeName string, s *nodev1.Session) {
	if !w.mgr.HasSubscribers(hubv1.NoticeKind_NOTICE_KIND_FAILED) {
		return
	}
	nID := nodeID(nodeName)
	nTitle := w.nodeTitles[nodeName]
	wsTitle := w.workspaces[nodeName][s.Workspace]
	notice, _, _ := notify.BuildNotice(hubv1.NoticeKind_NOTICE_KIND_FAILED, s, nil, nID, nTitle, wsTitle, w.origin)
	w.mgr.Deliver(notify.Delivery{
		NodeID:  nID,
		Session: s.Name,
		Notice:  notice,
	})
}
