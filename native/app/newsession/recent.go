package newsession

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
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The strip: mt-9; its title mb-2 px-1 text-xs medium muted.
	stripBox   = s.Of(s.Margin(36, 0, 0, 0))
	stripTitle = s.Of(s.Padding(0, 4), s.Margin(0, 0, 8, 0), theme.TextXS, s.FontWeight(s.Medium), muted)
	// The cards: grid-cols-1 gap-2, three across from sm.
	cardsNarrow = s.Of(s.Gap(8))
	cardsWide   = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Stretch))
	// A card: .surface-card rounded-card p-3 gap-1.5, its border and face
	// strengthened by a hover.
	card = s.Of(s.Gap(6), s.Padding(12), s.Radius(theme.RadiusCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.MinWidth(0), s.Cursor(s.CursorPointer),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.04)}), s.Hover(s.BorderColor(s.Palette.BorderStrong)))
	cardWide = s.Of(s.Grow(1), s.Basis(0))
	cardHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	cardName = s.Of(oneLine, s.Grow(1), s.FontSize(13), s.FixedLineHeight(20), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	cardFoot = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.FontSize(11), s.FixedLineHeight(16), muted)
	cardAgo  = s.Of(s.NoShrink(true), s.FontFeatures("tnum"), s.Opacity(0.75))
	// The mark of a session that waits on you, and of one at work, a dot
	// size-1.5; the arrow of one at rest shows as the pointer is over it.
	waiting = s.Of(theme.Dot, s.Background(s.Palette.Warning))
	working = s.Of(theme.Dot, s.Background(theme.Clay))
	arrow   = s.Of(s.TextColor(s.Palette.TextMuted.Alpha(0.5)), s.Opacity(0), s.GroupHover(s.Opacity(1)))
)

// pulse is status-pulse, held, then at half, over two seconds.
var pulse = []ui.Keyframe{{Value: 1}, {At: 800 * time.Millisecond, Value: 1}, {At: time.Second, Value: 0.5}, {At: 1800 * time.Millisecond, Value: 0.5}, {At: 2 * time.Second, Value: 1}}

// recent is a session offered to go back to, with its machine.
type recent struct {
	node *state.Node
	se   *state.Session
}

// recentsOf are the sessions of every machine not archived, those at work or
// waiting first, then by the time of their last change: three of them.
func (p *page) recentsOf() []recent {
	var all []recent
	for _, n := range p.m.Nodes.Get() {
		for _, se := range n.Sessions.Get() {
			if se.Info.Get().GetArchiveTime() == nil {
				all = append(all, recent{n, se})
			}
		}
	}
	busy := func(r recent) bool {
		i := r.se.Info.Get()
		return i.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING || i.GetAttention()
	}
	slices.SortStableFunc(all, func(a, b recent) int {
		if busy(a) != busy(b) {
			if busy(a) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.se.Info.Get().GetUpdateTime().AsTime().UnixMilli(), a.se.Info.Get().GetUpdateTime().AsTime().UnixMilli())
	})
	return all[:min(recentCount, len(all))]
}

// recent is the strip of sessions to go back to.
func (p *page) recent() {
	window := p.c.Size()
	ui.Column().Style(stripBox).Children(func() {
		ui.Text("最近会话").Style(stripTitle)
		ui.Box().Style(cardsNarrow, s.Dynamic(func() s.Attr {
			if window.Get().Width >= windowSM {
				return cardsWide
			}
			return s.Of()
		})).Children(func() {
			ui.For(p.recents.Get, func(r recent) recent { return r }, p.card)
		})
	})
}

// card is a session to go back to: its agent, title and state over its
// workspace, machine and age.
func (p *page) card(r recent) {
	info := r.se.Info.Get
	ui.Column().Style(card, s.Dynamic(func() s.Attr {
		if p.c.Size().Get().Width >= windowSM {
			return cardWide
		}
		return s.Of()
	})).Group().Role(ui.RoleButton).Label(func() string { return info().GetTitle() }).
		OnClick(func() { p.nav.Go(nav.SessionOf(r.se.Key)) }).Children(func() {
		ui.Row().Style(cardHead).Children(func() {
			ui.DynamicOn(func() string { return info().GetAgent() }, func(a string) { icon.Agent(a, 16) })
			ui.Text(func() string { return info().GetTitle() }).Style(cardName)
			ui.DynamicOn(func() string {
				switch {
				case info().GetAttention():
					return "waiting"
				case info().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING:
					return "working"
				}
				return "idle"
			}, func(mark string) {
				switch mark {
				case "waiting":
					ui.Box().Style(waiting).Label("等待处理")
				case "working":
					ui.Box().Style(working, ui.LiveOpacity(ui.Keyframes(pulse, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))).Label("进行中")
				default:
					icon.Of(icon.ArrowUpRight, 14).Style(arrow)
				}
			})
		})
		ui.Row().Style(cardFoot).Children(func() {
			ui.Text(func() string {
				if w := workspaceTitle(r.node, info().GetWorkspace()); w != "" {
					return w + " · " + r.node.Info.Get().GetTitle()
				}
				return r.node.Info.Get().GetTitle()
			}).Style(oneLine)
			ui.Show(func() bool { return info().GetUpdateTime() != nil }, func() {
				ui.Text(func() string { return shortAgo(info().GetUpdateTime().AsTime()) }).Style(cardAgo)
			})
		})
	})
}

// workspaceTitle is the title of a node's workspace, "" for one unknown.
func workspaceTitle(n *state.Node, name string) string {
	all := n.Workspaces.Get()
	if i := slices.IndexFunc(all, func(w *nodev1.Workspace) bool { return w.GetName() == name }); i >= 0 {
		return all[i].GetTitle()
	}
	return ""
}

// shortAgo is how long ago t was in the page's short words.
func shortAgo(t time.Time) string {
	mins := int(now().Sub(t) / time.Minute)
	switch {
	case mins < 1:
		return "刚刚"
	case mins < 60:
		return fmt.Sprintf("%d分前", mins)
	case mins < 24*60:
		return fmt.Sprintf("%d时前", mins/60)
	}
	return fmt.Sprintf("%d天前", mins/(24*60))
}
