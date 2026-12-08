package stage

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// tabsKey and dismissedKey are where the web keeps the phone's session
	// tabs and those closed by hand, for the browser tab (sessionStorage).
	tabsKey      = "trizano:mobile-session-tabs"
	dismissedKey = "trizano:mobile-session-tabs:dismissed"
	// maxTabs is how many tabs the strip keeps: as many as a thumb finds
	// again by place.
	maxTabs = 8
)

// tabRef is a tab as the web stores it.
type tabRef struct {
	NodeID      string `json:"nodeId"`
	SessionName string `json:"sessionName"`
}

func (t tabRef) key() string { return t.NodeID + "/" + t.SessionName }

func readJSON[T any](st *store.Store, key string) T {
	var v T
	if text, ok := st.Session.Get(key); ok {
		// What another version or a full disk left is read as nothing.
		_ = json.Unmarshal([]byte(text), &v)
	}
	return v
}

func writeJSON(st *store.Store, key string, v any) {
	text, _ := json.Marshal(v)
	st.Session.Set(key, string(text))
}

// visited is the tabs once current is shown with its family (its parent,
// itself and its children, in that order): the tabs there stay where they
// are and the new ones go after them, but for relatives closed by hand.
// Past maxTabs the oldest go, never current.
func visited(tabs, family []tabRef, current tabRef, dismissed []string) []tabRef {
	held := map[string]bool{}
	for _, t := range tabs {
		held[t.key()] = true
	}
	next := slices.Clone(tabs)
	for _, t := range family {
		if k := t.key(); !held[k] && (k == current.key() || !slices.Contains(dismissed, k)) {
			held[k] = true
			next = append(next, t)
		}
	}
	for len(next) > maxTabs {
		i := slices.IndexFunc(next, func(t tabRef) bool { return t.key() != current.key() })
		next = slices.Delete(next, i, i+1)
	}
	return next
}

var (
	// The strip: h-12, .glass-surface (whose blur MyGo does not draw).
	strip    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(48), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(theme.Glass))
	stripRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(0), s.Padding(0, 10), s.Overflow(s.ScrollX))
	// A tab: h-9, rounded-full, text-xs; the current one on the card, faintly
	// ringed with the primary.
	tabPill      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.NoShrink(true), s.Radius(999), s.BorderWidth(1), theme.TextXS)
	tabCurrent   = s.Of(s.BorderColor(s.Palette.Accent.Alpha(0.25)), s.Background(theme.Card), s.Padding(0, 2, 0, 12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Color: theme.ShadowXS}))
	tabOther     = s.Of(s.BorderColor(s.Transparent), s.Background(s.Palette.SurfaceHover.Alpha(0.6)), s.Padding(0, 12), s.TextColor(s.Palette.TextMuted))
	tabLink      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(s.Fill), s.MaxWidth(160), s.Gap(6), s.Cursor(s.CursorPointer))
	tabRelation  = s.Of(s.FontSize(10), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
	tabDot       = s.Of(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true))
	tabCloseLook = s.Of(theme.Ghost, s.Padding(0), s.Width(32), s.Height(32), s.NoShrink(true), s.Margin(0, 0, 0, 6), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.Divider),
		s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	clearOthers = s.Of(theme.Ghost, s.FontWeight(s.Regular), s.Height(36), s.NoShrink(true), s.Padding(0, 12), s.Justify(s.Center), theme.TextXS, s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
)

// pulse is the dot of a running session fading in and out (.status-pulse).
var pulse = []ui.Keyframe{{Value: 1}, {At: 800 * time.Millisecond, Value: 1}, {At: time.Second, Value: 0.5}, {At: 1800 * time.Millisecond, Value: 0.5}, {At: 2 * time.Second, Value: 1}}

// tab is a tab shown: where it goes, and its session.
type tab struct {
	ref tabRef
	se  *state.Session
}

// tabs is the phone's strip of session tabs over a conversation
// (MobileSessionTabs): the sessions shown lately with the current one's
// parent and children, each where it first came, so that switching keeps
// the thumb's memory of where a tab is.
func tabs(m *state.App, key state.SessionKey, se *state.Session) {
	c, st, n := ui.Current(), store.Use(), nav.Use()
	current := tabRef{key.Node, se.Info.Peek().GetName()}
	// The current session in tree order with its parent and its children,
	// from any machine.
	family := ui.NewMemoFunc(func() []tabRef {
		info := se.Info.Get()
		var out []tabRef
		if p := info.GetParent(); p.GetSession() != "" {
			out = append(out, tabRef{cmp(p.GetNodeId(), key.Node), p.GetSession()})
		}
		out = append(out, current)
		for _, nd := range m.Nodes.Get() {
			for _, other := range nd.Sessions.Get() {
				o := other.Info.Get()
				if o.GetArchiveTime() == nil && o.GetParent().GetSession() == current.SessionName && cmp(o.GetParent().GetNodeId(), nd.ID) == key.Node {
					out = append(out, tabRef{nd.ID, o.GetName()})
				}
			}
		}
		return out
	}, slices.Equal)
	// Showing a session brings back its tab, even one closed before.
	visit := func(held []tabRef) []tabRef {
		dismissed := readJSON[[]string](st, dismissedKey)
		if i := slices.Index(dismissed, current.key()); i >= 0 {
			dismissed = slices.Delete(dismissed, i, i+1)
			writeJSON(st, dismissedKey, dismissed)
		}
		return visited(held, family.Peek(), current, dismissed)
	}
	recent := ui.NewSignalFunc(readJSON[[]tabRef](st, tabsKey), slices.Equal)
	// What the tabs hold is written at once: a tab closed into another
	// session hands the strip over to that session's.
	setRecent := func(v []tabRef) {
		recent.Set(v)
		writeJSON(st, tabsKey, v)
	}
	ui.Watch(func() string {
		var keys []string
		for _, t := range family.Get() {
			keys = append(keys, t.key())
		}
		return strings.Join(keys, "\n")
	}, func(string, string) { setRecent(visit(recent.Peek())) })
	shown := ui.NewMemoFunc(func() []tab {
		var out []tab
		for _, ref := range recent.Get() {
			if other := m.Session(state.KeyOf(ref.NodeID, ref.SessionName)); other != nil && other.Info.Get().GetArchiveTime() == nil {
				out = append(out, tab{ref, other})
			}
		}
		return out
	}, slices.Equal)
	closeTabs := func(keys []string) {
		dismissed := readJSON[[]string](st, dismissedKey)
		for _, k := range keys {
			if !slices.Contains(dismissed, k) {
				dismissed = append(dismissed, k)
			}
		}
		writeJSON(st, dismissedKey, dismissed)
		setRecent(slices.DeleteFunc(slices.Clone(recent.Peek()), func(t tabRef) bool { return slices.Contains(keys, t.key()) }))
	}
	// The current tab closes into its right-hand neighbour, or its
	// left-hand one at the end.
	closeCurrent := func() {
		ts := shown.Peek()
		i := slices.IndexFunc(ts, func(t tab) bool { return t.ref == current })
		next := ts[max(0, i-1)].ref
		if i+1 < len(ts) {
			next = ts[i+1].ref
		}
		closeTabs([]string{current.key()})
		n.Go(nav.SessionOf(state.KeyOf(next.NodeID, next.SessionName)))
	}
	ui.Show(func() bool { return len(shown.Get()) >= 2 && c.Size().Get().Width < panes.PhoneMax }, func() {
		ui.Row().Style(strip).Role(ui.RoleNavigation).Label("近期与关联会话").Children(func() {
			ui.Row().Style(stripRow).Scrollbars(false).Children(func() {
				ui.For(shown, func(t tab) tabRef { return t.ref }, func(t tab) {
					el := tabView(t, current, family, closeCurrent, n)
					if t.ref == current {
						// An archived session shows without a tab of its own.
						el.ScrollIntoView(ui.ScrollIntoViewOptions{})
					}
				})
			})
			ui.Show(func() bool { return len(shown.Get()) >= 3 }, func() {
				ui.Button("清空其他").Style(clearOthers).OnClick(func() {
					var keys []string
					for _, t := range shown.Peek() {
						if t.ref != current {
							keys = append(keys, t.ref.key())
						}
					}
					closeTabs(keys)
				})
			})
		})
	})
}

// cmp is a, or b when a is "".
func cmp(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// tabView is a tab: only the current one closes, set apart from its title,
// so that a tap on another always goes to it.
func tabView(t tab, current tabRef, family *ui.Memo[[]tabRef], closeCurrent func(), n *nav.Nav) ui.Element {
	active := t.ref == current
	info := func() *nodev1.Session { return t.se.Info.Get() }
	relation := func() string {
		f := family.Get()
		switch {
		case len(f) > 0 && t.ref == f[0] && f[0] != current:
			return "父"
		case !active && slices.Contains(f, t.ref):
			return "子"
		}
		return ""
	}
	look := tabOther
	if active {
		look = tabCurrent
	}
	return ui.Row().Style(tabPill, look).Children(func() {
		ui.Row().Style(tabLink).Role(ui.RoleLink).Label(func() string { return info().GetTitle() }).
			OnClick(func() { n.Go(nav.SessionOf(state.KeyOf(t.ref.NodeID, t.ref.SessionName))) }).Children(func() {
			// A session keeps its agent.
			icon.Agent(t.se.Info.Peek().GetAgent(), 14)
			ui.Text(relation).Style(tabRelation).Hidden(func() bool { return relation() == "" })
			ui.Text(func() string { return info().GetTitle() }).Style(s.SingleLine(true), s.MinWidth(0))
			ui.DynamicOn(func() uint8 {
				switch {
				case info().GetAttention():
					return 1
				case info().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING:
					return 2
				}
				return 0
			}, func(dot uint8) {
				switch dot {
				case 1:
					ui.Box().Style(tabDot, s.Background(s.Palette.Warning))
				case 2:
					ui.Box().Style(tabDot, s.Background(theme.Clay), ui.LiveOpacity(ui.Keyframes(pulse, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})))
				}
			})
		})
		if active {
			ui.Button("").Label(func() string { return "关闭标签 " + info().GetTitle() }).Style(tabCloseLook).OnClick(closeCurrent).Children(func() { icon.Of(icon.X, 14) })
		}
	})
}
