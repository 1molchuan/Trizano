// Package sidebar lists the sessions of every node, and opens the one clicked.
package sidebar

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// tick is how often relative times are recomputed; they are in whole minutes,
// so half a minute keeps them within half a unit of the truth.
const tick = 30 * time.Second

// offlineOpacity dims the rows of a node that is offline, yet keeps them readable.
const offlineOpacity = 0.45

// row is one line of the list. It is comparable and holds the identity of what
// it shows, so a list keyed by it keeps the lines of what did not come or go.
type row struct {
	kind    kind
	node    *state.Node
	ws      *nodev1.Workspace // set for workspace and session rows
	session *state.Session    // set for session rows
}

type kind uint8

const (
	nodeRow kind = iota
	workspaceRow
	sessionRow
)

var (
	// 44 DIPs is the least a finger hits reliably; session rows are taller
	// than that, node and workspace titles are padded up to it.
	line    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Padding(0, 12), s.MinHeight(44))
	session = s.Of(line, s.Padding(8, 12), s.Hover(s.Background(s.Palette.SurfaceHover)))
	current = s.Of(session, s.Background(s.Palette.SurfacePressed))
	title   = s.Of(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
	small   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	body    = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	// The marker's box is as wide as a spinner, so titles line up whether or
	// not a row shows one.
	marker = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
	dot    = s.Of(s.Width(9), s.Height(9), s.Radius(5))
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
	isOpen := ui.NewSelector(m.Open)
	ui.List(rows, func(r row) row { return r }, func(r row, _ ui.ListRow) {
		switch r.kind {
		case nodeRow:
			nodeLine(r)
		case workspaceRow:
			workspaceLine(r)
		case sessionRow:
			sessionLine(r, act, now, isOpen)
		}
	}).Label("会话").EstimatedRowHeight(52).Style(s.Grow(1), s.MinHeight(0))
}

// rowsOf flattens the nodes into rows: a node, then each workspace that has
// listed sessions, then those sessions, newest first.
func rowsOf(m *state.App) []row {
	var out []row
	for _, n := range m.Nodes.Get() {
		out = append(out, row{kind: nodeRow, node: n})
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
		for _, w := range workspaces {
			start := len(out)
			out = append(out, row{kind: workspaceRow, node: n, ws: w})
			for _, se := range listed {
				if se.Info.Get().Workspace == w.Name {
					out = append(out, row{kind: sessionRow, node: n, ws: w, session: se})
				}
			}
			if len(out) == start+1 {
				out = out[:start]
			}
		}
	}
	return out
}

// dimmed fades a row while its node is offline.
func dimmed(n *state.Node) s.Attr {
	return s.Opacity(func() float32 {
		if n.Info.Get().State == hubv1.NodeState_NODE_STATE_OFFLINE {
			return offlineOpacity
		}
		return 1
	})
}

func nodeLine(r row) {
	n := r.node
	ui.Row().Style(line, s.Padding(8, 12, 0, 12), dimmed(n)).Children(func() {
		ui.Box().Style(marker).Children(func() {
			ui.Box().Style(dot, s.Dynamic(func() s.Attr {
				switch n.Info.Get().State {
				case hubv1.NodeState_NODE_STATE_ONLINE:
					return s.Background(s.Palette.Success)
				case hubv1.NodeState_NODE_STATE_CONNECTING:
					return s.Background(s.Palette.Warning)
				}
				return s.Background(s.Palette.TextMuted)
			}))
		})
		ui.Text(func() string { return n.Info.Get().Title }).Style(title)
		ui.Text(func() string {
			switch n.Info.Get().State {
			case hubv1.NodeState_NODE_STATE_CONNECTING:
				return "连接中…"
			case hubv1.NodeState_NODE_STATE_OFFLINE:
				return "离线"
			}
			return ""
		}).Style(small)
	})
}

func workspaceLine(r row) {
	ui.Row().Style(line, s.MinHeight(32), dimmed(r.node)).Children(func() {
		// Indented to the node's title, past the marker and the gap.
		ui.Text(r.ws.Title).Style(small, s.FontWeight(s.Semibold), s.Padding(0, 0, 0, 26))
	})
}

func sessionLine(r row, act state.Actions, now *ui.Signal[time.Time], isOpen *ui.Selector[state.SessionKey]) {
	se := r.session
	ui.Row().Style(s.Dynamic(func() s.Attr {
		if isOpen.Is(se.Key) {
			return current
		}
		return session
	}), dimmed(r.node)).OnClick(func() { act.Open(se.Key) }).Children(func() {
		ui.Box().Style(marker).Children(func() {
			ui.Show(func() bool { return se.Info.Get().State == nodev1.SessionState_SESSION_STATE_RUNNING }, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14))
			}, func() {
				ui.Box().Style(dot, s.Dynamic(func() s.Attr {
					if c, ok := Mark(se.Info.Get()); ok {
						return s.Background(c)
					}
					return s.Attr{}
				}))
			})
		})
		ui.Column().Style(body).Children(func() {
			ui.Text(func() string { return Title(se.Info.Get()) }).Style(s.SingleLine(true))
			ui.Text(func() string {
				info := se.Info.Get()
				return info.Agent + " · " + Ago(info.UpdateTime.AsTime(), now.Get())
			}).Style(small)
		})
	})
}

// Title is the title of a session, "新会话" while it has none.
func Title(info *nodev1.Session) string {
	if info.Title == "" {
		return "新会话"
	}
	return info.Title
}

// Mark is the color of the dot that tells a session failed or wants attention;
// ok is false for a session with neither.
func Mark(info *nodev1.Session) (c s.Color, ok bool) {
	switch {
	case info.State == nodev1.SessionState_SESSION_STATE_FAILED:
		return s.Palette.Danger, true
	case info.Attention:
		return s.Palette.Accent, true
	}
	return s.Color{}, false
}

// Ago says how long before now t was, in its largest whole unit.
func Ago(t, now time.Time) string {
	switch d := now.Sub(t); {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	default:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	}
}
