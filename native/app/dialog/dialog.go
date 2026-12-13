// Package dialog is the frame of the dialogs that open over a page, the
// web's DialogPopup: the dimmed window, and on it a popup with a header, a
// panel that scrolls and a footer of buttons. Centered from Tailwind's sm
// breakpoint, below it the popup sticks to the bottom of the window as a
// sheet, with a grip, a taller close button and buttons that stack.
//
// Frame draws the popup and calls content, which fills it with Header,
// Panel and Footer, told whether the window is as wide as sm. Escape, a
// press outside and the close button all call Options.Close. A question is
// an Alert (the web's AlertDialog): no close button and no closing by a press
// outside. The questions of toast.Confirm are not drawn here.
package dialog

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Sm is Tailwind's sm breakpoint: below it a dialog is a sheet.
const Sm = 640

// sheetShare is how much of the window's height a sheet takes at most
// (max-h-[86dvh]).
const sheetShare = 0.86

var (
	// bg-white/48 (bg-black/28 dark) over the window, p-4, a quarter of the
	// room left above the popup as rows 1fr auto 3fr place it.
	backdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.DialogScrim), s.Align(s.Center))
	padded    = s.Padding(16)
	sheetRoom = s.Padding(32, 0, 0, 0)
	// An alert's viewport leaves pt-12 above the sheet.
	alertRoom = s.Padding(48, 0, 0, 0)
	// rounded-2xl border bg-popover shadow-lg/5, clipped to its corners.
	popup = s.Of(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	boxed = s.Of(s.Radius(theme.Radius2XL), s.BorderWidth(1))
	sheet = s.Of(s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	grip  = s.Of(s.AlignSelf(s.Center), s.NoShrink(true), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// The header: p-6 pb-3 over a panel (pe-12 pb-4 under sm, for the close
	// button), gap-2; its title text-xl semibold, leading-none.
	head      = s.Of(s.Gap(8), s.NoShrink(true))
	headWide  = s.Padding(24, 24, 12, 24)
	headSheet = s.Padding(24, 48, 16, 24)
	heading   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	explain   = s.Of(theme.TextSM, s.TextColor(s.Palette.TextMuted))
	// The footer: border-t bg-muted/72 py-4 px-6, its buttons at the end;
	// under sm a column from the bottom.
	foot      = s.Of(s.Gap(8), s.NoShrink(true), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	footWide  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	footSheet = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	hintBox   = s.Of(s.Margin(0, s.AutoMargin, 0, 0), s.Gap(4), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// The close button, ghost icon size-8 (size-11 under sm), at end-2 top-2.
	shut      = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Width(32), s.Height(32), s.Padding(0))
	shutSheet = s.Of(s.Width(44), s.Height(44))
	none      = s.Of()
	// An alert's header: p-6 (pb-4 under sm), its text centered under sm.
	alertHead      = s.Of(s.Gap(8), s.NoShrink(true))
	alertHeadWide  = s.Padding(24)
	alertHeadSheet = s.Of(s.Padding(24, 24, 16, 24), s.Align(s.Center), s.TextAlign(s.Center))
	alertTitle     = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	alertCenter    = s.TextAlign(s.Center)
)

var (
	// PanelPadding is the panel's: p-6 under a header, so pt-1.
	PanelPadding = s.Padding(4, 24, 24, 24)
	// touch is what a footer's buttons take under sm: min-h-11, and the
	// text-base the web's buttons have there.
	touch = s.Of(s.MinHeight(44), s.FontSize(16), s.FixedLineHeight(24))
)

// Options says how a dialog is drawn.
type Options struct {
	// Label names the popup for assistive tools.
	Label string
	// MaxWidth is the popup's widest, as max-w-lg is 512.
	MaxWidth float32
	// Close is what Escape, a press outside and the close button do.
	Close func()
	// Alert makes the popup a question: no close button, a press outside
	// does not close it, and the sheet leaves 48 above it, not 32.
	Alert bool
	// Fixed, unless nil, gives the popup's width and height from the
	// window's, as a class like h-[min(82vh,760px)] does, in place of
	// filling the room up to MaxWidth.
	Fixed func(window ui.Size) (w, h float32)
}

// Wide says whether the window is as wide as Sm.
func Wide(c *ui.Context) func() bool {
	size := c.Size()
	return func() bool { return size.Get().Width >= Sm }
}

// Pick is w while the window is wide and n under Sm.
func Pick(wide func() bool, w, n s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		if wide() {
			return w
		}
		return n
	})
}

// Frame is a dialog: it covers the page, and content fills the popup.
func Frame(c *ui.Context, o Options, content func(wide func() bool)) {
	size := c.Size()
	wide := Wide(c)
	room := sheetRoom
	if o.Alert {
		room = alertRoom
	}
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(backdrop, Pick(wide, padded, room)).Modal().OverlayShortcut(0, ui.KeyEscape, o.Close).Children(func() {
			ui.Spacer()
			pop := ui.Column().Style(popup, s.MaxWidth(o.MaxWidth), Pick(wide, boxed, sheet), s.MaxHeight(func() s.Length {
				switch {
				case wide():
					return s.Px(size.Get().Height - 32)
				case o.Alert:
					return s.Px(size.Get().Height - 48)
				}
				return s.Px(size.Get().Height * sheetShare)
			})).Label(o.Label)
			if o.Fixed != nil {
				pop = pop.Style(s.Width(func() s.Length { w, _ := o.Fixed(size.Get()); return s.Px(w) }),
					s.Height(func() s.Length { _, h := o.Fixed(size.Get()); return s.Px(h) }))
			}
			if o.Alert {
				pop = pop.Role(ui.RoleAlertDialog)
			} else {
				pop = pop.OnPressOutside(o.Close)
			}
			pop.Children(func() {
				ui.Box().Style(grip).Hidden(wide)
				content(wide)
				if !o.Alert {
					ui.Button("").Label("Close").Style(theme.Ghost, shut, Pick(wide, none, shutSheet)).OnClick(o.Close).
						Children(func() { icon.Of(icon.X, 16) })
				}
			})
			ui.Box().Style(s.Grow(3)).Hidden(func() bool { return !wide() })
		})
	})
}

// text is a string, or a function giving one that the text follows.
func text(v any) ui.Element {
	if f, ok := v.(func() string); ok {
		return ui.Text(f)
	}
	return ui.Text(v.(string))
}

// Header is the popup's title, with Icon before it unless nil, and what it
// explains: a string or a func() string, "" for nothing.
func Header(wide func() bool, icon func(), title string, explainer any) {
	ui.Column().Style(head, Pick(wide, headWide, headSheet)).Children(func() {
		ui.Row().Style(heading).Children(func() {
			if icon != nil {
				icon()
			}
			ui.Text(title)
		})
		if explainer != "" {
			text(explainer).Style(explain)
		}
	})
}

// AlertHeader is an alert's header (AlertDialogHeader): p-6, its title and
// what content draws under it, centered under sm; content's texts take
// AlertText.
func AlertHeader(wide func() bool, title string, content func()) {
	ui.Column().Style(alertHead, Pick(wide, alertHeadWide, alertHeadSheet)).Children(func() {
		ui.Text(title).Style(alertTitle, AlertText(wide))
		content()
	})
}

// AlertText is how a text under an alert's title lines up: centered under sm.
func AlertText(wide func() bool) s.Attr { return Pick(wide, none, alertCenter) }

// Note is the muted text-sm of a header's explanation (DialogDescription).
func Note() s.Attr { return explain }

// Panel is the popup's body, which scrolls where the popup has no room for
// it; look styles the column inside.
func Panel(look s.Attr, content func()) {
	ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).Children(func() {
		ui.Column().Style(PanelPadding, look).Children(content)
	})
}

// Footer is the popup's buttons, which take tall under sm, where they stack,
// the first at the bottom; hint, unless nil, stands at the start where there
// is room.
func Footer(wide func() bool, hint func(), buttons func(tall s.Attr)) {
	ui.Row().Style(foot, Pick(wide, footWide, footSheet)).Children(func() {
		if hint != nil {
			ui.Row().Style(hintBox).Hidden(func() bool { return !wide() }).Children(hint)
		}
		buttons(Pick(wide, none, touch))
	})
}
