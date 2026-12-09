package knowledgepane

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The knowledge of a workspace without sessions, in a dialog
// (KnowledgeDialog): its own bar with the search and a way to close it,
// over the views' tabs and the view.

var (
	// Its bar: h-11 border-b px-3 gap-2; the tabs' row h-9 ps-1.5 pe-2.
	dialogBar  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(44), s.NoShrink(true), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background))
	dialogTabs = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.NoShrink(true), s.Padding(0, 8, 0, 6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background))
	dialogBody = s.Of(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background))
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
			showDialog(m, act, h, r, func() { req.Set(nil) })
		}
	})
}

// ShowDialog shows the knowledge of a workspace in a dialog. Call it in a
// handler of the window.
func ShowDialog(node string, ws *nodev1.Workspace) { hosts[ui.Current()].Set(&request{node, ws}) }

func showDialog(m *state.App, act state.Actions, h Hooks, r *request, close func()) {
	c := ui.Current()
	// h-[min(82vh,760px)] w-[min(94vw,960px)] max-w-none, as wide under sm too.
	fixed := func(win ui.Size) (float32, float32) { return min(win.Width*0.94, 960), min(win.Height*0.82, 760) }
	dialog.Frame(c, dialog.Options{Label: "项目知识 - " + r.ws.GetTitle(), MaxWidth: 960, Close: close, Fixed: fixed}, func(wide func() bool) {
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
	})
}
