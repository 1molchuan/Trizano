package ide

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/gitpane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// The sizes the sidebars are dragged between, and the room the editor
	// keeps (SIDEBAR, AUX, EDITOR_MIN), the activity bar's width, and the
	// least the bottom panel is dragged to (PANEL_MIN).
	sidebarMin, sidebarMax = 170, 640
	auxMin, auxMax         = 340, 900
	editorMin              = 280
	activityWidth          = 44
	panelMin               = 100
	// panelShare is how much of the body the panel is dragged up to.
	panelShare = 0.75
)

// widths are the two sidebars as they are drawn.
type widths struct{ sidebar, aux float64 }

func clamp(v, lo, hi float64) float64 { return float64(int(max(lo, min(hi, v)) + 0.5)) }

// fitWidths fits the two sidebars inside the room the row has, keeping the
// editor's least (fitSidebarWidths): the sidebar gives way first, then the
// chat, then both in step.
func fitWidths(avail float64, sidebarOpen, auxOpen bool, sidebarRaw, auxRaw float64) widths {
	sb, aux := clamp(sidebarRaw, sidebarMin, sidebarMax), clamp(auxRaw, auxMin, auxMax)
	if avail <= 0 {
		return widths{sb, aux}
	}
	room := max(0, avail-editorMin)
	switch {
	case sidebarOpen && auxOpen:
		if excess := sb + aux - room; excess > 0 {
			cutSide := min(excess, sb-sidebarMin)
			sb -= cutSide
			cutAux := min(excess-cutSide, aux-auxMin)
			aux -= cutAux
			if rem := excess - cutSide - cutAux; rem > 0 {
				ratio := 0.0
				if total := sb + aux; total > 0 {
					ratio = max(0, (total-rem)/total)
				}
				sb, aux = float64(int(sb*ratio)), float64(int(aux*ratio))
			}
		}
	case sidebarOpen:
		sb = min(sb, room)
	case auxOpen:
		aux = min(aux, room)
	}
	return widths{sb, aux}
}

// bench is the workbench of a project (Workbench).
type bench struct {
	*window
	node, projectName, wsName, wsKey string
	worktree                         string
	// place is what the route says of the project: the session the agent
	// panel shows and the file to open.
	place   *ui.Memo[Place]
	ws      *ui.Memo[*nodev1.Workspace]
	session *ui.Memo[*state.Session]
	// at is the session's scope in the panes and the drafts, or the window's
	// own with none.
	at *ui.Memo[string]
	// creating is the path being asked for of a new file, nil for none.
	creating *ui.Signal[*string]
	part     *filespane.Part
	outline  *outlineState
	snips    *snippetState
	tree     *git.Tree
	sync     *gitpane.Sync
	// branchOpen is the branch list of the source control view dropped down,
	// which the status bar's branch asks for too.
	branchOpen *ui.Signal[bool]
	rv         *review.Entry
	queue      *reviewQueue
	// cursor is where the caret of the file shown was last, for the status
	// bar of a file the editor does not show.
	cursor *ui.Signal[Location]
	// suppress is the place a jump through the history is going to, whose
	// caret move is not a place to record.
	suppress *Location
	// sidebarLive and auxLive are the widths while a handle drags them.
	sidebarLive, auxLive, panelLive *ui.Signal[float64]
	fitted                          *ui.Memo[widths]
	row                             ui.Element
	// bodyHeight is the editor column's height, which the panel is dragged
	// up to three quarters of; panelMounted that the panel is made, once shown
	// and until it has been folded away for a while.
	bodyHeight   *ui.Signal[float32]
	panelMounted *ui.Signal[bool]
	// restoring is the dialog of the files discarded, open.
	restoring *ui.Signal[bool]
	// ls is the workspace's language session; panelTab is the bottom
	// panel's tab shown; pending is a place to put the caret at once its
	// file shows (language.go).
	ls         *lsp.Space
	panelTab   *ui.Signal[string]
	pending    *Location
	searchTerm *ui.Signal[string]
}

var (
	// The row of the bars and the editor.
	benchRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip))
	sideBox  = s.Of(s.MinWidth(0), s.NoShrink(true), s.Background(theme.Sidebar), s.MinHeight(0))
	bodyBox  = s.Of(s.MinWidth(0), s.Grow(1), s.MinHeight(0))
	// The chat's side: bg-background, a border-strong/60 line at its edge.
	auxBox = s.Of(s.MinWidth(0), s.NoShrink(true), s.Background(s.Palette.Background), s.MinHeight(0), s.Overflow(s.Clip), s.BorderColor(s.Palette.BorderStrong.Alpha(0.6)))
)

// workbench makes the IDE window on a workspace of a node.
func (w *window) workbench(t target, ws *nodev1.Workspace) {
	node, wsName := t.node.ID, ws.GetName()
	b := &bench{window: w, node: node, projectName: t.project.GetName(), worktree: t.worktree, wsName: wsName, wsKey: layout.WsKey(node, wsName),
		cursor: ui.NewSignal(Location{}), sidebarLive: ui.NewSignal(0.0), auxLive: ui.NewSignal(0.0), panelLive: ui.NewSignal(0.0), bodyHeight: ui.NewSignal(float32(0)), panelMounted: ui.NewSignal(false), creating: ui.NewSignal[*string](nil), restoring: ui.NewSignal(false), panelTab: ui.NewSignal(tabTerminal)}
	b.place = ui.NewMemo(func() Place {
		p, _ := PlaceOf(w.n.Current())
		return p
	})
	b.ws = ui.NewMemo(func() *nodev1.Workspace { return ws })
	b.session = ui.NewMemo(func() *state.Session {
		if k := b.place.Get().Key(); k.Session != "" {
			return w.m.Session(k)
		}
		return nil
	})
	b.at = ui.NewMemo(func() string {
		if k := b.place.Get().Key(); k.Session != "" {
			return k.Node + "/sessions/" + k.Session
		}
		return newChatScope(b.wsKey)
	})
	b.tree = git.For(w.m, w.act).Watch(git.Key{Node: node, Workspace: wsName}, false)
	b.sync, b.branchOpen = b.newSync(), ui.NewSignal(false)
	b.rv = review.For(w.m, w.act).Watch(node, wsName)
	b.queue = b.newReviewQueue()
	panelPlace := panes.Inline()
	props := panes.Props{M: w.m, Act: w.act, Scope: b.at.Peek(), Key: state.SessionKey{Node: node}, Session: b.session.Peek(), Workspace: b.ws, Place: panelPlace}
	b.part = w.files.Part(props, filespane.PartHooks{
		ShowInTree: b.showInTree,
		ShowAgent:  func() { b.lay.Aux.Set(true) },
		Session:    b.session.Get,
		Scope:      b.at.Get,
		OnCursor:   b.onCursor,
		// Typing in a file takes the editor off the agent's files.
		OnEdit: func() {
			if b.place.Peek().Session != "" {
				b.ps.SetFollowAgent(b.at.Peek(), false)
			}
		},
		ShowTerminal: func(name string) {
			b.ps.SetTerminal(b.wsKey, name)
			b.panelTab.Set(tabTerminal)
			b.lay.Panel.Set(true)
		},
	})
	b.searchTerm = ui.NewSignal("")
	b.outline = newOutline(b)
	b.commands = b.commandsOf

	b.effects()
	b.language()
	b.snippets()
	b.vim()
	b.followFileOps()
	title := func() string {
		if ws := b.ws.Get(); ws != nil {
			return ws.GetTitle() + " · " + w.nodeTitle(node)
		}
		return "打开项目…"
	}
	b.titleBar(func() { w.picker(title) }, b.navButtons, b.layoutButtons)
	b.row = ui.Row().Style(benchRow, s.Reverse(func() bool { return w.set.IDESideBarLocation.Get() == settings.SideRight }))
	b.fitted = ui.NewMemo(func() widths {
		avail := float64(b.row.Size().Get().Width)
		if avail > 0 {
			if w.set.IDEActivityBarLocation.Get() == settings.BarDefault {
				avail -= activityWidth
			}
			for _, open := range []*ui.Signal[bool]{w.lay.Sidebar, w.lay.Aux} {
				if open.Get() {
					avail--
				}
			}
		}
		return fitWidths(avail, w.lay.Sidebar.Get(), w.lay.Aux.Get(), w.lay.SidebarWidth.Get(), w.lay.AuxWidth.Get())
	})
	b.row.Children(func() {
		ui.Show(func() bool { return w.set.IDEActivityBarLocation.Get() == settings.BarDefault }, func() { b.activityBar(false) })
		b.primarySidebar()
		b.bodyColumn(panelPlace, props)
		b.auxSide()
	})
	ui.DialogBase(b.outline.picking, b.outline.dialog)
	b.restoreDialog()
	ui.Show(w.set.IDEStatusBarVisible.Get, func() { w.statusBar(b.statusItems) })
}

// nodeTitle is the machine's name.
func (w *window) nodeTitle(node string) string {
	for _, n := range w.m.Nodes.Peek() {
		if n.ID == node {
			return n.Info.Get().GetTitle()
		}
	}
	return node
}

// showInTree shows a folder or file of the open file's path in the explorer.
func (b *bench) showInTree(path string) {
	b.lay.Open(layout.IDEFiles)
	b.c.Post(func() { b.files.Reveal(b.wsKey, path, path != b.openFile()) })
}

// effects are what the window does as its state changes: telling the panes
// it shows the project, opening the file the route names, the panel for a
// command asked of its terminal and source control for a diff asked for,
// and following the agent.
func (b *bench) effects() {
	var leave func()
	ui.Watch(b.at.Get, func(scope, _ string) {
		if leave != nil {
			leave()
		}
		leave = b.ps.ShowIDE(b.wsKey, scope)
	})
	ui.OnCleanup(func() { leave() })
	type opening struct {
		file string
		line int
	}
	ui.Watch(func() opening { p := b.place.Get(); return opening{p.File, p.Line} }, func(o, _ opening) {
		if o.file != "" {
			b.files.Refresh(b.wsKey)
			b.ps.ShowFile(b.wsKey, o.file, o.line)
		}
	})
	// The chat's "在终端运行" and its notes on diff lines come here.
	ui.Watch(func() bool { _, ok := b.ps.PendingCommand(b.wsKey); return ok }, func(pending, _ bool) {
		if pending {
			b.lay.Panel.Set(true)
		}
	})
	ui.Watch(func() bool { _, ok := b.ps.DiffJump(b.wsKey); return ok }, func(jump, _ bool) {
		if jump {
			b.lay.Open(layout.IDEGit)
		}
	})
	b.follow()
	b.keys()
}

// follow goes to each file the agent of the panel's session changes, unless
// following is paused; not to what it changed before (useFollow).
func (b *bench) follow() {
	var release func()
	ui.Watch(func() state.SessionKey { return b.place.Get().Key() }, func(k, _ state.SessionKey) {
		if release != nil {
			release()
			release = nil
		}
		if k.Session != "" {
			release = b.act.Watch(k)
		}
	})
	ui.OnCleanup(func() {
		if release != nil {
			release()
		}
	})
	type change struct{ key, path string }
	latest := ui.NewMemo(func() change {
		se := b.session.Get()
		ws := b.ws.Get()
		if se == nil {
			return change{}
		}
		items := b.m.Timeline(se.Key).Items.Get()
		for i := len(items) - 1; i >= 0; i-- {
			it := items[i]
			changes := worklog.ChangesOf(it.Value.Get().GetTool())
			for j := len(changes) - 1; j >= 0; j-- {
				if t := filespane.TargetOf(ws, "", changes[j].GetPath()); !t.External && t.Path != "" {
					return change{fmt.Sprintf("%s:%d:%s", it.ID, j, t.Path), t.Path}
				}
			}
		}
		return change{}
	})
	var seenOf, seenKey string
	ui.Watch(func() [2]string { return [2]string{b.place.Get().Session, latest.Get().key} }, func(now, _ [2]string) {
		if b.place.Peek().Session == "" {
			return
		}
		if seenOf != now[0] {
			seenOf, seenKey = now[0], now[1]
			return
		}
		if now[1] == seenKey {
			return
		}
		seenKey = now[1]
		if now[1] != "" {
			b.ps.FollowFile(b.at.Peek(), b.wsKey, latest.Peek().path)
		}
	})
}

// keys registers the shortcuts of the window's commands that its parts
// answer.
func (b *bench) keys() {
	l := b.lay
	keys.Handle(keys.SidebarToggle, func() { l.Toggle(l.Sidebar) })
	keys.Handle(keys.PaneTerminal, func() { l.Toggle(l.Panel) })
	keys.Handle(keys.PaneToggleArea, func() { l.Toggle(l.Aux) })
	keys.Handle(keys.PaneFiles, func() { l.Open(layout.IDEFiles) })
	keys.Handle(keys.PaneDiff, func() { l.Open(layout.IDEGit) })
	keys.Handle(keys.NavBack, func() { b.jump(b.hist.Back(b.wsKey)) })
	keys.Handle(keys.NavForward, func() { b.jump(b.hist.Forward(b.wsKey)) })
	ui.Show(func() bool { return b.set.CanOpenIn(b.c) }, func() {
		keys.Handle(keys.EditorOpen, func() { session.OpenFile(b.c, b.node, b.ws.Peek().GetPath(), 0, true) })
	})
	ui.Show(func() bool { return !l.Panel.Get() }, func() { keys.Handle(keys.TerminalNew, b.newTerminal) })
	ui.Show(func() bool { return !b.ps.Files(b.wsKey).Reviewing && b.part.InEditor() }, func() { keys.Handle(keys.FileSave, b.part.Save) })
}

// newTerminal opens the panel with a terminal of the workspace's: a panel
// that is not made yet starts one itself when none is docked.
func (b *bench) newTerminal() {
	had := false
	for _, n := range b.m.Nodes.Peek() {
		if n.ID != b.node {
			continue
		}
		for _, t := range n.Terminals.Peek() {
			if i := t.Info.Peek(); i.GetDocked() && i.GetWorkspace() == b.wsName && i.GetAgent() == "" {
				had = true
			}
		}
	}
	mounted := b.panelMounted.Peek()
	b.panelTab.Set(tabTerminal)
	b.lay.Panel.Set(true)
	if mounted || had {
		b.c.Post(func() { keys.Run(keys.TerminalNew) })
	}
}

// jump goes to a place of the history, which is not recorded again.
func (b *bench) jump(loc Location, ok bool) {
	if !ok {
		return
	}
	b.suppress = &loc
	if st := editor.Active().Status.Peek(); loc.Path == b.openFile() && st != nil && st.Path == loc.Path {
		editor.Active().RevealPosition(loc.Line, loc.Column)
		return
	}
	b.ps.ShowFile(b.wsKey, loc.Path, loc.Line)
}

// onCursor is the caret of the open file moving: a place to remember, unless
// it is where a jump through the history was going.
func (b *bench) onCursor(path string, line, col int) {
	at := Location{path, line, col}
	b.cursor.Set(at)
	if b.suppress != nil && b.suppress.Path == path {
		b.suppress = nil
		return
	}
	b.hist.Record(b.wsKey, at)
}

// navButtons are the title bar's arrows through the places visited.
func (b *bench) navButtons() {
	for _, a := range []struct {
		ic    *ui.SVG
		label string
		cmd   keys.Command
		can   func() bool
		go_   func()
	}{
		{icon.ArrowLeft, "返回", keys.NavBack, func() bool { return b.hist.CanBack(b.wsKey) }, func() { keys.Run(keys.NavBack) }},
		{icon.ArrowRight, "前进", keys.NavForward, func() bool { return b.hist.CanForward(b.wsKey) }, func() { keys.Run(keys.NavForward) }},
	} {
		iconButton(a.ic, a.label, 24, 14).Tooltip(panes.Hint(a.label, a.cmd)).Disabled(func() bool { return !a.can() }).Style(s.Disabled(s.Opacity(0.35))).OnClick(a.go_)
	}
}

// layoutButtons are the title bar's toggles of the sidebar, the panel and the
// chat, and the menu of the layout.
func (b *bench) layoutButtons() {
	swapped := func() bool { return b.set.IDESideBarLocation.Get() == settings.SideRight }
	toggle := func(label string, ic func() *ui.SVG, on *ui.Signal[bool], cmd keys.Command) {
		btn := ui.ButtonBase().Label(label).Tooltip(panes.Hint(label, cmd)).Checked(on.Get).Style(barButton, size24, s.When(on, s.TextColor(s.Palette.Text))).
			OnClick(func() { b.lay.Toggle(on) })
		btn.Children(func() {
			ui.DynamicOn(func() *ui.SVG { return ic() }, func(i *ui.SVG) { icon.Of(i, 16) })
		})
	}
	toggle("主侧栏", func() *ui.SVG {
		if swapped() {
			return icon.PanelRight
		}
		return icon.PanelLeft
	}, b.lay.Sidebar, keys.SidebarToggle)
	toggle("终端面板", func() *ui.SVG { return icon.PanelBottom }, b.lay.Panel, keys.PaneTerminal)
	toggle("智能体对话", func() *ui.SVG {
		if swapped() {
			return icon.PanelLeft
		}
		return icon.PanelRight
	}, b.lay.Aux, keys.PaneToggleArea)
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("布局选项").Tooltip("布局选项").Style(barButton, size24, s.When(open, lit)).Children(func() { icon.Of(icon.Ellipsis, 16) })
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, 240)
		menu.Switch(mb, icon.ArrowLeftRight, "对话在左、文件在右", swapped, func() {
			if swapped() {
				b.set.IDESideBarLocation.Set(settings.SideLeft)
			} else {
				b.set.IDESideBarLocation.Set(settings.SideRight)
			}
		})
	}, ui.Placement{Align: s.End})
}

// statusItems are what the status bar says of the project: its machine, the
// branch, what awaits review, the agent at work, then the editor's status and
// the account limits.
func (b *bench) statusItems() {
	n := b.window.nodeOf(b.node)
	ui.Row().Style(statusItem).Tooltip(n.Info.Peek().GetTransport()).Children(func() {
		ui.Box().Style(theme.Dot, s.Dynamic(func() s.Attr {
			if n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				return s.Background(theme.SuccessForeground)
			}
			return s.Background(s.Palette.TextMuted.Alpha(0.5))
		}))
		ui.Text(func() string { return n.Info.Get().GetTitle() })
	})
	ui.Show(func() bool { st := b.tree.Status.Get(); return st.GetRepository() && st.GetBranch() != "" }, b.branchStatus)
	count := b.reviewFiles
	ui.Show(func() bool { return count() > 0 }, func() {
		ui.ButtonBase().Label("待审阅").Style(statusButton).OnClick(func() { b.lay.Open(layout.IDEReview) }).Children(func() {
			icon.Of(icon.CircleDot, 12)
			ui.Text(func() string { return fmt.Sprintf("%d 个文件待审阅", count()) })
		})
	})
	ui.Show(func() bool {
		se := b.session.Get()
		return se != nil && se.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING
	}, func() {
		ui.Row().Style(statusItem).Children(func() {
			ui.Box().Style(theme.Dot, statusDot)
			ui.Text("智能体正在工作")
		})
	})
	b.problemCounts()
	ui.Box().Style(s.Grow(1))
	b.serverItem()
	st := editor.Active().Status
	shown := func() bool {
		v := st.Get()
		return v != nil && v.WsKey == b.wsKey && v.Path == b.ps.Files(b.wsKey).Active
	}
	ui.Show(shown, func() { b.editorItems(func() *editor.Status { return st.Get() }) }, func() {
		ui.Show(func() bool { return b.cursor.Get().Path != "" && b.cursor.Get().Path == b.ps.Files(b.wsKey).Active }, func() {
			ui.Text(func() string { return fmt.Sprintf("行 %d，列 %d", b.cursor.Get().Line, b.cursor.Get().Column) }).Style(statusItem, s.FontFeatures("tnum"))
		})
	})
	usageRing(b.window)
}

func (w *window) nodeOf(id string) *state.Node {
	return w.m.Nodes.Peek()[slices.IndexFunc(w.m.Nodes.Peek(), func(n *state.Node) bool { return n.ID == id })]
}

// reviewCounts is what awaits review, nothing until it is known.
func (b *bench) reviewCounts() review.Counts {
	if c := b.rv.Counts.Get(); c != nil {
		return *c
	}
	return review.Counts{}
}

// reviewFiles is how many files await review.
func (b *bench) reviewFiles() int { return int(b.reviewCounts().Files) }

// openFile is the file shown in the editor group, read once: for a handler.
func (b *bench) openFile() string {
	return ui.Untrack(func() string { return b.ps.Files(b.wsKey).Active })
}
