package panes

import (
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"github.com/1molchuan/trizano/native/state"
)

const (
	// floatWidth is the most a column floating over the chat takes, and
	// floatShare the share of the room: w-[min(480px,70%)].
	floatWidth = 480
	floatShare = 70
	// launcherMin is the least the docked launcher takes.
	launcherMin = 360
	// foldFrom and foldTo are the window widths at which panes fold the
	// sidebar away while they show: a laptop's.
	foldFrom, foldTo = 1024, 1360
	// unfoldWait is how long the sidebar waits to come back as panes go,
	// for those of the conversation switched to.
	unfoldWait = 300 * time.Millisecond
)

var (
	backdrop  = s.Of(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.ZIndex(20))
	floatBox  = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.ZIndex(30), s.Background(s.Palette.Background))
	floatSide = s.Of(s.Width(s.Percent(floatShare)), s.MaxWidth(floatWidth), s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.Divider), theme.ShadowPanel)
	floatFull = s.Of(s.Left(0))
	docked    = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Background(s.Palette.Background))
	liftedBox = s.Of(s.Left(0), s.ZIndex(30))
	slot      = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.NoShrink(true))
	sheetLook = s.Of(s.Width(s.Fill), s.Background(s.Palette.Background))
	dockedBox = s.Of(s.NoShrink(true), s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.Divider))
)

// Sidebar is the window's sidebar, which the shell owns.
type Sidebar struct {
	// Away reports whether the sidebar is out of sight: a phone's drawer, or
	// folded away in a wide window.
	Away func() bool
	// Open reports whether a wide window shows it; Fold folds it away, or
	// brings it back, for now only: the choice kept stays as it was.
	Open func() bool
	Fold func(open bool)
	// Trigger makes the sidebar's toggle (SidebarTrigger).
	Trigger func()
	// Drawer opens or closes a phone's drawer of it.
	Drawer func(open bool)
}

// Hooks are what the panes ask of the packages they do not import.
type Hooks struct {
	Sidebar Sidebar
	// Pill shows a session's state, as the chat's header does.
	Pill func(se *state.Session)
	// OpenURL opens a URL typed in the launcher in the browser pane.
	OpenURL func(p Props, url string)
	// Servers follows the dev servers listening on the session's node, as the
	// launcher lists them (useListeningPorts, sortListeningPorts); it is
	// called as the launcher is made, and the list lasts as the launcher
	// does. OpenServer opens one in the browser pane. Without Servers the
	// launcher offers none.
	Servers    func(p Props) func() []Server
	OpenServer func(p Props, srv Server)
	// Knowledge follows the project knowledge of the session's workspace as
	// the launcher's card counts it (useKnowledge); it is called as the
	// launcher is made, loads the knowledge, and keeps it in step while the
	// launcher lasts. Without it the card has no badge.
	Knowledge func(p Props) func() KnowledgeCounts
}

// KnowledgeCounts is what the launcher tells of a workspace's knowledge: the
// notes, the todos not done and the plans, once it is loaded.
type KnowledgeCounts struct {
	Loaded                  bool
	Notes, OpenTodos, Plans int
}

// Place is where the session of the panes shows: its pane of the split
// ("" for none), and whether that pane touches the window's top-left
// corner.
type Place struct {
	PaneID string
	// Top, Left and Right say whether the pane touches the window's top
	// edge, and its left and right edges.
	Top, Left, Right func() bool
}

// area is the panes of one session beside its chat.
type area struct {
	p     Props
	hooks Hooks
	place Place
	ps    *layout.Panes
	// width is the room for the chat and the panes together.
	width func() float32
	// drag is the columns' widths while a handle is dragged, nil otherwise.
	drag *ui.Signal[[]float64]
}

func (a *area) lay() layout.PaneLayout { return a.ps.Layout(a.p.Scope) }

func (a *area) props(place *Placement) Props {
	p := a.p
	p.Place = place
	return p
}

// shape is what the area shows.
type shape uint8

const (
	none shape = iota
	launcherDocked
	launcherFloating
	columns
	floating
	sheet
)

// Area makes the panes of p's session beside its chat, inside main, the
// row holding the chat: docked columns after the chat, and what floats
// over it. width is main's width, 0 until it is laid out: nothing shows
// before, so that a pane never mounts in the wrong place first.
func Area(p Props, width func() float32, place Place, hooks Hooks) {
	c := ui.Current()
	a := &area{p: p, hooks: hooks, place: place, ps: Use(), width: width, drag: ui.NewSignalFunc[[]float64](nil, nil)}
	ps, scope := a.ps, p.Scope
	phone := phoneOf()
	measured := func() bool { return width() > 0 }
	mode := ui.NewMemo(func() layout.Mode {
		switch {
		case phone():
			return layout.ModeSheet
		case layout.Docks(max(1, len(a.lay().Columns)), float64(width())):
			return layout.ModeColumns
		}
		return layout.ModeOverlay
	})
	// Away, the panes stay open but off screen until the header's toggle,
	// a shortcut or a link brings them back.
	shown := ui.NewMemo(func() bool {
		v := ps.View(scope)
		return measured() && (len(a.lay().Columns) > 0 || !phone() && v.Launcher) && !v.Away
	})
	// A phone opens on the conversation: the sheet waits until a pane is
	// asked for on this page.
	ui.Watch(func() layout.Mode {
		if !measured() {
			return ""
		}
		return mode.Get()
	}, func(m, _ layout.Mode) {
		if m == "" {
			return
		}
		if m == layout.ModeSheet && !ps.HasView(scope) {
			ps.SetAway(scope, true)
		}
		ps.SetMode(scope, m)
	})
	// Esc restores a maximized pane, or sends the floating column or the
	// empty launcher away, in the focused pane of the split only.
	split := layout.UseSplit()
	ui.Show(func() bool {
		l, m := a.lay(), mode.Get()
		return shown.Get() && m != layout.ModeSheet && (l.Maximized != "" || m == layout.ModeOverlay || len(l.Columns) == 0 && ps.View(scope).Launcher)
	}, func() {
		overlay.Use(overlay.Pane, func() {
			if ps.Layout(scope).Maximized != "" {
				ps.Maximize(scope, "")
			} else {
				ps.SetAway(scope, true)
			}
		}, func() bool { return split.PaneFocused(place.PaneID) })
	})
	foldSidebar(c, scope, hooks.Sidebar, func() bool { return shown.Get() && mode.Get() != layout.ModeSheet }, phone)

	ui.DynamicOn(func() shape {
		switch {
		case !shown.Get():
			return none
		case len(a.lay().Columns) == 0 && mode.Get() == layout.ModeColumns:
			return launcherDocked
		case len(a.lay().Columns) == 0:
			return launcherFloating
		}
		return map[layout.Mode]shape{layout.ModeColumns: columns, layout.ModeOverlay: floating, layout.ModeSheet: sheet}[mode.Get()]
	}, func(sh shape) {
		switch sh {
		case launcherDocked:
			ui.Column().Style(dockedBox, s.Width(func() s.Length {
				w := float64(width())
				return s.Px(float32(max(launcherMin, min(math.Round(w*0.45), layout.ColumnRoom(1, w)))))
			})).Children(func() { a.emptyLauncher() })
		case launcherFloating:
			ui.Box().Style(backdrop).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress {
					ps.SetAway(scope, true)
				}
			})
			ui.Column().Style(floatBox, floatSide).Children(func() { a.emptyLauncher() })
		case columns:
			a.columns()
		case floating:
			a.floating()
		case sheet:
			a.sheet()
		}
	})
}

// columns are the docked columns, each with the line to drag on its left.
// A drag changes the columns' widths as it goes, the chat giving or taking
// the room; the layout keeps them once, as the drag ends. The columns'
// panes sit over the room their slots keep, so that a maximized one covers
// the chat from where it is and nothing in it starts over.
func (a *area) columns() {
	ps, scope := a.ps, a.p.Scope
	widths := ui.NewMemoFunc(func() []float64 {
		if d := a.drag.Get(); d != nil {
			return d
		}
		return layout.ColumnWidths(a.lay().Columns, float64(a.width()))
	}, slices.Equal)
	ids := ui.NewMemoFunc(func() []int {
		var ids []int
		for _, c := range a.lay().Columns {
			ids = append(ids, c.ID)
		}
		return ids
	}, slices.Equal)
	index := func(id int) int { _, i := columnOf(a.lay(), id); return i }
	canSplit := func() bool { return len(a.lay().Columns) == 2 || layout.Docks(2, float64(a.width())) }
	ui.For(ids, func(id int) int { return id }, func(id int) {
		ui.Row().Style(slot).Children(func() {
			drag := func(offset float32) []float64 {
				w := float64(a.width())
				return layout.DragColumn(layout.ColumnWidths(a.lay().Columns, w), index(id), float64(offset), layout.ColumnRoom(len(a.lay().Columns), w))
			}
			Handle(true, "调整窗格列宽", func(offset float32) { a.drag.Set(drag(offset)) }, func(offset float32) {
				ps.ResizeColumns(scope, drag(offset))
				a.drag.Set(nil)
			})
			ui.Box().Style(s.Width(func() s.Length {
				if i := index(id); i >= 0 {
					return s.Px(float32(widths.Get()[i]))
				}
				return s.Px(0)
			}))
		})
	})
	ui.For(ids, func(id int) int { return id }, func(id int) {
		cl := &column{a: a, id: id, canSplit: canSplit,
			launcher:   func() bool { return ps.View(scope).Launcher && index(id) == a.lay().LastColumn },
			areaToggle: func() bool { return index(id) == len(a.lay().Columns)-1 }}
		// Docked, the column sits over its slot: after every slot to its
		// right, and its handle.
		left := func() s.Length {
			ws, at := widths.Get(), index(id)
			x := float64(a.width())
			for _, w := range ws[max(0, at):] {
				x -= 1 + w
			}
			return s.Px(float32(x + 1))
		}
		ui.Column().Style(docked, s.Left(left), s.Width(func() s.Length {
			if i := index(id); i >= 0 {
				return s.Px(float32(widths.Get()[i]))
			}
			return s.Px(0)
		}), s.When(cl.lifted, liftedBox, s.Width(s.Fill))).Children(cl.view)
	})
}

// floating is one column over the chat, which a click beside it sends
// away; maximized, it covers the chat.
func (a *area) floating() {
	ps, scope := a.ps, a.p.Scope
	maximized := func() bool { return a.lay().Maximized != "" }
	ui.Show(func() bool { return !maximized() }, func() {
		ui.Box().Style(backdrop).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				ps.SetAway(scope, true)
			}
		})
	})
	ui.Column().Style(floatBox, s.When(func() bool { return !maximized() }, floatSide), s.When(maximized, floatFull)).Children(func() {
		ui.DynamicOn(func() int {
			l := a.lay()
			at := l.LastColumn
			if l.Maximized != "" {
				at = layout.ColumnOf(l, l.Maximized)
			}
			return l.Columns[at].ID
		}, func(id int) {
			cl := &column{a: a, id: id, canSplit: func() bool { return false },
				launcher: func() bool { return ps.View(scope).Launcher }, areaToggle: func() bool { return true }}
			cl.view()
		})
	})
}

// sheet is a phone's: one pane, full screen, over the conversation.
func (a *area) sheet() {
	ps, scope := a.ps, a.p.Scope
	back := func() { ps.SetAway(scope, true) }
	Drawer(Right, "窗格", sheetLook, back, func() {
		ui.DynamicOn(func() layout.Kind { return ps.CurrentPane(scope) }, func(k layout.Kind) {
			Panes[k].View(a.props(newPlacement(true, back, func() bool { return true })))
		})
	})
}

// emptyLauncher is the launcher of a session with no panes: its tab, the
// toggle, and the launcher.
func (a *area) emptyLauncher() {
	ps, scope := a.ps, a.p.Scope
	ui.Column().Style(columnBox).Children(func() {
		ui.Row().Style(header, titlebar.Inset(nil, a.place.Right, 6, 8)).Children(func() {
			titlebar.Handle(a.place.Top)
			ui.Row().Style(launcherTab).Children(func() {
				ui.Text("新标签页").Style(tabTitle).Role(ui.RoleTab)
				ui.Button("").Label("关闭新标签页").Style(tabClose).OnClick(func() { ps.SetAway(scope, true) }).Children(func() { icon.Of(icon.X, 12) })
			})
			ui.Spacer()
			AreaToggle(a.p, func() bool { return true })
		})
		launcher(a.p, a.hooks)
	})
}

// folds are the windows' sidebars folded away for the panes.
var folds = map[*ui.Context]*fold{}

// fold is a window's: the scopes whose panes show beside or over their
// chat, and whether the sidebar is folded for them rather than by the
// person, who unfolding it takes it back.
type fold struct {
	showing map[string]bool
	folded  bool
	unfold  func()
}

// foldSidebar folds the open sidebar away on a laptop while panes show
// (useFoldedSidebar), so that the chat and the panes both have room; the
// sidebar comes back as the last panes go, unless the person opened or
// closed it meanwhile.
func foldSidebar(c *ui.Context, scope string, sb Sidebar, on, phone func() bool) {
	f, ok := folds[c]
	if !ok {
		f = &fold{showing: map[string]bool{}, unfold: func() {}}
		folds[c] = f
	}
	ui.Watch(sb.Open, func(open, _ bool) {
		if open {
			f.folded = false
		}
	})
	ui.Watch(on, func(on, _ bool) {
		if !on || phone() {
			return
		}
		f.showing[scope] = true
		f.unfold()
		if w := c.Size().Peek().Width; sb.Open() && w >= foldFrom && w <= foldTo {
			f.folded = true
			sb.Fold(false)
		}
		ui.OnCleanup(func() {
			delete(f.showing, scope)
			// Another conversation's panes may show at once (a switch of
			// conversation): they keep it folded.
			f.unfold = c.After(unfoldWait, func() {
				if len(f.showing) > 0 || !f.folded {
					return
				}
				f.folded = false
				sb.Fold(true)
			})
		})
	})
}
