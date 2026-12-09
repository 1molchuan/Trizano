package sidebar

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The sidebar's menus are the web's (app/menu); these are the sidebar's
// own entries on them.
var (
	// A group's label: px-2 py-1.5 font-medium text-xs, muted.
	menuHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(6, 8), s.FontWeight(s.Medium), theme.TextXS, toneMuted)
	// An icon and a name of an entry (IconLabel).
	entry      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Grow(1))
	trailText  = s.Of(theme.TextXS, toneMuted, s.FontFeatures("tnum"))
	menuDanger = menu.Danger()
)

func panel(p ui.Element, w float32) { menu.Panel(p, w) }

func contextMenu(target ui.Element, w float32, fn func(m *ui.MenuParts)) { menu.Context(target, w, fn) }

func menuItem(m *ui.MenuParts, ic *ui.SVG, label string) ui.Element {
	return menu.Web.Item(m, ic, label)
}

func checkItem[V ui.StringValue](m *ui.MenuParts, label V, on func() bool, flip func(), content func()) ui.Element {
	return menu.Web.Check(m, label, on, flip, content)
}

func switchItem(m *ui.MenuParts, label string, on func() bool, flip func()) ui.Element {
	return menu.Web.Switch(m, nil, label, on, flip)
}

// iconLabel is an entry's icon, muted, and its name.
func iconLabel(ic *ui.SVG, label string) {
	ui.Row().Style(entry).Children(func() {
		icon.Of(ic, 14).Style(toneMuted)
		ui.Text(label).Style(one)
	})
}

func subMenu(m *ui.MenuParts, label string, w float32, head func(), fn func(sub *ui.MenuParts)) *ui.MenuParts {
	return menu.Web.Sub(m, nil, label, w, head, fn)
}

func separator(m *ui.MenuParts) { menu.Separator(m) }
