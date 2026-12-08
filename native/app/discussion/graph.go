package discussion

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The tree's geometry and looks, as DiscussionGraphDialog.tsx has them. The
// node lays its coordinates out (layout.go); they are drawn as they are.

const (
	// canvasPad is the room around the tree when it is fitted.
	canvasPad = 24
	// minScale and maxScale bound the zoom; initialMax is the most a fit
	// enlarges the tree.
	minScale, maxScale, initialMax = 0.25, 3, 1.15
	// narrowWidth is the canvas's width under which the tree is fitted to
	// the width alone; narrowMin is the least scale it is fitted at then.
	narrowWidth, narrowMin = 640, 0.7
	// fitAllMin is the least scale at which a wide canvas shows the whole
	// tree; below it the tree is fitted to the width and read from the top.
	fitAllMin = 0.6
	// dragThreshold is how far (in DIPs) a press moves before it is a drag
	// rather than a click.
	dragThreshold = 5
	// zoomStep is what the buttons zoom by.
	zoomStep = 1.25
)

// view is where the tree is seen: its canvas offset, and its scale.
type view struct{ tx, ty, scale float32 }

func clamp(v, lo, hi float32) float32 { return max(lo, min(hi, v)) }

// fit is where the whole tree shows in a canvas of vw by vh (fitTransform).
func fit(g *nodev1.DiscussionGraph, vw, vh float32) view {
	cw, ch := max(g.GetWidth(), 1)+2*canvasPad, max(g.GetHeight(), 1)+2*canvasPad
	fitW := vw / cw
	if vw < narrowWidth {
		sc := clamp(min(max(fitW, narrowMin), initialMax), minScale, maxScale)
		return view{canvasPad * sc, canvasPad * sc, sc}
	}
	centered := func(content, room, sc float32) float32 {
		if content*sc < room {
			return (room-content*sc)/2 + canvasPad*sc
		}
		return canvasPad * sc
	}
	if all := min(fitW, vh/ch); all >= fitAllMin {
		sc := clamp(min(all, initialMax), minScale, maxScale)
		return view{centered(cw, vw, sc), centered(ch, vh, sc), sc}
	}
	sc := clamp(min(fitW, initialMax), minScale, maxScale)
	return view{centered(cw, vw, sc), canvasPad * sc, sc}
}

// zoomAt zooms to scale about the point (x, y) of the canvas, which stays
// where it is.
func (v view) zoomAt(x, y, factor float32) view {
	sc := clamp(v.scale*factor, minScale, maxScale)
	r := sc / v.scale
	return view{x - (x-v.tx)*r, y - (y-v.ty)*r, sc}
}

// units is a text's width in characters of the latin kind: a wide one
// counts 1.85 (visualUnits).
func units(r rune) float32 {
	if r > 0x2e7f {
		return 1.85
	}
	return 1
}

// truncate cuts text to fit maxPx at charPx a unit, with an ellipsis
// (truncateText).
func truncate(text string, maxPx, charPx float32) string {
	budget := max(2, float32(math.Floor(float64(maxPx/charPx))))
	var used float32
	for i, r := range text {
		if used+units(r) > budget {
			return trimRight(text[:i]) + "…"
		}
		used += units(r)
	}
	return text
}

func trimRight(t string) string {
	for len(t) > 0 && (t[len(t)-1] == ' ' || t[len(t)-1] == '\t') {
		t = t[:len(t)-1]
	}
	return t
}

// width is the text's width in latin characters.
func width(text string) float32 {
	var w float32
	for _, r := range text {
		w += units(r)
	}
	return w
}

type point struct{ x, y float32 }

// wire is an edge drawn: its path, and for the cross kinds the arrow at its
// end and the place of its label.
type wire struct {
	edge  *nodev1.GraphEdge
	path  *ui.Path
	arrow []point
	label *point
}

// wireOf draws an edge between its nodes, nil when one is missing
// (buildEdgePath).
func wireOf(e *nodev1.GraphEdge, byID map[string]*nodev1.GraphNode, all []*nodev1.GraphNode) *wire {
	from, to := byID[e.GetFrom()], byID[e.GetTo()]
	if from == nil || to == nil {
		return nil
	}
	x1, y1 := from.GetX()+from.GetW(), from.GetY()+from.GetH()/2
	if e.GetKind() == "tree" {
		x2, y2 := to.GetX(), to.GetY()+to.GetH()/2
		mid := (x1 + x2) / 2
		return &wire{edge: e, path: new(ui.Path).MoveTo(x1, y1).CubeTo(mid, y1, mid, y2, x2, y2).Cap(ui.RoundCap)}
	}
	// A cross edge arcs out to the right of any box between its ends.
	x2, y2 := to.GetX()+to.GetW(), to.GetY()+to.GetH()/2
	top, bottom := min(y1, y2), max(y1, y2)
	right := max(x1, x2)
	for _, n := range all {
		if n.GetY()+n.GetH() > top && n.GetY() < bottom {
			right = max(right, n.GetX()+n.GetW())
		}
	}
	// The bow stays inside the right margin the node reserves (layout.go:
	// min(160, 48 + 0.14 * span)).
	cx := right + min(140, 28+(bottom-top)*0.14)
	w := &wire{edge: e, path: new(ui.Path).MoveTo(x1, y1).CubeTo(cx, y1, cx, y2, x2, y2).Cap(ui.RoundCap),
		arrow: []point{{x2, y2}, {x2 + 7, y2 - 3.5}, {x2 + 7, y2 + 3.5}}}
	if e.GetLabel() != "" {
		w.label = &point{0.125*x1 + 0.75*cx + 0.125*x2, (y1 + y2) / 2}
	}
	return w
}

// stroke is how an edge kind is drawn (edgeStroke).
type stroke struct {
	color s.Color
	width float32
	dash  []float32
}

func strokeOf(kind string) stroke {
	switch kind {
	case "reply":
		return stroke{s.Palette.TextMuted.Alpha(0.68), 1.5, []float32{5, 4}}
	case "link":
		return stroke{theme.Info, 1.6, nil}
	case "advance":
		return stroke{theme.Clay, 2.2, nil}
	}
	return stroke{s.Palette.BorderStrong, 1.5, nil}
}

// nodeLook is how a node is drawn (nodeVisualStyle).
type nodeLook struct {
	fill, stroke s.Color
	strokeWidth  float32
	dashed       bool
	opacity      float32
	title, sub   s.Color
	badge        *badge
	pulsing      bool
}

// badge is the pill of a failed or a winning node.
type badge struct {
	text           string
	fill, line, fg s.Color
}

func looksOf(n *nodev1.GraphNode) nodeLook {
	l := nodeLook{fill: theme.Card, stroke: s.Palette.BorderStrong, strokeWidth: 1.25, opacity: 1, title: s.Palette.Text, sub: s.Palette.TextMuted}
	switch n.GetKind() {
	case "topic":
		l.fill, l.stroke, l.strokeWidth = theme.Clay.Alpha(0.1), theme.Clay.Alpha(0.42), 1.5
	case "stage":
		l.fill = s.Palette.SurfaceHover
	case "group":
		l.fill, l.dashed = theme.Muted.Alpha(0.65), true
	case "ask_user":
		l.fill, l.stroke, l.strokeWidth = theme.WarningSurface, s.Palette.Warning, 1.5
	}
	switch n.GetState() {
	case "active":
		l.stroke, l.strokeWidth, l.dashed, l.pulsing = theme.Clay, 2.2, false, true
	case "pending":
		l.fill, l.stroke, l.dashed, l.opacity = theme.Muted.Alpha(0.35), s.Palette.BorderStrong, true, 0.78
		l.title = s.Palette.TextMuted
	case "failed":
		l.fill, l.stroke, l.strokeWidth, l.dashed = theme.ErrorSurface, s.Palette.Danger, 1.8, false
		l.badge = &badge{"失败", s.Palette.Danger.Alpha(0.16), s.Palette.Danger.Alpha(0.45), theme.DestructiveForeground}
	case "winner":
		l.fill, l.stroke, l.strokeWidth, l.dashed = theme.SuccessSurface, s.Palette.Success, 2.2, false
		l.badge = &badge{"胜出", s.Palette.Success.Alpha(0.16), s.Palette.Success.Alpha(0.45), theme.SuccessForeground}
	case "eliminated":
		l.opacity = 0.48
	case "highlight":
		l.fill, l.stroke, l.strokeWidth, l.dashed = theme.Clay.Alpha(0.12), theme.Clay, 2.2, false
	}
	return l
}

// legendNote is the hint under the canvas: what a touch screen and a mouse
// do with the tree.
func legendNote(coarse, navigable bool) string {
	switch {
	case coarse && navigable:
		return "点击节点查看操作 · 拖动平移 · 双指缩放"
	case coarse:
		return "点击节点查看完整标题 · 拖动平移 · 双指缩放"
	case navigable:
		return "点击节点跳转发言 · 滚轮/拖动平移 · Ctrl/⌘+滚轮缩放"
	}
	return "滚轮/拖动平移 · Ctrl/⌘+滚轮缩放"
}

// summary is the dialog's count of the tree's stages and entries.
func summary(g *nodev1.DiscussionGraph) string {
	return fmt.Sprintf("%d 个阶段 · %d 条发言", len(g.GetStages()), g.GetEntryCount())
}
