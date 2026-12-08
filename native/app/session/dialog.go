package session

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The dialogs' frame: the web's DialogPopup, as package workspace draws it.

// sm is Tailwind's sm breakpoint: below it a dialog sticks to the bottom of
// the window as a sheet, at most 86% of its height.
const (
	sm         = 640
	sheetShare = 0.86
)

var (
	// bg-white/48 (bg-black/28 dark) over the window, p-4, a quarter of the
	// room left above the popup as rows 1fr auto 3fr place it.
	scrim     = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	backdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(scrim), s.Align(s.Center))
	padded    = s.Padding(16)
	sheetRoom = s.Padding(32, 0, 0, 0)
	// rounded-2xl border bg-popover shadow-lg/5, clipped to its corners.
	popup = s.Of(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	boxed = s.Of(s.Radius(theme.Radius2XL), s.BorderWidth(1))
	sheet = s.Of(s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	grip  = s.Of(s.AlignSelf(s.Center), s.NoShrink(true), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// The header: p-6 pb-3 over a panel (pe-12 pb-4 under sm), gap-2; its
	// title text-xl semibold, leading-none.
	head      = s.Of(s.Gap(8), s.NoShrink(true))
	headWide  = s.Padding(24, 24, 12, 24)
	headSheet = s.Padding(24, 48, 16, 24)
	heading   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	explain   = s.Of(theme.TextSM, s.TextColor(s.Palette.TextMuted))
	// The panel, p-6 pt-1, which scrolls.
	panelBox = s.Of(s.Padding(4, 24, 24, 24))
	// The footer: border-t bg-muted/72 py-4 px-6, its buttons at the end;
	// under sm a column from the bottom, buttons min-h-11.
	foot      = s.Of(s.Gap(8), s.NoShrink(true), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	footWide  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	footSheet = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	tall      = s.MinHeight(44)
	plain     = s.Of()
	// The close button, ghost icon size-8 (size-11 under sm), at end-2 top-2.
	shut      = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Width(32), s.Height(32), s.Padding(0))
	shutSheet = s.Of(s.Width(44), s.Height(44))
)

// pick chooses a style by whether the window is as wide as sm.
func pick(wide func() bool, w, n s.Attr) func() s.Attr {
	return func() s.Attr {
		if wide() {
			return w
		}
		return n
	}
}

// frame is a dialog: the dimmed window, and on it the popup of at most
// maxWidth with a grip on a phone and its close button, which content fills
// with a header, a panel and a footer. Escape and a press outside close it.
func frame(c *ui.Context, label string, maxWidth float32, close func(), content func(wide func() bool)) {
	size := c.Size()
	wide := func() bool { return size.Get().Width >= sm }
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(backdrop, s.Dynamic(pick(wide, padded, sheetRoom))).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
			ui.Spacer()
			ui.Column().Style(popup, s.MaxWidth(maxWidth), s.Dynamic(pick(wide, boxed, sheet)), s.MaxHeight(func() s.Length {
				if wide() {
					return s.Px(size.Get().Height - 32)
				}
				return s.Px(size.Get().Height * sheetShare)
			})).Label(label).OnPressOutside(close).Children(func() {
				ui.Box().Style(grip).Hidden(wide)
				content(wide)
				ui.Button("").Label("Close").Style(theme.Ghost, shut, s.Dynamic(pick(wide, plain, shutSheet))).OnClick(close).
					Children(func() { icon.Of(icon.X, 16) })
			})
			ui.Box().Style(s.Grow(3)).Hidden(func() bool { return !wide() })
		})
	})
}

// dialogHeader is the popup's title, with its icon unless nil, and what it
// explains.
func dialogHeader(wide func() bool, ic func(), title string, description func() string) {
	ui.Column().Style(head, s.Dynamic(pick(wide, headWide, headSheet))).Children(func() {
		ui.Row().Style(heading).Children(func() {
			if ic != nil {
				ic()
			}
			ui.Text(title)
		})
		ui.Text(description).Style(explain)
	})
}

// dialogPanel is the popup's body, which scrolls where the popup has no
// room for it.
func dialogPanel(look s.Attr, content func()) {
	ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).Children(func() {
		ui.Column().Style(panelBox, look).Children(content)
	})
}

// dialogFooter is the popup's buttons; under sm they stack, the first at
// the bottom.
func dialogFooter(wide func() bool, buttons func(tall func() s.Attr)) {
	ui.Row().Style(foot, s.Dynamic(pick(wide, footWide, footSheet))).Children(func() { buttons(pick(wide, plain, tall)) })
}
