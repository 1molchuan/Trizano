package live

import (
	"context"
	"maps"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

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

func nodeID(name string) string { return strings.TrimPrefix(name, "nodes/") }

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
	if !slices.Equal(nodes, held) {
		l.m.Nodes.Set(nodes)
	}
	for _, n := range held {
		if !slices.Contains(nodes, n) {
			l.nodeGone(n.ID)
		}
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
	l.m.Nodes.Set(slices.DeleteFunc(slices.Clone(l.m.Nodes.Peek()), func(n *state.Node) bool { return n.ID == id }))
	l.nodeGone(id)
}

// nodeGone forgets the timelines of a node the model no longer has, and
// tells the hooks.
func (l *live) nodeGone(id string) {
	l.forgetTasks(id)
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
	for _, fn := range slices.Clone(l.nodeReloads) {
		(*fn)(id, true)
	}
}

// nodeEvent applies a node's event other than its hello, and then tells the
// hooks of it. What only modules beyond the model keep (reviews, knowledge)
// is theirs alone.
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
		n.PutSession(k.Session.GetSession())
	case *nodev1.Event_SessionRemoved:
		name := k.SessionRemoved.GetName()
		key := state.KeyOf(id, name)
		l.forget(key)
		n.Sessions.Set(slices.DeleteFunc(slices.Clone(n.Sessions.Peek()), func(s *state.Session) bool { return s.Key == key }))
		dropNamed(n.Tasks, func(task string) bool { return strings.HasPrefix(task, name+"/tasks/") })
		delete(l.tasksOf, key)
	case *nodev1.Event_Items:
		l.timelineEvent(state.KeyOf(id, k.Items.GetSession()), ev)
	case *nodev1.Event_Delta:
		l.timelineEvent(state.KeyOf(id, k.Delta.GetSession()), ev)
	case *nodev1.Event_Agents:
		n.Agents.Set(k.Agents.GetAgents())
	case *nodev1.Event_Terminal:
		putNamed(n.Terminals, k.Terminal.GetTerminal())
	case *nodev1.Event_TerminalRemoved:
		dropNamed(n.Terminals, func(name string) bool { return name == k.TerminalRemoved.GetName() })
	case *nodev1.Event_BrowserTab:
		putNamed(n.BrowserTabs, k.BrowserTab.GetTab())
	case *nodev1.Event_BrowserTabRemoved:
		dropNamed(n.BrowserTabs, func(name string) bool { return name == k.BrowserTabRemoved.GetName() })
	case *nodev1.Event_Task:
		putNamed(n.Tasks, k.Task.GetTask())
	case *nodev1.Event_Commands:
		// The commands of a timeline not kept come with its view.
		if tl, ok := l.opened[state.KeyOf(id, k.Commands.GetSession())]; ok {
			tl.Commands.Set(k.Commands.GetCommands())
		}
	case *nodev1.Event_Settings:
		n.Settings.Set(k.Settings.GetSettings())
	case *nodev1.Event_RateLimits:
		limits := maps.Clone(n.RateLimits.Peek())
		limits[k.RateLimits.GetLimits().GetAgent()] = k.RateLimits.GetLimits()
		n.RateLimits.Set(limits)
	}
	for _, fn := range slices.Clone(l.nodeEvents) {
		(*fn)(id, ev)
	}
}

// named is what a node names: a terminal, a browser tab, a task.
type named interface{ GetName() string }

// putNamed takes a thing a node sent, keeping the one held of its name.
func putNamed[T named](list *ui.Signal[[]*state.Named[T]], v T) {
	for _, x := range list.Peek() {
		if x.Name == v.GetName() {
			x.Info.Set(v)
			return
		}
	}
	list.Set(append(slices.Clip(list.Peek()), state.NewNamed(v)))
}

// dropNamed takes out the things whose names drop says.
func dropNamed[T named](list *ui.Signal[[]*state.Named[T]], drop func(name string) bool) {
	held := list.Peek()
	if kept := slices.DeleteFunc(slices.Clone(held), func(x *state.Named[T]) bool { return drop(x.Name) }); len(kept) != len(held) {
		list.Set(kept)
	}
}

// setNamed takes all the things of a kind a node has, keeping the one held
// of each name.
func setNamed[T named](list *ui.Signal[[]*state.Named[T]], vs []T) {
	held := list.Peek()
	byName := make(map[string]*state.Named[T], len(held))
	for _, x := range held {
		byName[x.Name] = x
	}
	out := make([]*state.Named[T], len(vs))
	for i, v := range vs {
		if x, ok := byName[v.GetName()]; ok {
			x.Info.Set(v)
			out[i] = x
		} else {
			out[i] = state.NewNamed(v)
		}
	}
	if !slices.Equal(out, held) {
		list.Set(out)
	}
}

// nodeFailed tells that a node's state could not be loaded: the error is
// shown, and stays with the node until it loads.
func (l *live) nodeFailed(id string, err error) {
	if n := l.node(id); n != nil {
		n.LoadError.Set(err)
	}
	l.m.Report(err)
}

// nodeReloaded replaces what the model knows of a node, keeping the
// sessions, terminals, browser tabs and tasks it still has, loads again the
// watched timelines of its sessions, and tells the hooks. Its other
// timelines go rather than load again, as each may be large: watching one
// loads it.
func (l *live) nodeReloaded(id string, s *nodeState) {
	n := l.node(id)
	if n == nil {
		return
	}
	n.LoadError.Set(nil)
	n.Agents.Set(s.agents.GetAgents())
	n.Workspaces.Set(s.workspaces.GetWorkspaces())
	setNamed(n.Terminals, s.terminals.GetTerminals())
	setNamed(n.BrowserTabs, s.tabs.GetTabs())
	// Only the active tasks: the watched timelines' reloads load the rest of
	// their sessions'.
	setNamed(n.Tasks, s.tasks.GetTasks())
	l.forgetTasks(id)
	n.Settings.Set(s.settings.GetSettings())
	limits := make(map[string]*nodev1.AgentRateLimits, len(s.limits.GetAgents()))
	for _, r := range s.limits.GetAgents() {
		limits[r.GetAgent()] = r
	}
	n.RateLimits.Set(limits)
	fresh := make(map[state.SessionKey]*nodev1.Session, len(s.sessions.GetSessions()))
	for _, info := range s.sessions.GetSessions() {
		fresh[state.KeyOf(id, info.GetName())] = info
	}
	held := n.Sessions.Peek()
	var sessions []*state.Session
	for _, se := range held {
		if info, ok := fresh[se.Key]; ok {
			se.Info.Set(info)
			sessions = append(sessions, se)
			delete(fresh, se.Key)
		}
	}
	for key, info := range fresh {
		sessions = append(sessions, state.NewSession(key, info))
	}
	if !slices.Equal(sessions, held) {
		n.Sessions.Set(sessions)
	}
	for key := range l.opened {
		if key.Node == id && l.watched[key] == 0 {
			l.forget(key)
		}
	}
	for key := range l.watched {
		if key.Node == id && l.has(key) {
			l.reload(key)
		}
	}
	for _, fn := range slices.Clone(l.nodeReloads) {
		(*fn)(id, false)
	}
}

// loadMissing loads the watched timelines of a node's that the model lacks,
// as one whose loading failed while the node was away.
func (l *live) loadMissing(id string) {
	for key := range l.watched {
		if key.Node == id && l.opened[key] == nil && l.has(key) {
			l.reload(key)
		}
	}
}

// has reports whether the model knows a session.
func (l *live) has(key state.SessionKey) bool {
	n := l.node(key.Node)
	return n != nil && slices.ContainsFunc(n.Sessions.Peek(), func(s *state.Session) bool { return s.Key == key })
}

// forget stops keeping a timeline current, and unloads it.
func (l *live) forget(key state.SessionKey) {
	l.released = slices.DeleteFunc(l.released, func(k state.SessionKey) bool { return k == key })
	if f, ok := l.fetching[key]; ok {
		f.cancel()
		delete(l.fetching, key)
	}
	if tl, ok := l.opened[key]; ok {
		delete(l.opened, key)
		tl.Unload()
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
// came back behind the events about it. The first load of a session's
// since its node loaded loads its tasks too.
func (l *live) load(key state.SessionKey, all bool, gaps int) {
	if !l.tasksOf[key] {
		l.loadTasks(key)
	}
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
		res, err := l.Node(key.Node).Sessions.GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: sessionName(key), LastTurns: turns, BriefTools: true})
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
	tl.EarlierChanges.Set(res.GetEarlierChanges())
	tl.Commands.Set(res.GetCommands())
	tl.Loaded.Set(true)
	l.opened[key] = tl
	l.node(key.Node).PutSession(res.GetSession())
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

// loadTasks loads all the tasks of a session, of which its node's load
// brought those that run or ended lately (ListTasksRequest.active_only).
// What answers after a reset of the model goes nowhere.
func (l *live) loadTasks(key state.SessionKey) {
	l.tasksOf[key] = true
	epoch := l.m.Epoch.Peek()
	go func() {
		res, err := l.Node(key.Node).Sessions.ListTasks(l.ctx, &nodev1.ListTasksRequest{Session: sessionName(key)})
		l.post(func() {
			if l.m.Epoch.Peek() == epoch {
				l.tasksLoaded(key, res.GetTasks(), err)
			}
		})
	}()
}

// tasksLoaded adds the tasks of a session's that the model lacks, keeping
// those it holds: the events keep them as current as the answer. A session
// the model does not know, being gone or its node not loaded yet, takes
// none; its node's load loads its watched sessions' again.
func (l *live) tasksLoaded(key state.SessionKey, tasks []*nodev1.Task, err error) {
	if err != nil {
		delete(l.tasksOf, key)
		l.m.Report(err)
		return
	}
	if !l.has(key) {
		return
	}
	n := l.node(key.Node)
	held := n.Tasks.Peek()
	names := make(map[string]bool, len(held))
	for _, t := range held {
		names[t.Name] = true
	}
	out := slices.Clip(held)
	for _, t := range tasks {
		if !names[t.GetName()] {
			out = append(out, state.NewNamed(t))
		}
	}
	if len(out) != len(held) {
		n.Tasks.Set(out)
	}
}

// forgetTasks has the sessions of a node load their tasks again, as its
// load replaced them.
func (l *live) forgetTasks(id string) {
	maps.DeleteFunc(l.tasksOf, func(key state.SessionKey, _ bool) bool { return key.Node == id })
}
