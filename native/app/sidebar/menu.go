package sidebar

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The sidebar's menus have the look of web/src/components/ui/menu.tsx, on
// MyGo's menus without a look: its drawn menus highlight in the accent and
// mark their items with characters.
var (
	// The popup: rounded-lg border bg-popover shadow-lg/5, p-1, w-32 at least.
	menuPanel = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.MinWidth(128))
	// An item: min-h-7 gap-2 rounded-sm px-2 py-1 text-sm, bg-accent while
	// highlighted (which is having the focus), at 64% while disabled.
	menuRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(28), s.Gap(8), s.Padding(4, 8), s.Radius(theme.RadiusSM),
		theme.TextSM, toneText, s.Focused(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.64)))
	// A check or radio item keeps its mark in a column of 16 and pe-4; a
	// switch item, pe-1.5 and gap-4.
	menuMarked = s.Padding(4, 16, 4, 8)
	menuSwitch = s.Of(s.Padding(4, 6, 4, 8), s.Gap(16))
	menuMark   = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	menuDanger = s.TextColor(theme.DestructiveForeground)
	// An item's icon: size-4, -mx-0.5, at 80%.
	menuGlyph = s.Of(s.Opacity(0.8), s.Margin(0, -2))
	// A submenu's arrow, at the end.
	menuArrow = s.Of(s.Opacity(0.8), s.Margin(0, -2, 0, s.AutoMargin))
	menuSep   = s.Of(s.Height(1), s.NoShrink(true), s.Margin(4, 8), s.Background(s.Palette.Border))
	// A group's label: px-2 py-1.5 font-medium text-xs, muted.
	menuHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(6, 8), s.FontWeight(s.Medium), theme.TextXS, toneMuted)
	// An icon and a name of an entry (IconLabel).
	entry     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Grow(1))
	trailText = s.Of(theme.TextXS, toneMuted, s.FontFeatures("tnum"))
	// The switch of a switch item, as the web's at sm: a 12 thumb in a
	// track 22 by 14, the primary's while on.
	track   = s.Of(s.Width(22), s.Height(14), s.Radius(7), s.Padding(1), s.NoShrink(true), s.Direction(s.Horizontal))
	trackOn = s.Of(track, s.Background(s.Palette.Accent), s.Justify(s.End))
	trackNo = s.Of(track, s.Background(theme.Input))
	thumb   = s.Of(s.Width(12), s.Height(12), s.Radius(6), s.Background(s.Palette.Background), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
)

// menuPhone is an item in a window narrower than sm: min-h-8, text-base;
// its icons go to size-4.5.
var menuPhone = s.Of(s.MinHeight(32), s.FontSize(16), s.FixedLineHeight(24))

// narrow returns whether the window being made is narrower than sm, read in
// a binding.
func narrow() func() bool {
	c := ui.Current()
	return func() bool { return c.Size().Get().Width < sm }
}

// rowSize is an item's size, larger in a narrow window.
func rowSize(small func() bool) s.Attr {
	return s.Dynamic(func() s.Attr {
		if small() {
			return menuPhone
		}
		return s.Of()
	})
}

// glyph is an item's icon, size-4, size-4.5 in a narrow window.
func glyph(ic *ui.SVG, small func() bool) ui.Element {
	size := func() s.Length {
		if small() {
			return 18
		}
		return 16
	}
	return icon.Of(ic, 16).Style(s.Width(size), s.Height(size))
}

// panel styles a menu's panel, w wide, which covers the page while it shows.
func panel(p ui.Element, w float32) {
	p.Style(menuPanel, s.Width(w))
	overlay.Cover()
}

// contextMenu gives target a menu of the items fn makes, opening where it
// is clicked with the secondary button or pressed long: 5 above the
// pointer, as Base UI's context menus (their sideOffset).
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
			glyph(ic, small).Style(menuGlyph)
		}
		ui.Text(label).Style(grow)
	})
}

// checkItem is an item marked while on, which keeps the menu open as it
// flips it, as the web's check and radio items do.
func checkItem[V ui.StringValue](m *ui.MenuParts, label V, on func() bool, flip func(), content func()) ui.Element {
	small := narrow()
	return m.Item().Style(menuRow, menuMarked, rowSize(small)).FocusRing(false).Checked(on).KeepOpen().Label(label).OnClick(flip).Children(func() {
		ui.Box().Style(menuMark).Children(func() {
			glyph(icon.MenuCheck, small).Hidden(func() bool { return !on() })
		})
		content()
	})
}

// switchItem is an item of a switch, which keeps the menu open.
func switchItem(m *ui.MenuParts, label string, on func() bool, flip func()) ui.Element {
	return m.Item().Style(menuRow, menuSwitch, rowSize(narrow())).FocusRing(false).Checked(on).KeepOpen().Label(label).OnClick(flip).Children(func() {
		ui.Text(label).Style(grow)
		ui.Row().Style(s.Dynamic(func() s.Attr {
			if on() {
				return trackOn
			}
			return trackNo
		})).Children(func() { ui.Box().Style(thumb) })
	})
}

// iconLabel is an entry's icon, muted, and its name.
func iconLabel(ic *ui.SVG, label string) {
	ui.Row().Style(entry).Children(func() {
		icon.Of(ic, 14).Style(toneMuted)
		ui.Text(label).Style(one)
	})
}

// subMenu is an item opening a submenu w wide of the items fn makes: its
// label, what head adds after it, and the submenu's arrow.
func subMenu(m *ui.MenuParts, label string, w float32, head func(), fn func(sub *ui.MenuParts)) *ui.MenuParts {
	sub, small := m.Submenu(), narrow()
	sub.Trigger.Style(menuRow, rowSize(small)).FocusRing(false).Label(label).Children(func() {
		ui.Text(label).Style(grow)
		if head != nil {
			head()
		}
		glyph(icon.ChevronRight, small).Style(menuArrow)
	})
	sub.Popup(func(p ui.Element) {
		panel(p, w)
		fn(sub)
	})
	return sub
}

// separator is a line between groups of items.
func separator(m *ui.MenuParts) { m.Separator().Style(menuSep) }
