// Package knowledge is the project knowledge of workspaces (notes, project
// todos and plans) and the listings of the agents' own instruction and
// memory files, as web/src/state/knowledge.ts keeps them: loaded as a view
// first watches a workspace, again at every KnowledgeChanged of a workspace
// watched, and as its node is loaded again. A load that fails keeps the last
// snapshot beside its error. Deletes hide at once and reach the node after an
// undo window of their own. The pure logic of the pane is in logic.go.
//
// Keep makes the knowledge of a window's model, which For then returns.
// Everything here belongs to the main thread.
package knowledge

import (
	"context"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// UndoDelete is how long a delete waits to be undone, as UNDO_DELETE_MS.
const UndoDelete = 5 * time.Second

// Entry is a workspace's notes, todos and plans as last loaded.
type Entry struct {
	Notes  []*nodev1.Note
	Todos  []*nodev1.ProjectTodo
	Plans  []*nodev1.Plan
	Loaded bool
	// Loading is true while a load is under way.
	Loading bool
	// Error says why the last load failed, "" when it did not; Unimplemented
	// that the node is too old for the service.
	Error         string
	Unimplemented bool
}

// MemoryEntry is the agents' files of a workspace as last listed.
type MemoryEntry struct {
	Files         []*nodev1.AgentMemoryFile
	Loaded        bool
	Loading       bool
	Error         string
	Unimplemented bool
}

// Focus is what a workspace's knowledge pane was last asked to show: a
// view, and an item of it unless "". Nonce tells one ask from the next.
type Focus struct {
	Tab   Tab
	Item  string
	Nonce int
}

// Workspace is the knowledge of one workspace of a node, which views bind
// to. An item that a load finds unchanged keeps its pointer.
type Workspace struct {
	Node, Name string
	Knowledge  *ui.Signal[*Entry]
	Memory     *ui.Signal[*MemoryEntry]
	Focus      *ui.Signal[Focus]
	// watchers counts the views watching it; cancel and cancelMemory drop the
	// answers of the loads under way.
	watchers             int
	cancel, cancelMemory func()
}

// Key is the workspace's key, the panes' wsKey.
func (w *Workspace) Key() string { return w.Node + "/" + w.Name }

// DeleteKind is what a delete removes.
type DeleteKind string

const (
	DeleteNote DeleteKind = "note"
	DeleteTodo DeleteKind = "todo"
	DeletePlan DeleteKind = "plan"
)

// PendingDelete is a delete waiting out its undo window.
type PendingDelete struct {
	ID          int
	Key         string
	Name, Label string
	Expires     time.Time
}

// Knowledge is the knowledge of one window's model.
type Knowledge struct {
	m   *state.App
	act state.Actions
	c   *ui.Context
	// scope makes the loads and deletes; a new one serves each epoch.
	scope state.Scope
	ws    map[string]*Workspace
	// Pending are the deletes waiting, oldest first.
	Pending *ui.Signal[[]*PendingDelete]
	timers  map[int]func()
	next    int
	focuses int
}

var kept = map[*state.App]*Knowledge{}

// Keep makes the knowledge of m, for as long as the view being made lasts.
func Keep(m *state.App, act state.Actions) {
	k := &Knowledge{m: m, act: act, c: ui.Current(), ws: map[string]*Workspace{}, Pending: ui.NewSignalFunc[[]*PendingDelete](nil, nil), timers: map[int]func(){}}
	kept[m] = k
	stopEvents := act.OnNodeEvent(k.onEvent)
	stopReloads := act.OnNodeReloaded(k.onReloaded)
	ui.OnCleanup(func() {
		stopEvents()
		stopReloads()
		k.stopTimers()
		delete(kept, m)
	})
	// What was asked of the hub before a reset goes nowhere: the knowledge
	// starts empty, and asks through a scope of the new epoch.
	ui.Watch(m.Epoch.Get, func(int, int) {
		k.stopTimers()
		k.ws = map[string]*Workspace{}
		k.Pending.Set(nil)
		k.scope = act.Scope()
	})
}

// For returns the knowledge of m, which Keep made.
func For(m *state.App) *Knowledge { return kept[m] }

func (k *Knowledge) stopTimers() {
	for _, stop := range k.timers {
		stop()
	}
	k.timers = map[int]func(){}
}

// Workspace returns the knowledge of a workspace as held, making an empty
// one the first time; it loads nothing.
func (k *Knowledge) Workspace(node, workspace string) *Workspace {
	key := node + "/" + workspace
	w, ok := k.ws[key]
	if !ok {
		w = &Workspace{
			Node: node, Name: workspace,
			Knowledge: ui.NewSignal(&Entry{}), Memory: ui.NewSignal(&MemoryEntry{}), Focus: ui.NewSignal(Focus{}),
			cancel: func() {}, cancelMemory: func() {},
		}
		k.ws[key] = w
	}
	return w
}

// Watch keeps a workspace's knowledge in step until the view being made
// goes: the first watcher loads it, and while any watches, its changes and
// its node coming back online when it lacks it load it again.
func (k *Knowledge) Watch(node, workspace string) *Workspace {
	w := k.Workspace(node, workspace)
	w.watchers++
	ui.OnCleanup(func() { w.watchers-- })
	first := w.watchers == 1
	online := func() bool {
		for _, n := range k.m.Nodes.Get() {
			if n.ID == node {
				return n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE
			}
		}
		return false
	}
	// A watch's apply runs at once, and may write signals as a view's body
	// may not.
	ui.Watch(online, func(on, was bool) {
		e := w.Knowledge.Peek()
		if first || on && !was && (!e.Loaded || e.Error != "") {
			first = false
			k.Refresh(node, workspace)
		}
	})
	return w
}

// same keeps the items of before that did not change, so that what shows
// one binds to the same pointer.
func same[T proto.Message](before, now []T, name func(T) string) []T {
	for i, x := range now {
		if j := slices.IndexFunc(before, func(b T) bool { return name(b) == name(x) }); j >= 0 && proto.Equal(before[j], x) {
			now[i] = before[j]
		}
	}
	return now
}

// Refresh loads a workspace's knowledge again; the answer of a load still
// under way is dropped.
func (k *Knowledge) Refresh(node, workspace string) {
	w := k.Workspace(node, workspace)
	w.cancel()
	loading := *w.Knowledge.Peek()
	loading.Loading = true
	w.Knowledge.Set(&loading)
	var res *nodev1.GetKnowledgeResponse
	w.cancel = k.scope.Do(func(ctx context.Context) error {
		var err error
		res, err = k.act.Node(node).Knowledge.GetKnowledge(ctx, &nodev1.GetKnowledgeRequest{Workspace: workspace})
		return err
	}, func(err error) {
		was := w.Knowledge.Peek()
		e := *was
		e.Loading = false
		if err != nil {
			e.Error, e.Unimplemented = toast.Message(err), connect.CodeOf(err) == connect.CodeUnimplemented
		} else {
			e = Entry{
				Notes:  same(was.Notes, res.GetNotes(), (*nodev1.Note).GetName),
				Todos:  same(was.Todos, res.GetTodos(), (*nodev1.ProjectTodo).GetName),
				Plans:  same(was.Plans, res.GetPlans(), (*nodev1.Plan).GetName),
				Loaded: true,
			}
		}
		w.Knowledge.Set(&e)
	})
}

// RefreshMemory lists the agents' files of a workspace again.
func (k *Knowledge) RefreshMemory(node, workspace string) {
	w := k.Workspace(node, workspace)
	w.cancelMemory()
	loading := *w.Memory.Peek()
	loading.Loading = true
	w.Memory.Set(&loading)
	var res *nodev1.ListAgentMemoryResponse
	w.cancelMemory = k.scope.Do(func(ctx context.Context) error {
		var err error
		res, err = k.act.Node(node).Knowledge.ListAgentMemory(ctx, &nodev1.ListAgentMemoryRequest{Workspace: workspace})
		return err
	}, func(err error) {
		was := w.Memory.Peek()
		e := *was
		e.Loading = false
		if err != nil {
			e.Error, e.Unimplemented = toast.Message(err), connect.CodeOf(err) == connect.CodeUnimplemented
		} else {
			e = MemoryEntry{Files: same(was.Files, res.GetFiles(), (*nodev1.AgentMemoryFile).GetPath), Loaded: true}
		}
		w.Memory.Set(&e)
	})
}

// Show asks the workspace's knowledge pane to show a view, and an item of
// it unless "".
func (k *Knowledge) Show(node, workspace string, tab Tab, item string) {
	k.focuses++
	k.Workspace(node, workspace).Focus.Set(Focus{Tab: tab, Item: item, Nonce: k.focuses})
}

func (k *Knowledge) onEvent(node string, ev *nodev1.Event) {
	switch e := ev.GetKind().(type) {
	case *nodev1.Event_Knowledge:
		if w, ok := k.ws[node+"/"+e.Knowledge.GetWorkspace()]; ok && w.watchers > 0 {
			k.Refresh(node, w.Name)
		}
	case *nodev1.Event_WorkspaceRemoved:
		k.forget(func(w *Workspace) bool { return w.Node == node && w.Name == e.WorkspaceRemoved.GetName() })
	}
}

// onReloaded drops what is held of a node that went, or that is not
// watched of one loaded again, and loads the watched ones again, keeping
// what they held should that fail.
func (k *Knowledge) onReloaded(node string, gone bool) {
	k.forget(func(w *Workspace) bool { return w.Node == node && (gone || w.watchers == 0) })
	if gone {
		return
	}
	for _, w := range k.ws {
		if w.Node == node {
			k.Refresh(node, w.Name)
		}
	}
}

// forget empties what is held of the workspaces drop says.
func (k *Knowledge) forget(drop func(*Workspace) bool) {
	for key, w := range k.ws {
		if drop(w) {
			w.cancel()
			w.cancelMemory()
			w.Knowledge.Set(&Entry{})
			w.Memory.Set(&MemoryEntry{})
			if w.watchers == 0 {
				delete(k.ws, key)
			}
		}
	}
}

// ScheduleDelete hides an item at once and deletes it once the undo window
// passes, unless Undo is called first; a failed delete says so and loads
// the workspace again.
func (k *Knowledge) ScheduleDelete(node, workspace string, kind DeleteKind, name, label string) {
	key := node + "/" + workspace
	k.next++
	id := k.next
	pending := slices.DeleteFunc(slices.Clone(k.Pending.Peek()), func(d *PendingDelete) bool {
		if d.Key == key && d.Name == name {
			k.timers[d.ID]()
			delete(k.timers, d.ID)
			return true
		}
		return false
	})
	k.Pending.Set(append(pending, &PendingDelete{ID: id, Key: key, Name: name, Label: label, Expires: k.c.Now().Add(UndoDelete)}))
	k.timers[id] = k.c.After(UndoDelete, func() {
		delete(k.timers, id)
		k.drop(id)
		api := k.act.Node(node).Knowledge
		k.scope.Do(func(ctx context.Context) error {
			var err error
			switch kind {
			case DeleteNote:
				_, err = api.DeleteNote(ctx, &nodev1.DeleteNoteRequest{Name: name})
			case DeleteTodo:
				_, err = api.DeleteTodo(ctx, &nodev1.DeleteTodoRequest{Name: name})
			case DeletePlan:
				_, err = api.DeletePlan(ctx, &nodev1.DeletePlanRequest{Name: name})
			}
			return err
		}, func(err error) {
			if err != nil {
				toast.Show(k.c, toast.Toast{Title: "删除失败", Description: toast.Message(err), Tone: toast.Error})
				k.Refresh(node, workspace)
			}
		})
	})
}

// Undo cancels a delete before it reaches the node.
func (k *Knowledge) Undo(id int) {
	if stop, ok := k.timers[id]; ok {
		stop()
		delete(k.timers, id)
	}
	k.drop(id)
}

func (k *Knowledge) drop(id int) {
	k.Pending.Set(slices.DeleteFunc(slices.Clone(k.Pending.Peek()), func(d *PendingDelete) bool { return d.ID == id }))
}

// Hidden reports whether an item of the workspace waits to be deleted,
// read in a binding.
func (k *Knowledge) Hidden(key string) func(name string) bool {
	return func(name string) bool {
		return slices.ContainsFunc(k.Pending.Get(), func(d *PendingDelete) bool { return d.Key == key && d.Name == name })
	}
}

// TogglePin pins a note or a plan to a session, or takes it off, sending
// the session's pins without those that name what the workspace no longer
// has, which the node would refuse.
func (k *Knowledge) TogglePin(node string, se *nodev1.Session, name string, pinned bool) {
	pins := se.GetKnowledgePins()
	if w, ok := k.ws[node+"/"+se.GetWorkspace()]; ok && w.Knowledge.Peek().Loaded {
		e := w.Knowledge.Peek()
		pins = nil
		for _, p := range ResolveVisiblePins(se.GetKnowledgePins(), e.Notes, e.Plans) {
			pins = append(pins, p.Name)
		}
	}
	next := slices.DeleteFunc(slices.Clone(pins), func(n string) bool { return n == name })
	title := "取消挂接失败"
	if pinned {
		next, title = append(next, name), "挂接失败"
		if slices.Contains(pins, name) {
			next = pins
		}
	}
	var res *nodev1.UpdateSessionResponse
	k.scope.Do(func(ctx context.Context) error {
		var err error
		res, err = k.act.Node(node).Sessions.UpdateSession(ctx, &nodev1.UpdateSessionRequest{Name: se.GetName(), KnowledgePins: &nodev1.KnowledgePins{Names: next}})
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(k.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
			return
		}
		k.act.PutSession(node, res.GetSession())
	})
}
