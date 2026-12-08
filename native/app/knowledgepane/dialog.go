package knowledgepane

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The knowledge of a workspace without sessions, in a dialog
// (KnowledgeDialog): its own bar with the search and a way to close it,
// over the views' tabs and the view.

var (
	// The dimmed window, p-4; under sm the popup sticks to its bottom.
	backdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.DialogScrim), s.Align(s.Center), s.Justify(s.Center))
	padded    = s.Padding(16)
	sheetRoom = s.Padding(32, 0, 0, 0)
	// The popup: h-[min(82vh,760px)] w-[min(94vw,960px)], rounded-2xl
	// border bg-popover shadow-lg/5, clipped; under sm max-h-[86dvh], as wide
	// as the window, rounded at the top.
	popup = s.Of(s.MinWidth(0), s.MinHeight(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	boxed = s.Of(s.Radius(theme.Radius2XL), s.BorderWidth(1))
	sheet = s.Of(s.Width(s.Fill), s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	grip  = s.Of(s.AlignSelf(s.Center), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.NoShrink(true), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// Its bar: h-11 border-b px-3 gap-2; the tabs' row h-9 ps-1.5 pe-2.
	dialogBar  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(44), s.NoShrink(true), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background))
	dialogTabs = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.NoShrink(true), s.Padding(0, 8, 0, 6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background))
	dialogBody = s.Of(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background))
	// DialogPopup's own close button, ghost icon: size-8 at end-2 top-2,
	// size-11 under sm.
	shut      = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Width(32), s.Height(32), s.Padding(0))
	shutSheet = s.Of(s.Width(44), s.Height(44))
)

// request is a workspace whose knowledge the dialog shows.
type request struct {
	node string
	ws   *nodev1.Workspace
}

// hosts are the windows' dialogs, by their contexts.
var hosts = map[*ui.Context]*ui.Signal[*request]{}

// Host shows the dialog ShowDialog opens. Call it once in the window's view.
func Host(m *state.App, act state.Actions, h Hooks) {
	c := ui.Current()
	req := ui.NewSignal[*request](nil)
	hosts[c] = req
	ui.OnCleanup(func() { delete(hosts, c) })
	ui.DynamicOn(req.Get, func(r *request) {
		if r != nil {
			dialog(m, act, h, r, func() { req.Set(nil) })
		}
	})
}

// ShowDialog shows the knowledge of a workspace in a dialog. Call it in a
// handler of the window.
func ShowDialog(node string, ws *nodev1.Workspace) { hosts[ui.Current()].Set(&request{node, ws}) }

func dialog(m *state.App, act state.Actions, h Hooks, r *request, close func()) {
	c := ui.Current()
	wide := func() bool { return c.Size().Get().Width >= sm }
	pick := func(w, n s.Attr) s.Attr {
		return s.Dynamic(func() s.Attr {
			if wide() {
				return w
			}
			return n
		})
	}
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(backdrop, pick(padded, s.Of(sheetRoom, s.Justify(s.End)))).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
			ui.Column().Style(popup, pick(s.Of(boxed, s.Width(func() s.Length { return s.Px(min(c.Size().Get().Width*0.94, 960)) }),
				s.Height(func() s.Length { return s.Px(min(c.Size().Get().Height*0.82, 760)) })),
				s.Of(sheet, s.Height(func() s.Length { return s.Px(min(c.Size().Get().Height*0.82, 760, c.Size().Get().Height*0.86)) })))).
				Label("项目知识 - " + r.ws.GetTitle()).OnPressOutside(close).Children(func() {
				ui.Box().Style(grip).Hidden(wide)
				sh := newShell(m, act, h, r.node, func() *nodev1.Workspace { return r.ws }, func() *nodev1.Session { return nil }, func() bool { return true })
				sh.settings = close
				ui.Row().Style(dialogBar).Children(func() {
					ui.Text("项目知识").Style(theme.TextSM, s.FontWeight(s.Medium))
					ui.Spacer()
					ui.Button("").Label("搜索 " + r.ws.GetTitle()).Style(s.Dynamic(func() s.Attr {
						if sh.searchOpen.Get() {
							return s.Of(theme.Secondary, theme.ButtonIconXS)
						}
						return s.Of(theme.Ghost, theme.ButtonIconXS)
					})).OnClick(func() { sh.searchOpen.Set(!sh.searchOpen.Peek()) }).Children(func() { icon.Of(icon.Search, 14) })
					ui.Button("").Label("关闭项目知识").Style(theme.Ghost, theme.ButtonIconXS).OnClick(close).Children(func() { icon.Of(icon.X, 16) })
				})
				ui.Row().Style(dialogTabs).Children(sh.tabs)
				ui.Column().Style(dialogBody).Children(sh.body)
				ui.Button("").Label("Close").Style(theme.Ghost, shut, pick(s.Of(), shutSheet)).OnClick(close).Children(func() { icon.Of(icon.X, 16) })
			})
		})
	})
}
