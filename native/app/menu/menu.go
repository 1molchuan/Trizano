// Package menu is the look of web/src/components/ui/menu.tsx on MyGo's
// menus, which have none of their own: the panel, its items (plain, marked,
// radio, switch, submenu), separators and the shortcut at an item's end.
// The sidebar, the files pane, the knowledge pane and the IDE window use it.
// A Look says how its items are sized and what they do: Web's are text-sm,
// larger under sm, and check and radio items keep the menu open; Dense's are
// the IDE's text-[13px] at every width, and close it. The functions of the
// package that take no Look are Dense's.
package menu

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Sm is Tailwind's sm breakpoint, under which Web's items grow: a window
// narrower than it is a phone's.
const Sm = 640

var (
	// The popup: rounded-lg border bg-popover shadow-lg/5, p-1, w-32 at least.
	panelLook = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.MinWidth(128))
	// A popover that holds its own rows: the same panel without padding.
	popoverLook = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG)
	// An item: min-h-7 gap-2 rounded-sm px-2 py-1, bg-accent while
	// highlighted (which is having the focus), at 64% while disabled.
	row = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(28), s.Gap(8), s.Padding(4, 8), s.Radius(theme.RadiusSM),
		s.TextColor(s.Palette.Text), s.Focused(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.64)))
	// The IDE's items are text-[13px]; the web's text-sm, and under sm
	// min-h-8 text-base.
	denseText = s.Of(s.FontSize(13), s.FixedLineHeight(20))
	phone     = s.Of(s.MinHeight(32), s.FontSize(16), s.FixedLineHeight(24))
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
	// A destructive item: text-destructive-foreground.
	danger = s.TextColor(theme.DestructiveForeground)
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

// Look is how a menu's items are sized and what its check and radio items do.
type Look struct{ dense bool }

var (
	// Web is the web's menus.
	Web = Look{}
	// Dense is the IDE's.
	Dense = Look{dense: true}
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

// Context gives target a menu w wide of the items fn makes, opening where it
// is clicked with the secondary button or pressed long: 5 above the pointer,
// as Base UI's context menus (their sideOffset).
func Context(target ui.Element, w float32, fn func(m *ui.MenuParts)) {
	cm := ui.ContextMenuBase(target, ui.NewSignal(false))
	cm.Popup(func(p ui.Element) {
		Panel(p, w)
		fn(cm)
	}, ui.Placement{Offset: -5})
}

// Danger is the text of a destructive item.
func Danger() s.Attr { return danger }

// narrow returns whether the window being made is narrower than Sm, read in
// a binding.
func narrow() func() bool {
	c := ui.Current()
	return func() bool { return c.Size().Get().Width < Sm }
}

// rowStyle is an item's look and size: Dense's fixed, Web's following small.
func (l Look) rowStyle(small func() bool, more ...s.Attr) s.Attr {
	size := s.Attr(denseText)
	if !l.dense {
		size = s.Of(theme.TextSM, s.Dynamic(func() s.Attr {
			if small() {
				return phone
			}
			return s.Of()
		}))
	}
	return s.Of(append([]s.Attr{row, size}, more...)...)
}

// icon is an item's icon, size-4 (size-4.5 under sm, Web's).
func (l Look) icon(ic *ui.SVG, small func() bool) ui.Element {
	if l.dense {
		return icon.Of(ic, 16)
	}
	size := func() s.Length {
		if small() {
			return 18
		}
		return 16
	}
	return icon.Of(ic, 16).Style(s.Width(size), s.Height(size))
}

// Row is the look of an item, for items made by hand.
func (l Look) Row() s.Attr { return l.rowStyle(narrow()) }

// Item is an item: its icon, if any, and its label.
func (l Look) Item(m *ui.MenuParts, ic *ui.SVG, label string) ui.Element {
	return l.ItemAfter(m, ic, label, nil)
}

// ItemAfter is an item with what after draws, unless nil, following its label.
func (l Look) ItemAfter(m *ui.MenuParts, ic *ui.SVG, label string, after func()) ui.Element {
	small := narrow()
	return m.Item().Style(l.rowStyle(small)).FocusRing(false).Label(label).Children(func() {
		if ic != nil {
			l.icon(ic, small).Style(glyph)
		}
		ui.Text(label).Style(grow)
		if after != nil {
			after()
		}
	})
}

// Marked is an item with a mark of its own in front, as an editor's.
func (l Look) Marked(m *ui.MenuParts, mk func(float32) ui.Element, label string) ui.Element {
	return m.Item().Style(l.rowStyle(narrow())).FocusRing(false).Label(label).Children(func() {
		mk(16).Style(glyph)
		ui.Text(label).Style(grow)
	})
}

// item is a check, radio or switch item: it closes the menu as it flips
// where the look closes it.
func (l Look) item[V ui.StringValue](m *ui.MenuParts, label V, on func() bool, flip func(), more s.Attr, small func() bool) ui.Element {
	el := m.Item().Style(l.rowStyle(small, more)).FocusRing(false).Checked(on).Label(label).OnClick(flip)
	if !l.dense {
		el = el.KeepOpen()
	}
	return el
}

// checkMark is the column of a marked item, its mark showing while on.
func (l Look) checkMark(on func() bool, small func() bool) {
	ui.Box().Style(mark).Children(func() {
		l.icon(icon.MenuCheck, small).Hidden(func() bool { return !on() })
	})
}

// Check is an item marked while on; content is what follows the mark. Dense
// closes the menu as it flips, as the menu bar's checkbox items do
// (closeOnClick).
func (l Look) Check[V ui.StringValue](m *ui.MenuParts, label V, on func() bool, flip func(), content func()) ui.Element {
	small := narrow()
	return l.item(m, label, on, flip, marked, small).Children(func() {
		l.checkMark(on, small)
		content()
	})
}

// Radio is an item marked while chosen. Dense closes the menu as it is
// chosen (closeOnClick).
func (l Look) Radio(m *ui.MenuParts, label string, on func() bool, choose func()) ui.Element {
	small := narrow()
	return l.item(m, label, on, choose, marked, small).Children(func() {
		l.checkMark(on, small)
		ui.Text(label).Style(grow)
	})
}

// Switch is an item of a switch, with an icon before its label unless it is
// nil, which keeps the menu open.
func (l Look) Switch(m *ui.MenuParts, ic *ui.SVG, label string, on func() bool, flip func()) ui.Element {
	small := narrow()
	return m.Item().Style(l.rowStyle(small, switchy)).FocusRing(false).Checked(on).KeepOpen().Label(label).OnClick(flip).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1)).Children(func() {
			if ic != nil {
				l.icon(ic, small).Style(glyph)
			}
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

// Sub is an item opening a submenu w wide of the items fn makes: its icon,
// unless nil, its label, what head adds after it, unless nil, and the
// submenu's arrow.
func (l Look) Sub(m *ui.MenuParts, ic *ui.SVG, label string, w float32, head func(), fn func(sub *ui.MenuParts)) *ui.MenuParts {
	sub, small := m.Submenu(), narrow()
	sub.Trigger.Style(l.rowStyle(small)).FocusRing(false).Label(label).Children(func() {
		if ic != nil {
			l.icon(ic, small).Style(glyph)
		}
		ui.Text(label).Style(grow)
		if head != nil {
			head()
		}
		l.icon(icon.ChevronRight, small).Style(arrow)
	})
	sub.Popup(func(p ui.Element) {
		Panel(p, w)
		fn(sub)
	})
	return sub
}

// Item is Dense's.
func Item(m *ui.MenuParts, ic *ui.SVG, label string) ui.Element { return Dense.Item(m, ic, label) }

// Check is Dense's.
func Check(m *ui.MenuParts, label string, on func() bool, flip func(), content func()) ui.Element {
	return Dense.Check(m, label, on, flip, content)
}

// Radio is Dense's; closes is whether choosing closes the menu.
func Radio(m *ui.MenuParts, label string, on func() bool, choose func(), closes bool) ui.Element {
	el := Dense.Radio(m, label, on, choose)
	if !closes {
		el = el.KeepOpen()
	}
	return el
}

// Switch is Dense's.
func Switch(m *ui.MenuParts, ic *ui.SVG, label string, on func() bool, flip func()) ui.Element {
	return Dense.Switch(m, ic, label, on, flip)
}

// Sub is an item opening a submenu w wide of the items fn makes, Dense's.
func Sub(m *ui.MenuParts, label string, w float32, fn func(sub *ui.MenuParts)) {
	Dense.Sub(m, nil, label, w, nil, fn)
}

// Separator is a line between groups of items.
func Separator(m *ui.MenuParts) { m.Separator().Style(rule) }

// Shortcut is the keys at an item's end, in an item's content.
func Shortcut(keys string) { ui.Text(keys).Style(keysLook) }

// Badge is a small label after an item's text, in an item's content.
func Badge(text string) { ui.Text(text).Style(badgeLook) }

// Truncated is an item's text, which gives way as the item narrows.
func Truncated(text string) { ui.Text(text).Style(grow) }

// Row is the look of an item, for items made by hand, Dense's.
func Row() s.Attr { return Dense.Row() }
