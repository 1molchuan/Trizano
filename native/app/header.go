package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/sidebar"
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
	// The sidebar's toggle on a phone, where the web has its sheet: here it
	// goes back to the list.
	back = s.Of(theme.Ghost, theme.ButtonIconSM, s.Margin(0, 0, 0, -4), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
)

// header shows the open session's place and title, and its state.
func header(m *state.App, wide *ui.Memo[bool]) {
	size := ui.Current().Size()
	// The width of the header: the window's, less the sidebar's beside it.
	width := ui.NewMemo(func() float32 {
		if wide.Get() {
			return size.Get().Width - theme.SidebarWidth
		}
		return size.Get().Width
	})
	// The session may be gone while its key is still open, deleted from
	// another client.
	cur := ui.NewMemo(func() *state.Session { return m.Session(m.Open.Get()) })
	info := func() *nodev1.Session {
		if se := cur.Get(); se != nil {
			return se.Info.Get()
		}
		return &nodev1.Session{}
	}
	loc := ui.NewMemo(func() [2]string { n, w := where(m, info()); return [2]string{n, w} })
	ui.Row().Style(bar).Children(func() {
		ui.Button("").Label("返回").Style(back).Hidden(wide).OnClick(func() { m.Open.Set(state.SessionKey{}) }).
			Children(func() { icon.Of(icon.PanelLeft, 16) })
		ui.Row().Style(crumb).Label("会话位置").Children(func() {
			ui.Row().Style(s.Gap(6), s.MinWidth(0), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool { return width.Get() < nodeFrom }).Children(func() {
				icon.Of(icon.Server, 14).Style(s.Opacity(0.8))
				ui.Text(func() string { return loc.Get()[0] }).Style(place)
				ui.Text("/").Style(slash)
			})
			ui.Row().Style(s.Gap(6), s.MinWidth(0)).Hidden(func() bool { return width.Get() < workspaceFrom }).Children(func() {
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
	})
}

// where is the titles of the open session's node and workspace.
func where(m *state.App, info *nodev1.Session) (node, workspace string) {
	key := m.Open.Get()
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
