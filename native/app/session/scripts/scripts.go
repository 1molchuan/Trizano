// Package scripts is the project scripts of workspaces: the commands kept
// with a workspace or in its scripts.json manifests, which run in terminals
// of their own (web/src/state/scripts.ts and lib/scripts.ts). Each
// workspace's list is fetched as a view first watches it, and again as its
// node tells the workspace changed or loads its state again.
package scripts

import (
	"context"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Icons are the scripts' icons, and Titles their names (SCRIPT_ICONS,
// SCRIPT_ICON_TITLES), in the order the scripts dialog offers them.
var (
	Order = []nodev1.ScriptIcon{
		nodev1.ScriptIcon_SCRIPT_ICON_UNSPECIFIED, nodev1.ScriptIcon_SCRIPT_ICON_TEST, nodev1.ScriptIcon_SCRIPT_ICON_LINT,
		nodev1.ScriptIcon_SCRIPT_ICON_BUILD, nodev1.ScriptIcon_SCRIPT_ICON_DEBUG, nodev1.ScriptIcon_SCRIPT_ICON_CONFIGURE,
	}
	Icons = map[nodev1.ScriptIcon]*ui.SVG{
		nodev1.ScriptIcon_SCRIPT_ICON_UNSPECIFIED: icon.Play, nodev1.ScriptIcon_SCRIPT_ICON_TEST: icon.FlaskConical,
		nodev1.ScriptIcon_SCRIPT_ICON_LINT: icon.ListChecks, nodev1.ScriptIcon_SCRIPT_ICON_BUILD: icon.Hammer,
		nodev1.ScriptIcon_SCRIPT_ICON_DEBUG: icon.Bug, nodev1.ScriptIcon_SCRIPT_ICON_CONFIGURE: icon.Settings2,
	}
	Titles = map[nodev1.ScriptIcon]string{
		nodev1.ScriptIcon_SCRIPT_ICON_UNSPECIFIED: "播放", nodev1.ScriptIcon_SCRIPT_ICON_TEST: "测试",
		nodev1.ScriptIcon_SCRIPT_ICON_LINT: "检查", nodev1.ScriptIcon_SCRIPT_ICON_BUILD: "构建",
		nodev1.ScriptIcon_SCRIPT_ICON_DEBUG: "调试", nodev1.ScriptIcon_SCRIPT_ICON_CONFIGURE: "配置",
	}
)

// Whole are the scripts that apply to the whole workspace, those bound to no
// file extensions.
func Whole(list []*nodev1.ProjectScript) []*nodev1.ProjectScript {
	var out []*nodev1.ProjectScript
	for _, sc := range list {
		if len(sc.GetExtensions()) == 0 {
			out = append(out, sc)
		}
	}
	return out
}

// Entry is a workspace's scripts as last listed, and why the last listing
// failed, "" when it did not.
type Entry struct {
	Scripts []*nodev1.ProjectScript
	Error   string
}

type key struct{ node, workspace string }

// Scripts is the scripts of one window's model, by workspace. All of it is
// for the main thread.
type Scripts struct {
	m       *state.App
	act     state.Actions
	c       *ui.Context
	scope   state.Scope
	entries map[key]*ui.Signal[*Entry]
	watched map[key]int
	// seq counts each workspace's fetches, so that only the last one's answer
	// is taken.
	seq map[key]int
}

var (
	allMu sync.Mutex
	all   = map[*state.App]*Scripts{}
)

// Keep keeps the scripts of the window's model as long as its view lasts:
// their fetches run in its scope, and its node's events keep them current.
// Call it once in the window's view.
func Keep(m *state.App, act state.Actions) {
	s := &Scripts{m: m, act: act, c: ui.Current(), scope: act.Scope(), entries: map[key]*ui.Signal[*Entry]{}, watched: map[key]int{}, seq: map[key]int{}}
	allMu.Lock()
	all[m] = s
	allMu.Unlock()
	stopEvents := act.OnNodeEvent(func(node string, ev *nodev1.Event) {
		if w := ev.GetWorkspace(); w != nil {
			s.reload(key{node, w.GetWorkspace().GetName()})
		}
		if r := ev.GetWorkspaceRemoved(); r != nil {
			s.forget(func(k key) bool { return k == key{node, r.GetName()} })
		}
	})
	stopReloads := act.OnNodeReloaded(func(node string, gone bool) {
		s.forget(func(k key) bool { return k.node == node && (gone || s.watched[k] == 0) })
		for k := range s.watched {
			if k.node == node && !gone {
				s.load(k)
			}
		}
	})
	epoch := m.Epoch.Peek()
	ui.Watch(m.Epoch.Get, func(e, _ int) {
		if e != epoch {
			epoch = e
			s.forget(func(key) bool { return true })
		}
	})
	ui.OnCleanup(func() {
		stopEvents()
		stopReloads()
		allMu.Lock()
		delete(all, m)
		allMu.Unlock()
	})
}

// Of returns the scripts Keep keeps for the window's model.
func Of(m *state.App) *Scripts {
	allMu.Lock()
	defer allMu.Unlock()
	return all[m]
}

func (s *Scripts) entry(k key) *ui.Signal[*Entry] {
	e, ok := s.entries[k]
	if !ok {
		e = ui.NewSignalFunc[*Entry](nil, nil)
		s.entries[k] = e
	}
	return e
}

// Watch keeps the scripts of a node's workspace loaded while the view being
// made lasts, and returns them, bound: the workspace's own until the list
// answers.
func (s *Scripts) Watch(node, workspace string) func() Entry {
	k := key{node, workspace}
	s.watched[k]++
	ui.OnCleanup(func() {
		if s.watched[k]--; s.watched[k] == 0 {
			delete(s.watched, k)
		}
	})
	// The first watcher fetches; a watch's apply runs at once, and may write
	// signals as a view's body may not.
	first := s.watched[k] == 1
	ui.Watch(s.m.Epoch.Get, func(int, int) {
		if first {
			first = false
			s.load(k)
		}
	})
	return func() Entry { return s.Get(node, workspace) }
}

// Get returns the scripts of a node's workspace as last fetched for whoever
// watches them, fetching none of its own: the workspace's own until a list
// answers. It reads the signals, so that a binding calling it follows them.
func (s *Scripts) Get(node, workspace string) Entry {
	if got := s.entry(key{node, workspace}).Get(); got != nil {
		return *got
	}
	return Entry{Scripts: s.workspace(node, workspace).GetScripts()}
}

// workspace is the node's workspace of the name, nil while unknown.
func (s *Scripts) workspace(node, name string) *nodev1.Workspace {
	for _, n := range s.m.Nodes.Get() {
		if n.ID != node {
			continue
		}
		for _, w := range n.Workspaces.Get() {
			if w.GetName() == name {
				return w
			}
		}
	}
	return nil
}

func (s *Scripts) load(k key) {
	s.seq[k]++
	seq := s.seq[k]
	var res *nodev1.ListScriptsResponse
	s.scope.Do(func(ctx context.Context) (err error) {
		res, err = s.act.Node(k.node).Workspaces.ListScripts(ctx, &nodev1.ListScriptsRequest{Workspace: k.workspace})
		return err
	}, func(err error) {
		if s.seq[k] != seq {
			return
		}
		if err != nil {
			toast.Show(s.c, toast.Toast{Title: "无法加载脚本清单", Description: toast.Message(err), Tone: toast.Error})
			s.entry(k).Set(&Entry{Error: toast.Message(err)})
			return
		}
		s.entry(k).Set(&Entry{Scripts: res.GetScripts()})
	})
}

// reload fetches a workspace's scripts again if a view watches them or they
// were fetched.
func (s *Scripts) reload(k key) {
	if s.watched[k] > 0 || s.entry(k).Peek() != nil {
		s.load(k)
	}
}

// Reload fetches a workspace's scripts again, as its .trizano/scripts.json
// was saved.
func (s *Scripts) Reload(node, workspace string) { s.reload(key{node, workspace}) }

// forget drops what was fetched of the workspaces drop names.
func (s *Scripts) forget(drop func(key) bool) {
	for k, e := range s.entries {
		if drop(k) {
			s.seq[k]++
			e.Set(nil)
		}
	}
}

// Run runs a script of the whole workspace in a terminal docked in the
// panes, which show calls with the terminal's name: the one already running
// it, or one made for it (runScript).
func (s *Scripts) Run(scope state.Scope, node, workspace string, sc *nodev1.ProjectScript, show func(terminal string)) {
	for _, n := range s.m.Nodes.Peek() {
		if n.ID != node {
			continue
		}
		for _, t := range n.Terminals.Peek() {
			if i := t.Info.Peek(); i.GetDocked() && i.GetWorkspace() == workspace && i.GetScript() == sc.GetId() && i.GetState() == nodev1.TerminalState_TERMINAL_STATE_RUNNING {
				show(t.Name)
				return
			}
		}
	}
	var res *nodev1.CreateTerminalResponse
	scope.Do(func(ctx context.Context) (err error) {
		res, err = s.act.Node(node).Terminals.CreateTerminal(ctx, &nodev1.CreateTerminalRequest{Workspace: workspace, Script: sc.GetId(), Docked: true})
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(s.c, toast.Toast{Title: "无法运行「" + sc.GetName() + "」", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		show(res.GetTerminal().GetName())
	})
}
