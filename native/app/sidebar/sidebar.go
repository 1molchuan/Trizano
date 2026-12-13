// Package sidebar is the window's sidebar, the web client's AppSidebar.tsx
// and components/sidebar: the brand and the pages atop, the bar choosing how
// the sessions group, sort and filter, the sessions of every node in a
// virtual list as model.Build places them, and the settings, the connection
// and the undo of an archive at its foot.
//
// What a row shows of a session binds to that session's signals, so a
// change in one session remakes no row unless it moves in the list. The
// RPCs go through the sidebar's Scope, so that they end with the sidebar
// rather than with a row, which goes as its session is archived or scrolls
// away. What other packages do (their dialogs, the split, the editor) comes
// through Hooks.
package sidebar

import (
	"context"
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/app/workspace"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the sidebar asks of other packages.
type Hooks struct {
	// Shown says the sidebar is on screen, beside the page or as the list
	// of a narrow window: archiving offers its undo there, else in a toast.
	Shown func() bool
	// OpenIn opens a directory of the node in the editor the settings name.
	OpenIn func(node, path string)
	// Knowledge shows the workspace's knowledge, Import imports the node's
	// CLI sessions into it, Scripts edits its scripts.
	Knowledge, Import, Scripts func(node string, ws *nodev1.Workspace)
	// TerminalWindow opens the terminal (its resource name) in a window of
	// its own.
	TerminalWindow func(node, terminal string)
}

// side is one window's sidebar.
type side struct {
	m     *state.App
	act   state.Actions
	hooks Hooks
	c     *ui.Context
	nav   *nav.Nav
	set   *settings.Settings
	seen  *seen.Seen
	view  *model.View
	undo  *model.Undo
	scope state.Scope
	// cleanup lives outside the virtual rows that open it.
	cleanup *ui.Signal[*cleanupRequest]
	// minute and second tick for the rows showing how long ago and how
	// long for.
	minute, second *clock
	// focused is the session the page shows, isOpen whether a row's is it.
	focused *ui.Memo[state.SessionKey]
	isOpen  *ui.Selector[state.SessionKey]
	// renaming is the *state.Session or *state.Terminal whose row shows its
	// rename field, nil for none; editing tells a row whether it is its.
	renaming *ui.Signal[any]
	editing  *ui.Selector[any]
	// hot is the root of the open tree the pointer is on, nil for none;
	// warm tells a row whether it is its tree's.
	hot  *ui.Signal[*state.Session]
	warm *ui.Selector[*state.Session]
	// refocus is the parent whose arrow the keyboard pressed: its row,
	// made anew, gives its arrow the focus back.
	refocus state.SessionKey
}

var (
	// The head: --workspace-topbar-height, px-3, the brand and the toggle
	// apart.
	head      = s.Of(s.Height(theme.TopBar), s.NoShrink(true), s.Padding(0, 12), s.Gap(8), s.Justify(s.SpaceBetween))
	brandLink = s.Of(s.Gap(8), s.Padding(4), s.Radius(theme.RadiusLG), s.MinWidth(0), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	// text-[15px] semibold, tracking-tight (-0.025em).
	brandName = s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.LetterSpacing(-0.375), s.SingleLine(true), s.MinWidth(0))
	logo      = s.Of(s.Width(20), s.Height(20), s.NoShrink(true))
	// The toggle: size-7, muted until hovered.
	trigger = s.Of(theme.Ghost, theme.ButtonIconSM, toneMuted, s.Hover(s.TextColor(s.Palette.Text), s.Background(s.Palette.SurfaceHover)))
	// The pages: mx-2 mt-1 gap-0.5, each h-8 rounded-lg px-2.5 text-[13px].
	pagesBox = s.Of(s.Margin(4, 8, 0, 8), s.Gap(2), s.NoShrink(true))
	pageItem = s.Of(s.Height(32), s.Gap(8), s.Radius(theme.RadiusLG), s.Padding(0, inset), s.FontSize(13), s.Cursor(s.CursorPointer))
	pageOff  = s.Of(pageItem, s.TextColor(s.Palette.Text.Alpha(0.85)), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	pageOn   = s.Of(pageItem, s.Background(theme.SidebarSelected), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	// The search's keys, text-[11px], shown while it is hovered.
	pageKeys = s.Of(s.FontSize(11), toneMuted, s.Opacity(0), s.GroupHover(s.Opacity(1)))
	count11  = s.Of(s.FontSize(11), toneMuted, s.FontFeatures("tnum"))
	// The line under the pages: mx-3 mt-2, border-sidebar-border/80.
	rule = s.Of(s.Height(1), s.NoShrink(true), s.Margin(8, 12, 0, 12), s.Background(theme.SidebarBorder.Alpha(0.8)))
	// A tip, as the web's Hint: rounded-md border bg-popover text-xs
	// shadow-md/5, px-2 py-1, at most w-64.
	tipBox = s.Of(s.Padding(4, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover),
		s.TextColor(s.Palette.Text), theme.TextXS, s.MaxWidth(256), s.Gap(2),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 6, Spread: -1, Color: s.RGBA(0, 0, 0, 0.05)}, s.BoxShadow{Y: 2, Blur: 4, Spread: -2, Color: s.RGBA(0, 0, 0, 0.05)}))
	toneMuted = s.TextColor(s.Palette.TextMuted)
	toneText  = s.TextColor(s.Palette.Text)
	one       = s.Of(s.SingleLine(true), s.MinWidth(0))
	grow      = s.Of(one, s.Grow(1))
)

// inset is --sidebar-row-content-inset, where the rows' content starts.
const inset = 10

// View makes the sidebar in the column around it.
func View(m *state.App, act state.Actions, hooks Hooks) {
	c := ui.Current()
	n := nav.Use()
	sb := &side{
		m: m, act: act, hooks: hooks, c: c, nav: n, set: settings.Use(), seen: seen.Use(),
		view: model.UseView(), undo: model.UseUndo(), scope: act.Scope(),
		minute: newClock(c, time.Minute, hooks.Shown), second: newClock(c, time.Second, hooks.Shown),
		renaming: ui.NewSignal[any](nil),
		cleanup:  ui.NewSignal[*cleanupRequest](nil),
	}
	sb.focused = ui.NewMemo(func() state.SessionKey { return n.Current().Key() })
	sb.isOpen = ui.NewSelector(sb.focused)
	sb.editing = ui.NewSelector(sb.renaming)
	sb.hot = ui.NewSignal[*state.Session](nil)
	sb.warm = ui.NewSelector(sb.hot)

	sb.header()
	sb.pages()
	ui.Box().Style(rule)
	sb.sectionBar()
	sb.list()
	sb.footer()
	ui.DynamicOn(sb.cleanup.Get, func(req *cleanupRequest) {
		if req != nil {
			sb.cleanupDialog(req)
		}
	})

	keys.Handle(keys.SessionNew, sb.startSession)
	// Mod+Z undoes the archive on offer, unless the keys are a field's own
	// undo or a terminal's.
	ui.Show(func() bool { return sb.undo.Pending.Get() != nil }, func() {
		ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
			if !keys.FocusInTerminal() && !c.FocusTakesText() {
				session.UndoArchive(sb.c)
			}
		})
	})
}

// header is the brand, going Home, the accounts' quota ring, and the toggle
// putting the sidebar away: beside the page, or in a narrow window its
// drawer.
func (sb *side) header() {
	ui.Row().Style(head, titlebar.Inset(titlebar.Always, nil, 12, 12)).Children(func() {
		titlebar.Handle(nil)
		ui.Row().Style(brandLink).Label("Trizano").OnClick(func() { sb.nav.Go(nav.Route{}) }).Children(func() {
			ui.Image(icon.Logo).Style(logo)
			ui.Text("Trizano").Style(brandName)
		})
		ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
			usage.QuotaRing(sb.m, sb.act, usage.RingOptions{Size: 26, Side: ui.SideBottom, Align: s.End})
			hint(ui.Button("").Label("收起侧边栏").Style(trigger).
				OnClick(func() { keys.Run(keys.SidebarToggle) }).Children(func() { icon.Of(icon.PanelLeft, 16) }), "收起侧边栏 (⌘B)")
		})
	})
}

// addWorkspace adds a workspace, on the node or on one the person picks
// when node is "", and opens a new session in it.
func (sb *side) addWorkspace(node string) {
	created := func(node, ws string) { sb.nav.Go(nav.Route{Node: node, Workspace: ws}) }
	if node == "" {
		workspace.Add(sb.c, created)
		return
	}
	workspace.Directory(sb.c, node, func(ws string) { created(node, ws) })
}

// pages are the pages the web's nav stack goes to, and the search, which
// opens the command palette.
func (sb *side) pages() {
	at := func(p nav.Page) func() bool { return func() bool { return sb.nav.Current().Page == p } }
	to := func(p nav.Page) func() { return func() { sb.nav.Go(nav.Route{Page: p}) } }
	counts := func() (online, all int) {
		for _, n := range sb.m.Nodes.Get() {
			if n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
				online++
			}
			all++
		}
		return online, all
	}
	ui.Column().Style(pagesBox).Label("快捷导航").Children(func() {
		pageRow(icon.SquarePen, "新会话", at(nav.Home), to(nav.Home), nil)
		pageRow(icon.Search, "搜索", nil, func() { keys.Run(keys.PaletteToggle) }, func() {
			ui.Text(func() string { return keys.Label(keys.KeysOf(keys.PaletteToggle)) }).Style(pageKeys)
		})
		pageRow(icon.ChartColumn, "用量统计", at(nav.Usage), to(nav.Usage), nil)
		pageRow(icon.Server, "机器节点", at(nav.Machines), to(nav.Machines), func() {
			n := ui.Text(func() string { on, all := counts(); return fmt.Sprintf("%d/%d", on, all) }).Style(count11).
				Hidden(func() bool { on, all := counts(); return on == all })
			n.Tooltip(func() string { on, all := counts(); return fmt.Sprintf("%d 台离线", all-on) })
		})
	})
}

// pageRow is an item of the pages: its icon, its name, and what follows it.
func pageRow(ic *ui.SVG, label string, active func() bool, run func(), after func()) {
	ui.Row().Group().Style(s.Dynamic(func() s.Attr {
		if active != nil && active() {
			return pageOn
		}
		return pageOff
	})).Label(label).OnClick(run).Children(func() {
		icon.Of(ic, 16).Style(toneMuted)
		ui.Text(label).Style(grow)
		if after != nil {
			after()
		}
	})
}

// startSession opens the new session page, in the place of the session the
// page shows, as the web's useStartSession.
func (sb *side) startSession() {
	to := nav.Route{}
	if key := sb.nav.Current().Key(); key != (state.SessionKey{}) {
		if se := sb.m.Session(key); se != nil {
			to.Node, to.Workspace = key.Node, se.Info.Peek().GetWorkspace()
		}
	}
	sb.nav.Go(to)
}

// openSettings shows the settings at section over the page, as the web's
// useOpenSettings: in place of settings already shown.
func (sb *side) openSettings(section string) {
	r := sb.nav.Current()
	shown := r.Settings != ""
	r.Settings = section
	if shown {
		sb.nav.Replace(r)
	} else {
		sb.nav.Go(r)
	}
}

// attempt makes an RPC, then calls then; on failure it tells title and
// why, as the web's attempt.
func (sb *side) attempt(title string, fn func(ctx context.Context) error, then func()) {
	sb.scope.Do(fn, func(err error) {
		if err != nil {
			toast.Show(sb.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
			return
		}
		if then != nil {
			then()
		}
	})
}

// copyText copies text, and says so with done, as the web's copyText.
func (sb *side) copyText(text, done string) {
	sb.c.WriteClipboardThen(text, func(err error) {
		if err != nil {
			toast.Show(sb.c, toast.Toast{Title: "无法复制", Description: err.Error(), Tone: toast.Error})
			return
		}
		toast.Show(sb.c, toast.Toast{Title: done, Description: text, Tone: toast.Success, Duration: copiedFor})
	})
}

// copiedFor is how long the toasts of a copy and of a new title show, as
// the web's 2500.
const copiedFor = 2500 * time.Millisecond

// hint gives el the web's Hint of label.
func hint[V ui.StringValue](el ui.Element, label V) {
	ui.TooltipBase(el, label, func(tip ui.Element) {
		tip.Style(tipBox)
		ui.Text(label)
	})
}

// clock is a time that moves on by every while a row shows it, as the
// web's shared clocks of a minute and a second, and by a minute at most often
// while the window's looping animations rest (theme.Ticks), moving on at once
// as they move again. While the sidebar is out of sight (shown) its ticks
// move no row, whose text would lay out and paint for nothing each second:
// missed tells the next tick in sight to.
type clock struct {
	c       *ui.Context
	every   time.Duration
	ticks   *ui.Signal[int]
	users   int
	stop    func()
	shown   func() bool
	looping ui.Reader[bool]
	missed  bool
}

func newClock(c *ui.Context, every time.Duration, shown func() bool) *clock {
	k := &clock{c: c, every: every, ticks: ui.NewSignal(0), shown: shown, looping: theme.Looping(c)}
	ui.Watch(shown, func(on, _ bool) {
		if on && k.missed {
			k.missed = false
			k.ticks.Set(k.ticks.Peek() + 1)
		}
	})
	ui.Watch(k.looping.Get, func(on, _ bool) {
		if on && k.users > 0 {
			k.stop()
			k.tick()
		}
	})
	return k
}

// use has the clock tick for as long as the component calling it lasts.
func (k *clock) use() {
	if k.users++; k.users == 1 {
		k.stop = k.c.After(theme.Ticks(k.looping, k.every), k.tick)
	}
	ui.OnCleanup(func() {
		if k.users--; k.users == 0 {
			k.stop()
		}
	})
}

func (k *clock) tick() {
	if k.shown() {
		k.ticks.Set(k.ticks.Peek() + 1)
	} else {
		k.missed = true
	}
	k.stop = k.c.After(theme.Ticks(k.looping, k.every), k.tick)
}

// now is the window's time, read in a binding that follows the ticks.
func (k *clock) now() time.Time {
	k.ticks.Get()
	return k.c.Now()
}

// Dot is the dot of a state, which pulses as work goes on.
func Dot(st theme.Status) ui.Element { return statusDot(st, nil) }

// statusDot is Dot, pulsing while shown says it is on screen (theme.StatusPulse).
func statusDot(st theme.Status, shown func() bool) ui.Element {
	d := ui.Box().Style(theme.Dot, s.Background(theme.Statuses[st].Dot))
	if theme.Statuses[st].Pulse {
		d.Style(theme.StatusPulse(shown))
	}
	return d
}

// Pill is a state's dot and words, as the header shows it.
func Pill(st theme.Status) ui.Element {
	return ui.Row().Style(s.Gap(4), s.NoShrink(true), theme.TextXS, s.TextColor(theme.Statuses[st].Text)).Children(func() {
		Dot(st)
		ui.Text(theme.Statuses[st].Label)
	})
}

// StatusOf is what a session needs from the person, as far as its info
// tells, or 0 for nothing.
func StatusOf(info *nodev1.Session) theme.Status {
	switch {
	case info.Attention:
		return theme.Waiting
	case info.State == nodev1.SessionState_SESSION_STATE_RUNNING:
		return theme.Working
	case info.State == nodev1.SessionState_SESSION_STATE_FAILED:
		return theme.Failed
	}
	return 0
}

// Title is the title of a session, "新会话" while it has none.
func Title(info *nodev1.Session) string {
	if info.Title == "" {
		return "新会话"
	}
	return info.Title
}

// Ago says how long before now t was, in its largest whole unit, as the
// web's rows do.
func Ago(t, now time.Time) string {
	switch d := now.Sub(t); {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d分", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d时", int(d.Hours()))
	default:
		return fmt.Sprintf("%d天", int(d.Hours()/24))
	}
}
