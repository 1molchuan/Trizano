// Package panes is the panes beside a session's chat (the web client's
// web/src/components/panes/PaneArea.tsx and what it is made of): columns of
// tabs docked beside the chat, one floating over it where there is less
// room, and one pane in a full-screen sheet on a phone, with the work rail's
// toggle, the "new tab" launcher, maximizing, the columns' widths and which
// panes stay mounted out of sight. The state is layout.Panes'.
//
// What each pane shows is its own package's: it registers its view
// (Register) and draws it with Frame; a pane not registered shows that it
// is still to come.
package panes

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Props are what a pane is given: the session whose pane it is, and where
// it shows.
type Props struct {
	M   *state.App
	Act state.Actions
	// Scope is the session's key in layout.Panes, "<node>/sessions/<id>".
	Scope   string
	Key     state.SessionKey
	Session *state.Session
	// Workspace is the session's workspace, and Agent its agent, nil for one
	// its node no longer has.
	Workspace *ui.Memo[*nodev1.Workspace]
	Agent     *ui.Memo[*nodev1.Agent]
	Place     *Placement
}

// WsKey is the key of the session's workspace in layout.Panes.
func (p Props) WsKey() string { return layout.WsKey(p.Key.Node, p.Workspace.Peek().GetName()) }

// Placement is where a pane shows: as a tab of a column, the tab shown or
// one kept out of sight, or alone in a phone's sheet.
type Placement struct {
	// Sheet is the phone's sheet, which Back leaves for the chat.
	Sheet bool
	Back  func()
	// Active reports whether the pane is the tab its column shows; always
	// in a sheet.
	Active func() bool
	// actions are the pane's actions, which its column's header shows while
	// it is the tab shown. Frame keeps them in step with the pane.
	actions *ui.Signal[*actions]
}

type actions struct{ fn func() }

// Inline is the placement of a pane a window lays out itself, as the IDE's
// bottom panel: always the pane shown, its actions those Actions makes.
func Inline() *Placement { return newPlacement(false, nil, func() bool { return true }) }

// Actions makes the actions of the pane placed, in a row of its own that
// follows them as the pane changes them.
func (pl *Placement) Actions() {
	ui.DynamicOn(pl.actions.Get, func(act *actions) {
		if act != nil {
			ui.Row().Style(actionsBox).Children(act.fn)
		}
	})
}

func newPlacement(sheet bool, back func(), active func() bool) *Placement {
	return &Placement{Sheet: sheet, Back: back, Active: active, actions: ui.NewSignal[*actions](nil).OwnedWrite()}
}

// Pane is a kind of pane: what its tab and the launcher show of it, and its
// view.
type Pane struct {
	Title   string
	Icon    *ui.SVG
	Command keys.Command
	// Retain keeps the pane mounted, out of sight, while another tab of its
	// column shows: a terminal keeps its connection, a side chat its scroll,
	// the files their tree. The others mount again when shown.
	Retain bool
	// View makes the pane, with Frame.
	View func(Props)
}

// Panes are the panes by kind (registry.tsx), in layout.Kinds' order.
var Panes = map[layout.Kind]*Pane{
	layout.Tasks:     {Title: "后台任务", Icon: icon.List, Command: keys.PaneTasks},
	layout.Terminal:  {Title: "终端", Icon: icon.SquareTerminal, Command: keys.PaneTerminal, Retain: true},
	layout.Diff:      {Title: "Git", Icon: icon.GitBranch, Command: keys.PaneDiff},
	layout.Files:     {Title: "文件", Icon: icon.Folder, Command: keys.PaneFiles, Retain: true},
	layout.Knowledge: {Title: "项目知识", Icon: icon.BookOpen, Command: keys.PaneKnowledge, Retain: true},
	layout.Sidechat:  {Title: "侧栏对话", Icon: icon.MessageCircle, Command: keys.PaneSidechat, Retain: true},
	layout.Services:  {Title: "服务", Icon: icon.Server, Command: keys.PaneServices},
	layout.Browser:   {Title: "浏览器", Icon: icon.Globe, Command: keys.PaneBrowser, Retain: true},
}

func init() {
	for kind, p := range Panes {
		p.View = func(pr Props) {
			Frame(pr, kind, FrameOptions{}, func() { Empty(p.Icon, "这个窗格还在迁移中", "", nil) })
		}
	}
}

// Register gives kind its view, for the package of a pane to call as it
// starts (init).
func Register(kind layout.Kind, view func(Props)) { Panes[kind].View = view }

// Use returns the panes' state of the window whose view is being made.
// The editor's pool lets go of the buffer of a file no tab holds any more.
func Use() *layout.Panes { return layout.UsePanes(editor.Close) }
