package panes

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// PhoneMax is the window width under which the panes are a phone's sheet,
// as the web's useIsMobile (Tailwind's md).
const PhoneMax = screen.WideMin

var (
	// PaneAreaToggle: a round 28 DIP button, bordered and filled while the
	// panes show.
	areaToggle = s.Of(theme.Ghost, s.Padding(0), s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.BorderColor(s.Transparent), s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	areaExpanded = s.Of(s.BorderColor(s.Palette.BorderStrong), s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	runningDot   = s.Of(s.Position(s.Absolute), s.Top(2), s.Right(2), s.Width(6), s.Height(6), s.Radius(3), s.Background(theme.Info),
		s.BorderWidth(2), s.BorderColor(s.Palette.Background))
	// PaneMenu's trigger: text-foreground/75.
	menuTrigger = s.Of(theme.Ghost, theme.ButtonIconSM, s.TextColor(s.Palette.Text.Alpha(0.75)), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	menuRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
)

// Hint is a tooltip's words with the keys of a command, as the web's Hint
// with a Kbd, which follow the keys in use: the words alone while the
// command has none.
func Hint(text string, cmd keys.Command) func() string {
	return func() string {
		if k := keys.KeysOf(cmd); k != "" {
			return text + "  " + keys.Label(k)
		}
		return text
	}
}

// MenuItem is an item of a menu drawn in the window, as the web's: its
// icon, its label, and the keys of its command unless "".
func MenuItem(m *ui.Menu, ic *ui.SVG, label string, cmd keys.Command) *ui.MenuItem {
	it := m.Item(label).Content(func(ui.MenuItemContent) {
		ui.Row().Style(menuRow).Children(func() {
			icon.Of(ic, 16)
			ui.Text(label)
		})
	})
	if cmd != "" {
		it.Trailing(keys.Label(keys.KeysOf(cmd)))
	}
	return it
}

// running reports whether a task of the session runs.
func running(p Props) bool {
	for _, n := range p.M.Nodes.Get() {
		if n.ID != p.Key.Node {
			continue
		}
		for _, t := range n.Tasks.Get() {
			if strings.HasPrefix(t.Name, p.Session.Info.Peek().GetName()+"/") && t.Info.Get().GetState() == nodev1.TaskState_TASK_STATE_RUNNING {
				return true
			}
		}
	}
	return false
}

// AreaToggle is the work rail's toggle (PaneAreaToggle): in the chat's
// header while the panes are away or float, in the rightmost column's
// header while they show beside the chat. A phone has none.
func AreaToggle(p Props, expanded func() bool) {
	ps := Use()
	phone := phoneOf()
	label := func() string {
		switch {
		case expanded():
			return "收起右侧面板"
		case len(ps.Layout(p.Scope).Columns) == 0:
			return "打开右侧面板"
		}
		return "展开右侧面板"
	}
	ui.Button("").Label(label).Tooltip(func() string { return Hint(label(), keys.PaneToggleArea)() }).
		Style(areaToggle, s.When(expanded, areaExpanded)).Hidden(phone).
		OnClick(func() { ps.ToggleArea(p.Scope) }).
		Children(func() {
			ui.Show(expanded, func() { icon.Of(icon.PanelRightClose, 16) }, func() {
				icon.Of(icon.PanelRightOpen, 16)
				ui.Box().Style(runningDot).Hidden(func() bool { return !running(p) })
			})
		})
}

// Menu is a phone's panes as one menu in the chat's header (PaneMenu): it
// shows one pane at a time, full screen.
func Menu(p Props) {
	ps := Use()
	phone := phoneOf()
	ui.Button("").Label("窗格").Style(menuTrigger).Hidden(func() bool { return !phone() }).
		PopoverMenuButton(func(m *ui.Menu) {
			for _, kind := range layout.Kinds {
				shown := !ps.View(p.Scope).Away && ps.CurrentPane(p.Scope) == kind
				m.Item(Panes[kind].Title).Checked(shown).OnClick(func() {
					if shown {
						ps.Close(p.Scope, kind)
					} else {
						ps.Open(p.Scope, kind)
					}
				})
			}
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
		Children(func() { icon.Of(icon.PanelRight, 16) })
}

// phoneOf reports, bound, whether the window is a phone's.
func phoneOf() func() bool {
	size := ui.Current().Size()
	return func() bool { return size.Get().Width < PhoneMax }
}
