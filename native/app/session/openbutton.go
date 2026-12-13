package session

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// OpenInButton: h-7 rounded-lg border-border/80, the editor's part w-7
	// and the chevron's w-5, a rule between them while hovered.
	openBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Height(28), s.NoShrink(true), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)))
	openPart = s.Of(bare, s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	openMain = s.Of(openPart, s.Width(26), s.Radius(7, 0, 0, 7))
	openMore = s.Of(openPart, s.Width(20), s.Radius(0, 7, 7, 0), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
	openOn   = s.Background(s.Palette.SurfaceHover)
	openRule = s.Of(s.Width(1), s.Height(16), s.AlignSelf(s.Center), s.Background(s.Palette.Border), s.Opacity(0), s.GroupHover(s.Opacity(1)))
	// A menu drawn here as the web's MenuPopup: rounded-lg border bg-popover
	// shadow-lg/5; its items min-h-7 rounded-sm px-2 py-1 gap-2 text-sm,
	// their icons size-4 at 80%; a group's label px-2 py-1.5 text-xs
	// medium muted; a rule mx-2 my-1.
	menuPanel = s.Of(s.Gap(0), s.Padding(6), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG)
	menuItem  = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(28), s.Gap(8), s.Padding(4, 8), s.Radius(theme.RadiusSM), theme.TextSM, s.TextColor(s.Palette.Text),
		s.Background(s.Transparent), s.BorderWidth(0), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	menuIcon  = s.Opacity(0.8)
	menuGroup = s.Of(s.Padding(6, 8), theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
	menuRule  = s.Of(s.Height(1), s.Margin(4, 8), s.Background(s.Palette.Border))
	// A script's source: rounded bg-muted px-1.5 py-0.5 text-[10px] muted.
	sourceBadge = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(theme.Muted), s.FontSize(10), s.FixedLineHeight(14), s.TextColor(s.Palette.TextMuted))
	copyPath    = s.Of(bare, s.Width(24), s.Height(24), s.NoShrink(true), s.Padding(0), s.Radius(theme.RadiusMD), s.Background(s.Transparent), s.BorderWidth(0), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

// menuRow is an item of a menu drawn here, which chose closes it.
func menuRow(label string, ic func(), chose func(), more func()) ui.Element {
	return ui.Button("").Label(label).Style(menuItem).OnClick(chose).Children(func() {
		ic()
		ui.Text(label).Style(s.Grow(1), oneLine)
		if more != nil {
			more()
		}
	})
}

// openInButton opens the session's directory in this device's editor; its
// chevron, the other editors and the workspace's scripts (OpenInButton).
func openInButton(h *host, key state.SessionKey, n *state.Node, se *state.Session, ws *ui.Memo[*nodev1.Workspace], entry func() scripts.Entry) {
	info := se.Info.Get
	ed := h.set.PreferredEditor
	root := func() string {
		if p := info().GetWorktreePath(); p != "" {
			return p
		}
		return ws.Get().GetPath()
	}
	place := func() string {
		if root() == ws.Get().GetPath() {
			return "工作区"
		}
		return "Worktree"
	}
	open := ui.NewSignal(false)
	scope := scopeOf(key)
	ps := panes.Use()
	var more ui.Element
	ui.Row().Style(openBox).Group().Hidden(func() bool { return h.c.Size().Get().Width < windowSM }).Children(func() {
		ui.DynamicOn(ed, func(e settings.ExternalEditor) {
			if e.ID == "" {
				return
			}
			label := func() string { return "在 " + e.Title + " 中打开" + place() }
			ui.Button("").Label(label).Tooltip(func() string { return panes.Hint(label(), keys.EditorOpen)() }).
				Style(openMain).OnClick(func() { h.openIn(e, n, root()) }).
				Children(func() { icon.Editor(string(e.ID), 16) })
			ui.Box().Style(openRule)
		})
		more = ui.Button("").Label("打开方式与项目脚本").Style(openMore, s.When(open.Get, openOn)).OnClick(func() { open.Set(!open.Peek()) }).
			Children(func() { icon.Of(icon.ChevronDown, 14) })
	})
	ui.Popover(more, open, func(panel ui.Element) {
		panel.Style(menuPanel, s.Width(288))
		chose := func(fn func()) func() {
			return func() {
				open.Set(false)
				fn()
			}
		}
		ui.Row().Style(s.Align(s.Start), s.Gap(8), s.Padding(6, 8)).Children(func() {
			icon.Of(icon.Monitor, 16).Style(s.TextColor(s.Palette.TextMuted), s.Margin(2, 0, 0, 0))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(func() string { return n.Info.Get().GetTitle() }).Style(oneLine, theme.TextSM, s.FontWeight(s.Medium))
				ui.Text(func() string { return tildePath(root(), n.Info.Get().GetInfo().GetHomeDir()) }).Style(oneLine, theme.TextXS, s.TextColor(s.Palette.TextMuted)).Tooltip(root)
			})
			ui.Button("").Label("复制路径").Tooltip("复制路径").Style(copyPath).OnClick(func() { CopyText(h.c, root(), "已复制路径") }).
				Children(func() { icon.Of(icon.Folder, 14) })
		})
		ui.Box().Style(menuRule)
		ui.Text("打开方式").Style(menuGroup)
		ui.Show(func() bool { return len(h.set.Editors.Get()) == 0 }, func() {
			ui.Text(h.set.EditorStatus).Style(menuGroup)
		})
		ui.For(h.set.Editors, func(e settings.ExternalEditor) settings.ExternalEditor { return e }, func(e settings.ExternalEditor) {
			menuRow(e.Title, func() { icon.Editor(string(e.ID), 16) }, chose(func() {
				h.set.Editor.Set(e.ID)
				h.openIn(e, n, root())
			}), func() {
				icon.Of(icon.Check, 14).Style(menuIcon).Hidden(func() bool { return ed().ID != e.ID })
			})
		})
		ui.Box().Style(menuRule)
		ui.Text("项目脚本").Style(menuGroup)
		ui.For(func() []*nodev1.ProjectScript { return scripts.Whole(entry().Scripts) }, func(sc *nodev1.ProjectScript) *nodev1.ProjectScript { return sc }, func(sc *nodev1.ProjectScript) {
			menuRow("运行 "+sc.GetName(), func() { icon.Of(scripts.Icons[sc.GetIcon()], 16).Style(menuIcon) }, chose(func() { runScript(h, key, info().GetWorkspace(), sc) }), func() {
				if src := keys.ScriptSourceLabels[sc.GetSource()]; src != "" {
					ui.Text(src).Style(sourceBadge)
				}
			}).Tooltip(sc.GetCommand())
		})
		menuRow("添加项目脚本", func() { icon.Of(icon.Plus, 16).Style(menuIcon) }, chose(func() { EditScripts(h.c, key.Node, ws.Peek(), true) }), nil)
		ui.Show(func() bool { return len(entry().Scripts) > 0 }, func() {
			menuRow("编辑脚本…", func() { icon.Of(icon.Pencil, 16).Style(menuIcon) }, chose(func() { EditScripts(h.c, key.Node, ws.Peek(), false) }), nil)
		})
		ui.Box().Style(menuRule)
		menuRow("在终端窗格中打开", func() { icon.Of(icon.SquareTerminal, 16).Style(menuIcon) }, chose(func() { ps.Open(scope, layout.Terminal) }), nil)
	}, ui.Placement{Align: s.End})
}

// runScript runs a script of the session's workspace in a terminal of its
// panes.
func runScript(h *host, key state.SessionKey, workspace string, sc *nodev1.ProjectScript) {
	h.scripts.Run(h.scope, key.Node, workspace, sc, func(terminal string) {
		h.hooks.ShowTerminal(scopeOf(key), layout.WsKey(key.Node, workspace), terminal)
	})
}

// Scripts are the scripts of the session's workspace that apply to all of
// it, as last fetched for its header, for the command palette.
func Scripts(c *ui.Context, key state.SessionKey) []*nodev1.ProjectScript {
	h := hosts[c]
	return scripts.Whole(h.scripts.Get(key.Node, h.m.Session(key).Info.Peek().GetWorkspace()).Scripts)
}

// RunScript runs a script of the session's workspace in a terminal of its
// panes (runScript).
func RunScript(c *ui.Context, key state.SessionKey, sc *nodev1.ProjectScript) {
	h := hosts[c]
	runScript(h, key, h.m.Session(key).Info.Peek().GetWorkspace(), sc)
}
