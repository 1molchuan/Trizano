package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The header's widths from which its place shows, as the web's container
// queries have them: the workspace from @lg (32rem), the node too from @2xl
// (42rem).
const workspaceFrom, nodeFrom = 512, 672

var (
	// The header's face is the page's at 86%, as .glass-header (whose blur
	// MyGo does not draw).
	bar   = s.Of(s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background.Alpha(0.86)))
	crumb = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6), theme.TextSM)
	place = s.Of(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
	slash = s.TextColor(s.Palette.TextMuted.Alpha(0.45))
	title = s.Of(s.Padding(2, 4), s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0))
	// The sidebar's toggle while the sidebar is away (SidebarTrigger): on a
	// phone, where the web has its sheet, it goes back to the list.
	back = s.Of(theme.Ghost, theme.ButtonIconSM, s.Margin(0, 0, 0, -4), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
)

// header shows a session's place and title, its state, and trailing,
// atop its pane of the stage.
func header(m *state.App, sh *shell, key state.SessionKey, pane *stage.Pane, trailing func()) {
	width := pane.Width
	// The session may be gone while its key is still shown, deleted from
	// another client.
	cur := ui.NewMemo(func() *state.Session { return m.Session(key) })
	info := func() *nodev1.Session {
		if se := cur.Get(); se != nil {
			return se.Info.Get()
		}
		return &nodev1.Session{}
	}
	loc := ui.NewMemo(func() [2]string { n, w := where(m, key, info()); return [2]string{n, w} })
	ui.Row().Style(bar).Children(func() {
		// With the sidebar away its toggle comes here on the top-left pane.
		ui.Show(pane.TopLeft, sh.trigger)
		ui.Row().Style(crumb).Label("会话位置").Children(func() {
			ui.Row().Style(s.Gap(6), s.MinWidth(0), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool { return width() < nodeFrom }).Children(func() {
				icon.Of(icon.Server, 14).Style(s.Opacity(0.8))
				ui.Text(func() string { return loc.Get()[0] }).Style(place)
				ui.Text("/").Style(slash)
			})
			ui.Row().Style(s.Gap(6), s.MinWidth(0)).Hidden(func() bool { return width() < workspaceFrom }).Children(func() {
				ui.Text(func() string { return loc.Get()[1] }).Style(place, s.Padding(2, 4))
				ui.Text("/").Style(slash)
			})
			ui.Text(func() string { return sidebar.Title(info()) }).Style(title)
		})
		ui.DynamicOn(func() theme.Status { return sidebar.StatusOf(info()) }, func(st theme.Status) {
			if st != 0 {
				sidebar.Pill(st)
			}
		})
		ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(trailing)
	})
}

// where is the titles of a session's node and workspace.
func where(m *state.App, key state.SessionKey, info *nodev1.Session) (node, workspace string) {
	for _, n := range m.Nodes.Get() {
		if n.ID != key.Node {
			continue
		}
		for _, w := range n.Workspaces.Get() {
			if w.Name == info.Workspace {
				return n.Info.Get().Title, w.Title
			}
		}
	}
	return "", ""
}
