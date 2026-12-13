// Package knowledgepane is the project knowledge workbench
// (web/src/components/panes/knowledge): a workspace's notes, project todos,
// plans and the agents' memory and rule files, in the panes beside a
// session, or in a dialog for a workspace without sessions; and the
// capsules of the knowledge pinned to a session over its composer
// (PinnedKnowledgeBar). Its data is package knowledge's.
package knowledgepane

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the knowledge asks of other views.
type Hooks struct {
	// NewSession starts a session of a node's workspace with text, in a new
	// git worktree on branch unless "", with the agent the node's new
	// sessions remember (createKnowledgeSession), and gives done the
	// session, nil when none was made.
	NewSession func(node, workspace, text, branch string, done func(*nodev1.Session))
	// HubUpdate shows the hub's update, which a node too old for the
	// knowledge waits on.
	HubUpdate func()
}

const (
	// splitWidth is the width from which a list and its detail show side by
	// side, as SPLIT_BREAKPOINT.
	splitWidth = 1040
	// pollEvery is how often the plans load again while they show, as
	// PLAN_POLL_MS: agents edit their files without an event.
	pollEvery = 10 * time.Second
)

var tabLabels = map[knowledge.Tab]string{knowledge.Notes: "笔记", knowledge.Todos: "项目待办", knowledge.Plans: "计划", knowledge.Memory: "记忆与规则"}

var (
	// A view's tab: h-7 rounded-md px-2 text-xs, bg-selected while shown.
	tabButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.NoShrink(true), s.Gap(4), s.Radius(theme.RadiusMD), s.Padding(0, 8),
		theme.TextXS, muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6)), s.TextColor(s.Palette.Text)))
	tabShown = s.Of(s.Background(s.Palette.SurfacePressed), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfacePressed)))
	tabCount = s.Of(theme.Mono, s.FontSize(10), muted, tabular, s.FontWeight(s.Regular))
	tabList  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.MinWidth(0), s.Overflow(s.ScrollX))
	tabsBar  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Grow(1), s.MinWidth(0))
	// The workspace followed: max-w-36 rounded bg-accent px-1.5 py-0.5
	// text-[10.5px].
	owner = s.Of(s.MaxWidth(144), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.Padding(2, 6), s.FontSize(10.5), s.FixedLineHeight(14), muted, one)
	// The search floats over the list: top-2 inset-x-2.5, h-[34px]
	// rounded-[10px] border-strong, a popover's face and shadow.
	searchBar = s.Of(s.Position(s.Absolute), s.Top(8), s.Left(10), s.Right(10), s.ZIndex(15), s.Height(34), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Padding(0, 6, 0, 10), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.Background(theme.Popover), theme.ShadowPanel)
	searchField = s.Of(bare, grow, theme.TextXS, s.Height(20), s.TextColor(s.Palette.Text))
	hits        = s.Of(s.NoShrink(true), theme.Mono, s.FontSize(10.5), muted, tabular)
	closeSearch = s.Of(iconButton, s.Width(20), s.Height(20), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	searchOn    = s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text))
	// A failure over what was kept: mx-3 mt-2.5 rounded-[10px]
	// bg-error-surface px-2.5 py-2 text-[11.5px].
	errorBanner = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Margin(10, 12, 0, 12), s.Padding(8, 10), s.Radius(10),
		s.Background(theme.ErrorSurface), s.FontSize(11.5), s.TextColor(theme.DestructiveForeground))
	bodyBox = s.Of(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip))
	split   = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip))
)

// Register gives the panes the knowledge pane. Call it as the window's view
// is made.
func Register(h Hooks) {
	panes.Register(layout.Knowledge, func(p panes.Props) { pane(p, h) })
}

// Open asks the knowledge pane of a session's panes to show a view, and an
// item of it unless "", and opens it.
func Open(m *state.App, key state.SessionKey, workspace string, tab knowledge.Tab, item string) {
	knowledge.For(m).Show(key.Node, workspace, tab, item)
	panes.Use().Open(key.Node+"/sessions/"+key.Session, layout.Knowledge)
}

// pane is the knowledge of a session's workspace in its panes; it follows
// the workspace the session is in.
func pane(p panes.Props, h Hooks) {
	ui.DynamicOn(func() string { return p.Workspace.Get().GetName() }, func(string) {
		sh := newShell(p.M, p.Act, h, p.Key.Node, p.Workspace.Get, func() *nodev1.Session { return p.Session.Info.Get() },
			func() bool { return p.Place.Sheet || p.Place.Active() })
		panes.Frame(p, layout.Knowledge, panes.FrameOptions{
			Tabs: sh.tabs,
			Actions: func() {
				panes.Button(icon.Search, "搜索 "+ui.Untrack(sh.ws).GetTitle()).Style(s.When(sh.searchOpen.Get, searchOn)).Checked(sh.searchOpen.Get).
					OnClick(func() { sh.searchOpen.Set(!sh.searchOpen.Peek()) })
			},
		}, sh.body)
	})
}

// shell is the knowledge of one workspace shown, in the pane or the dialog
// (KnowledgeShell): which view shows, what is searched and which item each
// view opened.
type shell struct {
	m     *state.App
	act   state.Actions
	c     *ui.Context
	k     *knowledge.Knowledge
	nav   *nav.Nav
	h     Hooks
	scope state.Scope
	node  string
	ws    func() *nodev1.Workspace
	// session is the session whose pane it is, nil in the dialog.
	session    func() *nodev1.Session
	visible    func() bool
	w          *knowledge.Workspace
	tab        *ui.Signal[knowledge.Tab]
	query      *ui.Signal[string]
	searchOpen *ui.Signal[bool]
	// The items each view opened, "" for none, and those signals by view:
	// the todos open none.
	selNote, selPlan, selMemory *ui.Signal[string]
	sel                         map[knowledge.Tab]*ui.Signal[string]
	pollTick                    *ui.Signal[int]
	// The items not waiting to be deleted, and what the search finds of them.
	notes func() []*nodev1.Note
	todos func() []*nodev1.ProjectTodo
	plans func() []*nodev1.Plan
	found *ui.Memo[knowledge.Found]
	// wide says the list and the detail show side by side; set as the body
	// is made.
	wide func() bool
	// settings runs before the hub's update shows: the dialog closes.
	settings func()
	// readOnly says the node is away: what was loaded shows, and nothing
	// changes it.
	readOnly *ui.Memo[bool]
}

// mode is what the body shows: a view, or the first load under way or
// failed.
type mode struct {
	tab             knowledge.Tab
	loading, failed bool
}

func newShell(m *state.App, act state.Actions, h Hooks, node string, ws func() *nodev1.Workspace, session func() *nodev1.Session, visible func() bool) *shell {
	k, c := knowledge.For(m), ui.Current()
	name := ui.Untrack(func() string { return ws().GetName() })
	sh := &shell{
		m: m, act: act, c: c, k: k, nav: nav.Use(), h: h, scope: act.Scope(), node: node, ws: ws, session: session, visible: visible,
		w: k.Watch(node, name), tab: ui.NewSignal(knowledge.Notes), query: ui.NewSignal(""), searchOpen: ui.NewSignal(false),
		selNote: ui.NewSignal(""), selPlan: ui.NewSignal(""), selMemory: ui.NewSignal(""), pollTick: ui.NewSignal(0), settings: func() {},
	}
	sh.sel = map[knowledge.Tab]*ui.Signal[string]{knowledge.Notes: sh.selNote, knowledge.Plans: sh.selPlan, knowledge.Memory: sh.selMemory}
	sh.readOnly = ui.NewMemo(func() bool {
		info := sh.nodeInfo()
		return info != nil && info.GetState() != hubv1.NodeState_NODE_STATE_ONLINE
	})
	hidden := k.Hidden(sh.w.Key())
	sh.notes = ui.NewMemoFunc(func() []*nodev1.Note {
		return slices.DeleteFunc(slices.Clone(sh.w.Knowledge.Get().Notes), func(n *nodev1.Note) bool { return hidden(n.Name) })
	}, slices.Equal).Get
	sh.todos = ui.NewMemoFunc(func() []*nodev1.ProjectTodo {
		return slices.DeleteFunc(slices.Clone(sh.w.Knowledge.Get().Todos), func(t *nodev1.ProjectTodo) bool { return hidden(t.Name) })
	}, slices.Equal).Get
	sh.plans = ui.NewMemoFunc(func() []*nodev1.Plan {
		return slices.DeleteFunc(slices.Clone(sh.w.Knowledge.Get().Plans), func(p *nodev1.Plan) bool { return hidden(p.Name) })
	}, slices.Equal).Get
	sh.found = ui.NewMemoFunc(func() knowledge.Found {
		return knowledge.Filter(sh.query.Get(), sh.notes(), sh.todos(), sh.plans(), sh.w.Memory.Get().Files)
	}, nil)

	// The agents' files are listed again as the knowledge shows
	// (useAgentMemory).
	ui.Watch(m.Epoch.Get, func(int, int) { k.RefreshMemory(node, name) })
	// What another view asks the pane to show (focusKnowledge), even before
	// it was made.
	last := 0
	ui.Watch(sh.w.Focus.Get, func(f, _ knowledge.Focus) {
		if f.Nonce == 0 || f.Nonce == last {
			return
		}
		last = f.Nonce
		sh.tab.Set(f.Tab)
		if sel := sh.sel[f.Tab]; sel != nil && f.Item != "" {
			sel.Set(f.Item)
		}
	})
	// Closing the search clears it; a view it finds nothing in gives way to
	// the first that has hits.
	ui.Watch(sh.searchOpen.Get, func(open, _ bool) {
		if !open {
			sh.query.Set("")
		}
	})
	ui.Watch(func() knowledge.Tab {
		return knowledge.ResolveSearchTab(sh.tab.Get(), sh.found.Get().Counts, sh.query.Get())
	}, func(t, _ knowledge.Tab) { sh.tab.Set(t) })
	// The plans load again every 10 s while they show.
	away := screen.Hidden(c)
	ui.Show(func() bool { return visible() && sh.tab.Get() == knowledge.Plans && !sh.readOnly.Get() && !away.Get() }, func() {
		var stop func()
		var tick func()
		tick = func() {
			stop = c.After(pollEvery, func() {
				k.Refresh(node, name)
				sh.pollTick.Set(sh.pollTick.Peek() + 1)
				tick()
			})
		}
		tick()
		ui.OnCleanup(func() { stop() })
	})
	// Escape closes the search first, then goes back from an item to its
	// list.
	ui.Show(func() bool { return visible() && (sh.searchOpen.Get() || sh.detailOpen()) }, func() {
		overlay.Use(overlay.Bar, func() {
			if sh.searchOpen.Peek() {
				sh.searchOpen.Set(false)
				return
			}
			sh.sel[sh.tab.Peek()].Set("")
		}, visible)
	})
	return sh
}

// detailOpen reports whether the view shown opened an item.
func (sh *shell) detailOpen() bool {
	sel := sh.sel[sh.tab.Get()]
	return sel != nil && sel.Get() != ""
}

func (sh *shell) nodeInfo() *hubv1.Node {
	for _, n := range sh.m.Nodes.Get() {
		if n.ID == sh.node {
			return n.Info.Get()
		}
	}
	return nil
}

// hubUpdate shows the hub's update, closing the dialog first.
func (sh *shell) hubUpdate() {
	sh.settings()
	sh.h.HubUpdate()
}

func (sh *shell) refresh() { sh.k.Refresh(sh.node, sh.w.Name) }

// tabs are the views' tabs with their counts, a badge while the node is
// away, and the workspace followed.
func (sh *shell) tabs() {
	ui.Row().Style(tabsBar).Children(func() {
		ui.Row().Style(tabList).Role(ui.RoleTabList).Label("项目知识视图").Children(func() {
			for _, t := range knowledge.Tabs {
				shown := func() bool { return sh.tab.Get() == t }
				ui.Row().Style(tabButton, s.When(shown, tabShown)).Role(ui.RoleTab).Checked(shown).Label(tabLabels[t]).OnClick(func() { sh.tab.Set(t) }).Children(func() {
					ui.Text(tabLabels[t])
					ui.Text(func() string { return strconv.Itoa(sh.found.Get().Counts[t]) }).Style(tabCount)
				})
			}
		})
		ui.Spacer()
		ui.Show(sh.readOnly.Get, func() { badge(sh.c, "只读缓存", false) })
		ui.Text(func() string {
			if info := sh.nodeInfo(); info != nil {
				return info.GetTitle() + " / " + sh.ws().GetTitle()
			}
			return sh.ws().GetTitle()
		}).Style(owner).Tooltip("跟随当前会话所属工作区")
	})
}

// body is the view shown, under the search and a failure to load again,
// over the deletes waiting.
func (sh *shell) body() {
	body := ui.Column().Style(bodyBox)
	size := body.Size()
	sh.wide = func() bool { return size.Get().Width >= splitWidth }
	body.Children(func() {
		ui.Show(sh.searchOpen.Get, sh.searchBar)
		ui.Show(func() bool {
			e := sh.w.Knowledge.Get()
			return e.Error != "" && e.Loaded && sh.tab.Get() != knowledge.Memory
		}, func() {
			ui.Row().Style(errorBanner).Role(ui.RoleAlert).Children(func() {
				ui.Text(func() string {
					return "刷新项目知识失败（" + sh.w.Knowledge.Get().Error + "），已保留上次内容"
				}).Style(grow)
				ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(sh.refresh)
				ui.Show(func() bool { return sh.w.Knowledge.Get().Unimplemented }, func() {
					ui.Button("查看 Hub 更新").Style(theme.Primary, theme.ButtonXS).OnClick(sh.hubUpdate)
				})
			})
		})
		ui.DynamicOn(func() mode {
			e, t := sh.w.Knowledge.Get(), sh.tab.Get()
			return mode{tab: t, loading: !e.Loaded && e.Loading && t != knowledge.Memory, failed: !e.Loaded && e.Error != "" && t != knowledge.Memory}
		}, func(md mode) {
			switch {
			case md.loading:
				ui.Column().Style(center).Children(func() { icon.Spinner(24, "加载中") })
			case md.failed:
				sh.loadFailed()
			case md.tab == knowledge.Notes:
				sh.notesTab()
			case md.tab == knowledge.Todos:
				sh.todosTab()
			case md.tab == knowledge.Plans:
				sh.plansTab()
			default:
				sh.memoryTab()
			}
		})
		undoDock(sh.c, sh.k, sh.w.Key())
	})
}

// searchBar is the search floating over the view, which pushes nothing
// down.
func (sh *shell) searchBar() {
	title := func() string { return sh.ws().GetTitle() }
	ui.Row().Style(searchBar).Children(func() {
		icon.Of(icon.Search, 14).Style(muted)
		ui.TextInput(sh.query).Placeholder(func() string { return "搜索 " + title() + " 的笔记、项目待办、计划与记忆…" }).OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape {
				sh.searchOpen.Set(false)
				return true
			}
			return false
		}).Label(func() string { return "搜索 " + title() + " 的项目知识" }).AutoFocus().Style(searchField)
		ui.Show(func() bool { return strings.TrimSpace(sh.query.Get()) != "" }, func() {
			ui.Text(func() string { return fmt.Sprintf("共 %d 命中", sh.found.Get().Total) }).Style(hits)
		})
		ui.Button("").Label("关闭搜索").Style(closeSearch).OnClick(func() { sh.searchOpen.Set(false) }).Children(func() { icon.Of(icon.X, 14) })
	})
}

// loadFailed is the first load's failure, with a way to try again, and to
// the hub's update when the node is too old.
func (sh *shell) loadFailed() {
	unimplemented := func() bool { return sh.w.Knowledge.Get().Unimplemented }
	ui.Column().Style(failed).Children(func() {
		ui.Text(func() string { return "加载项目知识失败：" + sh.w.Knowledge.Get().Error }).Style(failedText, s.FontWeight(s.Medium))
		ui.Show(unimplemented, func() {
			ui.Text("升级 Hub 后，各机器的节点会在任务结束时自动换成新版。").Style(muted, s.TextAlign(s.Center))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(sh.refresh)
			ui.Show(unimplemented, func() { ui.Button("查看 Hub 更新").Style(theme.Primary, theme.ButtonXS).OnClick(sh.hubUpdate) })
		})
	})
}

// master is a view's list and the item it opened: side by side when wide,
// else the list hides while an item is open. cur is the item open, "" for
// none; empty says what to open beside the list.
func (sh *shell) master(cur func() string, list func(), detail func(name string), empty string) {
	ui.Row().Style(split).Children(func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			if sh.wide() {
				return s.Of(listSide, s.MinHeight(0))
			}
			return s.Of(grow, s.MinHeight(0))
		})).Hidden(func() bool { return !sh.wide() && cur() != "" }).Children(list)
		ui.DynamicOn(cur, func(name string) {
			if name != "" {
				ui.Column().Style(grow, s.MinHeight(0)).Children(func() { detail(name) })
				return
			}
			ui.Show(sh.wide, func() { ui.Column().Style(placeholder).Children(func() { ui.Text(empty) }) })
		})
	})
}

// pinned reports, bound, whether the session has the item pinned.
func (sh *shell) pinned(name string) func() bool {
	return func() bool { return slices.Contains(sh.session().GetKnowledgePins(), name) }
}

// canPin reports whether the items can be pinned: in a session's pane, its
// node online.
func (sh *shell) canPin() bool { return sh.session() != nil && !sh.readOnly.Get() }

func (sh *shell) togglePin(name string) {
	se := sh.session()
	sh.k.TogglePin(sh.node, se, name, !slices.Contains(se.GetKnowledgePins(), name))
}

// openSession goes to a session of the node.
func (sh *shell) openSession(name string) { sh.nav.Go(nav.SessionOf(state.KeyOf(sh.node, name))) }

// since is how long ago t was, "" for no time.
func since(t *timestamppb.Timestamp) string {
	if t == nil {
		return ""
	}
	return format.RelativeTime(t.AsTime(), time.Now())
}
