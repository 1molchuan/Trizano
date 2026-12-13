// Package gitpane is the Git pane beside a session's chat
// (web/src/components/panes/diff): the changes of a work tree, the work
// trees of its repository with the sessions in them, and the commit graph of
// every branch; with the changes' dock over the composer (Dock).
//
// The pane shows the session's own work tree until another one is picked in
// Worktrees (layout.GitView). The status of work trees is native/app/git's,
// shared and kept fresh as the web's lib/git.ts keeps it; what awaits review
// is native/app/review's.
package gitpane

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Hooks are what the pane asks of other packages.
type Hooks struct {
	// Annotate adds a note on a line of the diff to the session's
	// annotations over its composer, as annotationsStore.add, and says so.
	Annotate func(p panes.Props, id, snippet, note string, loc *annotations.Location)
	// OpenIn opens a file of the node in the editor the settings name, at a
	// line unless 0 (openIn).
	OpenIn func(node, path string, line int)
}

// Register makes View, with the hooks given, the Git pane's view.
func Register(h Hooks) { panes.Register(layout.Diff, func(p panes.Props) { View(p, h) }) }

// view is what the pane shows: a tab, of a work tree.
type view struct {
	tab      layout.GitTab
	worktree string
}

// View is the Git pane (GitPane): the tab its session's pane shows, of the
// work tree picked, else the session's own.
func View(p panes.Props, h Hooks) {
	ps := panes.Use()
	ui.DynamicOn(func() view {
		v := ps.GitView(p.Scope)
		if v.Worktree != nil {
			return view{v.Tab, *v.Worktree}
		}
		return view{v.Tab, p.Session.Info.Get().GetWorktreePath()}
	}, func(v view) {
		switch v.tab {
		case layout.GitWorktrees:
			worktreesView(p, v.worktree)
		case layout.GitGraph:
			graphView(p, v.worktree)
		default:
			changesView(p, h, v.worktree)
		}
	})
}

var gitTabs = []struct {
	tab   layout.GitTab
	label string
}{{layout.GitChanges, "变更"}, {layout.GitWorktrees, "Worktrees"}, {layout.GitGraph, "提交图"}}

var (
	// GitTabs: gap-0.5; a tab h-7 rounded-md px-2.5 text-xs, the one shown
	// bg-accent and medium, the others muted, bg-accent/60 hovered.
	tabRow = s.Gap(2)
	tabBox = s.Of(s.Height(28), s.Padding(0, 10), s.Radius(theme.RadiusMD), theme.TextXS, s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6)), s.TextColor(s.Palette.Text)))
	tabOn = s.Of(s.Background(s.Palette.SurfaceHover), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))
)

// tabs are the pane's views, in the row under its column's header.
func tabs(p panes.Props, shown layout.GitTab) func() {
	return func() {
		ui.Row().Style(tabRow).Role(ui.RoleTabList).Label("Git 视图").Children(func() {
			for _, t := range gitTabs {
				ui.ButtonBase().Role(ui.RoleTab).Checked(t.tab == shown).Label(t.label).Style(tabBox, s.When(t.tab == shown, tabOn)).
					OnClick(func() { panes.Use().ShowGit(p.Scope, t.tab, nil) }).Children(func() { ui.Text(t.label) })
			}
		})
	}
}

var (
	// The bar over a maximized pane viewing another work tree: at the
	// bottom, centered, pb-3; rounded-full border bg-card/95 py-1.5 ps-4
	// pe-2 text-xs, shadow-panel, gap-3.
	backPlace = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.ZIndex(40), s.Direction(s.Horizontal), s.Justify(s.Center), s.Padding(0, 16, 12, 16))
	backBox   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(6, 8, 6, 16), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card.Alpha(0.95)), theme.TextXS, theme.ShadowPanel)
)

// floatRoom is the room at the end of a view's scroll that the composer
// floating over the maximized pane takes (--composer-float), more than
// room: the view's own padding there.
func floatRoom(p panes.Props, room float32) s.Attr {
	ps := panes.Use()
	return s.Padding(func() s.Edges { return s.Pad(0, 0, room+ps.View(p.Scope).Float, 0) })
}

// back is the way back to the session's own work tree while the pane,
// maximized over the chat, shows another (SessionView's).
func back(p panes.Props) {
	ps := panes.Use()
	shown := func() bool {
		v, gv := ps.View(p.Scope), ps.GitView(p.Scope)
		own := gv.Worktree == nil || *gv.Worktree == p.Session.Info.Get().GetWorktreePath()
		return ps.Layout(p.Scope).Maximized == layout.Diff && !v.Away && !v.Launcher && v.Mode != layout.ModeSheet && !own
	}
	ui.Show(shown, func() {
		ui.Row().Style(backPlace).PassThrough(true).Children(func() {
			ui.Row().Style(backBox).Children(func() {
				ui.Text("正在查看其他 worktree").Style(s.TextColor(s.Palette.TextMuted))
				ui.Button("回到本会话的 worktree").Style(theme.Secondary, theme.ButtonXS).OnClick(func() {
					own := p.Session.Info.Peek().GetWorktreePath()
					ps.ShowGit(p.Scope, ps.GitView(p.Scope).Tab, &own)
				})
			})
		})
	})
}

// letters are the marks of the changes of files, their colors and names
// (DiffFileView's BADGE); the file tree marks its rows the same way.
var letters = map[string]struct {
	letter string
	color  s.Color
	title  string
}{
	"modified":  {"M", theme.WarningForeground, "已修改"},
	"added":     {"A", theme.SuccessForeground, "新增"},
	"deleted":   {"D", theme.DestructiveForeground, "已删除"},
	"renamed":   {"R", theme.InfoForeground, "已重命名"},
	"untracked": {"U", s.Palette.TextMuted, "未跟踪"},
}

// stat is the lines added and deleted, in their colors (DiffStat):
// font-mono text-xs, gap-1.
func stat(adds, dels func() int, look s.Attr) ui.Element {
	return ui.Row().Style(s.Gap(4), theme.Mono, theme.TextXS, s.FontFeatures("tnum"), look).Label(func() string {
		return fmt.Sprintf("增加 %d 行，删除 %d 行", adds(), dels())
	}).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("+%d", adds()) }).Style(s.TextColor(theme.DiffAdd))
		ui.Text(func() string { return fmt.Sprintf("−%d", dels()) }).Style(s.TextColor(theme.DiffDel))
	})
}

// editors are the titles of the editors "open in" starts, as the web's
// EDITORS.
var editors = map[settings.Editor]string{
	settings.EditorVSCode: "VS Code", settings.EditorCursor: "Cursor", settings.EditorWindsurf: "Windsurf",
	settings.EditorVSCodeInsiders: "VS Code Insiders", settings.EditorZed: "Zed",
}

// canOpenIn reports, bound, whether the device can open an editor: any but
// a phone, as the web's useCanOpenIn.
func canOpenIn() func() bool {
	c := ui.Current()
	return func() bool { return c.Size().Get().Width >= 768 || c.Preferences().Pointer != ui.PointerCoarse }
}
