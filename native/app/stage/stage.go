// Package stage is the split stage of the Agents window
// (web/src/components/session/SplitStage.tsx): up to four panes of
// layout.Split, each a session with its panes beside it, or the draft of a
// new one, with the lines between them to drag, the focused pane marked,
// sessions dropped on a pane to split it or to show there, and the window's
// route showing the focused pane.
package stage

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the stage asks of the packages it does not import.
type Hooks struct {
	panes.Hooks
	// Header makes a session's header, the bar atop its chat, with trailing
	// at its end.
	Header func(key state.SessionKey, pane *Pane, trailing func())
	// Timeline and Composer make a session's timeline and its composer.
	Timeline, Composer func(key state.SessionKey)
	// NewSession makes the draft of a new session that a pane shows, which
	// calls created with the session made, to show it in its place.
	NewSession func(hints layout.Hints, pane *Pane, created func(state.SessionKey))
}

// Pane is a pane of the split as the views in it see it (SplitPaneInfo).
type Pane struct {
	ID string
	// Multi says the stage shows more than one pane; Single that it shows one
	// whatever the split holds, on a phone or a narrow stage.
	Multi, Single func() bool
	// CanSplitRight and CanSplitDown say the pane has room to split, and the
	// split room for one more; CanClose that it may close.
	CanSplitRight, CanSplitDown, CanClose func() bool
	// Top, TopLeft and TopRight say whether the pane touches the window's
	// top edge, and its corners.
	Top, TopLeft, TopRight func() bool
	// Width is the pane's width.
	Width func() float32
	// Focused says the pane takes the shortcuts and Escape.
	Focused                      func() bool
	SplitRight, SplitDown, Close func()
}

var (
	stageBox = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background))
	leafBox  = s.Of(s.Position(s.Absolute), s.Direction(s.Horizontal), s.Align(s.Stretch), s.Background(s.Palette.Background))
	cell     = s.Of(s.Position(s.Absolute), s.Direction(s.Horizontal), s.Align(s.Stretch))
	accent   = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(2), s.ZIndex(30), s.Background(s.Palette.Accent))
	// The zone a session dropped would go to: rounded-lg, border-2 of the
	// primary at 60%, filled with it at 15%, 4 DIPs in from the pane.
	dropBox = s.Of(s.Position(s.Absolute), s.ZIndex(40), s.Radius(theme.RadiusLG), s.BorderWidth(2), s.BorderColor(s.Palette.Accent.Alpha(0.6)),
		s.Background(s.Palette.Accent.Alpha(0.15)), ui.Animate(&ui.Transition{Position: true, Size: true}))
	// SplitPaneMenu's trigger: size-7, rounded-lg, muted.
	menuButton = s.Of(theme.Ghost, theme.ButtonIconSM, s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

// rect is a box in the stage, in DIPs.
type rect struct{ x, y, w, h float32 }

// leafPlace is where a leaf shows, and the window's edges it touches.
type leafPlace struct {
	r                rect
	top, left, right bool
}

// handlePlace is the line between a branch's sides.
type handlePlace struct {
	branch *layout.Node
	r      rect
}

// places are where the tree's leaves and lines show.
type places struct {
	leaves  map[string]leafPlace
	handles []handlePlace
}

// place lays n out in r as the web's flex rows and columns do: the sides
// share the room but the line's 1 DIP by the ratio, live while a line is
// dragged.
func place(n *layout.Node, r rect, e leafPlace, live map[string]float64, out *places) {
	if n.IsLeaf() {
		e.r = r
		out.leaves[n.ID] = e
		return
	}
	ratio := n.Ratio
	if v, ok := live[n.ID]; ok {
		ratio = v
	}
	if n.Dir == layout.Row {
		wa := (r.w - 1) * float32(ratio)
		out.handles = append(out.handles, handlePlace{n, rect{r.x + wa, r.y, 1, r.h}})
		place(n.A, rect{r.x, r.y, wa, r.h}, leafPlace{top: e.top, left: e.left}, live, out)
		place(n.B, rect{r.x + wa + 1, r.y, r.w - 1 - wa, r.h}, leafPlace{top: e.top, right: e.right}, live, out)
		return
	}
	ha := (r.h - 1) * float32(ratio)
	out.handles = append(out.handles, handlePlace{n, rect{r.x, r.y + ha, r.w, 1}})
	place(n.A, rect{r.x, r.y, r.w, ha}, e, live, out)
	place(n.B, rect{r.x, r.y + ha + 1, r.w, r.h - 1 - ha}, leafPlace{left: e.left, right: e.right}, live, out)
}

// stage is the split stage of a window.
type stage struct {
	m     *state.App
	act   state.Actions
	hooks Hooks
	sp    *layout.Split
	// single, multi and places as the Pane's say.
	single, multi *ui.Memo[bool]
	places        *ui.Memo[places]
	// live are the ratios of the lines dragged now.
	live *ui.Signal[map[string]float64]
}

// item is a leaf as the stage shows it: a leaf showing something else is
// made anew.
type item struct {
	id      string
	content layout.Content
}

// routeContent is what the route shows in the focused pane.
func routeContent(r nav.Route) layout.Content {
	if r.Page == nav.Session {
		return layout.SessionContent(r.Key())
	}
	return layout.Content{Kind: layout.KindNew, Hints: layout.Hints{NodeHint: r.Node, WorkspaceHint: r.Workspace, WorktreeHint: r.Worktree, KindHint: r.Kind, ModeHint: r.Mode}}
}

// routeOf is the route of what a pane shows, keeping the settings shown.
func routeOf(c layout.Content, settings string) nav.Route {
	if c.Kind == layout.KindSession {
		r := nav.SessionOf(c.SessionKey())
		r.Settings = settings
		return r
	}
	return nav.Route{Node: c.NodeHint, Workspace: c.WorkspaceHint, Worktree: c.WorktreeHint, Kind: c.KindHint, Mode: c.ModeHint, Settings: settings}
}

// View makes the split stage of the window, which shows the route's
// session, or the draft of a new one, in its focused pane.
func View(m *state.App, act state.Actions, hooks Hooks) {
	c := ui.Current()
	sp, n := layout.UseSplit(), nav.Use()
	el := ui.Row().Style(stageBox).Label("分屏")
	size := el.Size()
	st := &stage{m: m, act: act, hooks: hooks, sp: sp, live: ui.NewSignalFunc[map[string]float64](nil, nil)}
	// A phone, or a stage too narrow for two, shows the focused pane alone.
	st.single = ui.NewMemo(func() bool {
		w := size.Get().Width
		return c.Size().Get().Width < panes.PhoneMax || w > 0 && w < layout.SplitMinStageWidth
	})
	st.multi = ui.NewMemo(func() bool { return layout.CountLeaves(sp.Root.Get()) > 1 && !st.single.Get() })
	st.places = ui.NewMemoFunc(func() places {
		out := places{leaves: map[string]leafPlace{}}
		full := leafPlace{top: true, left: true, right: true}
		r := rect{0, 0, size.Get().Width, size.Get().Height}
		if st.single.Get() {
			full.r = r
			out.leaves[sp.FocusedLeaf().ID] = full
		} else {
			place(sp.Root.Get(), r, full, st.live.Get(), &out)
		}
		return out
	}, nil)

	// The route and the focused pane follow each other: a route gone to
	// shows in the focused pane, or focuses the pane already showing its
	// session; a pane focused, or showing something else, goes to its route,
	// in place of the one before.
	ui.Watch(func() [2]string { return [2]string{routeContent(n.Current()).Key(), sp.FocusedContent().Key()} }, func(v, prev [2]string) {
		if v[0] != prev[0] {
			if v[0] != v[1] {
				if to := routeContent(n.Current()); to.Kind == layout.KindSession {
					sp.OpenSession(to.Node, to.Name)
				} else {
					sp.OpenNew(to.Hints)
				}
			}
			return
		}
		if v[1] != v[0] {
			n.Replace(routeOf(layout.FocusedLeaf(sp.Root.Peek(), sp.Focused.Peek()).Content, n.Current().Settings))
		}
	})
	ui.Show(func() bool { return !st.single.Get() }, func() {
		keys.Handle(keys.SplitRight, func() { st.split(sp.Focused.Peek(), layout.Row) })
		keys.Handle(keys.SplitDown, func() { st.split(sp.Focused.Peek(), layout.Col) })
	})
	ui.Show(st.multi, func() { keys.Handle(keys.SplitClose, func() { sp.Close(sp.Focused.Peek()) }) })

	el.Children(func() {
		ui.For(func() []item {
			var out []item
			if st.single.Get() {
				l := sp.FocusedLeaf()
				return []item{{l.ID, l.Content}}
			}
			for _, l := range layout.Leaves(sp.Root.Get()) {
				out = append(out, item{l.ID, l.Content})
			}
			return out
		}, func(it item) item { return it }, st.leaf)
		ui.For(func() []string {
			var ids []string
			for _, h := range st.places.Get().handles {
				ids = append(ids, h.branch.ID)
			}
			return ids
		}, func(id string) string { return id }, st.handle)
	})
}

// canSplit reports whether the pane has the room to split along dir, and
// the tree the room for one more.
func (st *stage) canSplit(id string, dir layout.Dir) bool {
	if st.single.Get() || layout.CountLeaves(st.sp.Root.Get()) >= layout.MaxPanes {
		return false
	}
	r := st.places.Get().leaves[id].r
	if dir == layout.Row {
		return r.w == 0 || r.w >= layout.MinPaneWidth*2
	}
	return r.h == 0 || r.h >= layout.MinPaneHeight*2
}

func (st *stage) split(id string, dir layout.Dir) {
	if st.canSplit(id, dir) {
		st.sp.Split(id, dir, layout.SplitOpts{})
	}
}

// at binds a box to the place of the leaf or line of id.
func at(r func() rect) s.Attr {
	return s.Of(s.Left(func() s.Length { return s.Px(r().x) }), s.Top(func() s.Length { return s.Px(r().y) }),
		s.Width(func() s.Length { return s.Px(r().w) }), s.Height(func() s.Length { return s.Px(r().h) }))
}

// handle is the line between a branch's sides, which a drag moves.
func (st *stage) handle(id string) {
	find := func(ps places) handlePlace {
		for _, h := range ps.handles {
			if h.branch.ID == id {
				return h
			}
		}
		return handlePlace{branch: &layout.Node{}}
	}
	row := find(st.places.Peek()).branch.Dir == layout.Row
	// ratioAt is the branch's ratio once its line moved by offset, each side
	// keeping its least.
	ratioAt := func(offset float32) float64 {
		b := find(st.places.Peek()).branch
		box := st.branchBox(b)
		total, minA, minB := box.h-1, layout.MinSize(b.A).Height, layout.MinSize(b.B).Height
		if row {
			total, minA, minB = box.w-1, layout.MinSize(b.A).Width, layout.MinSize(b.B).Width
		}
		if total <= 0 {
			return b.Ratio
		}
		return layout.ClampRatioIn(b.Ratio+float64(offset/total), minA, minB, float64(total))
	}
	label := "调整上下分屏比例"
	if row {
		label = "调整左右分屏比例"
	}
	ui.Box().Style(cell, at(func() rect { return find(st.places.Get()).r })).Children(func() {
		panes.Handle(row, label, func(offset float32) {
			live := map[string]float64{id: ratioAt(offset)}
			st.live.Set(live)
		}, func(offset float32) {
			st.sp.SetRatio(id, ratioAt(offset))
			st.live.Set(nil)
		}).Style(s.Grow(1))
	})
}

// branchBox is the room of a branch: its sides and the line between them.
func (st *stage) branchBox(b *layout.Node) rect {
	ps := st.places.Peek()
	var r rect
	for i, l := range layout.Leaves(b) {
		lr := ps.leaves[l.ID].r
		if i == 0 {
			r = lr
			continue
		}
		x2, y2 := max(r.x+r.w, lr.x+lr.w), max(r.y+r.h, lr.y+lr.h)
		r.x, r.y = min(r.x, lr.x), min(r.y, lr.y)
		r.w, r.h = x2-r.x, y2-r.y
	}
	return r
}

// leaf is a pane of the split: a session, or the draft of a new one, which
// a press focuses, and on which a session's row dropped splits it, or shows
// in it.
func (st *stage) leaf(it item) {
	sp, id := st.sp, it.id
	lp := func() leafPlace { return st.places.Get().leaves[id] }
	pane := &Pane{
		ID: id, Multi: st.multi.Get, Single: st.single.Get,
		CanSplitRight: func() bool { return st.canSplit(id, layout.Row) },
		CanSplitDown:  func() bool { return st.canSplit(id, layout.Col) },
		CanClose:      st.multi.Get,
		Top:           func() bool { return lp().top },
		TopLeft:       func() bool { p := lp(); return p.top && p.left },
		TopRight:      func() bool { p := lp(); return p.top && p.right },
		Width:         func() float32 { return lp().r.w },
		Focused:       func() bool { return sp.PaneFocused(id) },
		SplitRight:    func() { st.split(id, layout.Row) },
		SplitDown:     func() { st.split(id, layout.Col) },
		Close:         func() { sp.Close(id) },
	}
	zone := ui.NewSignal(layout.Zone(""))
	box := ui.Row().Style(leafBox, at(func() rect { return lp().r })).Label("分屏窗格")
	zoneAt := func(p ui.Point) layout.Zone {
		x, y, _ := box.WindowToLocal(p.X, p.Y)
		r := lp().r
		return layout.DropZoneAt(layout.Rect{Width: float64(r.w), Height: float64(r.h)}, float64(x), float64(y), pane.CanSplitRight(), pane.CanSplitDown())
	}
	box.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && st.multi.Peek() {
			sp.Focus(id)
		}
	}).OnDragMove(func(_ dnd.Session, p ui.Point) { zone.Set(zoneAt(p)) }).
		OnDragOver(func(_ dnd.Session, in bool) {
			if !in {
				zone.Set("")
			}
		}).
		OnDrop(func(v dnd.Session, p ui.Point) {
			z := zone.Peek()
			zone.Set("")
			if z == "" {
				z = zoneAt(p)
			}
			content := layout.SessionContent(v.Key)
			switch z {
			case layout.ZoneCenter:
				sp.Replace(id, content)
			case layout.ZoneLeft, layout.ZoneRight:
				sp.Split(id, layout.Row, layout.SplitOpts{Content: content, Before: z == layout.ZoneLeft})
			default:
				sp.Split(id, layout.Col, layout.SplitOpts{Content: content, Before: z == layout.ZoneTop})
			}
		})
	ui.Watch(box.FocusWithin, func(in, _ bool) {
		if in && st.multi.Peek() {
			sp.Focus(id)
		}
	})
	box.Children(func() {
		ui.Column().Style(page).Children(func() {
			if it.content.Kind == layout.KindSession {
				st.session(it.content.SessionKey(), pane)
			} else {
				st.hooks.NewSession(it.content.Hints, pane, func(key state.SessionKey) { sp.Replace(id, layout.SessionContent(key)) })
			}
		})
		ui.Box().Style(accent).Hidden(func() bool { return !st.multi.Get() || sp.Focused.Get() != id })
		ui.Box().Style(dropBox, s.Dynamic(func() s.Attr { return dropZones[zone.Get()] })).Hidden(func() bool { return zone.Get() == "" })
	})
}

// dropZones are where the zone a session would go to shows: half the pane
// at a side, or all of it.
var dropZones = map[layout.Zone]s.Attr{
	"":                s.Of(s.Top(4), s.Right(4), s.Bottom(4), s.Left(4)),
	layout.ZoneCenter: s.Of(s.Top(4), s.Right(4), s.Bottom(4), s.Left(4)),
	layout.ZoneLeft:   s.Of(s.Top(4), s.Bottom(4), s.Left(4), s.Width(s.Percent(50)), s.Margin(0, 4, 0, 0)),
	layout.ZoneRight:  s.Of(s.Top(4), s.Bottom(4), s.Right(4), s.Width(s.Percent(50)), s.Margin(0, 0, 0, 4)),
	layout.ZoneTop:    s.Of(s.Top(4), s.Left(4), s.Right(4), s.Height(s.Percent(50)), s.Margin(0, 0, 4, 0)),
	layout.ZoneBottom: s.Of(s.Bottom(4), s.Left(4), s.Right(4), s.Height(s.Percent(50)), s.Margin(4, 0, 0, 0)),
}

// Menu is the menu of a pane's header (SplitPaneMenu): split it right or
// down, or close it. A stage showing one pane whatever it holds has none.
func Menu(pane *Pane) {
	ui.Show(func() bool { return !pane.Single() }, func() {
		ui.Button("").Label("分屏与面板").Tooltip("分屏与面板").Style(menuButton).PopoverMenuButton(func(m *ui.Menu) {
			panes.MenuItem(m, icon.Columns2, "向右分屏", keys.SplitRight).Disabled(!pane.CanSplitRight()).OnClick(pane.SplitRight)
			panes.MenuItem(m, icon.Rows2, "向下分屏", keys.SplitDown).Disabled(!pane.CanSplitDown()).OnClick(pane.SplitDown)
			m.Separator()
			panes.MenuItem(m, icon.X, "关闭面板", keys.SplitClose).Disabled(!pane.CanClose()).OnClick(pane.Close)
		}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).Children(func() { icon.Of(icon.Ellipsis, 16) })
	})
}

// Keep keeps the split in step with the model while the window lasts: the
// panes of a session or a node deleted go, and the whole split as the model
// resets. Call it once, outside what signing out takes down.
func Keep(m *state.App, act state.Actions) {
	sp := layout.UseSplit()
	stopEvents := act.OnNodeEvent(func(node string, ev *nodev1.Event) {
		if r := ev.GetSessionRemoved(); r != nil {
			sp.ForgetSession(node, r.GetName())
		}
	})
	stopReloads := act.OnNodeReloaded(func(node string, gone bool) {
		if gone {
			sp.ForgetNode(node)
		}
	})
	ui.OnCleanup(func() {
		stopEvents()
		stopReloads()
	})
	epoch := m.Epoch.Peek()
	ui.Watch(m.Epoch.Get, func(e, _ int) {
		if e != epoch {
			epoch = e
			sp.Reset()
		}
	})
}
