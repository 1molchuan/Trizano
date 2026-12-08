// Package workspace is the dialogs that pick a directory of a node to add as
// a workspace and a file of a workspace to go to: the web client's
// web/src/components/WorkspaceDialog.tsx, AddWorkspaceDialog.tsx and
// FilePicker.tsx.
//
// They are opened from anywhere by Add, Directory and PickFile, which say
// what to do with the answer; Host, made once in the window's view, shows
// them, as toast.Host shows the questions of toast.Confirm. Each is modal:
// it covers the page (overlay.Cover), and Escape closes it.
package workspace

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// sm is Tailwind's sm breakpoint: below it a dialog sticks to the bottom of
// the window as a sheet.
const sm = 640

// host is a window's dialogs: each is open while its request is not nil.
type host struct {
	m    *state.App
	act  state.Actions
	dir  *ui.Signal[*dirRequest]
	node *ui.Signal[*nodeRequest]
	file *ui.Signal[*fileRequest]
}

// hosts are the windows' dialogs, by their contexts.
var hosts = map[*ui.Context]*host{}

// Host shows the dialogs Add, Directory and PickFile open. Call it once in
// the window's view.
func Host(m *state.App, act state.Actions) {
	c := ui.Current()
	h := &host{m: m, act: act, dir: ui.NewSignal[*dirRequest](nil), node: ui.NewSignal[*nodeRequest](nil), file: ui.NewSignal[*fileRequest](nil)}
	hosts[c] = h
	ui.OnCleanup(func() { delete(hosts, c) })
	ui.DynamicOn(h.dir.Get, func(r *dirRequest) {
		if r != nil {
			directoryDialog(c, h, r)
		}
	})
	ui.DynamicOn(h.node.Get, func(r *nodeRequest) {
		if r != nil {
			nodeDialog(c, h, r)
		}
	})
	ui.DynamicOn(h.file.Get, func(r *fileRequest) {
		if r != nil {
			fileDialog(c, h, r)
		}
	})
}

var (
	// The dialog: bg-white/48 (bg-black/28 dark) over the window, p-4, a
	// quarter of the room left above it as rows 1fr auto 3fr place it;
	// under sm it sticks to the bottom, as wide as the window, rounded at
	// the top.
	scrim     = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	backdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(scrim), s.Align(s.Center))
	padded    = s.Padding(16)
	sheetRoom = s.Padding(32, 0, 0, 0)
	// A popup: rounded-2xl border bg-popover shadow-lg/5, clipped to its
	// corners, as wide as it may be.
	popup = s.Of(s.Width(s.Fill), s.MinWidth(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	boxed = s.Radius(theme.Radius2XL)
	sheet = s.Of(s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	grip  = s.Of(s.AlignSelf(s.Center), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// The header: p-6 with pb-3 above a panel (pe-12 pb-4 under sm, for the
	// close button), gap-2; its title text-xl semibold, leading-none.
	head      = s.Of(s.Gap(8))
	headWide  = s.Padding(24, 24, 12, 24)
	headSheet = s.Padding(24, 48, 16, 24)
	heading   = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	explain   = s.Of(theme.TextSM, s.TextColor(s.Palette.TextMuted))
	// The panel: p-6 under a header, so pt-1.
	panelBox = s.Of(s.MinHeight(0), s.Padding(4, 24, 24, 24), s.Gap(12))
	// The footer: border-t bg-muted/72 py-4 px-6, its buttons at the end;
	// under sm a column from the bottom, buttons min-h-11.
	foot      = s.Of(s.Gap(8), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	footWide  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	footSheet = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	tall      = s.MinHeight(44)
	plain     = s.Of()
	// The close button, ghost icon: size-9 sm:size-8, max-sm:size-11, at
	// end-2 top-2.
	shut      = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Width(32), s.Height(32), s.Padding(0))
	shutSheet = s.Of(s.Width(44), s.Height(44))
)

// wideFn reports whether the window is as wide as sm.
func wideFn(c *ui.Context) func() bool { return func() bool { return c.Size().Get().Width >= sm } }

// pick chooses the style by the width of the window.
func pick(wide func() bool, w, n s.Attr) func() s.Attr {
	return func() s.Attr {
		if wide() {
			return w
		}
		return n
	}
}

// frame is the web's DialogPopup: the dimmed window, and on it the popup of
// at most maxWidth, which content fills with a header, a panel and a
// footer. Escape and a press outside close it, as does its close button.
func frame(c *ui.Context, label string, maxWidth float32, close func(), content func(wide func() bool)) {
	wide := wideFn(c)
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(backdrop, s.Dynamic(pick(wide, padded, sheetRoom))).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
			ui.Spacer()
			ui.Column().Style(popup, s.MaxWidth(maxWidth), s.Dynamic(pick(wide, s.Of(boxed, s.BorderWidth(1)), s.Of(sheet)))).Label(label).
				OnPressOutside(close).Children(func() {
				ui.Box().Style(grip).Hidden(wide)
				content(wide)
				ui.Button("").Label("Close").Style(theme.Ghost, shut, s.Dynamic(pick(wide, plain, shutSheet))).OnClick(close).
					Children(func() { icon.Of(icon.X, 16) })
			})
			ui.Box().Style(s.Grow(3)).Hidden(func() bool { return !wide() })
		})
	})
}

// header is the popup's title and what it explains.
func header(wide func() bool, title string, description func() string) {
	ui.Column().Style(head, s.Dynamic(pick(wide, headWide, headSheet))).Children(func() {
		ui.Text(title).Style(heading)
		ui.Text(description).Style(explain)
	})
}

// footer is the popup's buttons, with a hint at the start where there is room.
func footer(wide func() bool, hint func(), buttons func()) {
	ui.Row().Style(foot, s.Dynamic(pick(wide, footWide, footSheet))).Children(func() {
		if hint != nil {
			ui.Row().Style(s.Margin(0, s.AutoMargin, 0, 0), s.Gap(4), theme.TextXS, s.TextColor(s.Palette.TextMuted)).Hidden(func() bool { return !wide() }).Children(hint)
		}
		buttons()
	})
}
