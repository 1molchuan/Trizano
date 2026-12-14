package sidebar

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// choice is an entry of a menu choosing a value: the value, its name and
// its icon.
type choice[T any] struct {
	id    T
	label string
	icon  *ui.SVG
}

var groupings = []choice[settings.SidebarGroup]{
	{settings.GroupMachine, "机器", icon.Server}, {settings.GroupWorkspace, "工作区", icon.Folder},
	{settings.GroupTime, "时间", icon.Clock}, {settings.GroupStatus, "状态", icon.Layers},
}

var sorts = []choice[settings.SessionSort]{{settings.SortActivity, "最近活跃", icon.Clock}, {settings.SortCreated, "创建时间", icon.Plus}, {settings.SortPrompt, "最近发消息", icon.MessageSquare}}

var statusCats = []choice[model.StatusCat]{
	{model.Attn, "需要处理", icon.CircleAlert}, {model.Working, "工作中", icon.LoaderCircle},
	{model.Unread, "未读", icon.CircleDot}, {model.Idle, "空闲", icon.CircleCheck},
}

// agentRanks and agentLabels order and name the agents the web knows best,
// as lib/rateLimits.ts.
var (
	agentRanks  = map[string]int{"claude": 0, "codex": 1, "antigravity": 2}
	agentLabels = map[string]string{"claude": "Claude", "codex": "Codex", "antigravity": "Antigravity"}
)

func agentRank(a string) int {
	if r, ok := agentRanks[a]; ok {
		return r
	}
	return 99
}

func agentLabel(a string) string {
	if l, ok := agentLabels[a]; ok {
		return l
	}
	if a == "" {
		return ""
	}
	return strings.ToUpper(a[:1]) + a[1:]
}

var (
	// The bar: mx-2 mt-2 mb-0.5 h-7, ps-2.5 pe-1.
	secBar = s.Of(s.Height(28), s.NoShrink(true), s.Margin(8, 8, 2, 8), s.Padding(0, 4, 0, inset))
	// The grouping's name, which folds the list: h-6 gap-0.5 text-xs.
	secName = s.Of(s.Height(24), s.Gap(2), theme.TextXS, toneMuted, s.Cursor(s.CursorPointer), s.Hover(toneText))
	// A chevron that shows while its head is hovered, and turned while
	// what it heads is folded.
	chevronHover  = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
	chevronFolded = s.Rotate(-90)
	// The bar's buttons: size-6.5 rounded-md, muted until hovered or open.
	barButton = s.Of(s.Width(26), s.Height(26), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		toneMuted, s.Hover(s.Background(s.Palette.SurfaceHover), toneText))
	barButtonOpen = s.Of(barButton, s.Background(s.Palette.SurfaceHover), toneText)
	// The dot of filters narrowing the list: size-1.5 bg-clay, top-0.75 right-0.75.
	filterDot = s.Of(s.Position(s.Absolute), s.Top(3), s.Right(3), s.Width(6), s.Height(6), s.Radius(3), s.Background(theme.Clay))
	resetLink = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.FontWeight(s.Regular), s.TextColor(theme.Clay), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true)))
)

// sectionBar is the bar above the list: the grouping's name, folding the
// whole list, the menu of grouping, sorting, showing and filtering, and
// adding a workspace.
func (sb *side) sectionBar() {
	ui.Row().Group().Style(secBar).Children(func() {
		ui.Row().Style(secName).OnClick(sb.view.ToggleListShut).Children(func() {
			ui.Text(sb.groupLabel)
			icon.Of(icon.ChevronDown, 12).Style(s.Dynamic(func() s.Attr {
				if sb.view.State().ListShut {
					return chevronFolded
				}
				return chevronHover
			}))
		})
		ui.Spacer()
		ui.Row().Style(s.Gap(2)).Children(func() {
			sb.filterMenu()
			hint(ui.ButtonBase().Label("添加工作区").Style(barButton).OnClick(func() { sb.addWorkspace("") }).
				Children(func() { icon.Of(icon.FolderPlus, 14) }), "添加工作区")
		})
	})
}

func (sb *side) groupLabel() string {
	g := sb.set.SidebarGroup.Get()
	return groupings[slices.IndexFunc(groupings, func(x choice[settings.SidebarGroup]) bool { return x.id == g })].label
}

// filterMenu is the menu of grouping, sorting, what rows show, filtering,
// folding every folder and marking everything read.
func (sb *side) filterMenu() {
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("筛选与分组").Style(s.Dynamic(func() s.Attr {
		if open.Get() {
			return barButtonOpen
		}
		return barButton
	})).Children(func() {
		icon.Of(icon.ListFilter, 14)
		ui.Box().Style(filterDot).Hidden(func() bool { return !sb.view.State().FiltersActive() })
	})
	hint(mb.Trigger, "筛选与分组")
	mb.Popup(func(p ui.Element) {
		panel(p, 200)
		set := sb.set
		subMenu(mb, "分组", 160, func() { ui.Text(sb.groupLabel).Style(trailText) }, func(sub *ui.MenuParts) {
			for _, g := range groupings {
				checkItem(sub, g.label, func() bool { return set.SidebarGroup.Get() == g.id }, func() { set.SidebarGroup.Set(g.id) },
					func() { iconLabel(g.icon, g.label) })
			}
		})
		subMenu(mb, "排序", 160, nil, func(sub *ui.MenuParts) {
			for _, o := range sorts {
				checkItem(sub, o.label, func() bool { return set.SessionSort.Get() == o.id }, func() { set.SessionSort.Set(o.id) },
					func() { iconLabel(o.icon, o.label) })
			}
		})
		subMenu(mb, "显示", 160, nil, func(sub *ui.MenuParts) {
			checkItem(sub, "子会话", func() bool { return !set.HideChildSessions.Get() }, func() { set.HideChildSessions.Set(!set.HideChildSessions.Peek()) },
				func() { iconLabel(icon.ListTree, "子会话") })
			showItem(sub, set.SidebarShowTime, icon.Clock, "时间")
			separator(sub)
			showItem(sub, set.SidebarShowWorkspace, icon.Folder, "工作区")
			showItem(sub, set.SidebarShowMachine, icon.Server, "机器")
			showItem(sub, set.SidebarShowBranch, icon.GitBranch, "分支")
		})
		filters := func() bool { return sb.view.State().FiltersActive() }
		ui.Row().Style(menuHead).Children(func() {
			ui.Text("筛选")
			ui.Text("重置").Style(resetLink).Hidden(func() bool { return !filters() }).OnClick(sb.view.ResetFilters)
		})
		hidden := func() model.ViewState { return sb.view.State() }
		subMenu(mb, "状态", 160, nil, func(sub *ui.MenuParts) {
			for _, c := range statusCats {
				checkItem(sub, c.label, func() bool { return !slices.Contains(hidden().HiddenStatuses, c.id) }, func() { sb.view.ToggleHiddenStatus(c.id) },
					func() { iconLabel(c.icon, c.label) })
			}
		})
		agents := ui.NewMemoFunc(sb.agents, slices.Equal[[]string])
		subMenu(mb, "智能体", 176, nil, func(sub *ui.MenuParts) {
			ui.For(agents, func(a string) string { return a }, func(a string) {
				checkItem(sub, agentLabel(a), func() bool { return !slices.Contains(hidden().HiddenAgents, a) }, func() { sb.view.ToggleHiddenAgent(a) }, func() {
					ui.Row().Style(entry).Children(func() {
						icon.Agent(a, 14)
						ui.Text(agentLabel(a)).Style(one)
					})
				})
			})
		}).Trigger.Disabled(func() bool { return len(agents.Get()) == 0 })
		ui.Show(func() bool { return len(sb.m.Nodes.Get()) > 1 }, func() {
			subMenu(mb, "机器", 192, nil, func(sub *ui.MenuParts) {
				ui.For(sb.m.Nodes, func(n *state.Node) *state.Node { return n }, func(n *state.Node) {
					title := func() string {
						if i := n.Info.Get(); i.GetState() != hubv1.NodeState_NODE_STATE_ONLINE {
							return i.GetTitle() + " · 离线"
						}
						return n.Info.Get().GetTitle()
					}
					checkItem(sub, title, func() bool { return !slices.Contains(hidden().HiddenNodes, n.ID) }, func() { sb.view.ToggleHiddenNode(n.ID) }, func() {
						ui.Row().Style(entry).Children(func() {
							icon.Of(icon.Monitor, 14).Style(toneMuted)
							ui.Text(title).Style(one)
						})
					})
				})
			})
		})
		switchItem(mb, "已归档", func() bool { return hidden().ShowArchived }, func() { sb.view.SetShowArchived(!sb.view.Peek().ShowArchived) })
		separator(mb)
		allFolded := func() bool {
			keys, folded := sb.folderKeys(), sb.view.State().Folded
			return len(keys) > 0 && !slices.ContainsFunc(keys, func(k string) bool { return !folded[k] })
		}
		mb.Item().Style(menu.Web.Row()).FocusRing(false).KeepOpen().OnClick(func() { sb.view.SetAllFolded(sb.folderKeys(), !allFolded()) }).Children(func() {
			ui.Text(func() string {
				if allFolded() {
					return "全部展开"
				}
				return "全部收起"
			}).Style(grow)
		})
		unread := ui.NewMemoFunc(sb.unread, slices.Equal[[]model.Placed])
		mb.Item().Style(menu.Web.Row()).FocusRing(false).Label("全部标为已读").Disabled(func() bool { return len(unread.Get()) == 0 }).OnClick(func() {
			for _, p := range unread.Peek() {
				sb.seen.Mark(p.S.Key, p.Info.GetRev())
			}
		}).Children(func() {
			ui.Text("全部标为已读").Style(grow)
			ui.Text(func() string { return strconv.Itoa(len(unread.Get())) }).Style(trailText).Hidden(func() bool { return len(unread.Get()) == 0 })
		})
	}, ui.Placement{Align: s.Start, Offset: 4})
}

// showItem is an item showing one more detail on the rows.
func showItem(m *ui.MenuParts, set *settings.Setting[bool], ic *ui.SVG, label string) {
	checkItem(m, label, set.Get, func() { set.Set(!set.Peek()) }, func() { iconLabel(ic, label) })
}

// folderKeys are the keys of every workspace folder, for folding them all.
func (sb *side) folderKeys() []string {
	var out []string
	for _, n := range sb.m.Nodes.Get() {
		for _, w := range n.Workspaces.Get() {
			out = append(out, model.FolderKey(n.ID, w.GetName()))
		}
	}
	return out
}

// agents are the agents of every session, the best known first; read in a
// binding, it follows them.
func (sb *side) agents() []string {
	var out []string
	for _, n := range sb.m.Nodes.Get() {
		for _, se := range n.Sessions.Get() {
			info := se.Info.Get()
			if a := info.GetAgent(); info.GetSideSessionOf() == "" && !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(agentRank(a), agentRank(b)), cmp.Compare(a, b)) })
	return out
}

// unread are the listed sessions that finished unseen and wait on nothing;
// read in a binding, it follows them.
func (sb *side) unread() []model.Placed {
	var out []model.Placed
	for _, p := range model.AllSessions(model.Snapshot(sb.m.Nodes.Get())) {
		if !p.Info.GetAttention() && sb.seen.Unseen(p.S) {
			out = append(out, p)
		}
	}
	return out
}
