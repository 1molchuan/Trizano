// Package session is a session's page around its timeline and composer, the
// web client's web/src/components/session: the header atop the chat, the
// session's actions that the header's title menu, the sidebar's menu and
// the command palette share, the handoff, native import and scripts
// dialogs, opening the session's directory in an editor, and the context
// popover over the composer.
//
// Host, made once in the window's view, holds what outlasts a header (the
// dialogs, the context popover's state, the scope the actions' calls run
// in), so that the actions and the dialogs are reached from anywhere with
// the window's context, as the web's module functions are.
package session

import (
	"net/url"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the session's page asks of packages it does not import.
type Hooks struct {
	// Search opens or closes the search of the session's timeline.
	Search func(key state.SessionKey)
	// OpenURL opens an editor's link on this device.
	OpenURL func(link string)
	// ShowTerminal shows a terminal of the workspace in the panes of the
	// session's scope, as a script runs in it.
	ShowTerminal func(scope, wsKey, terminal string)
	// OpenFile opens a file the session touched in its panes, from its
	// worktree or outside its workspace too.
	OpenFile func(key state.SessionKey, path string)
}

// host is a window's session actions and what they open.
type host struct {
	m       *state.App
	act     state.Actions
	c       *ui.Context
	scope   state.Scope
	hooks   Hooks
	nav     *nav.Nav
	split   *layout.Split
	set     *settings.Settings
	undo    *model.Undo
	scripts *scripts.Scripts
	// The dialogs, each open while its request is not nil, and the session
	// whose context popover is open, the zero key for none.
	handoff *ui.Signal[*handoffRequest]
	script  *ui.Signal[*scriptRequest]
	imports *ui.Signal[*importRequest]
	context *ui.Signal[state.SessionKey]
}

// bare is a button without MyGo's own look: no face, border or padding, its
// content from the start, shrinking as a row needs; its states are the
// styles' after it.
var bare = s.Of(s.Padding(0), s.Gap(0), s.Radius(0), s.Background(s.Transparent), s.BorderWidth(0), s.Justify(s.Start), s.Shrink(1),
	s.Cursor(s.CursorPointer), s.Hover(), s.Pressed())

// hosts are the windows' hosts, by their contexts.
var hosts = map[*ui.Context]*host{}

// Host keeps the window's session actions, its dialogs and the scripts of
// its workspaces. Call it once in the window's view.
func Host(m *state.App, act state.Actions, hooks Hooks) {
	c := ui.Current()
	scripts.Keep(m, act)
	h := &host{
		m: m, act: act, c: c, scope: act.Scope(), hooks: hooks, nav: nav.Use(), split: layout.UseSplit(), set: settings.Use(),
		undo: model.UseUndo(), scripts: scripts.Of(m),
		handoff: ui.NewSignal[*handoffRequest](nil), script: ui.NewSignal[*scriptRequest](nil), imports: ui.NewSignal[*importRequest](nil),
		context: ui.NewSignal(state.SessionKey{}),
	}
	hosts[c] = h
	ui.OnCleanup(func() { delete(hosts, c) })
	ui.DynamicOn(h.handoff.Get, func(r *handoffRequest) {
		if r != nil {
			handoffDialog(h, r)
		}
	})
	ui.DynamicOn(h.script.Get, func(r *scriptRequest) {
		if r != nil {
			scriptDialog(h, r)
		}
	})
	ui.DynamicOn(h.imports.Get, func(r *importRequest) {
		if r != nil {
			importDialog(h, r)
		}
	})
}

// attempt is the done of a call whose failure a toast tells under title, as
// the web's attempt: then runs once it succeeded.
func (h *host) attempt(title string, then func()) func(error) {
	return func(err error) {
		if err != nil {
			toast.Show(h.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
			return
		}
		then()
	}
}

// nodeOf is the node of the id, nil while unknown. It reads the signals,
// so that a binding calling it follows them.
func nodeOf(m *state.App, id string) *state.Node {
	for _, n := range m.Nodes.Get() {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// workspaceOf is the node's workspace of the name, nil for none.
func workspaceOf(n *state.Node, name string) *nodev1.Workspace {
	for _, w := range n.Workspaces.Get() {
		if w.GetName() == name {
			return w
		}
	}
	return nil
}

// agentOf is the node's agent of the id, nil for one it no longer has.
func agentOf(n *state.Node, id string) *nodev1.Agent {
	for _, a := range n.Agents.Get() {
		if a.GetId() == id {
			return a
		}
	}
	return nil
}

// scopeOf is the session's key in the panes' state, "<node>/sessions/<id>".
func scopeOf(key state.SessionKey) string { return key.Node + "/sessions/" + key.Session }

// idOf is the last segment of a resource name.
func idOf(name string) string { return name[strings.LastIndex(name, "/")+1:] }

// isDiscussion reports whether a session is a discussion room.
func isDiscussion(info *nodev1.Session) bool { return info.GetAgent() == "discussion" }

// online reports whether a node is connected.
func online(n *state.Node) bool { return n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE }

// hubHost is the host this device reaches the hub at.
func (h *host) hubHost() string {
	u, _ := url.Parse(h.act.Hub().URL)
	return u.Hostname()
}

// tildePath is the path with the node's home as "~"; the home is unknown
// while the node is offline.
func tildePath(path, home string) string {
	if home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + path[len(home):]
	}
	return path
}
