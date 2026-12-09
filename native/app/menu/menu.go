// Package menu is the look of web/src/components/ui/menu.tsx on MyGo's
// menus, which have none of their own: the panel, its items (plain, marked,
// radio, switch, submenu), separators and the shortcut at an item's end.
// The IDE window's menus use it; the files pane, the sidebar and the editor
// each still keep a copy of the same styles, which this package takes in
// time.
package menu

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// The popup: rounded-lg border bg-popover shadow-lg/5, p-1, w-32 at least.
	panelLook = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.MinWidth(128))
	// A popover that holds its own rows: the same panel without padding.
	popoverLook = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG)
	// An item: min-h-7 (min-h-8 under sm) gap-2 rounded-sm px-2 py-1, bg-accent while
	// highlighted (which is having the focus), at 64% while disabled. The IDE's
	// items are text-[13px].
	row = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), theme.OnPhone(s.MinHeight(28), s.MinHeight(32)), s.Gap(8), s.Padding(4, 8), s.Radius(theme.RadiusSM),
		s.FontSize(13), s.FixedLineHeight(20), s.TextColor(s.Palette.Text), s.Focused(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.64)))
	// A check or radio item keeps its mark in a column of 16 and pe-4; a
	// switch item, pe-1.5 and gap-4.
	marked  = s.Padding(4, 16, 4, 8)
	switchy = s.Of(s.Padding(4, 6, 4, 8), s.Gap(16))
	mark    = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	// An item's icon: size-4, -mx-0.5, at 80%.
	glyph = s.Of(s.Opacity(0.8), s.Margin(0, -2))
	arrow = s.Of(s.Opacity(0.8), s.Margin(0, -2, 0, s.AutoMargin))
	rule  = s.Of(s.Height(1), s.NoShrink(true), s.Margin(4, 8), s.Background(s.Palette.Border))
	grow  = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
	// The shortcut at an item's end: ms-auto text-xs tracking-widest, muted.
	keysLook = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), theme.TextXS, s.TextColor(s.Palette.TextMuted.Alpha(0.72)))
	// A badge after an item's label: rounded bg-muted px-1.5 py-0.5 text-[10px].
	badgeLook = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(theme.Muted), s.FontSize(10), s.FixedLineHeight(14), s.TextColor(s.Palette.TextMuted))
	// The switch of a switch item: a 12 thumb in a track 22 by 14, the
	// primary's while on.
	track   = s.Of(s.Width(22), s.Height(14), s.Radius(7), s.Padding(1), s.NoShrink(true), s.Direction(s.Horizontal))
	trackOn = s.Of(track, s.Background(s.Palette.Accent), s.Justify(s.End))
	trackNo = s.Of(track, s.Background(theme.Input))
	thumb   = s.Of(s.Width(12), s.Height(12), s.Radius(6), s.Background(s.Palette.Background), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
)

// Panel styles a menu's panel w wide (0 for as wide as its items), which
// covers the page while it shows.
func Panel(p ui.Element, w float32) {
	p.Style(panelLook)
	if w > 0 {
		p.Style(s.Width(w))
	}
	overlay.Cover()
}

// PopoverPanel styles a popover w wide that holds rows of its own, which
// covers the page while it shows.
func PopoverPanel(p ui.Element, w float32) {
	p.Style(popoverLook, s.Width(w))
	overlay.Cover()
}

// Item is an item: its icon, if any, and its label.
func Item(m *ui.MenuParts, ic *ui.SVG, label string) ui.Element {
	return m.Item().Style(row).FocusRing(false).Label(label).Children(func() {
		if ic != nil {
			icon.Of(ic, 16).Style(glyph)
		}
		ui.Text(label).Style(grow)
	})
}

// Check is an item marked while on, which closes the menu as it flips, as
// the menu bar's checkbox items do (closeOnClick). content is what follows
// the mark.
func Check(m *ui.MenuParts, label string, on func() bool, flip func(), content func()) ui.Element {
	return m.Item().Style(row, marked).FocusRing(false).Checked(on).Label(label).OnClick(flip).Children(func() {
		ui.Box().Style(mark).Children(func() {
			icon.Of(icon.MenuCheck, 16).Hidden(func() bool { return !on() })
		})
		content()
	})
}

// Radio is an item marked while chosen; closes closes the menu as it is
// chosen (closeOnClick).
func Radio(m *ui.MenuParts, label string, on func() bool, choose func(), closes bool) ui.Element {
	el := m.Item().Style(row, marked).FocusRing(false).Checked(on).Label(label).OnClick(choose)
	if !closes {
		el = el.KeepOpen()
	}
	return el.Children(func() {
		ui.Box().Style(mark).Children(func() {
			icon.Of(icon.MenuCheck, 16).Hidden(func() bool { return !on() })
		})
		ui.Text(label).Style(grow)
	})
}

// Switch is an item of a switch, with an icon before its label, which keeps
// the menu open.
func Switch(m *ui.MenuParts, ic *ui.SVG, label string, on func() bool, flip func()) ui.Element {
	return m.Item().Style(row, switchy).FocusRing(false).Checked(on).KeepOpen().Label(label).OnClick(flip).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1)).Children(func() {
			icon.Of(ic, 16).Style(glyph)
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

// Sub is an item opening a submenu w wide of the items fn makes.
func Sub(m *ui.MenuParts, label string, w float32, fn func(sub *ui.MenuParts)) {
	sub := m.Submenu()
	sub.Trigger.Style(row).FocusRing(false).Label(label).Children(func() {
		ui.Text(label).Style(grow)
		icon.Of(icon.ChevronRight, 16).Style(arrow)
	})
	sub.Popup(func(p ui.Element) {
		Panel(p, w)
		fn(sub)
	})
}

// Separator is a line between groups of items.
func Separator(m *ui.MenuParts) { m.Separator().Style(rule) }

// Shortcut is the keys at an item's end, in an item's content.
func Shortcut(keys string) { ui.Text(keys).Style(keysLook) }

// Badge is a small label after an item's text, in an item's content.
func Badge(text string) { ui.Text(text).Style(badgeLook) }

// Truncated is an item's text, which gives way as the item narrows.
func Truncated(text string) { ui.Text(text).Style(grow) }

// Row is the look of an item, for items made by hand.
func Row() s.Attr { return row }
