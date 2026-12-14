package stage

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	page    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	mainRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	chat    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	covered = s.Invisible(true)
	// The composer floating over a maximized Git pane: the lane along the
	// bottom of main, above the pane (z-40), whose gaps let a press through.
	floatLane = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.ZIndex(40))
	swipes    = s.Of(s.Grow(1), s.MinHeight(0))
	// The header of a page without its session: .glass-header (whose blur
	// MyGo does not draw), px-3, gap-2.
	bar        = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background.Alpha(0.86)))
	missingBox = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), theme.TextSM, s.TextColor(s.Palette.TextMuted))
	homeButton = s.Of(theme.Outline, theme.ButtonSM)
	trigger    = s.Margin(0, 0, 0, -4)
)

// session shows a session in a pane (SessionView): the chat under its
// header, and the panes beside it with their headers level with the
// chat's; or, while its node, the session or its workspace is not known,
// that it is missing.
func (st *stage) session(key state.SessionKey, pane *Pane) {
	m := st.m
	node := ui.NewMemo(func() *state.Node {
		for _, n := range m.Nodes.Get() {
			if n.ID == key.Node {
				return n
			}
		}
		return nil
	})
	se := ui.NewMemo(func() *state.Session { return m.Session(key) })
	ws := ui.NewMemo(func() *nodev1.Workspace {
		if node.Get() == nil || se.Get() == nil {
			return nil
		}
		for _, w := range node.Get().Workspaces.Get() {
			if w.GetName() == se.Get().Info.Get().GetWorkspace() {
				return w
			}
		}
		return nil
	})
	agent := ui.NewMemo(func() *nodev1.Agent {
		if node.Get() == nil || se.Get() == nil {
			return nil
		}
		for _, a := range node.Get().Agents.Get() {
			if a.GetId() == se.Get().Info.Get().GetAgent() {
				return a
			}
		}
		return nil
	})
	ui.DynamicOn(func() *state.Session {
		if ws.Get() == nil {
			return nil
		}
		return se.Get()
	}, func(found *state.Session) {
		if found == nil {
			st.missing(pane)
			return
		}
		if host := found.Info.Peek().GetSideSessionOf(); host != "" {
			ps := panes.Use()
			scope := key.Node + "/" + host
			ps.BindSide(scope, found.Info.Peek().GetName())
			st.sp.Replace(pane.ID, layout.SessionContent(state.KeyOf(key.Node, host)))
			st.sp.ForgetSession(key.Node, found.Info.Peek().GetName())
			ps.Open(scope, layout.Sidechat)
			return
		}
		st.page(panes.Props{M: m, Act: st.act, Scope: key.Node + "/" + found.Info.Peek().GetName(), Key: key, Session: found, Workspace: ws, Agent: agent}, pane)
	})
}

// page is a session's page: the chat and the panes, and while the panes
// are not maximized over it, the chat's shortcuts.
func (st *stage) page(p panes.Props, pane *Pane) {
	m, ps, scope := st.m, panes.Use(), p.Scope
	maximized := func() bool { return ps.Layout(scope).Maximized != "" }
	areaShown := func() bool {
		v := ps.View(scope)
		return (len(ps.Layout(scope).Columns) > 0 || v.Launcher) && !v.Away
	}
	// Entering a split of several panes sends the panes away, so that they
	// do not crowd narrow panes: they stay a click away in the header.
	ui.Watch(pane.Multi, func(multi, was bool) {
		if multi && !was && ps.View(scope).Asked != layout.Sidechat {
			ps.SetAway(scope, true)
		}
	})
	// What is on screen counts as seen, what arrives while it shows too.
	ui.Watch(func() uint64 { return p.Session.Info.Get().GetRev() }, func(rev, _ uint64) { seen.Use().Mark(p.Key, rev) })
	ui.Show(pane.Focused, func() {
		for _, kind := range layout.Kinds {
			keys.Handle(panes.Panes[kind].Command, func() { ps.Toggle(scope, kind) })
		}
		keys.Handle(keys.PaneToggleArea, func() { ps.ToggleArea(scope) })
		keys.Handle(keys.PaneCloseAll, func() { ps.CloseAll(scope) })
		keys.Handle(keys.PaneMaximize, func() { ps.ToggleMaximized(scope) })
	})

	// A maximized Git pane viewing the session's own work tree has the composer
	// float over it, to ask for what the diff shows; viewing another's, it
	// stays under the chat, covered with it (SessionView's floatComposer).
	floating := func() bool {
		v, gv := ps.View(scope), ps.GitView(scope)
		own := gv.Worktree == nil || *gv.Worktree == p.Session.Info.Get().GetWorktreePath()
		return ps.Layout(scope).Maximized == layout.Diff && !v.Away && !v.Launcher && v.Mode != layout.ModeSheet && own
	}
	main := ui.Row().Style(mainRow)
	width := main.Size()
	main.Children(func() {
		// Under a maximized pane the chat keeps its place and scroll, out of
		// sight and reach.
		ui.Column().Style(chat, s.When(maximized, covered)).Children(func() {
			st.hooks.Header(p.Key, pane, func() {
				panes.Menu(p)
				// While the panes show docked beside the chat, their rightmost
				// column's header holds the toggle.
				ui.Show(func() bool { return !(areaShown() && ps.View(scope).Mode == layout.ModeColumns) }, func() { panes.AreaToggle(p, areaShown) })
				Menu(pane)
			})
			ui.Show(func() bool { return !pane.Multi() }, func() { tabs(m, p.Key, p.Session) })
			area := ui.Column().Style(swipes)
			panes.Swipe(area, func() bool { return !maximized() }, func() { st.hooks.Sidebar.Drawer(true) }, func() { ps.Reveal(scope) })
			area.Children(func() { st.hooks.Timeline(p.Key) })
			ui.Show(func() bool { return !floating() }, func() { st.hooks.Composer(p.Key) })
		})
		panes.Area(p, func() float32 { return width.Get().Width }, panes.Place{PaneID: pane.ID, Top: pane.Top, Left: pane.TopLeft, Right: pane.TopRight}, st.hooks.Hooks)
		ui.Show(floating, func() {
			lane := ui.Column().Style(floatLane).PassThrough(true)
			ui.Watch(lane.Size().Get, func(sz, _ ui.Size) { ps.SetFloat(scope, sz.Height) })
			ui.OnCleanup(func() { ps.SetFloat(scope, 0) })
			lane.Children(func() { st.hooks.Composer(p.Key) })
		})
	})
}

// missing is a pane whose session is not there (yet): a spinner while the
// model loads, then the message with a way home (MissingView). Its header
// keeps the sidebar's toggle, the only other way out on a phone; in a
// split of several panes, the pane's menu too.
func (st *stage) missing(pane *Pane) {
	live := func() bool { return st.m.Stream.Get() == state.Live }
	ui.Column().Style(page).Children(func() {
		ui.Row().Style(bar).Children(func() {
			ui.Show(func() bool { return pane.TopLeft() && st.hooks.Sidebar.Away() }, func() {
				ui.Box().Style(trigger).Children(st.hooks.Sidebar.Trigger)
			})
			ui.Spacer()
			ui.Show(pane.Multi, func() { Menu(pane) })
		})
		ui.Column().Style(missingBox).Children(func() {
			ui.Show(live, func() {
				ui.Text("找不到这个会话")
				ui.Show(func() bool { return !pane.Multi() }, func() {
					n := nav.Use()
					ui.Button("返回首页").Style(homeButton).OnClick(func() { n.Go(nav.Route{}) }).Children(func() { icon.Of(icon.House, 16) })
				})
			}, func() { icon.Spinner(16, "加载中") })
		})
	})
}
