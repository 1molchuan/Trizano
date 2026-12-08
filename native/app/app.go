// Package app is the window's view: the sessions on the left (a drawer on a
// phone), and the page the route names on the right, under the window's
// shortcuts, layers, toasts and questions. Home and the sessions' pages are
// the split stage.
package app

import (
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/app/workspace"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// sidebarOpenKey is where the web keeps whether the sidebar shows, "true"
// or "false", and sidebarWidthKey how wide it is dragged, in DIPs.
const (
	sidebarOpenKey  = "trizano:sidebar-open"
	sidebarWidthKey = "trizano:sidebar-width"
)

const (
	// sidebarMin is the least the sidebar is dragged to, 13rem, and mainMin
	// the room the page keeps beside it, 40rem (SIDEBAR_MIN_WIDTH,
	// MAIN_MIN_WIDTH).
	sidebarMin, mainMin = 208, 640
)

var (
	window = s.Of(s.Width(s.Fill), s.Height(s.Fill), theme.Body, s.Background(s.Palette.Background))
	row    = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinHeight(0))
	// The sidebar is a pane of its own color, the line that drags its width
	// at its right while the page shows beside it.
	side = s.Of(s.MinHeight(0), s.Background(theme.Sidebar), s.NoShrink(true))
	main = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	// A phone's sidebar is a drawer: calc(100vw - 3rem) wide, at most 20rem.
	drawer = s.Of(s.Background(theme.Sidebar), s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.SidebarBorder))
	// A page without its view yet, as the web's NotFound: its words muted,
	// a button under them, centered, gap-3 p-4.
	notice = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16))
	muted  = s.TextColor(s.Palette.TextMuted)
	// The bar atop a page without its view yet: .glass-header (whose blur
	// MyGo does not draw), px-3 gap-2, and its title.
	bar   = s.Of(s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background.Alpha(0.86)))
	title = s.Of(s.Padding(2, 4), s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0))
	// The sidebar's toggle while the sidebar is away (SidebarTrigger).
	back = s.Of(theme.Ghost, theme.ButtonIconSM, s.Margin(0, 0, 0, -4), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text)))
)

// kind is what a route shows.
type kind uint8

const (
	stagePage kind = iota // Home and the sessions' pages
	terminalPage
	idePage
	usagePage
	machinesPage
	settingsPage
	notFound
)

// placeholders are the titles of the pages still to come.
var placeholders = map[kind]string{
	terminalPage: "终端", idePage: "IDE", machinesPage: "机器", settingsPage: "设置",
}

// page is what a route shows.
type page struct{ kind kind }

// kinds are what the routes of each page show, but for the settings over
// them.
var kinds = map[nav.Page]kind{
	nav.Home: stagePage, nav.Session: stagePage, nav.Terminal: terminalPage, nav.IDE: idePage,
	nav.Usage: usagePage, nav.Machines: machinesPage, nav.NotFound: notFound,
}

func pageOf(r nav.Route) page {
	if r.Settings != "" {
		return page{kind: settingsPage}
	}
	return page{kind: kinds[r.Page]}
}

// shell is the frame of the window around its pages.
type shell struct {
	nav  *nav.Nav
	page *ui.Memo[page]
	wide *ui.Memo[bool]
	// open says the sidebar shows in a wide window, and drawer that a
	// phone's drawer of it is open.
	open, drawer *ui.Signal[bool]
	st           *store.Store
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
	if !sh.wide.Peek() {
		sh.drawer.Set(!sh.drawer.Peek())
		return
	}
	sh.open.Set(!sh.open.Peek())
	if sh.open.Peek() {
		sh.st.Local.Set(sidebarOpenKey, "true")
	} else {
		sh.st.Local.Set(sidebarOpenKey, "false")
	}
}

// trigger is the sidebar's button in a page's bar while the sidebar is
// away: it shows the sidebar, on a phone as a drawer.
func (sh *shell) trigger() {
	ui.Button("").Label("显示侧栏").Style(back).Hidden(sh.beside).OnClick(sh.toggle).Children(func() { icon.Of(icon.PanelLeft, 16) })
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
	stage.Keep(m, act)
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
		nav:    n,
		page:   ui.NewMemo(func() page { return pageOf(n.Current()) }),
		wide:   ui.NewMemo(func() bool { return size.Get().Width >= screen.WideMin }),
		open:   ui.NewSignal(open != "false"),
		drawer: ui.NewSignal(false),
		st:     st,
	}
	// Going somewhere closes the drawer, as the web's AppSidebar does.
	ui.Watch(n.Current, func(nav.Route, nav.Route) { sh.drawer.Set(false) })

	ui.WatchFunc(m.Failure.Get, func(err, _ error) {
		if err != nil {
			toast.Show(c, toast.Toast{Title: toast.Message(err), Tone: toast.Error})
		}
	}, nil)

	// The sidebar's width, as it was dragged last; what was stored and reads
	// as no number is the 16rem it starts at, as the web's readNumber.
	width := float32(theme.SidebarWidth)
	if text, ok := st.Local.Get(sidebarWidthKey); ok {
		if v, err := strconv.ParseFloat(text, 32); err == nil {
			width = max(sidebarMin, float32(v))
		}
	}
	live := ui.NewSignal(width)
	// A drag takes the sidebar no narrower than sidebarMin, and stops where
	// the page would have less than mainMin.
	drag := func(offset float32) {
		if next := max(sidebarMin, width+offset); size.Peek().Width-next >= mainMin {
			live.Set(next)
		}
	}

	n.View(func() {
		ui.Row().Style(window, row).Children(func() {
			ui.Column().Style(side, s.Width(func() s.Length { return s.Px(live.Get()) })).Hidden(func() bool { return !sh.beside() }).Children(func() {
				sidebar.View(m, act, sh.sidebarHooks(c))
			})
			panes.Handle(true, "调整侧栏宽度", drag, func(offset float32) {
				drag(offset)
				width = live.Peek()
				st.Local.Set(sidebarWidthKey, strconv.FormatFloat(float64(width), 'f', -1, 32))
			}).Hidden(func() bool { return !sh.beside() })
			ui.Column().Style(main).Children(func() {
				sh.banner(m)
				ui.DynamicOn(sh.page.Get, func(p page) { sh.show(m, act, p) })
			})
		})
		// Narrow, the sidebar is a drawer over the page.
		ui.Show(func() bool { return sh.drawer.Get() && !sh.wide.Get() }, func() {
			panes.Drawer(panes.Left, "侧栏", s.Of(drawer, s.Width(func() s.Length { return s.Px(min(320, size.Get().Width-48)) })), func() { sh.drawer.Set(false) }, func() {
				sidebar.View(m, act, sh.sidebarHooks(c))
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
	notify.View(m, notify.Hooks{Shown: act.Watching})
	workspace.Host(m, act)
	notices.Requests(m, act)
	ps := panes.Use()
	session.Host(m, act, session.Hooks{
		Search:       func(state.SessionKey) { migrating(c) },
		OpenURL:      c.OpenURL,
		ShowTerminal: ps.OpenTerminal,
		OpenFile:     func(state.SessionKey, string) { migrating(c) },
	})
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
	workspace.PickFile(c, node, ws, nil, func(string, bool) { migrating(c) })
}

// show makes a page.
func (sh *shell) show(m *state.App, act state.Actions, p page) {
	switch p.kind {
	case stagePage:
		stage.View(m, act, sh.stageHooks(m, act))
	case usagePage:
		usage.View(m, act, usage.Hooks{Trigger: sh.trigger, Save: usage.SaveDownload})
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

// stageHooks are what the stage asks of the window's other views; what is
// still to come says so.
func (sh *shell) stageHooks(m *state.App, act state.Actions) stage.Hooks {
	c := ui.Current()
	side := panes.Sidebar{
		Away: func() bool { return !sh.beside() }, Open: sh.open.Get, Fold: sh.open.Set,
		Trigger: sh.trigger, Drawer: sh.drawer.Set,
	}
	return stage.Hooks{
		Hooks: panes.Hooks{
			Sidebar: side,
			Pill: func(se *state.Session) {
				ui.DynamicOn(func() theme.Status { return sidebar.StatusOf(se.Info.Get()) }, func(st theme.Status) {
					if st != 0 {
						sidebar.Pill(st)
					}
				})
			},
			OpenURL: func(panes.Props, string) { migrating(c) },
		},
		Header: func(key state.SessionKey, pane *stage.Pane, trailing func()) {
			session.Header(m, act, key, pane, side, trailing)
		},
		Timeline: func(key state.SessionKey) { timeline.View(m, act, key, timelineHooks(c)) },
		Composer: func(key state.SessionKey) {
			session.WithContext(m, act, key, func() {
				composer.View(m, act, key, composer.Slots{Model: composer.Describe}, composer.Hooks{})
			})
		},
		NewSession: func(_ layout.Hints, pane *stage.Pane, _ func(state.SessionKey)) { sh.newSession(pane) },
	}
}

// migrating says that what was asked for is still to come.
func migrating(c *ui.Context) { toast.Show(c, toast.Toast{Title: "这个功能还在迁移中"}) }

// newSession is the draft of a new session a pane of the stage shows, still
// to come.
func (sh *shell) newSession(pane *stage.Pane) {
	ui.Row().Style(bar).Children(func() {
		ui.Show(pane.TopLeft, sh.trigger)
		ui.Text("新建会话").Style(title)
		ui.Spacer()
		stage.Menu(pane)
	})
	ui.Column().Style(notice).Children(func() {
		ui.Text("这个页面还在迁移中").Style(muted)
		ui.Button("返回").Style(theme.Outline).OnClick(sh.back)
	})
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

// sidebarHooks are the sidebar's ways into what other packages do; those
// still to come say so.
func (sh *shell) sidebarHooks(c *ui.Context) sidebar.Hooks {
	later := func() { migrating(c) }
	sp := layout.UseSplit()
	return sidebar.Hooks{
		Shown: func() bool {
			if sh.wide.Get() {
				return sh.beside()
			}
			return sh.drawer.Get()
		},
		OpenBeside: func(key state.SessionKey) { sp.OpenBeside(key.Node, "sessions/"+key.Session) },
		// Full but for the session's own pane (SessionActions' splitFull).
		SplitFull: func(key state.SessionKey) bool {
			root := sp.Root.Peek()
			return layout.CountLeaves(root) >= layout.MaxPanes && layout.FindSessionLeaf(root, key.Node, "sessions/"+key.Session) == nil
		},
		OpenIn:         func(string, string) { later() },
		Knowledge:      func(string, *nodev1.Workspace) { later() },
		Import:         func(string, *nodev1.Workspace) { later() },
		Scripts:        func(string, *nodev1.Workspace) { later() },
		TerminalWindow: func(string, string) { later() },
	}
}

// timelineHooks are what the timeline asks of panes and dialogs still to
// come: each says so.
func timelineHooks(c *ui.Context) timeline.Hooks {
	later := func() { migrating(c) }
	return timeline.Hooks{
		OpenFile:     func(string, int) { later() },
		RunCommand:   func(string, bool) { later() },
		OpenSubagent: func(timeline.Subagent) { later() },
		Fork:         func(int) { later() },
		Handoff:      func(int) { later() },
		ShowChanges:  later,
		ShowPrompt:   func(string) { later() },
		OpenGraph:    func(*nodev1.DiscussionGraph) { later() },
		OpenPlan:     func(string, string) { later() },
	}
}
