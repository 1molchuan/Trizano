package live

import (
	"context"
	"slices"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What follows runs on the main thread.

const (
	// tailTurns is how many of a session's last turns opening it loads, as
	// sync.ts's TAIL_TURNS: a long session's whole timeline is megabytes.
	tailTurns = 2
	// maxGapRetries is how often in a row a timeline may come back behind
	// the events about it before loading it gives up, as in sync.ts.
	maxGapRetries = 3
)

// fetch is a timeline being loaded.
type fetch struct {
	// all of its turns, or only the last ones.
	all bool
	// upgrade is set when all turns were asked for while only the last ones
	// load; all load next.
	upgrade bool
	// missed are the timeline events that arrived meanwhile, applied on top
	// of the answer.
	missed []*nodev1.Event
	// cancel drops the answer, as the session or its node goes.
	cancel context.CancelFunc
}

// node returns the model's node of an id, or nil for one the hub removed:
// the events of its own stream may come after the entry's removal.
func (l *live) node(id string) *state.Node {
	for _, n := range l.m.Nodes.Peek() {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// setNodes takes the entry's nodes, keeping the ones known.
func (l *live) setNodes(infos []*hubv1.Node) {
	held := l.m.Nodes.Peek()
	nodes := make([]*state.Node, len(infos))
	for i, info := range infos {
		id := nodeID(info.GetName())
		if j := slices.IndexFunc(held, func(n *state.Node) bool { return n.ID == id }); j >= 0 {
			held[j].Info.Set(info)
			nodes[i] = held[j]
		} else {
			nodes[i] = state.NewNode(id, info)
		}
	}
	for _, n := range held {
		if !slices.Contains(nodes, n) {
			l.forgetNode(n.ID)
		}
	}
	if !slices.Equal(nodes, held) {
		l.m.Nodes.Set(nodes)
	}
}

func (l *live) nodeChanged(info *hubv1.Node) {
	if n := l.node(nodeID(info.GetName())); n != nil {
		n.Info.Set(info)
		return
	}
	l.m.Nodes.Set(append(slices.Clip(l.m.Nodes.Peek()), state.NewNode(nodeID(info.GetName()), info)))
}

func (l *live) nodeRemoved(id string) {
	l.forgetNode(id)
	l.m.Nodes.Set(slices.DeleteFunc(slices.Clone(l.m.Nodes.Peek()), func(n *state.Node) bool { return n.ID == id }))
}

// nodeEvent applies a node's event other than its hello. What else a node
// tells (terminals, tasks, browser tabs, limits…) is not in the model.
func (l *live) nodeEvent(id string, ev *nodev1.Event) {
	n := l.node(id)
	if n == nil {
		return
	}
	switch k := ev.GetKind().(type) {
	case *nodev1.Event_Workspace:
		w := k.Workspace.GetWorkspace()
		ws := slices.Clone(n.Workspaces.Peek())
		if i := slices.IndexFunc(ws, func(x *nodev1.Workspace) bool { return x.GetName() == w.GetName() }); i >= 0 {
			ws[i] = w
		} else {
			ws = append(ws, w)
		}
		n.Workspaces.Set(ws)
	case *nodev1.Event_WorkspaceRemoved:
		n.Workspaces.Set(slices.DeleteFunc(slices.Clone(n.Workspaces.Peek()), func(x *nodev1.Workspace) bool { return x.GetName() == k.WorkspaceRemoved.GetName() }))
	case *nodev1.Event_Session:
		l.putSession(n, k.Session.GetSession())
	case *nodev1.Event_SessionRemoved:
		key := keyOf(id, k.SessionRemoved.GetName())
		l.forget(key)
		n.Sessions.Set(slices.DeleteFunc(slices.Clone(n.Sessions.Peek()), func(s *state.Session) bool { return s.Key == key }))
	case *nodev1.Event_Items:
		l.timelineEvent(keyOf(id, k.Items.GetSession()), ev)
	case *nodev1.Event_Delta:
		l.timelineEvent(keyOf(id, k.Delta.GetSession()), ev)
	}
}

// putSession takes a session the node sent, unless the model holds a newer
// copy: sessions are replaced whole.
func (l *live) putSession(n *state.Node, info *nodev1.Session) {
	key := keyOf(n.ID, info.GetName())
	for _, s := range n.Sessions.Peek() {
		if s.Key == key {
			if info.GetUpdateTime().AsTime().Compare(s.Info.Peek().GetUpdateTime().AsTime()) >= 0 {
				s.Info.Set(info)
			}
			return
		}
	}
	n.Sessions.Set(append(slices.Clip(n.Sessions.Peek()), state.NewSession(key, info)))
}

// nodeReloaded replaces what the model knows of a node, keeping the
// sessions it still has, and loads the open timeline again if it is the
// node's. Its other timelines go rather than load again, as each may be
// large: opening one loads it.
func (l *live) nodeReloaded(id string, workspaces []*nodev1.Workspace, infos []*nodev1.Session) {
	n := l.node(id)
	if n == nil {
		return
	}
	n.Workspaces.Set(workspaces)
	fresh := make(map[state.SessionKey]*nodev1.Session, len(infos))
	for _, info := range infos {
		fresh[keyOf(id, info.GetName())] = info
	}
	held := n.Sessions.Peek()
	var sessions []*state.Session
	for _, s := range held {
		if info, ok := fresh[s.Key]; ok {
			s.Info.Set(info)
			sessions = append(sessions, s)
			delete(fresh, s.Key)
		}
	}
	for key, info := range fresh {
		sessions = append(sessions, state.NewSession(key, info))
	}
	if !slices.Equal(sessions, held) {
		n.Sessions.Set(sessions)
	}
	open := l.m.Open.Peek()
	shown := open.Node == id && l.has(open)
	for key := range l.opened {
		if key.Node == id && !(shown && key == open) {
			l.forget(key)
		}
	}
	if shown {
		l.reload(open)
	}
}

// loadMissing loads the open timeline of a node's that the model lacks, as
// one whose loading failed while the node was away.
func (l *live) loadMissing(id string) {
	if open := l.m.Open.Peek(); open.Node == id && l.opened[open] == nil && l.has(open) {
		l.reload(open)
	}
}

// has reports whether the model knows a session.
func (l *live) has(key state.SessionKey) bool {
	n := l.node(key.Node)
	return n != nil && slices.ContainsFunc(n.Sessions.Peek(), func(s *state.Session) bool { return s.Key == key })
}

func (l *live) forgetNode(id string) {
	for key := range l.opened {
		if key.Node == id {
			l.forget(key)
		}
	}
	for key := range l.fetching {
		if key.Node == id {
			l.forget(key)
		}
	}
}

// forget stops keeping a timeline current, and empties it.
func (l *live) forget(key state.SessionKey) {
	if f, ok := l.fetching[key]; ok {
		f.cancel()
		delete(l.fetching, key)
	}
	if tl, ok := l.opened[key]; ok {
		delete(l.opened, key)
		tl.Items.Set(nil)
		tl.Earlier.Set(0)
		tl.Loaded.Set(false)
	}
}

// timelineEvent applies an items or delta event to an opened timeline, or
// holds it for one being loaded. The timelines of sessions not opened are
// not kept.
func (l *live) timelineEvent(key state.SessionKey, ev *nodev1.Event) {
	if f, ok := l.fetching[key]; ok {
		f.missed = append(f.missed, ev)
		return
	}
	tl, ok := l.opened[key]
	if !ok {
		return
	}
	if step(tl, ev) == gap {
		l.reload(key)
	}
}

// step applies an items or delta event to a timeline.
func step(tl *state.Timeline, ev *nodev1.Event) order {
	if d := ev.GetDelta(); d != nil {
		o := applyDelta(tl.Rev, tl.Items.Peek(), d)
		if o == next {
			tl.Rev = d.GetRev()
		}
		return o
	}
	items, o := applyItems(tl.Rev, tl.Earlier.Peek(), tl.Items.Peek(), ev.GetItems())
	if o == next {
		tl.Rev = ev.GetItems().GetRev()
		setItems(tl, items)
	}
	return o
}

// setItems sets a timeline's items if they are other items.
func setItems(tl *state.Timeline, items []*state.Item) {
	if !slices.Equal(items, tl.Items.Peek()) {
		tl.Items.Set(items)
	}
}

// reload fetches a timeline as the model holds it: all of it when it holds
// all, the last turns when it holds none.
func (l *live) reload(key state.SessionKey) {
	tl, ok := l.opened[key]
	l.load(key, ok && tl.Earlier.Peek() == 0, 0)
}

// load fetches a session's timeline, which events then keep current: all of
// it, or only its last turns. One fetch at a time: one of the last turns is
// followed by one of all when asked. gaps counts the fetches in a row that
// came back behind the events about it.
func (l *live) load(key state.SessionKey, all bool, gaps int) {
	if f, ok := l.fetching[key]; ok {
		f.upgrade = f.upgrade || all && !f.all
		return
	}
	ctx, cancel := context.WithCancel(l.ctx)
	f := &fetch{all: all, cancel: cancel}
	l.fetching[key] = f
	turns := int32(tailTurns)
	if all {
		turns = 0
	}
	go func() {
		defer cancel()
		res, err := l.sessions(key.Node).GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: sessionName(key), LastTurns: turns, BriefTools: true})
		l.post(func() { l.loaded(key, f, res, err, gaps) })
	}()
}

// loaded takes the answer of a fetch, unless the fetch was dropped, and
// applies the events that arrived meanwhile on top of it.
func (l *live) loaded(key state.SessionKey, f *fetch, res *nodev1.GetSessionViewResponse, err error, gaps int) {
	if l.fetching[key] != f {
		return
	}
	delete(l.fetching, key)
	if err != nil {
		l.m.Report(err)
		return
	}
	tl := l.m.Timeline(key)
	setItems(tl, reconcile(tl.Items.Peek(), res.GetItems()))
	tl.Rev = res.GetSession().GetRev()
	tl.Earlier.Set(int(res.GetEarlierTurns()))
	tl.Loaded.Set(true)
	l.opened[key] = tl
	l.putSession(l.node(key.Node), res.GetSession())
	for _, ev := range f.missed {
		if step(tl, ev) != gap {
			continue
		}
		if gaps >= maxGapRetries {
			l.m.Report(connect.NewError(connect.CodeAborted, "会话的时间线总是和事件对不上，稍后再打开试试"))
			return
		}
		l.load(key, f.all || f.upgrade, gaps+1)
		return
	}
	if f.upgrade {
		l.load(key, true, 0)
	}
}
