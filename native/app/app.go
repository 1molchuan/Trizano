// Package app is the window's view: the sessions on the left, and the page
// the route names on the right, under the window's shortcuts, layers,
// toasts and questions.
package app

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/app/workspace"
	"github.com/1molchuan/trizano/native/state"
)

// sidebarOpenKey is where the web keeps whether the sidebar shows, "true"
// or "false".
const sidebarOpenKey = "trizano:sidebar-open"

var (
	window = s.Of(s.Width(s.Fill), s.Height(s.Fill), theme.Body, s.Background(s.Palette.Background))
	panes  = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinHeight(0))
	// The sidebar is a pane of its own color, a line at its right while the
	// page shows beside it.
	sideBox  = s.Of(s.MinHeight(0), s.Background(theme.Sidebar))
	side     = s.Of(sideBox, s.Width(theme.SidebarWidth), s.NoShrink(true), s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.SidebarBorder))
	sideAll  = s.Of(sideBox, s.Grow(1), s.MinWidth(0))
	main     = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	empty    = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted))
	footer   = s.Of(s.Height(32), s.Padding(0, 8), s.Gap(6), s.Justify(s.End), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.SidebarBorder), theme.Text2XS, s.TextColor(s.Palette.TextMuted))
	streamOK = s.Background(s.Palette.Success)
	// A page without its view yet, as the web's NotFound: its words muted,
	// a button under them, centered, gap-3 p-4.
	notice = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16))
	muted  = s.TextColor(s.Palette.TextMuted)
)

// kind is what a route shows.
type kind uint8

const (
	choose kind = iota // Home with nothing chosen
	sessionPage
	newSession
	terminalPage
	idePage
	usagePage
	machinesPage
	settingsPage
	notFound
)

// placeholders are the titles of the pages still to come.
var placeholders = map[kind]string{
	newSession: "新建会话", terminalPage: "终端", idePage: "IDE", machinesPage: "机器", settingsPage: "设置",
}

// page is what a route shows: its kind, and the session of a session page.
type page struct {
	kind kind
	key  state.SessionKey
}

// kinds are what the routes of each page show, but for the settings over
// them and Home with something chosen.
var kinds = map[nav.Page]kind{
	nav.Home: choose, nav.Session: sessionPage, nav.Terminal: terminalPage, nav.IDE: idePage,
	nav.Usage: usagePage, nav.Machines: machinesPage, nav.NotFound: notFound,
}

func pageOf(r nav.Route) page {
	switch {
	case r.Settings != "":
		return page{kind: settingsPage}
	case r.Page == nav.Home && r != (nav.Route{}):
		return page{kind: newSession}
	}
	return page{kind: kinds[r.Page], key: r.Key()}
}

// shell is the frame of the window around its pages.
type shell struct {
	nav  *nav.Nav
	page *ui.Memo[page]
	wide *ui.Memo[bool]
	// open says the sidebar shows in a wide window.
	open *ui.Signal[bool]
	st   *store.Store
}

// banner offers the other entries while this one cannot be reached: in the
// browser alone, as the web's, where the desktop app changes entries itself.
func (sh *shell) banner(m *state.App) {
	if notices.InBrowser {
		notices.Banner(m, notices.Origin())
	}
}

// beside reports whether the sidebar shows beside the page.
func (sh *shell) beside() bool {
	return sh.wide.Get() && sh.open.Get() && sh.page.Get().kind != idePage
}

func (sh *shell) toggle() {
	sh.open.Set(!sh.open.Peek())
	if sh.open.Peek() {
		sh.st.Local.Set(sidebarOpenKey, "true")
	} else {
		sh.st.Local.Set(sidebarOpenKey, "false")
	}
}

// trigger is the sidebar's button in a page's bar while the sidebar is
// away: it shows the sidebar, or on a phone goes back to the list.
func (sh *shell) trigger() {
	ui.Button("").Label(func() string {
		if sh.wide.Get() {
			return "显示侧栏"
		}
		return "返回"
	}).Style(back).Hidden(sh.beside).OnClick(func() {
		if sh.wide.Peek() {
			sh.toggle()
		} else {
			sh.nav.Go(nav.Route{})
		}
	}).Children(func() { icon.Of(icon.PanelLeft, 16) })
}

// back leaves a page still to come: to the page before, or with none, as
// for a link opened, to the page under the settings, or Home.
func (sh *shell) back() {
	if sh.nav.CanGoBack() {
		sh.nav.Back()
		return
	}
	r := sh.nav.Current()
	if r.Settings == "" {
		r = nav.Route{}
	}
	r.Settings = ""
	sh.nav.Replace(r)
}

// Window shows the window's view while m is signed in, and signIn while it
// is not; signing in again comes back to the route the window showed.
func Window(m *state.App, act state.Actions, signIn func()) {
	ui.Show(m.SignedIn, func() { View(m, act) }, signIn)
}

// View makes the window's content.
func View(m *state.App, act state.Actions) {
	c := ui.Current()
	size := c.Size()
	st := store.Use()
	open, _ := st.Local.Get(sidebarOpenKey)
	n := nav.Use()
	sh := &shell{
		nav:  n,
		page: ui.NewMemo(func() page { return pageOf(n.Current()) }),
		wide: ui.NewMemo(func() bool { return size.Get().Width >= screen.WideMin }),
		open: ui.NewSignal(open != "false"),
		st:   st,
	}

	ui.WatchFunc(m.Failure.Get, func(err, _ error) {
		if err != nil {
			toast.Show(c, toast.Toast{Title: toast.Message(err), Tone: toast.Error})
		}
	}, nil)

	n.View(func() {
		ui.Row().Style(window, panes).Children(func() {
			// Narrow, the list and the page take turns.
			ui.Column().Style(s.Dynamic(func() s.Attr {
				if sh.wide.Get() {
					return side
				}
				return sideAll
			})).Hidden(func() bool {
				if sh.wide.Get() {
					return !sh.beside()
				}
				return sh.page.Get().kind != choose
			}).Children(func() {
				// Narrow, the list is the page the banner would sit atop.
				ui.Column().Hidden(sh.wide.Get).Children(func() { sh.banner(m) })
				sidebar.View(m, act)
				stream(m)
			})
			ui.Column().Style(main).Hidden(func() bool { return !sh.wide.Get() && sh.page.Get().kind == choose }).Children(func() {
				sh.banner(m)
				ui.DynamicOn(sh.page.Get, func(p page) { sh.show(m, act, p) })
			})
		})
	})

	keys.Handle(keys.SidebarToggle, sh.toggle)
	keys.Handle(keys.SessionPrev, func() { step(m, n, -1) })
	keys.Handle(keys.SessionNext, func() { step(m, n, 1) })
	keys.Handle(keys.NavBack, n.Back)
	keys.Handle(keys.NavForward, n.Forward)
	palette.View(m, act, paletteHooks(c))
	keys.Handle(keys.FilePicker, func() { pickFile(c, m, n) })
	keys.Root()
	overlay.Root()
	toast.Viewport()
	toast.Host()
	// No view shows a session beside the page yet: the split and the side
	// chat are still to come.
	notify.View(m, notify.Hooks{Shown: func(state.SessionKey) bool { return false }})
	workspace.Host(m, act)
	notices.Requests(m, act)
}

// pickFile opens the file picker over the workspace of the session or of the
// IDE window shown, as the web's FilePicker does. What a picked file opens
// in is the files pane's and the editor's, which are not here yet.
func pickFile(c *ui.Context, m *state.App, n *nav.Nav) {
	r := n.Current()
	node, ws := r.Node, ""
	switch {
	case r.Page == nav.Session && m.Session(r.Key()) != nil:
		node, ws = r.Key().Node, m.Session(r.Key()).Info.Peek().GetWorkspace()
	case r.Page == nav.IDE && r.Workspace != "":
		ws = "workspaces/" + r.Workspace
	default:
		toast.Show(c, toast.Toast{Title: "先打开一个会话或项目"})
		return
	}
	workspace.PickFile(c, node, ws, nil, func(string, bool) { toast.Show(c, toast.Toast{Title: "这个功能还在迁移中"}) })
}

// show makes a page.
func (sh *shell) show(m *state.App, act state.Actions, p page) {
	switch p.kind {
	case sessionPage:
		header(m, sh, p.key)
		timeline.View(m, act, p.key)
		composer.View(m, act, p.key)
	case usagePage:
		usage.View(m, act, usage.Hooks{Trigger: sh.trigger, Save: usage.SaveDownload})
	case choose:
		// Only to hold the sidebar's button while the sidebar is away.
		pageBar(sh, "").Hidden(sh.beside)
		ui.Column().Style(empty).Children(func() { ui.Text("选择一个会话") })
	case notFound:
		pageBar(sh, "")
		ui.Column().Style(notice).Children(func() {
			ui.Text("没有这个页面").Style(muted)
			ui.Button("返回首页").Style(theme.Outline).OnClick(func() { sh.nav.Go(nav.Route{}) })
		})
	default:
		pageBar(sh, placeholders[p.kind])
		ui.Column().Style(notice).Children(func() {
			ui.Text("这个页面还在迁移中").Style(muted)
			ui.Button("返回").Style(theme.Outline).OnClick(sh.back)
		})
	}
}

// pageBar is the bar atop a page but a session's: the sidebar's button
// while the sidebar is away, and the page's title.
func pageBar(sh *shell, name string) ui.Element {
	return ui.Row().Style(bar).Children(func() {
		sh.trigger()
		ui.Text(name).Style(title)
	})
}

// step goes to the session by places after the one shown in the sidebar's
// order, or from either end while none is shown, as the web's AppSidebar.
func step(m *state.App, n *nav.Nav, by int) {
	set, sn := settings.Use(), seen.Use()
	focused := n.Current().Key()
	order := model.Order(model.Input{
		Nodes: model.Snapshot(m.Nodes.Peek()), Sort: set.SessionSort.Peek(), Group: set.SidebarGroup.Peek(),
		HideChildren: set.HideChildSessions.Peek(), View: model.UseView().Peek(), Focused: focused,
		IsUnread: func(p model.Placed) bool { return sn.Unseen(p.S) }, Now: time.Now(),
	})
	at := slices.IndexFunc(order, func(p model.Placed) bool { return p.S.Key == focused })
	next := at + by
	if at < 0 && by < 0 {
		next = len(order) - 1
	} else if at < 0 {
		next = 0
	}
	if next >= 0 && next < len(order) {
		n.Go(nav.SessionOf(order[next].S.Key))
	}
}

// stream is the state of the connection to the hub, at the foot of the
// sidebar as the web's footer has it: a dot, and words while it is down.
func stream(m *state.App) {
	ui.Row().Style(footer).Children(func() {
		ui.Box().Style(theme.Dot, s.Dynamic(func() s.Attr {
			switch m.Stream.Get() {
			case state.Live:
				return streamOK
			case state.Reconnecting:
				return s.Background(s.Palette.Warning)
			}
			return s.Background(s.Palette.TextMuted)
		}))
		ui.Text(func() string {
			switch m.Stream.Get() {
			case state.Connecting:
				return "连接中…"
			case state.Reconnecting:
				return "重连中…"
			}
			return ""
		}).Hidden(func() bool { return m.Stream.Get() == state.Live })
	})
}
