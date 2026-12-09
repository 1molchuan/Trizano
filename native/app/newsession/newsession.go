// Package newsession is the page of a session still to be made
// (web/src/components/NewSession.tsx): a greeting, the machine and the
// workspace to work in, the composer with the agent's pickers, and the
// sessions most worth going back to. It is the draft a pane of the stage
// shows until the first message makes the session.
package newsession

import (
	"context"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/discussion"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the page asks of the packages it does not import.
type Hooks struct {
	// Sidebar is the window's sidebar, whose toggle the header of the pane at
	// the top left holds while it is away.
	Sidebar panes.Sidebar
	// Discussion is what the setup of a discussion room, which the page
	// shows over the composer while that kind is chosen, asks of the IDE.
	Discussion discussion.Hooks
}

// now is the clock of the greeting and of the sessions' ages.
var now = time.Now

const (
	// windowSM is Tailwind's sm, where the lane's gutters widen, the header
	// shows its words and the recent sessions share a row.
	windowSM = 640
	// headerLG is the header's @lg container width (32rem), from which a
	// pane in a split shows its machine.
	headerLG = 512
	// laneBottom is the lane's pb-10, under its content.
	laneBottom = 40
	// recentCount is how many recent sessions the page offers.
	recentCount = 3
)

var (
	// The header of a page without a session: .glass-header (whose blur
	// MyGo does not draw), h-topbar, gap-2, px-3, a line below.
	bar      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background.Alpha(0.86)))
	barWide  = s.Padding(0, 16)
	muted    = s.TextColor(s.Palette.TextMuted)
	oneLine  = s.Of(s.SingleLine(true), s.MinWidth(0))
	crumbs   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Grow(1), s.MinWidth(0), s.Gap(6), theme.TextSM)
	trigger  = s.Of(theme.Ghost, theme.ButtonIconSM, muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	actions  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))
	ideLink  = s.Of(theme.Ghost, s.Height(28), s.Padding(0, 8), s.Gap(2), s.Radius(theme.RadiusMD), theme.TextXS, s.NoShrink(true), muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	barChip  = s.Of(theme.Ghost, s.Height(28), s.Padding(0, 8), s.Gap(6), s.Radius(theme.RadiusLG), s.FontWeight(s.Medium), s.NoShrink(true), muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	menuBtn  = s.Of(theme.Ghost, theme.ButtonIconSM, muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	bodyView = s.Of(s.Grow(1), s.MinHeight(0))
	// The lane (.chat-lane) of the page, with room under it (pb-10), and the
	// column in it (.chat-content).
	laneBox = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 0, laneBottom, 0))
	content = s.Of(s.Width(s.Fill), s.MaxWidth(theme.ChatMax))
)

// page is the state of a page of the new session.
type page struct {
	m      *state.App
	act    state.Actions
	c      *ui.Context
	scope  state.Scope
	nav    *nav.Nav
	set    *settings.Settings
	hooks  Hooks
	pane   *stage.Pane
	create func(state.SessionKey)
	// nodeChoice and workspaceChoice are what the person chose, or the hints
	// of the route said; node and workspace what is shown of them, the
	// choice while it is still there and else the first.
	nodeChoice, workspaceChoice *ui.Signal[string]
	node                        *ui.Memo[*state.Node]
	workspace                   *ui.Memo[*nodev1.Workspace]
	online                      *ui.Memo[[]*state.Node]
	// worktree is the path of the worktree to make for the session.
	worktree *ui.Signal[string]
	// discussion says the discussion room is the kind chosen, and room is
	// the setup of the room.
	discussion *ui.Signal[bool]
	room       *discussion.Room
	// choice is what a session on the node starts with: the prefs as far as
	// the node's agents offer them; nil with no usable agent.
	choice *ui.Memo[*settings.NewSessionPrefs]
	agent  *ui.Memo[*nodev1.Agent]
	// ready says a session can be made: a machine, a workspace and an agent.
	ready *ui.Memo[bool]
	// recents are the sessions to offer going back to.
	recents *ui.Memo[[]recent]
	// embedded says the pane shares the stage with others.
	embedded func() bool
}

// View makes the page of a new session in a pane of the stage: hints are what
// the route said to start with, and made is called with the session the first
// message made, to show it in the pane's place.
func View(m *state.App, act state.Actions, hints layout.Hints, pane *stage.Pane, made func(state.SessionKey), hooks Hooks) {
	c := ui.Current()
	p := &page{
		m: m, act: act, c: c, scope: act.Scope(), nav: nav.Use(), set: settings.Use(), hooks: hooks, pane: pane, create: made,
		nodeChoice: ui.NewSignal(hints.NodeHint), workspaceChoice: ui.NewSignal(hints.WorkspaceHint),
		worktree: ui.NewSignal(hints.WorktreeHint), discussion: ui.NewSignal(hints.KindHint == "discussion"),
		embedded: pane.Multi,
	}
	p.online = ui.NewMemoFunc(func() []*state.Node {
		var out []*state.Node
		for _, n := range m.Nodes.Get() {
			if n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				out = append(out, n)
			}
		}
		return out
	}, slices.Equal)
	p.node = ui.NewMemo(func() *state.Node {
		online := p.online.Get()
		if i := slices.IndexFunc(online, func(n *state.Node) bool { return n.ID == p.nodeChoice.Get() }); i >= 0 {
			return online[i]
		}
		if len(online) > 0 {
			return online[0]
		}
		return nil
	})
	p.workspace = ui.NewMemo(func() *nodev1.Workspace {
		if p.node.Get() == nil {
			return nil
		}
		all := p.node.Get().Workspaces.Get()
		if i := slices.IndexFunc(all, func(w *nodev1.Workspace) bool { return w.GetName() == p.workspaceChoice.Get() }); i >= 0 {
			return all[i]
		}
		if len(all) > 0 {
			return all[0]
		}
		return nil
	})
	p.choice = ui.NewMemoFunc(func() *settings.NewSessionPrefs {
		n := p.node.Get()
		if n == nil {
			return nil
		}
		return settings.Resolve(p.set.Prefs(n.ID).Get(), n.Agents.Get())
	}, nil)
	p.agent = ui.NewMemo(func() *nodev1.Agent {
		if p.choice.Get() == nil {
			return nil
		}
		agents := p.node.Get().Agents.Get()
		return agents[slices.IndexFunc(agents, func(a *nodev1.Agent) bool { return a.GetId() == p.choice.Get().Agent })]
	})
	p.room = discussion.NewRoom(m, act, discussion.Env{
		Active: p.discussion.Get, Node: p.node.Get, Mode: hints.ModeHint,
		Workspace: func() string { return p.workspace.Get().GetName() },
	}, hooks.Discussion)
	p.ready = ui.NewMemo(func() bool {
		if p.discussion.Get() {
			return p.room.Ready()
		}
		return p.node.Get() != nil && p.workspace.Get() != nil && p.agent.Get() != nil
	})

	p.recents = ui.NewMemoFunc(p.recentsOf, slices.Equal)

	p.header()
	p.body()
}

// header is the bar atop the page: the workspace and its machine, the IDE,
// importing sessions and the terminal, and the pane's menu.
func (p *page) header() {
	away := func() bool { return p.pane.TopLeft() && p.hooks.Sidebar.Away() }
	el := ui.Row().Style(bar, s.Dynamic(func() s.Attr {
		if p.c.Size().Get().Width >= windowSM {
			return barWide
		}
		return s.Of()
	}), titlebar.Inset(away, p.pane.TopRight, 12, 12)).Label("新会话头部")
	width := el.Size()
	window := p.c.Size()
	phone := func() bool { return window.Get().Width < panes.PhoneMax }
	wide := func() bool { return window.Get().Width >= windowSM }
	el.Children(func() {
		titlebar.Handle(p.pane.Top)
		ui.Show(away, func() {
			ui.Box().Tooltip(panes.Hint("展开侧边栏", keys.SidebarToggle)).Children(p.hooks.Sidebar.Trigger)
		})
		ui.Row().Style(crumbs).Label("新会话位置").Children(func() {
			icon.Of(icon.Folder, 14).Style(muted)
			ui.Text(func() string {
				if w := p.workspace.Get(); w != nil {
					return w.GetTitle()
				}
				return "新会话"
			}).Style(oneLine, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			ui.Show(func() bool { return p.node.Get() != nil }, func() {
				ui.Text(func() string { return "· " + p.node.Get().Info.Get().GetTitle() }).Style(oneLine, theme.TextXS, muted).Hidden(func() bool {
					if p.embedded() {
						return width.Get().Width < headerLG
					}
					return !wide()
				})
			})
		})
		ui.Show(func() bool { return !p.embedded() && !phone() }, func() { p.ide() })
		ui.Show(func() bool {
			return !p.embedded() && (p.ready.Get() || p.node.Get() != nil && p.workspace.Get() != nil)
		}, func() {
			ui.Row().Style(actions).Children(func() {
				ui.Show(p.ready.Get, func() {
					ui.Button("").Label("导入本机会话").Tooltip("扫描并导入本机已安装的原生 CLI 会话").Style(barChip).OnClick(p.importNative).Children(func() {
						icon.Of(icon.Download, 16)
						ui.Text("导入本机会话").Hidden(func() bool { return !wide() })
					})
				})
				ui.Show(func() bool { return p.node.Get() != nil && p.workspace.Get() != nil }, func() {
					ui.Button("").Label("终端").Tooltip("在当前工作区打开终端").Style(barChip).OnClick(func() { p.terminal("") }).Children(func() {
						icon.Of(icon.SquareTerminal, 16)
						ui.Text("终端").Hidden(func() bool { return !wide() })
					})
				})
			})
		})
		stage.Menu(p.pane)
	})
}

// ide is "IDE ↗": the IDE window on the workspace, or its welcome page
// without one.
func (p *page) ide() {
	ui.Button("").Label("IDE").Tooltip(func() string {
		if p.workspace.Get() != nil && p.node.Get() != nil {
			return "在 IDE 窗口中打开这个工作区"
		}
		return "打开 IDE 窗口"
	}).Style(ideLink).OnClick(func() {
		if w, n := p.workspace.Peek(), p.node.Peek(); w != nil && n != nil {
			p.nav.Go(nav.Route{Page: nav.IDE, Node: n.ID, Workspace: strings.TrimPrefix(w.GetName(), "workspaces/")})
			return
		}
		p.nav.Go(nav.Route{Page: nav.IDE})
	}).Children(func() {
		ui.Text("IDE")
		icon.Of(icon.ArrowUpRight, 14)
	})
}

// importNative opens the dialog that imports the agents' own sessions of
// the workspace, which shows the session imported in this pane.
func (p *page) importNative() {
	w := p.workspace.Peek()
	session.ImportNative(p.c, p.node.Peek().ID, w.GetName(), w.GetTitle(), p.create)
}

// terminal opens a shell, or the agent's own CLI, in a terminal in the
// workspace, and shows it.
func (p *page) terminal(agent string) {
	node := p.node.Peek().ID
	var res *nodev1.CreateTerminalResponse
	p.scope.Do(func(ctx context.Context) (err error) {
		res, err = p.act.Node(node).Terminals.CreateTerminal(ctx, &nodev1.CreateTerminalRequest{Workspace: p.workspace.Peek().GetName(), Agent: agent})
		return err
	}, func(err error) {
		if err != nil {
			p.fail("无法打开终端", err)
			return
		}
		p.nav.Go(nav.Route{Page: nav.Terminal, Node: node, Terminal: strings.TrimPrefix(res.GetTerminal().GetName(), "terminals/")})
	})
}

// fail says what could not be done, as the web's attempt.
func (p *page) fail(title string, err error) {
	toast.Show(p.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
}

// start makes the session of the first message and shows it; done hears
// whether it was made, as the composer's text leaves with it.
func (p *page) start(text string, attachments []string, done func(bool)) {
	node, w := p.node.Peek().ID, p.workspace.Peek()
	req := &nodev1.CreateSessionRequest{Workspace: w.GetName(), Text: text, Attachments: attachments, WorktreePath: p.worktree.Peek()}
	failed := "无法创建会话"
	if p.discussion.Peek() {
		req.Agent = discussion.Agent
		req.Title, req.Discussion = p.room.Request()
		failed = "无法创建讨论室"
	} else {
		ch := p.choice.Peek()
		req.Agent, req.Model, req.Mode, req.Plan, req.Options = ch.Agent, ch.Model, ch.Mode, ch.Plan, ch.Options
	}
	var res *nodev1.CreateSessionResponse
	p.scope.Do(func(ctx context.Context) (err error) {
		res, err = p.act.Node(node).Sessions.CreateSession(ctx, req)
		return err
	}, func(err error) {
		if err != nil {
			p.fail(failed, err)
			done(false)
			return
		}
		// The session view finds it in the model at once, instead of after
		// its created event comes by.
		p.act.PutSession(node, res.GetSession())
		done(true)
		p.create(state.KeyOf(node, res.GetSession().GetName()))
	})
}
