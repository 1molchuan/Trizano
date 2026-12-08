// Package sidebar lists the sessions of every node, and goes to the one clicked.
package sidebar

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// tick is how often relative times are recomputed; they are in whole minutes,
// so half a minute keeps them within half a unit of the truth.
const tick = 30 * time.Second

// dimOpacity fades the rows of a node that is offline, and the marks of
// sessions with nothing to tell, yet keeps them readable: opacity-55.
const dimOpacity = 0.55

// The room between the web's sections: gap-3 between nodes, and mb-1.5
// below a workspace's sessions.
const nodeGap, workspaceGap = 12, 6

// row is one line of the list. It is comparable and holds the identity of what
// it shows, so a list keyed by it keeps the lines of what did not come or go.
type row struct {
	kind    kind
	node    *state.Node
	ws      *nodev1.Workspace // set for workspace and session rows
	session *state.Session    // set for session rows
	// top is the room above the row: the gap after the section before it.
	top float32
}

type kind uint8

const (
	nodeRow kind = iota
	workspaceRow
	sessionRow
)

var (
	list = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(2, 0, 8, 0))
	// Each row keeps px-2 from the sidebar's edges; its own content is inset
	// by --sidebar-row-content-inset, 10.
	rowBox   = s.Of(s.Padding(0, 8))
	nodeHead = s.Of(s.Height(28), s.Gap(4), s.Padding(0, 10), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	wsHead   = s.Of(s.Height(32), s.Gap(8), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.FontSize(13))
	sessLine = s.Of(s.Height(32), s.Gap(8), s.Padding(0, 8, 0, 10), s.Radius(theme.RadiusLG), s.FontSize(13), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	current = s.Of(sessLine, s.Background(theme.SidebarSelected), s.Hover(s.Background(theme.SidebarSelected)))
	one     = s.Of(s.SingleLine(true), s.MinWidth(0))
	grow    = s.Of(one, s.Grow(1))
	small   = s.Of(theme.TextXS, s.NoShrink(true))
	// The mark's box, size-4, holds the dot of a state on its corner, ringed
	// in the sidebar's color.
	mark      = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
	markDot   = s.Of(s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(2), s.BorderColor(theme.Sidebar), s.Position(s.Absolute), s.Right(-4), s.Bottom(-4))
	toneMuted = s.TextColor(s.Palette.TextMuted)
	toneText  = s.TextColor(s.Palette.Text)
	toneTold  = s.Of(toneText, s.FontWeight(s.Medium))
)

// View makes the sidebar.
func View(m *state.App, act state.Actions) {
	c := ui.Current()
	now := ui.NewSignal(time.Now())
	var again func()
	again = func() {
		now.Set(time.Now())
		c.After(tick, again)
	}
	c.After(tick, again)
	rows := ui.NewMemoFunc(func() []row { return rowsOf(m) }, slices.Equal[[]row])
	nv := nav.Use()
	isOpen := ui.NewSelector(ui.NewMemo(func() state.SessionKey { return nv.Current().Key() }))
	ui.List(rows, func(r row) row { return r }, func(r row, _ ui.ListRow) {
		ui.Column().Style(s.Padding(r.top, 0, 0, 0)).Children(func() {
			switch r.kind {
			case nodeRow:
				nodeLine(r)
			case workspaceRow:
				workspaceLine(r)
			case sessionRow:
				sessionLine(r, nv, now, isOpen)
			}
		})
	}).Label("会话").EstimatedRowHeight(32).RowStyle(rowBox).Style(list)
}

// rowsOf flattens the nodes into rows: a node, then each workspace that has
// listed sessions, then those sessions, newest first.
func rowsOf(m *state.App) []row {
	var out []row
	for i, n := range m.Nodes.Get() {
		r := row{kind: nodeRow, node: n}
		if i > 0 {
			r.top = workspaceGap + nodeGap
		}
		out = append(out, r)
		var listed []*state.Session
		for _, se := range n.Sessions.Get() {
			if info := se.Info.Get(); info.ArchiveTime == nil && info.Parent == nil {
				listed = append(listed, se)
			}
		}
		slices.SortStableFunc(listed, func(a, b *state.Session) int {
			return cmp.Compare(b.Info.Get().UpdateTime.AsTime().UnixNano(), a.Info.Get().UpdateTime.AsTime().UnixNano())
		})
		workspaces := slices.Clone(n.Workspaces.Get())
		slices.SortStableFunc(workspaces, func(a, b *nodev1.Workspace) int {
			return cmp.Compare(a.CreateTime.AsTime().UnixNano(), b.CreateTime.AsTime().UnixNano())
		})
		first := true
		for _, w := range workspaces {
			start := len(out)
			r := row{kind: workspaceRow, node: n, ws: w}
			if !first {
				r.top = workspaceGap
			}
			out = append(out, r)
			for _, se := range listed {
				if se.Info.Get().Workspace == w.Name {
					out = append(out, row{kind: sessionRow, node: n, ws: w, session: se})
				}
			}
			if len(out) == start+1 {
				out = out[:start]
				continue
			}
			first = false
		}
	}
	return out
}

func online(n *state.Node) bool { return n.Info.Get().State == hubv1.NodeState_NODE_STATE_ONLINE }

// nodeLine is a node's head: its title, faded while offline, and whether it
// connects or is offline.
func nodeLine(r row) {
	n := r.node
	offline := func() bool { return n.Info.Get().State == hubv1.NodeState_NODE_STATE_OFFLINE }
	ui.Row().Style(nodeHead).Children(func() {
		ui.Text(func() string { return n.Info.Get().Title }).Style(one, s.Opacity(func() float32 {
			if offline() {
				return 0.6
			}
			return 1
		}))
		ui.Spacer()
		ui.Show(func() bool { return n.Info.Get().State == hubv1.NodeState_NODE_STATE_CONNECTING }, func() {
			icon.Spinner(12, "连接中")
		})
		ui.Text("离线").Style(s.Opacity(0.7), s.NoShrink(true)).Hidden(func() bool { return !offline() })
	})
}

// workspaceLine is a workspace's head: its folder, open, and its title.
func workspaceLine(r row) {
	n := r.node
	ui.Row().Style(wsHead).Children(func() {
		ui.Box().Style(mark, toneMuted).Children(func() { icon.Of(icon.FolderOpen, 14) })
		ui.Text(r.ws.Title).Style(grow, s.TextColor(func() s.Color {
			if online(n) {
				return s.Palette.Text.Alpha(0.8)
			}
			return s.Palette.TextMuted
		}))
	})
}

// sessionLine is a session: the agent's mark with the dot of work going on,
// the title, and what it waits on or how long ago it changed.
func sessionLine(r row, nv *nav.Nav, now *ui.Signal[time.Time], isOpen *ui.Selector[state.SessionKey]) {
	se, n := r.session, r.node
	status := func() theme.Status { return StatusOf(se.Info.Get()) }
	// told is a state said in words at the end of the row; the others show
	// as the dot.
	told := func() bool { st := status(); return st != 0 && st != theme.Working && online(n) }
	quiet := func() bool { return online(n) && status() == 0 && !isOpen.Is(se.Key) }
	ui.Row().Group().Style(s.Dynamic(func() s.Attr {
		if isOpen.Is(se.Key) {
			return current
		}
		return sessLine
	}), s.Opacity(func() float32 {
		if !online(n) {
			return dimOpacity
		}
		return 1
	})).OnClick(func() { nv.Go(nav.SessionOf(se.Key)) }).Children(func() {
		ui.Box().Style(mark, s.Opacity(func() float32 {
			if quiet() {
				return dimOpacity
			}
			return 1
		}), s.GroupHover(s.Opacity(1))).Children(func() {
			icon.Agent(se.Info.Get().Agent, 16)
			ui.Show(func() bool { return online(n) && status() == theme.Working }, func() {
				Dot(theme.Working).Style(markDot)
			})
		})
		ui.Text(func() string { return Title(se.Info.Get()) }).Style(grow, s.Dynamic(func() s.Attr {
			switch {
			case !online(n) || quiet():
				return toneMuted
			case told():
				return toneTold
			}
			return toneText
		}))
		ui.Text(func() string {
			if told() {
				return theme.Statuses[status()].Label
			}
			return Ago(se.Info.Get().UpdateTime.AsTime(), now.Get())
		}).Style(small, s.Dynamic(func() s.Attr {
			if told() {
				return s.Of(s.FontWeight(s.Medium), s.TextColor(theme.Statuses[status()].Text))
			}
			return toneMuted
		}))
	})
}

// pulse is the fade of the dot of work going on, as status-pulse: held, then
// at half, over two seconds.
var pulse = []ui.Keyframe{{Value: 1}, {At: 800 * time.Millisecond, Value: 1}, {At: time.Second, Value: 0.5}, {At: 1800 * time.Millisecond, Value: 0.5}, {At: 2 * time.Second, Value: 1}}

// Dot is the dot of a state, which pulses as work goes on.
func Dot(st theme.Status) ui.Element {
	dot := ui.Box().Style(theme.Dot, s.Background(theme.Statuses[st].Dot))
	if theme.Statuses[st].Pulse {
		dot.Style(ui.LiveOpacity(ui.Keyframes(pulse, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})))
	}
	return dot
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
