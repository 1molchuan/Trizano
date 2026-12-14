// Package app is the window's view: the sessions on the left (a drawer on a
// phone), and the page the route names on the right, under the window's
// shortcuts, layers, toasts and questions. Home and the sessions' pages are
// the split stage.
package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/browserpane"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/discussion"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/gitpane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/ide"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/knowledgepane"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/machines"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/newsession"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/servicespane"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/settingsui"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/sidechat"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/taskspane"
	"github.com/1molchuan/trizano/native/app/terminal"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/app/webannotations"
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
	notFound
)

// page is what a route shows.
type page struct{ kind kind }

// kinds are what the routes of each page show; the settings show over
// them (settingsui).
var kinds = map[nav.Page]kind{
	nav.Home: stagePage, nav.Session: stagePage, nav.Terminal: terminalPage, nav.IDE: idePage,
	nav.Usage: usagePage, nav.Machines: machinesPage, nav.NotFound: notFound,
}

func pageOf(r nav.Route) page { return page{kind: kinds[r.Page]} }

// shell is the frame of the window around its pages.
type shell struct {
	nav  *nav.Nav
	page *ui.Memo[page]
	wide *ui.Memo[bool]
	// open says the sidebar shows in a wide window, and drawer that a
	// phone's drawer of it is open.
	open, drawer *ui.Signal[bool]
	st           *store.Store
	// m is the model, whose knowledge a workspace's menu shows.
	m      *state.App
	outbox *composer.Outbox
	// files are the files panes, which open the files the window's views name.
	files *filespane.Files
	// browser is the browser panes, which open the addresses the window's
	// views name.
	browser *browserpane.Browser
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

// away reports whether the sidebar is out of sight.
func (sh *shell) away() bool { return !sh.beside() }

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
		m:      m,
		outbox: composer.NewOutbox(act.Scope()),
	}
	// Going somewhere closes the drawer, as the web's AppSidebar does.
	ui.Watch(n.Current, func(r, _ nav.Route) {
		sh.drawer.Set(false)
		ide.Remember(r)
	})
	knowledge.Keep(m, act)
	sidechat.Restore(m, act)
	kh := knowledgeHooks(c, m, act, n)
	knowledgepane.Register(kh)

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

	// The files panes and the editor's pool are made before the pages that may
	// show them, the pool first: the panes follow what it finds on disk.
	editor.Host(m, act, editor.Hooks{ReloadScripts: func(node, workspace string) { scripts.Of(m).Reload(node, workspace) }, Dirty: unsaved})
	set := settings.Use()
	sh.files = filespane.Host(m, act, filespane.Hooks{
		OpenIn:    func(node, path string, line int, dir bool) { session.OpenFile(c, node, path, line, dir) },
		Editor:    func() (string, func(float32) ui.Element) { return session.Editor(c) },
		CanOpenIn: func() bool { return set.CanOpenIn(c) },
	})
	sh.browser = browserpane.Host(m, act)
	reportOpen(m, n)
	serveSaveAll(m)
	// What the pages make at once may ask for the scripts, which the host keeps.
	ps := panes.Use()
	session.Host(m, act, session.Hooks{
		// The title's menu shows for the session the route shows, whose
		// timeline handles the search's command.
		Search: func(state.SessionKey) { keys.Run(keys.SessionSearch) },
		OpenURL: func(link string) {
			c.OpenURLThen(link, func(err error) {
				if err != nil {
					toast.Show(c, toast.Toast{Title: "无法打开外部编辑器", Description: toast.Message(err), Tone: toast.Error})
				}
			})
		},
		ShowTerminal: ps.OpenTerminal,
		OpenFile:     func(key state.SessionKey, path string) { sh.files.Open(key, path, 0) },
	})
	// The window's looping animations rest while no one uses it.
	theme.Attend(n.View(func() {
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
	}))

	keys.Handle(keys.SidebarToggle, sh.toggle)
	keys.Handle(keys.SessionPrev, func() { step(m, n, -1) })
	keys.Handle(keys.SessionNext, func() { step(m, n, 1) })
	keys.Handle(keys.NavBack, n.Back)
	keys.Handle(keys.NavForward, n.Forward)
	palette.View(m, act, paletteHooks(c))
	settingsui.View(m, act, settingsHooks(c, m, act))
	keys.Handle(keys.FilePicker, func() { pickFile(c, m, n, sh.files) })
	th := sh.terminalHooks()
	panes.Register(layout.Terminal, func(p panes.Props) { terminal.Pane(p, th) })
	keys.Root()
	overlay.Root()
	toast.Viewport()
	toast.Host()
	notify.View(m, act, notify.Hooks{Shown: act.Watching})
	workspace.Host(m, act)
	notices.Requests(m, act)
	knowledgepane.Host(m, act, kh)
	discussion.Host()
}

// pickFile opens the file picker over the workspace of the session or of the
// IDE window shown, as the web's FilePicker does: a picked file opens in the
// session's files pane or the IDE. Mod+Enter uses the configured editor.
func pickFile(c *ui.Context, m *state.App, n *nav.Nav, files *filespane.Files) {
	r := n.Current()
	node, ws := r.Node, ""
	switch {
	case r.Page == nav.Session && m.Session(r.Key()) != nil:
		node, ws = r.Key().Node, m.Session(r.Key()).Info.Peek().GetWorkspace()
	case r.Page == nav.IDE && r.Workspace != "":
		ws = panes.Use().IDEWorkspace()
		if ws == "" {
			toast.Show(c, toast.Toast{Title: "请等待工作目录打开"})
			return
		}
	default:
		toast.Show(c, toast.Toast{Title: "先打开一个会话或项目"})
		return
	}
	wsKey, ps := layout.WsKey(node, ws), panes.Use()
	workspace.PickFile(c, node, ws, ps.Files(wsKey).Tabs, func(path string, inEditor bool) {
		switch {
		case inEditor:
			files.OpenInEditor(node, ws, path)
		case r.Page == nav.IDE:
			ps.ShowFile(wsKey, path, 0)
		case r.Page == nav.Session:
			ps.OpenFile(r.Key().Node+"/sessions/"+r.Key().Session, wsKey, path, 0)
		}
	})
}

// show makes a page.
func (sh *shell) show(m *state.App, act state.Actions, p page) {
	switch p.kind {
	case stagePage:
		stage.View(m, act, sh.stageHooks(m, act))
	case usagePage:
		usage.View(m, act, usage.Hooks{Trigger: sh.trigger, Away: sh.away, Save: usage.SaveDownload})
	case machinesPage:
		machines.View(m, act, machines.Hooks{Trigger: sh.trigger, Away: sh.away})
	case idePage:
		ide.View(sh.m, act, sh.files, sh.ideHooks(m, act))
	case terminalPage:
		ui.DynamicOn(func() [2]string { r := sh.nav.Current(); return [2]string{r.Node, r.Terminal} }, func(t [2]string) {
			terminal.Page(m, act, t[0], "terminals/"+t[1], sh.terminalHooks())
		})
	case notFound:
		pageBar(sh, "")
		ui.Column().Style(notice).Children(func() {
			ui.Text("没有这个页面").Style(muted)
			ui.Button("返回首页").Style(theme.Outline).OnClick(func() { sh.nav.Go(nav.Route{}) })
		})
	}
}

// stageHooks are what the stage asks of the window's other views.
func (sh *shell) stageHooks(m *state.App, act state.Actions) stage.Hooks {
	c := ui.Current()
	side := panes.Sidebar{
		Away: sh.away, Open: sh.open.Get, Fold: sh.open.Set,
		Trigger: sh.trigger, Drawer: sh.drawer.Set,
	}
	sh.installPanes()
	gitpane.Register(gitpane.Hooks{
		Annotate: func(p panes.Props, id, snippet, note string, loc *annotations.Location) {
			annotations.Add(p.Scope, id, snippet, note, loc)
			at := annotations.FormatLocation(loc)
			toast.Show(c, toast.Toast{Title: "已加入批注栏", Description: at, Tone: toast.Success, Duration: 2 * time.Second})
		},
		OpenIn: func(node, path string, line int) { session.OpenFile(c, node, path, line, false) },
	})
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
			OpenURL: func(p panes.Props, url string) { sh.openURL(p.Scope, p.Key.Node, p.Workspace.Peek().GetName(), url) },
			Servers: func(p panes.Props) func() []panes.Server { return browserpane.Servers(m, act, p) },
			OpenServer: func(p panes.Props, srv panes.Server) {
				sh.browser.Open(p.Scope, p.Key.Node, srv.Workspace, srv.URL, browserpane.OpenOptions{Title: srv.Name}, func() {})
			},
			Knowledge: func(p panes.Props) func() string {
				return knowledgeBadge(knowledge.For(m).Watch(p.Key.Node, p.Workspace.Peek().GetName()))
			},
			Scripts: func(p panes.Props) []panes.Script {
				var out []panes.Script
				for _, sc := range session.Scripts(c, p.Key) {
					out = append(out, panes.Script{Name: sc.GetName(), Command: sc.GetCommand(), Source: keys.ScriptSourceLabels[sc.GetSource()],
						Icon: scripts.Icons[sc.GetIcon()], Run: func() { session.RunScript(c, p.Key, sc) }})
				}
				return out
			},
		},
		Header: func(key state.SessionKey, pane *stage.Pane, trailing func()) {
			session.Header(m, act, key, pane, side, trailing)
		},
		Timeline: func(key state.SessionKey) { timeline.View(m, act, key, sh.timelineHooks(c, key)) },
		Composer: func(key state.SessionKey) { sh.composerView(m, act, key) },
		NewSession: func(hints layout.Hints, pane *stage.Pane, created func(state.SessionKey)) {
			newsession.View(m, act, hints, pane, created, newsession.Hooks{
				Sidebar: side,
				Terminal: func(p panes.Props) {
					hooks := sh.terminalHooks()
					hooks.Draft = true
					hooks.OpenFile = func(p panes.Props, path string, line int) {
						ws := p.Workspace.Peek()
						target := filespane.TargetOf(ws, "", path)
						sh.nav.Go(ide.LinkTo(p.Key.Node, ws.GetName(), target.Path, line, ""))
					}
					terminal.Pane(p, hooks)
				},
				Discussion: sh.discussionHooks(),
			})
		},
	}
}

// composerView is a session's composer with everything around it: its docks, its
// pickers and, under the overlay of a subagent, the subagent's own. The stage
// and the IDE's agent panel both make it.
func (sh *shell) composerView(m *state.App, act state.Actions, key state.SessionKey) {
	sh.composerWith(m, act, key, sh.timelineHooks(ui.Current(), key))
}

func (sh *shell) composerWith(m *state.App, act state.Actions, key state.SessionKey, of timeline.Hooks) {
	c := ui.Current()
	open := func(sub composer.Subagent) {
		if sub.Tool != "" {
			timeline.Overlay(key).Set(&timeline.Subagent{Tool: sub.Tool, Key: key})
			return
		}
		timeline.Overlay(key).Set(&timeline.Subagent{Key: state.SessionKey{Node: sub.Node, Session: sub.Session}})
	}
	slots := composer.Around(m, act, composer.AroundHooks{
		OpenSubagent: open,
		Handoff:      func(se *state.Session, agent string) { session.Handoff(c, se.Key, 0, agent, nil) },
		ShowContext:  func(se *state.Session) { session.ToggleContext(c, se.Key) },
		Dock:         func(se *state.Session) (func() bool, func()) { return gitpane.DockIn(m, act, se, of.SideScope) },
	})
	// Over the input, in the web's order: what runs, the notes taken on
	// pages, the quotes taken of the conversation, then the knowledge
	// pinned.
	docks := slots.Above
	slots.Above = func(se *state.Session) {
		docks(se)
		webannotations.Dock(m, act, se)
		ps := panes.Use()
		to := timeline.Reassign{
			Show: func(k state.SessionKey) {
				if sh.nav.Current().Page == nav.IDE {
					sh.nav.Replace(ide.Link(k.Node, se.Info.Peek().GetWorkspace(), k.Session))
					return
				}
				sh.nav.Go(nav.SessionOf(k))
			},
		}
		if of.SideScope == "" {
			to.Side = func(a *annotations.Annotation) {
				if sh.nav.Current().Page == nav.IDE {
					sh.nav.Go(nav.SessionOf(se.Key))
				}
				sidechat.Take(m, ps, scopeOf(se.Key), a)
			}
		}
		timeline.DockIn(m, se, of.SideScope, to)
		if of.SideScope != "" {
			_, name, _ := strings.Cut(of.SideScope, "/")
			knowledgepane.PinnedIn(m, se, state.KeyOf(key.Node, name))
		} else {
			knowledgepane.Pinned(m, se)
		}
	}
	hooks := composer.Hooks{
		Outbox:    sh.outbox,
		SideScope: of.SideScope,
		// The notes taken on pages go before the quotes taken of the
		// conversation, which go before the words, the notes' screenshots
		// before the draft's attachments (sendWithAnnotations).
		Extra: func(se *state.Session) bool {
			return len(annotations.Of(scopeOf(se.Key)).Get()) > 0 || len(webannotations.Of(scopeOf(se.Key)).Get()) > 0
		},
		Outgoing: func(se *state.Session, text string) (string, func()) {
			quoted, quotesSent := annotations.Outgoing(scopeOf(se.Key), text)
			words, _, notesSent := webannotations.Outgoing(scopeOf(se.Key), quoted)
			return words, func() {
				quotesSent()
				notesSent()
			}
		},
		Attach:     func(se *state.Session) []string { return webannotations.Shots(scopeOf(se.Key)) },
		SubmitEdit: timeline.Editor(m, act),
		Markdown:   markdown.Options{OpenFile: of.OpenFile, RunCommand: of.RunCommand, OpenURL: of.OpenURL, Media: of.Media},
	}
	// Under the overlay of a subagent, the composer is the subagent's.
	ui.DynamicOn(timeline.Overlay(key).Get, func(sub *timeline.Subagent) {
		switch {
		case sub == nil:
			end, own := timeline.EndOf(key), hooks
			own.Away, own.ToEnd = end.Away.Get, func() { end.ToEnd() }
			session.WithContext(m, act, key, func() { composer.View(m, act, key, slots, own) })
		default:
			// What the overlay's conversation shows decides how its pending prompt folds.
			end, over := timeline.OverlayEndOf(key), hooks
			over.Away, over.ToEnd = end.Away.Get, func() { end.ToEnd() }
			if sub.Tool != "" {
				composer.SubagentComposer(m, act, key, composer.Subagent{Tool: sub.Tool}, slots, over)
				return
			}
			composer.SubagentComposer(m, act, key, composer.Subagent{Node: sub.Key.Node, Session: sub.Key.Session}, slots, over)
		}
	})
}

// ideHooks are what the IDE window asks of the window around it.
func (sh *shell) ideHooks(m *state.App, act state.Actions) ide.Hooks {
	c := ui.Current()
	th := sh.terminalHooks()
	return ide.Hooks{
		Outbox:   sh.outbox,
		Chrome:   sh.chrome(c),
		Timeline: func(key state.SessionKey) { timeline.View(m, act, key, sh.timelineHooks(c, key)) },
		Composer: func(key state.SessionKey) { sh.composerView(m, act, key) },
		Terminal: func(p panes.Props) { terminal.Pane(p, th) },
		Graph: func(g *nodev1.DiscussionGraph, title string) {
			discussion.OpenGraph(c, g, discussion.Target{Title: title})
		},
	}
}

// chrome is the IDE's title bar of its own, with the room the window's buttons
// take as the window is made (hasCustomTitleBar); nil where the window has
// the system's.
func (sh *shell) chrome(c *ui.Context) *ide.Chrome {
	if !titlebar.Active() {
		return nil
	}
	// The bar has 8 of padding of its own; the buttons' room and the web's
	// px-3 make 12 beyond it.
	b := c.TitleBar().Peek()
	return &ide.Chrome{Start: b.Left + 4, End: b.Right + 4, Drag: func(bar ui.Element) { bar.DragWindow() }}
}

// openURL shows an address in the browser pane of a session (openBrowserUrl).
func (sh *shell) openURL(scope, node, workspace, url string) {
	sh.browser.Open(scope, node, workspace, url, browserpane.OpenOptions{}, func() {})
}

// scopeOf is a session's key in the drafts and the quotes,
// "<node>/sessions/<id>".
func scopeOf(key state.SessionKey) string { return key.Node + "/sessions/" + key.Session }

// terminalHooks are what the terminals ask of the window's other views.
func (sh *shell) terminalHooks() terminal.Hooks {
	c := ui.Current()
	return terminal.Hooks{
		Trigger:  sh.trigger,
		Away:     sh.away,
		OpenFile: func(p panes.Props, path string, line int) { sh.files.OpenFor(p, path, line) },
		PopOut:   func(node, terminal string) { openTerminal(c, node, terminal) },
	}
}

// migrating says the program cannot do what was asked: a desktop program
// without a shell, as the prototype, has no window to pop a terminal out to.
func migrating(c *ui.Context) { toast.Show(c, toast.Toast{Title: "这个功能还在迁移中"}) }

// pageBar is the bar atop a page but a session's: the sidebar's button
// while the sidebar is away, and the page's title.
func pageBar(sh *shell, name string) ui.Element {
	return ui.Row().Style(bar, titlebar.Inset(sh.away, titlebar.Always, 12, 12)).Children(func() {
		titlebar.Handle(nil)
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
		HideChildren: set.HideChildSessions.Peek(), ChildLimit: set.SidebarShowChildren.Peek(), View: model.UseView().Peek(), Focused: focused,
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

// sidebarHooks are the sidebar's ways into what other packages do.
func (sh *shell) sidebarHooks(c *ui.Context) sidebar.Hooks {
	return sidebar.Hooks{
		Shown: func() bool {
			if sh.wide.Get() {
				return sh.beside()
			}
			return sh.drawer.Get()
		},
		OpenIn:    func(node, path string) { session.OpenPath(c, node, path) },
		Knowledge: func(node string, ws *nodev1.Workspace) { openKnowledge(sh.m, sh.nav, node, ws) },
		Import: func(node string, ws *nodev1.Workspace) {
			session.ImportNative(c, node, ws.GetName(), ws.GetTitle(), nil)
		},
		Scripts:        func(node string, ws *nodev1.Workspace) { session.EditScripts(c, node, ws, false) },
		TerminalWindow: func(node, name string) { openTerminal(c, node, strings.TrimPrefix(name, "terminals/")) },
	}
}

// installPanes gives the side panes what they ask of the other panes.
func (sh *shell) installPanes() {
	files, browser := sh.files, sh.browser
	c := ui.Current()
	media := func(p panes.Props, path string, download bool) string { return files.Media(p.Key, path, download) }
	open := func(p panes.Props, path string, line int) { files.Open(p.Key, path, line) }
	ps := panes.Use()
	// A command goes to the terminal of the session's workspace, as the
	// timeline's do.
	run := func(p panes.Props, command string, insert bool) {
		mode := layout.CommandRun
		if insert {
			mode = layout.CommandInsert
		}
		ps.RunTerminalCommand(p.Scope, p.WsKey(), command, mode)
	}
	taskspane.Install(taskspane.Hooks{
		OpenFile:   open,
		RunCommand: run,
		Media:      media,
	})
	sidechat.Install(sidechat.Hooks{
		Timeline: func(p panes.Props, side state.SessionKey) timeline.Hooks {
			h := sh.timelineHooks(c, side)
			h.OpenFile = func(path string, line int) { files.OpenAs(p.Key, side, path, line) }
			h.RunCommand = func(command string, insert bool) { run(p, command, insert) }
			h.OpenURL = func(url string) { sh.openURL(p.Scope, p.Key.Node, p.Workspace.Peek().GetName(), url) }
			h.ShowChanges = func() { ps.ShowChanges(p.Scope, p.WsKey()) }
			h.OpenPlan = func(ws, plan string) { knowledgepane.Open(sh.m, p.Key, ws, knowledge.Plans, plan) }
			return h
		},
		Title:    session.EmbeddedTitle,
		Composer: sh.composerWith,
	})
	servicespane.Install(servicespane.Hooks{
		OpenInBrowser: func(p panes.Props, workspace, url, title string, done func()) {
			browser.Open(p.Scope, p.Key.Node, workspace, url, browserpane.OpenOptions{Title: title}, done)
		},
	})
}

// timelineHooks are what a session's timeline asks of the window's other
// parts.
func (sh *shell) timelineHooks(c *ui.Context, key state.SessionKey) timeline.Hooks {
	show := func(made state.SessionKey) { sh.nav.Go(nav.SessionOf(made)) }
	drafts, ps := composer.UseDrafts(), panes.Use()
	wsKey := func() string {
		project := sh.m.Session(key).Info.Peek().GetWorkspace()
		return layout.WsKey(key.Node, ps.SessionWorkspace(scopeOf(key), project))
	}
	return timeline.Hooks{
		// A message edited opens in the composer, which shows the turn.
		Edit: func(key state.SessionKey, item string, turn int, msg *nodev1.UserMessage) {
			drafts.EnterEdit(scopeOf(key), item, turn, msg)
		},
		Editing: func(key state.SessionKey) string {
			if e := drafts.Signal(scopeOf(key)).Get().Edit; e != nil {
				return e.Item
			}
			return ""
		},
		AskSide:  func(item, quote string) { sidechat.Ask(sh.m, ps, scopeOf(key), item, quote) },
		OpenFile: func(path string, line int) { sh.files.Open(key, path, line) },
		// A loopback address is a server of the node's, which the browser
		// pane shows.
		OpenURL: func(url string) {
			sh.openURL(scopeOf(key), key.Node, sh.m.Session(key).Info.Peek().GetWorkspace(), url)
		},
		Media: func(path string, download bool) string { return sh.files.Media(key, path, download) },
		// A command goes to the terminal of the session's workspace, run
		// there or put there unrun.
		RunCommand: func(command string, insert bool) {
			mode := layout.CommandRun
			if insert {
				mode = layout.CommandInsert
			}
			ps.RunTerminalCommand(scopeOf(key), wsKey(), command, mode)
		},
		Fork:    func(turn int) { session.Fork(c, key, int32(turn), show) },
		Handoff: func(turn int) { session.Handoff(c, key, int32(turn), "", nil) },
		ShowChanges: func() {
			ps.ShowChanges(scopeOf(key), wsKey())
		},
		ShowPrompt: func(item string) { composer.ShowPrompt(key, item) },
		OpenGraph: func(g *nodev1.DiscussionGraph) {
			discussion.OpenGraph(c, g, discussion.Target{Node: key.Node, Jump: func(item string) { ps.ShowInTimeline(scopeOf(key), item) }})
		},
		OpenPlan: func(ws, plan string) { knowledgepane.Open(sh.m, key, ws, knowledge.Plans, plan) },
	}
}

// discussionHooks are the IDE's ways in for the discussion rooms: a mode's
// file to edit, and the agent that writes a mode.
func (sh *shell) discussionHooks() discussion.Hooks {
	st := store.Use()
	return discussion.Hooks{
		EditMode:   func(node, ws, file string, line int, mode string) { ide.EditMode(sh.nav, node, ws, file, line, mode) },
		AuthorMode: func(node, ws, prompt, file string) { ide.AuthorMode(st, sh.nav, node, ws, prompt, file) },
	}
}

// knowledgeBadge is what the launcher's knowledge card tells of a workspace:
// its notes, and its todos not done or else its plans.
func knowledgeBadge(w *knowledge.Workspace) func() string {
	return func() string {
		e := w.Knowledge.Get()
		if !e.Loaded {
			return ""
		}
		var parts []string
		if n := len(e.Notes); n > 0 {
			parts = append(parts, fmt.Sprintf("%d 笔记", n))
		}
		if undone := len(e.Todos) - doneTodos(e.Todos); undone > 0 {
			parts = append(parts, fmt.Sprintf("%d 项目待办", undone))
		} else if n := len(e.Plans); n > 0 {
			parts = append(parts, fmt.Sprintf("%d 计划", n))
		}
		return strings.Join(parts, " · ")
	}
}

func doneTodos(todos []*nodev1.ProjectTodo) (n int) {
	for _, t := range todos {
		if t.GetDone() {
			n++
		}
	}
	return n
}
