package filespane

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The menus have the look of web/src/components/ui/menu.tsx, on MyGo's menus
// without a look: its drawn menus highlight in the accent and mark their
// items with characters.
var (
	// The popup: rounded-lg border bg-popover shadow-lg/5, p-1, w-32 at least.
	menuPanel = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.MinWidth(128))
	// An item: min-h-7 gap-2 rounded-sm px-2 py-1 text-sm, bg-accent while
	// highlighted (which is having the focus), at 64% while disabled.
	menuRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(28), s.Gap(8), s.Padding(4, 8), s.Radius(theme.RadiusSM),
		theme.TextSM, s.TextColor(s.Palette.Text), s.Focused(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.64)))
	// A check or radio item keeps its mark in a column of 16 and pe-4; a
	// switch item, pe-1.5 and gap-4.
	menuMarked = s.Padding(4, 16, 4, 8)
	menuSwitch = s.Of(s.Padding(4, 6, 4, 8), s.Gap(16))
	menuMark   = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	// An item's icon: size-4, -mx-0.5, at 80%.
	menuGlyph = s.Of(s.Opacity(0.8), s.Margin(0, -2))
	menuArrow = s.Of(s.Opacity(0.8), s.Margin(0, -2, 0, s.AutoMargin))
	menuSep   = s.Of(s.Height(1), s.NoShrink(true), s.Margin(4, 8), s.Background(s.Palette.Border))
	grow      = s.Grow(1)
	oneLine   = s.Of(s.SingleLine(true), s.MinWidth(0))
	// The switch of a switch item, as the web's at sm: a 12 thumb in a
	// track 22 by 14, the primary's while on.
	track   = s.Of(s.Width(22), s.Height(14), s.Radius(7), s.Padding(1), s.NoShrink(true), s.Direction(s.Horizontal))
	trackOn = s.Of(track, s.Background(s.Palette.Accent), s.Justify(s.End))
	trackNo = s.Of(track, s.Background(theme.Input))
	thumb   = s.Of(s.Width(12), s.Height(12), s.Radius(6), s.Background(s.Palette.Background), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
)

// sm is Tailwind's breakpoint, under which menu items grow: a window
// narrower than it is a phone's.
const sm = 640

// menuPhone is an item in a window narrower than sm: min-h-8, text-base.
var menuPhone = s.Of(s.MinHeight(32), s.FontSize(16), s.FixedLineHeight(24))

// narrow returns whether the window being made is narrower than sm, read in
// a binding.
func narrow() func() bool {
	c := ui.Current()
	return func() bool { return c.Size().Get().Width < sm }
}

func rowSize(small func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		if small() {
			return menuPhone
		}
		return s.Of()
	})
}

// panel styles a menu's panel, w wide unless 0, which covers the page while
// it shows.
func panel(p ui.Element, w float32) {
	p.Style(menuPanel)
	if w > 0 {
		p.Style(s.Width(w))
	}
	overlay.Cover()
}

// contextMenu gives target a menu of the items fn makes, opening where it is
// clicked with the secondary button or pressed long: 5 above the pointer, as
// Base UI's context menus.
func contextMenu(target ui.Element, w float32, fn func(m *ui.MenuParts)) {
	cm := ui.ContextMenuBase(target, ui.NewSignal(false))
	cm.Popup(func(p ui.Element) {
		panel(p, w)
		fn(cm)
	}, ui.Placement{Offset: -5})
}

// menuItem is an item: its icon, if any, and its label.
func menuItem(m *ui.MenuParts, ic *ui.SVG, label string) ui.Element {
	small := narrow()
	return m.Item().Style(menuRow, rowSize(small)).FocusRing(false).Label(label).Children(func() {
		if ic != nil {
			glyphOf(ic, small).Style(menuGlyph)
		}
		ui.Text(label).Style(grow)
	})
}

// glyphOf is an item's icon, size-4, size-4.5 in a narrow window.
func glyphOf(ic *ui.SVG, small func() bool) ui.Element {
	size := func() s.Length {
		if small() {
			return 18
		}
		return 16
	}
	return icon.Of(ic, 16).Style(s.Width(size), s.Height(size))
}

// markItem is an item with a mark of its own in front: an editor's, as the
// web's "在 VS Code 中打开".
func markItem(m *ui.MenuParts, mark func(float32) ui.Element, label string) ui.Element {
	small := narrow()
	return m.Item().Style(menuRow, rowSize(small)).FocusRing(false).Label(label).Children(func() {
		mark(16).Style(menuGlyph)
		ui.Text(label).Style(grow)
	})
}

// radioItem is an item marked while chosen, which keeps the menu open as it
// chooses, as the web's radio items do.
func radioItem(m *ui.MenuParts, label string, on func() bool, choose func()) ui.Element {
	small := narrow()
	return m.Item().Style(menuRow, menuMarked, rowSize(small)).FocusRing(false).Checked(on).KeepOpen().Label(label).OnClick(choose).Children(func() {
		ui.Box().Style(menuMark).Children(func() {
			glyphOf(icon.MenuCheck, small).Hidden(func() bool { return !on() })
		})
		ui.Text(label).Style(grow)
	})
}

// switchItem is an item of a switch, which keeps the menu open.
func switchItem(m *ui.MenuParts, ic *ui.SVG, label string, on func() bool, flip func()) ui.Element {
	small := narrow()
	return m.Item().Style(menuRow, menuSwitch, rowSize(small)).FocusRing(false).Checked(on).KeepOpen().Label(label).OnClick(flip).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), grow).Children(func() {
			glyphOf(ic, small).Style(menuGlyph)
			ui.Text(label)
		})
		ui.Row().Style(s.Dynamic(func() s.Attr {
			if on() {
				return trackOn
			}
			return trackNo
		})).Children(func() { ui.Box().Style(thumb) })
	})
}

// subMenu is an item opening a submenu of the items fn makes.
func subMenu(m *ui.MenuParts, ic *ui.SVG, label string, fn func(sub *ui.MenuParts)) {
	sub, small := m.Submenu(), narrow()
	sub.Trigger.Style(menuRow, rowSize(small)).FocusRing(false).Label(label).Children(func() {
		glyphOf(ic, small).Style(menuGlyph)
		ui.Text(label).Style(grow)
		glyphOf(icon.ChevronRight, small).Style(menuArrow)
	})
	sub.Popup(func(p ui.Element) {
		panel(p, 0)
		fn(sub)
	})
}

// separator is a line between groups of items.
func separator(m *ui.MenuParts) { m.Separator().Style(menuSep) }
