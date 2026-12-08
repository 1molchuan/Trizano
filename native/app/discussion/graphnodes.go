package discussion

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// A node's face: rounded-[10px], its stroke inside it, its text clipped.
	nodeFace = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Radius(10), s.Overflow(s.Clip))
	nodeName = s.Of(s.FontSize(12), s.FixedLineHeight(15), s.SingleLine(true))
	nodeSub  = s.Of(s.FontSize(10.5), s.FixedLineHeight(13), s.SingleLine(true))
	// The ring a tapped node wears (--ring), and the one an active node pulses.
	tappedRing = s.Of(s.Position(s.Absolute), s.Left(-3), s.Top(-3), s.Radius(13), s.BorderWidth(2), s.BorderColor(s.Palette.Focus))
	pulseRing  = s.Of(s.Position(s.Absolute), s.Left(-2), s.Top(-2), s.Radius(12), s.BorderWidth(2.5), s.BorderColor(theme.Clay.Alpha(0.45)))
	// The pill of a node's child session, and the badge of a failed or a
	// winning one.
	pillBox   = s.Of(s.Position(s.Absolute), s.Width(48), s.Height(16), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.Background(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center), s.FontSize(9.5), s.FixedLineHeight(12), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer))
	badgeBox  = s.Of(s.Position(s.Absolute), s.Width(34), s.Height(15), s.Radius(7.5), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.FontSize(9.5), s.FixedLineHeight(12), s.FontWeight(s.Semibold))
	askMark   = s.Of(s.Position(s.Absolute), s.Left(10), s.Width(16), s.Height(16), s.Radius(8), s.Background(s.Palette.Warning.Alpha(0.2)), s.Align(s.Center), s.Justify(s.Center), s.FontSize(11), s.FixedLineHeight(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
	edgeLabel = s.Of(s.Position(s.Absolute), s.TranslatePercent(-50, -50), s.Height(18), s.Radius(9), s.BorderWidth(1), s.Background(theme.Card), s.Align(s.Center), s.Justify(s.Center), s.FontSize(10), s.FixedLineHeight(14), s.NoWrap(true), s.TextColor(s.Palette.Text))
)

// edgeLayer draws edges over the room of the tree: those under the nodes,
// the tree's own, or the cross ones over them, with their arrows.
func edgeLayer(ws []*wire, byID map[string]*nodev1.GraphNode, cross bool) {
	type drawn struct {
		w     *wire
		color s.Color
		width float32
	}
	var list []drawn
	for _, w := range ws {
		st := strokeOf(w.edge.GetKind())
		if !cross && byID[w.edge.GetTo()].GetState() == "pending" {
			// An edge to a stage not reached yet: dashed, faint.
			st.dash, st.color = []float32{4, 4}, st.color.Alpha(0.65)
		}
		if st.dash != nil {
			w.path.Dash(0, st.dash...)
		}
		list = append(list, drawn{w, st.color, st.width})
	}
	ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Transform(ui.Translation(r.X, r.Y), func() {
			for _, d := range list {
				pt.StrokePath(d.w.path, d.width, d.color)
				if d.w.arrow != nil {
					a := d.w.arrow
					pt.FillPath(new(ui.Path).MoveTo(a[0].x, a[0].y).LineTo(a[1].x, a[1].y).LineTo(a[2].x, a[2].y).Close(), d.color)
				}
			}
		})
	})
}

// edgeLabelView is the pill on a cross edge's apex.
func edgeLabelView(w *wire) {
	label := truncate(w.edge.GetLabel(), 84, 6)
	ui.Box().IgnoreInput(true).Style(edgeLabel, s.BorderColor(strokeOf(w.edge.GetKind()).color), s.Left(w.label.x), s.Top(w.label.y),
		s.Width(min(98, float32(math.Ceil(float64(width(label))*6))+14))).Children(func() { ui.Text(label) })
}

// nodeView draws a node at its place in the tree: its face, the mark of its
// agent, its title and subtitle, and what its state adds.
func nodeView(n *nodev1.GraphNode, coarse func() bool, canOpen bool, tapped func() bool) {
	l := looksOf(n)
	ui.Box().IgnoreInput(true).Label(n.GetTitle()).Style(s.Position(s.Absolute), s.Left(n.GetX()), s.Top(n.GetY()), s.Width(n.GetW()), s.Height(n.GetH()), s.Opacity(l.opacity)).Children(func() {
		if l.pulsing {
			ui.Box().Style(pulseRing, s.Width(n.GetW()+4), s.Height(n.GetH()+4), livePulse())
		}
		ui.Box().Style(tappedRing, s.Width(n.GetW()+6), s.Height(n.GetH()+6)).Hidden(func() bool { return !tapped() })
		face := ui.Box().Style(nodeFace, s.Width(n.GetW()), s.Height(n.GetH()), s.Background(l.fill), s.BorderWidth(l.strokeWidth), s.BorderColor(l.stroke))
		if l.dashed {
			face.Style(s.BorderStyle(s.Dashed))
		}
		hasIcon := n.GetKind() == "entry" && n.GetAgent() != "" || n.GetKind() == "ask_user"
		left := float32(11)
		if hasIcon {
			left = 32
		}
		// The room the pill takes below the subtitle is kept as the device is.
		pill := canOpen && !ui.Untrack(coarse)
		right, below := float32(10), float32(10)
		switch {
		case l.badge != nil:
			right = 46
		case l.pulsing:
			right = 18
		}
		if pill {
			below = 58
		}
		face.Children(func() {
			switch {
			case n.GetKind() == "entry" && n.GetAgent() != "":
				ui.Box().Style(s.Position(s.Absolute), s.Left(10), s.Top((n.GetH()-16)/2)).Children(func() { icon.Agent(n.GetAgent(), 16) })
			case n.GetKind() == "ask_user":
				ui.Box().Style(askMark, s.Top(n.GetH()/2-8)).Children(func() { ui.Text("?") })
			}
			weight := s.Medium
			if n.GetKind() == "topic" || n.GetKind() == "stage" {
				weight = s.Semibold
			}
			ui.Column().Style(s.Position(s.Absolute), s.Left(left), s.Top(0), s.Height(n.GetH()), s.Justify(s.Center)).Children(func() {
				ui.Text(truncate(n.GetTitle(), max(24, n.GetW()-left-right), 6.8)).Style(nodeName, s.FontWeight(weight), s.TextColor(l.title))
				if n.GetSubtitle() != "" {
					ui.Text(truncate(n.GetSubtitle(), max(24, n.GetW()-left-below), 6)).Style(nodeSub, s.TextColor(l.sub))
				}
			})
		})
		if l.pulsing {
			ui.Box().Style(clayDot, s.Position(s.Absolute), s.Left(n.GetW()-13.5), s.Top(6.5), livePulse())
		}
		if b := l.badge; b != nil {
			ui.Box().Style(badgeBox, s.Left(n.GetW()-40), s.Top(6), s.Background(b.fill), s.BorderColor(b.line), s.TextColor(b.fg)).Children(func() { ui.Text(b.text) })
		}
		if canOpen {
			ui.Box().Style(pillBox, s.Left(n.GetW()-54), s.Top(n.GetH()-21)).Hidden(coarse).Children(func() { ui.Text("子会话 ↗") })
		}
	})
}

// tapView is the bar under the canvas of a touch screen, for the node
// tapped: its whole title, and what it can do.
func tapView(n *nodev1.GraphNode, canJump, canOpen bool, clear func(), jump, open func(string)) {
	ui.Column().Style(tapBar).Label("所选节点").Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(n.GetTitle()).Style(theme.TextSM, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				if n.GetSubtitle() != "" {
					ui.Text(n.GetSubtitle()).Style(theme.TextXS, muted, s.Margin(2, 0, 0, 0))
				}
			})
			ui.Button("").Label("取消选中").Style(theme.Ghost, theme.ButtonIconXS, s.NoShrink(true)).OnClick(clear).Children(func() { icon.Of(icon.X, 14) })
		})
		if canJump || canOpen {
			ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8)).Children(func() {
				if canJump {
					ui.Button("").Label("跳到发言").Style(theme.Primary, theme.ButtonSM, s.Grow(1), s.Gap(6), s.Justify(s.Center)).OnClick(func() { jump(n.GetItemId()) }).Children(func() {
						icon.Of(icon.LocateFixed, 14)
						ui.Text("跳到发言")
					})
				}
				if canOpen {
					ui.Button("").Label("打开子会话").Style(theme.Outline, theme.ButtonSM, s.Grow(1), s.Gap(6), s.Justify(s.Center)).OnClick(func() { open(n.GetSession()) }).Children(func() {
						ui.Text("打开子会话")
						icon.Of(icon.ArrowUpRight, 14)
					})
				}
			})
		}
	})
}
