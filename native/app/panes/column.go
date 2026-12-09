package panes

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/titlebar"
)

// The pane header's widths under which tab titles give way, as its
// container queries: the shown tab's under 16rem, the others' under 26rem.
const activeTitleFrom, titleFrom = 256, 416

var (
	// A column's header, level with the chat's: gap-1, ps-1.5 pe-2.
	header = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(theme.TopBar), s.NoShrink(true), s.Gap(4), s.Padding(0, 8, 0, 6),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	columnBox = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background))
	stack     = s.Of(s.Grow(1), s.MinHeight(0))
	paneBox   = s.Of(s.Grow(1), s.MinHeight(0))
	tabList   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.MinWidth(0), s.Shrink(1), s.Overflow(s.ScrollX))
	// A tab: h-7, rounded-lg, ps-2 pe-0.5, text-[13px]; the shown one on
	// bg-selected.
	tab       = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.NoShrink(true), s.Radius(theme.RadiusLG), s.Padding(0, 2, 0, 8), s.FontSize(13), s.TextColor(theme.Subtle), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	tabActive = s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfacePressed)))
	tabButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, 4, 0, 0), s.MinWidth(0), s.Cursor(s.CursorPointer))
	tabTitle  = s.SingleLine(true)
	// A tab's close button, 20 DIPs: faint on the shown tab, out of reach on
	// the others until the tab is hovered, so a tap meant for the tab never
	// closes it.
	tabClose       = s.Of(theme.Ghost, s.Padding(0), s.BorderWidth(0), s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Opacity(0.6), s.Hover(s.Background(s.Palette.SurfaceHover), s.Opacity(1)))
	tabCloseHidden = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(0.6)))
	// The launcher's tab: ps-2.5 pe-0.5, selected.
	launcherTab = s.Of(tab, tabActive, s.Gap(4), s.Padding(0, 2, 0, 10))
	actionsSlot = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Grow(1), s.MinWidth(0))
	// The status pill that leads back to the chat from a maximized column.
	backToChat = s.Of(theme.Ghost, s.Height(28), s.NoShrink(true), s.Padding(0, 6), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	// The ghost "退出全屏视图" of a maximized Git pane.
	exitFull = s.Of(theme.Ghost, theme.ButtonSM, s.NoShrink(true), s.TextColor(theme.Subtle), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	trigger  = s.Of(s.NoShrink(true))
)

// splitLabel is what moving a pane to the other column says.
func splitLabel(l layout.PaneLayout) string {
	if len(l.Columns) == 1 {
		return "拆分到右侧新列"
	}
	return "移到另一列"
}

// columnOf is the column of id and its index, or the zero column and -1 as
// it goes.
func columnOf(l layout.PaneLayout, id int) (layout.Column, int) {
	i := slices.IndexFunc(l.Columns, func(c layout.Column) bool { return c.ID == id })
	if i < 0 {
		return layout.Column{}, -1
	}
	return l.Columns[i], i
}

// column says how a column shows (WorkbenchColumn's props).
type column struct {
	a  *area
	id int
	// canSplit says a pane may go to a column of its own, which needs the
	// room for two.
	canSplit func() bool
	// launcher shows the "新标签页" launcher as this column's tab;
	// areaToggle the work rail's toggle at its header's end.
	launcher, areaToggle func() bool
}

func (cl *column) col() layout.Column {
	c, _ := columnOf(cl.a.lay(), cl.id)
	return c
}

// lifted reports whether the column covers the chat and the other column,
// maximized.
func (cl *column) lifted() bool {
	l := cl.a.lay()
	return l.Maximized != "" && slices.Contains(cl.col().Panes, l.Maximized)
}

// view makes the column: a header level with the chat's holding its tabs,
// the shown pane's actions and the column's own, over the panes it keeps. A
// pane that retains stays mounted out of sight while another tab shows, so
// a terminal switched back to is there at once; the others mount again.
func (cl *column) view() {
	a := cl.a
	active := func() layout.Kind {
		if cl.launcher() {
			return ""
		}
		return cl.col().Active
	}
	kinds := ui.NewMemoFunc(func() []layout.Kind { return cl.col().Panes }, slices.Equal)
	retained := newPool()
	ui.Watch(func() string {
		var keep []string
		for _, k := range kinds.Get() {
			if Panes[k].Retain {
				keep = append(keep, string(k))
			}
		}
		return string(active()) + "|" + strings.Join(keep, ",")
	}, func(key, _ string) {
		var keep []layout.Kind
		for _, k := range kinds.Peek() {
			if Panes[k].Retain {
				keep = append(keep, k)
			}
		}
		retained.sync(active(), keep)
	})
	places := ui.NewSignalFunc(map[layout.Kind]*Placement{}, nil).OwnedWrite()
	ui.Column().Style(columnBox).Children(func() {
		cl.header(active, places)
		ui.Column().Style(stack).Children(func() {
			ui.For(kinds, func(k layout.Kind) layout.Kind { return k }, func(k layout.Kind) {
				ui.Show(func() bool { return retained.isMounted(k, active()) }, func() {
					place := newPlacement(false, nil, func() bool { return active() == k })
					places.Set(withPlace(places.Peek(), k, place))
					ui.OnCleanup(func() { places.Set(withPlace(places.Peek(), k, nil)) })
					ui.Column().Style(paneBox).Hidden(func() bool { return active() != k }).Children(func() { Panes[k].View(a.props(place)) })
				})
			})
			ui.Show(cl.launcher, func() { launcher(a.p, a.hooks) })
		})
	})
}

func withPlace(m map[layout.Kind]*Placement, k layout.Kind, p *Placement) map[layout.Kind]*Placement {
	out := make(map[layout.Kind]*Placement, len(m))
	for key, v := range m {
		if key != k {
			out[key] = v
		}
	}
	if p != nil {
		out[k] = p
	}
	return out
}

func (cl *column) header(active func() layout.Kind, places *ui.Signal[map[layout.Kind]*Placement]) {
	a, scope := cl.a, cl.a.p.Scope
	ps := a.ps
	toggleMaximized := func() {
		if cl.lifted() {
			ps.Maximize(scope, "")
		} else {
			ps.Maximize(scope, cl.col().Active)
		}
	}
	// With the window's own title bar a double click on a header along the
	// top edge maximizes the window, as the system's would.
	flushTop := func() bool { return titlebar.Active() && a.place.Top() }
	flushStart := func() bool { return a.place.Left() && cl.lifted() && a.hooks.Sidebar.Away() }
	flushEnd := func() bool { return a.place.Right() && (cl.areaToggle() || cl.lifted()) }
	head := ui.Row().Style(header, titlebar.Inset(flushStart, flushEnd, 6, 8)).Label("窗格栏").OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && !flushTop() {
			toggleMaximized()
		}
	})
	head.Children(func() {
		titlebar.Handle(a.place.Top)
		width := head.Size()
		// With the sidebar away, a maximized column at the window's left
		// holds the sidebar's toggle.
		ui.Show(func() bool { return cl.lifted() && a.place.Left() && a.hooks.Sidebar.Away() }, func() {
			ui.Box().Style(trigger).Children(a.hooks.Sidebar.Trigger)
		})
		// The tabs take the room they need first; only past the header's
		// width do they scroll.
		ui.Row().Style(tabList).Role(ui.RoleTabList).Label("窗格").Children(func() {
			ui.For(func() []layout.Kind { return cl.col().Panes }, func(k layout.Kind) layout.Kind { return k }, func(k layout.Kind) {
				cl.tab(k, func() bool { return !cl.launcher() && cl.col().Active == k }, func() float32 { return width.Get().Width })
			})
			ui.Show(cl.launcher, func() {
				ui.Row().Style(launcherTab).Children(func() {
					ui.Text("新标签页").Style(tabTitle).Role(ui.RoleTab)
					ui.Button("").Label("关闭新标签页").Style(tabClose).OnClick(func() { ps.CloseLauncher(scope) }).Children(func() { icon.Of(icon.X, 12) })
				})
			})
		})
		Button(icon.Plus, "新标签页").Hidden(cl.launcher).OnClick(func() { ps.OpenLauncher(scope) })
		ui.Show(cl.lifted, func() {
			ui.Button("").Label("返回对话").Tooltip("返回对话").Style(backToChat).OnClick(func() { ps.Maximize(scope, "") }).
				Children(func() { a.hooks.Pill(a.p.Session) })
		})
		// The shown pane's actions, in the room the tabs leave.
		ui.Row().Style(actionsSlot).Children(func() {
			ui.DynamicOn(func() *actions {
				if pl := places.Get()[active()]; pl != nil {
					return pl.actions.Get()
				}
				return nil
			}, func(act *actions) {
				if act != nil {
					ui.Row().Style(actionsBox).Children(act.fn)
				}
			})
		})
		Button(icon.Columns2, "").Label(func() string { return splitLabel(a.lay()) }).Tooltip(func() string { return splitLabel(a.lay()) }).
			Hidden(func() bool { return !cl.canSplit() || cl.lifted() || cl.launcher() }).
			Disabled(func() bool { return !layout.CanMoveToOtherColumn(a.lay(), cl.col().Active) }).
			OnClick(func() { ps.MoveToOtherColumn(scope, cl.col().Active) })
		ui.Show(func() bool { return cl.lifted() && a.lay().Maximized == layout.Diff }, func() {
			ui.Button("退出全屏视图").Style(exitFull).OnClick(toggleMaximized).Children(func() { icon.Of(icon.Minimize2, 16) })
		}, func() {
			ui.DynamicOn(cl.lifted, func(lifted bool) {
				if lifted {
					Button(icon.Minimize2, "还原").OnClick(toggleMaximized)
				} else {
					Button(icon.Maximize2, "最大化").OnClick(toggleMaximized)
				}
			})
		})
		Button(icon.Ellipsis, "窗格布局").PopoverMenuButton(func(m *ui.Menu) {
			if ps.Layout(scope).Maximized != "" {
				MenuItem(m, icon.Minimize2, "还原窗格", keys.PaneMaximize).OnClick(func() { ps.ToggleMaximized(scope) })
			} else {
				MenuItem(m, icon.Maximize2, "最大化窗格", keys.PaneMaximize).OnClick(func() { ps.ToggleMaximized(scope) })
			}
			MenuItem(m, icon.X, "关闭所有窗格", keys.PaneCloseAll).OnClick(func() { ps.CloseAll(scope) })
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
		ui.Show(func() bool { return cl.areaToggle() || cl.lifted() }, func() { AreaToggle(a.p, func() bool { return true }) })
	})
}

// tab is a pane's tab: a middle click or its button closes it, and its
// menu moves, maximizes or closes it.
func (cl *column) tab(k layout.Kind, active func() bool, width func() float32) {
	a, scope, pane := cl.a, cl.a.p.Scope, Panes[k]
	ps := a.ps
	closeIt := func() { ps.Close(scope, k) }
	hover := ui.NewSignal(false)
	ui.Row().Group().OnHover(hover.Set).Style(tab, s.When(active, tabActive)).
		PopoverMenu(func(m *ui.Menu) {
			l := ps.Layout(scope)
			if cl.canSplit() {
				MenuItem(m, icon.Columns2, splitLabel(l), "").Disabled(l.Maximized != "" || !layout.CanMoveToOtherColumn(l, k)).OnClick(func() { ps.MoveToOtherColumn(scope, k) })
			}
			if l.Maximized == k {
				MenuItem(m, icon.Minimize2, "还原", "").OnClick(func() { ps.Maximize(scope, "") })
			} else {
				MenuItem(m, icon.Maximize2, "最大化", "").OnClick(func() { ps.Maximize(scope, k) })
			}
			m.Separator()
			MenuItem(m, icon.X, "关闭", "").OnClick(closeIt)
		}).
		Children(func() {
			ui.Row().Style(tabButton).Role(ui.RoleTab).Checked(active).Label(pane.Title).Tooltip(pane.Title).OnClick(func() { ps.Open(scope, k) }).
				OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Button == 2 {
						closeIt()
					}
				}).Children(func() {
				icon.Of(pane.Icon, 14)
				// A narrow header keeps the shown tab's title longest.
				ui.Text(pane.Title).Style(tabTitle).Hidden(func() bool {
					if active() {
						return width() < activeTitleFrom
					}
					return width() < titleFrom
				})
			})
			ui.Button("").Label("关闭"+pane.Title).Style(tabClose, s.When(func() bool { return !active() }, tabCloseHidden)).
				IgnoreInput(func() bool { return !active() && !hover.Get() }).OnClick(closeIt).
				Children(func() { icon.Of(icon.X, 12) })
		})
}
