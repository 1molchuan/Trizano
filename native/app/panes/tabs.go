package panes

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	ownTabs = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Grow(1), s.MinWidth(0), s.Margin(0, 4, 0, 0), s.Overflow(s.ScrollX))
	// A tab of a pane's own: h-7, rounded-lg, ps-2.5 pe-1 (pe-2.5 without
	// a close button), text-[15px].
	ownTab         = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.NoShrink(true), s.Gap(4), s.Radius(theme.RadiusLG), s.Padding(0, 4, 0, 10), s.FontSize(15), s.TextColor(theme.Subtle), s.Hover(s.Background(s.Palette.SurfaceHover)))
	ownTabActive   = s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfacePressed)))
	ownTabNoClose  = s.Padding(0, 10)
	ownTabButton   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.Cursor(s.CursorPointer))
	ownTabLabel    = s.Of(s.MaxWidth(192), s.SingleLine(true))
	ownTabIcon     = s.Opacity(0.8)
	ownTabCloseBox = s.Of(theme.Ghost, s.Padding(0), s.BorderWidth(0), s.Width(20), s.Height(20), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Opacity(0.7), s.Hover(s.Background(s.Palette.SurfaceHover), s.Opacity(1)))
)

// Tab is a tab of a pane's own: an open file, a terminal.
type Tab struct {
	ID    string
	Label string
	// Title is its tooltip, as a file's path; Icon is shown before the
	// label unless nil, and Look styles the label, as an exited terminal's.
	Title string
	Icon  *ui.SVG
	Look  s.Attr
}

// Tabs are a pane's own tabs in its header (PaneTabs), named label,
// scrolling sideways: the one shown scrolls into sight. A middle click or
// its button closes one when close is not nil.
func Tabs(tabs func() []Tab, active func() string, label string, choose func(id string), close func(id string)) {
	els := map[string]ui.Element{}
	ui.Row().Style(ownTabs).Role(ui.RoleTabList).Label(label).Children(func() {
		ui.For(tabs, func(t Tab) string { return t.ID }, func(t Tab) {
			selected := func() bool { return active() == t.ID }
			el := ui.Row().Style(ownTab, s.When(close == nil, ownTabNoClose), s.When(selected, ownTabActive))
			els[t.ID] = el
			ui.OnCleanup(func() { delete(els, t.ID) })
			el.Children(func() {
				ui.Row().Style(ownTabButton).Role(ui.RoleTab).Checked(selected).Label(t.Label).Tooltip(t.Title).OnClick(func() { choose(t.ID) }).
					OnPointer(func(ev ui.PointerEvent) {
						if close != nil && ev.Kind == ui.PointerPress && ev.Button == 2 {
							close(t.ID)
						}
					}).Children(func() {
					if t.Icon != nil {
						icon.Of(t.Icon, 14).Style(ownTabIcon)
					}
					ui.Text(t.Label).Style(ownTabLabel, t.Look)
				})
				if close != nil {
					ui.Button("").Label("关闭 " + t.Label).Style(ownTabCloseBox).OnClick(func() { close(t.ID) }).Children(func() { icon.Of(icon.X, 14) })
				}
			})
		})
	})
	ui.Watch(active, func(id, _ string) {
		if el, ok := els[id]; ok {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}
