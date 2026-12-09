package ide

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// IdeCommand is a command of the IDE's menus.
type IdeCommand = keys.IdeCommand

// compactBelow is the title bar's inner width under which the menus fold into
// one button (the web's 884).
const compactBelow = 884

var (
	// The title bar: h-9 gap-1 border-b bg-sidebar px-2.
	titleBox = s.Of(row, s.Height(36), s.NoShrink(true), s.Gap(4), s.Padding(0, 8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(theme.Sidebar))
	// The pill back to the Agents window: ms-1 h-6 rounded-full bg-primary
	// px-2.5 text-xs font-medium.
	pill = s.Of(bare, s.Height(24), s.NoShrink(true), s.Gap(4), s.Padding(0, 10), s.Margin(0, 0, 0, 4), s.Radius(999), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		theme.TextXS, s.FontWeight(s.Medium), s.Hover(s.Opacity(0.9)))
	// A menu of the bar: h-6 rounded px-2 text-[12px], muted till hovered or open.
	barMenu = s.Of(bare, s.Height(24), s.NoShrink(true), s.Padding(0, 8), s.Radius(theme.RadiusSM), s.FontSize(12), s.FixedLineHeight(16), muted,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

// titleBar is the window's top row: the mark, the menus (folding into one
// button when narrow), the navigation arrows, the project switcher at the
// centre, the layout toggles and the pill back to the Agents window. place is
// the project shown, nil on the welcome page.
func (w *window) titleBar(place *Place, centre, nav, actions func()) {
	var bar ui.Element
	chrome := w.hooks.Chrome
	inner := func() float32 {
		width := bar.Size().Get().Width
		if chrome != nil {
			width -= chrome.Start + chrome.End
		}
		return width - 16
	}
	bar = ui.Row().Style(titleBox)
	if chrome != nil {
		bar.Style(s.Padding(0, 8+chrome.End, 0, 8+chrome.Start))
		if chrome.Drag != nil {
			chrome.Drag(bar)
		}
	}
	bar.Children(func() {
		ui.Image(icon.Logo).Style(s.Width(16), s.Height(16), s.Margin(0, 4), s.NoShrink(true))
		ui.Show(func() bool { return w.set.IDEMenuBarVisibility.Get() != settings.MenuHidden }, func() {
			compact := func() bool {
				return w.set.IDEMenuBarVisibility.Get() == settings.MenuCompact || inner() > 0 && inner() < compactBelow
			}
			ui.Show(compact, w.menuFolded, w.menuBar)
		})
		if nav != nil {
			ui.Row().Style(row, s.Margin(0, 0, 0, 4), s.NoShrink(true), s.Gap(2)).Children(nav)
		}
		ui.Row().Style(row, s.Grow(1), s.MinWidth(0), s.Justify(s.Center), s.Padding(0, 8)).Children(centre)
		ui.Row().Style(row, s.NoShrink(true), s.Gap(2)).Children(func() {
			if actions != nil {
				actions()
			}
			iconButton(icon.Settings, "设置", 24, 16).Tooltip(panes.Hint("设置", keys.SettingsOpen)).OnClick(func() { w.openSettings("general") })
			ui.ButtonBase().Label("Agents 窗口").Style(pill).OnClick(func() { w.n.Go(AgentsTarget(place)) }).Children(func() {
				ui.Text("Agents 窗口")
				icon.Of(icon.ArrowUpRight, 14)
			})
		})
	})
}

// checkable are the commands the menus show with a check.
var checkable = []string{"view.sidebar", "view.panel", "view.aux", "view.wordWrap", "view.minimap"}

// byMenu are the commands of each menu, by group, in the order they came in
// a group.
func byMenu(cmds []IdeCommand, id keys.IdeMenu) []IdeCommand {
	own := slices.DeleteFunc(slices.Clone(cmds), func(c IdeCommand) bool { return c.Menu != id })
	slices.SortStableFunc(own, func(a, b IdeCommand) int { return a.Group - b.Group })
	return own
}

// subWidth is a submenu's width.
const subWidth = 260

// menuItems are a menu's commands, a separator where their group changes. The
// commands of a submenu are listed in it, where its first stands.
func menuItems(m *ui.MenuParts, cmds []IdeCommand) {
	opened := map[string]bool{}
	var shown []IdeCommand
	for _, c := range cmds {
		switch {
		case c.Sub == "":
			shown = append(shown, c)
		case !opened[c.Sub]:
			opened[c.Sub] = true
			shown = append(shown, c)
		}
	}
	for i, c := range shown {
		if i > 0 && shown[i-1].Group != c.Group {
			menu.Separator(m)
		}
		if c.Sub != "" {
			menu.Sub(m, c.Sub, subWidth, func(sub *ui.MenuParts) {
				menuItems(sub, subsOf(cmds, c.Sub))
			})
			continue
		}
		content := func() {
			menu.Truncated(c.Title)
			if c.Badge != "" {
				menu.Badge(c.Badge)
			}
			if c.Keys != "" {
				menu.Shortcut(keys.Label(c.Keys))
			}
		}
		if slices.Contains(checkable, c.ID) {
			menu.Check(m, c.Title, func() bool { return c.Checked }, c.Run, content).Disabled(c.Disabled)
			continue
		}
		m.Item().Style(menu.Row()).FocusRing(false).Label(c.Title).Disabled(c.Disabled).OnClick(c.Run).Children(content)
	}
}

// subsOf are the commands of a submenu, by their group in it.
func subsOf(cmds []IdeCommand, sub string) []IdeCommand {
	in := slices.DeleteFunc(slices.Clone(cmds), func(c IdeCommand) bool { return c.Sub != sub })
	slices.SortStableFunc(in, func(a, b IdeCommand) int { return a.Part - b.Part })
	for i := range in {
		in[i].Sub, in[i].Group = "", in[i].Part
	}
	return in
}

// menuBar is the menus in a row, each opening its popup; with one open the
// pointer opens the next as it moves over it.
func (w *window) menuBar() {
	opens := make([]*ui.Signal[bool], len(keys.IdeMenus))
	for i := range opens {
		opens[i] = ui.NewSignal(false)
	}
	anyOpen := func() bool { return slices.ContainsFunc(opens, func(o *ui.Signal[bool]) bool { return o.Peek() }) }
	ui.Row().Role(ui.RoleNavigation).Label("菜单栏").Style(row, s.NoShrink(true)).Children(func() {
		for i, m := range keys.IdeMenus {
			mb := ui.MenuBase(opens[i])
			mb.Trigger.Label(m.Label).Style(barMenu, s.When(opens[i], lit)).OnPointerMove(func(float32, float32) {
				if anyOpen() && !opens[i].Peek() {
					opens[i].Set(true)
				}
			}).Children(func() { ui.Text(m.Label) })
			// One menu is open at a time.
			ui.Watch(opens[i].Get, func(on, _ bool) {
				if on {
					for j, o := range opens {
						if j != i {
							o.Set(false)
						}
					}
				}
			})
			mb.Popup(func(p ui.Element) {
				menu.Panel(p, 240)
				menuItems(mb, byMenu(w.commands(), m.ID))
			}, ui.Placement{Align: s.Start, Offset: 4})
		}
	})
}

// menuFolded is the menus folded into one button's menu of submenus.
func (w *window) menuFolded() {
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("菜单").Tooltip("菜单").Style(barButton, size24, s.Hover(s.Background(s.Palette.SurfaceHover)), s.When(open, lit)).Children(func() { icon.Of(icon.Menu, 16) })
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, 160)
		cmds := w.commands()
		for _, m := range keys.IdeMenus {
			menu.Sub(mb, m.Label, 240, func(sub *ui.MenuParts) { menuItems(sub, byMenu(cmds, m.ID)) })
		}
	}, ui.Placement{Align: s.Start, Offset: 4})
}
