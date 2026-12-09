package filespane

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/menu"
)

// The menus are the web's (app/menu); these are the pane's names for them.
var oneLine = s.Of(s.SingleLine(true), s.MinWidth(0))

func panel(p ui.Element, w float32) { menu.Panel(p, w) }

func contextMenu(target ui.Element, w float32, fn func(m *ui.MenuParts)) { menu.Context(target, w, fn) }

func menuItem(m *ui.MenuParts, ic *ui.SVG, label string) ui.Element {
	return menu.Web.Item(m, ic, label)
}

// markItem is an item with a mark of its own in front: an editor's, as the
// web's "在 VS Code 中打开".
func markItem(m *ui.MenuParts, mark func(float32) ui.Element, label string) ui.Element {
	return menu.Web.Marked(m, mark, label)
}

// radioItem is an item marked while chosen, which keeps the menu open as it
// chooses, as the web's radio items do.
func radioItem(m *ui.MenuParts, label string, on func() bool, choose func()) ui.Element {
	return menu.Web.Radio(m, label, on, choose)
}

func switchItem(m *ui.MenuParts, ic *ui.SVG, label string, on func() bool, flip func()) ui.Element {
	return menu.Web.Switch(m, ic, label, on, flip)
}

// subMenu is an item opening a submenu of the items fn makes.
func subMenu(m *ui.MenuParts, ic *ui.SVG, label string, fn func(sub *ui.MenuParts)) {
	menu.Web.Sub(m, ic, label, 0, nil, fn)
}

func separator(m *ui.MenuParts) { menu.Separator(m) }
