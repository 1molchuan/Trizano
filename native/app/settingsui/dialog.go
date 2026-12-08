package settingsui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The dialogs over the settings, the web's DialogPopup, as package session
// draws it.

// sheetShare is how much of the window's height a dialog takes at most
// under sm, where it sticks to the bottom as a sheet (max-h-[86dvh]).
const sheetShare = 0.86

var (
	// bg-white/48 (bg-black/28 dark) over the window, p-4, a quarter of the
	// room left above the popup as rows 1fr auto 3fr place it.
	dlgScrim     = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	dlgBackdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(dlgScrim), s.Align(s.Center))
	dlgPadded    = s.Padding(16)
	dlgSheetRoom = s.Padding(32, 0, 0, 0)
	// rounded-2xl border bg-popover shadow-lg/5, clipped to its corners, at
	// most max-w-lg.
	dlgPopup = s.Of(s.Width(s.Fill), s.MaxWidth(512), s.MinWidth(0), s.MinHeight(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	dlgBoxed = s.Of(s.Radius(theme.Radius2XL), s.BorderWidth(1))
	dlgSheet = s.Of(s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	dlgGrip  = s.Of(s.AlignSelf(s.Center), s.NoShrink(true), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// The header: p-6 pb-3 over a panel (pe-12 pb-4 under sm), gap-2; its
	// title text-xl semibold, leading-none.
	dlgHead      = s.Of(s.Gap(8), s.NoShrink(true))
	dlgHeadWide  = s.Padding(24, 24, 12, 24)
	dlgHeadSheet = s.Padding(24, 48, 16, 24)
	dlgTitle     = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	dlgExplain   = s.Of(theme.TextSM, muted)
	// The panel, p-6 pt-1, which scrolls.
	dlgPanel = s.Of(s.Padding(4, 24, 24, 24))
	// The footer: border-t bg-muted/72 py-4 px-6, its buttons at the end;
	// under sm a column from the bottom, buttons min-h-11.
	dlgFoot      = s.Of(s.Gap(8), s.NoShrink(true), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	dlgFootWide  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	dlgFootSheet = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	dlgTall      = s.MinHeight(44)
	// The close button, ghost icon size-8 (size-11 under sm), at end-2 top-2.
	dlgShut      = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Width(32), s.Height(32), s.Padding(0))
	dlgShutSheet = s.Of(s.Width(44), s.Height(44))
	none         = s.Of()
)

// dialog is a dialog over the settings: the dimmed window, and on it the
// popup with a grip on a phone and its close button, which content fills
// with a header, a panel and a footer. Escape and a press outside close it.
func (sh *shell) dialog(label string, close func(), content func()) {
	size := sh.c.Size()
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(dlgBackdrop, pick(sh.sm, dlgPadded, dlgSheetRoom)).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
			ui.Spacer()
			ui.Column().Style(dlgPopup, pick(sh.sm, dlgBoxed, dlgSheet), s.MaxHeight(func() s.Length {
				if sh.sm() {
					return s.Px(size.Get().Height - 32)
				}
				return s.Px(size.Get().Height * sheetShare)
			})).Label(label).OnPressOutside(close).Children(func() {
				ui.Box().Style(dlgGrip).Hidden(sh.sm)
				content()
				ui.Button("").Label("Close").Style(theme.Ghost, dlgShut, pick(sh.sm, none, dlgShutSheet)).OnClick(close).
					Children(func() { icon.Of(icon.X, 16) })
			})
			ui.Box().Style(s.Grow(3)).Hidden(func() bool { return !sh.sm() })
		})
	})
}

// dialogHeader is the popup's title, and what it explains.
func (sh *shell) dialogHeader(title string, description any) {
	ui.Column().Style(dlgHead, pick(sh.sm, dlgHeadWide, dlgHeadSheet)).Children(func() {
		ui.Text(title).Style(dlgTitle)
		label(description).Style(dlgExplain)
	})
}

// dialogPanel is the popup's body, which scrolls where the popup has no
// room for it.
func dialogPanel(look s.Attr, content func()) {
	ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).Children(func() {
		ui.Column().Style(dlgPanel, look).Children(content)
	})
}

// dialogFooter is the popup's buttons; under sm they stack, the first at
// the bottom, each min-h-11.
func (sh *shell) dialogFooter(buttons func(tall s.Attr)) {
	ui.Row().Style(dlgFoot, pick(sh.sm, dlgFootWide, dlgFootSheet)).Children(func() { buttons(pick(sh.sm, none, dlgTall)) })
}
