package discussion

import (
	"fmt"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The full tree (DiscussionGraphDialog.tsx): the nodes and their edges on a
// canvas that is dragged, scrolled and zoomed, with a bar of what a tapped
// node can do on a touch screen.

// Target is what a tree opens from: the machine its rooms' sessions are on,
// the title it is shown under, and the jump to a node's entry in the
// timeline. A zero Node or a nil Jump leaves what needs it out.
type Target struct {
	Node  string
	Title string
	Jump  func(item string)
}

type graphRequest struct {
	g *nodev1.DiscussionGraph
	t Target
}

// hosts are the windows' open trees, by their contexts.
var hosts = map[*ui.Context]*ui.Signal[*graphRequest]{}

// Host keeps the window's tree dialog. Call it once in the window's view.
func Host() {
	c := ui.Current()
	open := ui.NewSignal[*graphRequest](nil)
	hosts[c] = open
	ui.OnCleanup(func() { delete(hosts, c) })
	ui.DynamicOn(open.Get, func(r *graphRequest) {
		if r != nil {
			graphDialog(c, r, func() { open.Set(nil) })
		}
	})
}

// OpenGraph shows a tree over the window.
func OpenGraph(c *ui.Context, g *nodev1.DiscussionGraph, t Target) {
	if t.Title == "" {
		t.Title = "讨论树"
	}
	hosts[c].Set(&graphRequest{g, t})
}

var (
	// The popup: the whole window, and from sm on inset-6, h-[84vh],
	// max-w-[72rem], rounded-2xl, bordered, shadow-2xl/40.
	graphPopup = s.Of(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Background(theme.Popover), s.Overflow(s.Clip))
	graphBoxed = s.Of(s.MaxWidth(1152), s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.Shadow2XL)
	// The bar: px-4 py-2.5 under a line, its title text-sm medium.
	graphBar   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.NoShrink(true), s.Padding(12, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	graphTitle = s.Of(oneLine, theme.TextSM, s.FontWeight(s.Medium))
	zoomLabel  = s.Of(theme.Ghost, theme.ButtonXS, s.Gap(4), s.Padding(0, 8), s.FontFeatures("tnum"))
	// The canvas: bg-background/60, grabbed while dragged.
	canvasBox = s.Of(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip), s.Background(s.Palette.Background.Alpha(0.6)), s.Cursor(s.CursorGrab), s.Pressed(s.Cursor(s.CursorGrabbing)))
	world     = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Origin(0, 0))
	// The tapped node's bar, and the legend under the canvas.
	tapBar = s.Of(s.NoShrink(true), s.Gap(8), s.Padding(12, 16), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider), s.Background(theme.Card))
	legend = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.NoShrink(true), s.Padding(11, 16), text11, muted,
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider), s.Background(theme.Card.Alpha(0.7)))
	legendItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))
	legendDot  = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true))
)

// graphDialog draws the tree of a request over the window.
func graphDialog(c *ui.Context, r *graphRequest, close func()) {
	g, t := r.g, r.t
	size := c.Size()
	wide := dialog.Wide(c)
	coarse := func() bool { return c.Preferences().Pointer == ui.PointerCoarse }
	byID := map[string]*nodev1.GraphNode{}
	for _, n := range g.GetNodes() {
		byID[n.GetId()] = n
	}
	var tree, cross []*wire
	for _, e := range g.GetEdges() {
		if w := wireOf(e, byID, g.GetNodes()); w != nil {
			if e.GetKind() == "tree" {
				tree = append(tree, w)
			} else {
				cross = append(cross, w)
			}
		}
	}
	canJump := func(n *nodev1.GraphNode) bool { return n.GetItemId() != "" && t.Jump != nil }
	canOpen := func(n *nodev1.GraphNode) bool { return n.GetSession() != "" && t.Node != "" }
	navigable := slices.ContainsFunc(g.GetNodes(), func(n *nodev1.GraphNode) bool { return canJump(n) || canOpen(n) })

	xf := ui.NewSignal(view{canvasPad, canvasPad, 1})
	selected := ui.NewSignal("")
	openChild := func(session string) {
		close()
		nav.Use().Go(nav.SessionOf(state.KeyOf(t.Node, session)))
	}
	jump := func(item string) {
		close()
		t.Jump(item)
	}
	var canvas ui.Element
	around := func(f float32) {
		sz := canvas.Size().Peek()
		xf.Set(xf.Peek().zoomAt(sz.Width/2, sz.Height/2, f))
	}
	refit := func() {
		if sz := canvas.Size().Peek(); sz.Width > 0 && sz.Height > 0 {
			xf.Set(fit(g, sz.Width, sz.Height))
		}
	}

	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Scrim), s.Align(s.Center), s.Justify(s.Center),
			dialog.Pick(wide, s.Padding(24), s.Padding(0))).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
			ui.Column().Style(graphPopup, dialog.Pick(wide, graphBoxed, s.Of()), s.Dynamic(func() s.Attr {
				// h-[84vh], at most the window less inset-6.
				if h := size.Get().Height; wide() {
					return s.Height(min(0.84*h, h-48))
				}
				return s.Height(s.Fill)
			})).Label("讨论树").OnPressOutside(close).Children(func() {
				ui.Row().Style(graphBar).Children(func() {
					ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Align(s.Center)).Children(func() {
						icon.Of(icon.GitFork, 16).Style(s.TextColor(theme.Clay))
						ui.Text(t.Title).Style(graphTitle)
						ui.Text(summary(g)).Style(theme.TextXS, muted, s.FontFeatures("tnum"), s.NoShrink(true)).Hidden(func() bool { return !wide() })
					})
					ui.Row().Style(s.Gap(4), s.NoShrink(true), s.Align(s.Center)).Children(func() {
						ui.Button("").Label("缩小").Style(theme.Ghost, theme.ButtonIconXS).OnClick(func() { around(1 / zoomStep) }).Children(func() { icon.Of(icon.Minus, 14) })
						ui.Button("").Label("适配画布").Style(zoomLabel).OnClick(refit).Children(func() {
							icon.Of(icon.Maximize2, 12)
							ui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(float64(xf.Get().scale)*100))) })
						})
						ui.Button("").Label("放大").Style(theme.Ghost, theme.ButtonIconXS).OnClick(func() { around(zoomStep) }).Children(func() { icon.Of(icon.Plus, 14) })
						ui.Button("").Label("关闭").Style(theme.Ghost, theme.ButtonIconXS, s.Margin(0, 0, 0, 4)).OnClick(close).Children(func() { icon.Of(icon.X, 16) })
					})
				})

				// at is the node under a point of the canvas, and whether the point is
				// on its pill of the child session.
				at := func(x, y float32) (*nodev1.GraphNode, bool) {
					v := xf.Peek()
					gx, gy := (x-v.tx)/v.scale, (y-v.ty)/v.scale
					for _, n := range slices.Backward(g.GetNodes()) {
						if gx >= n.GetX() && gx <= n.GetX()+n.GetW() && gy >= n.GetY() && gy <= n.GetY()+n.GetH() {
							return n, canOpen(n) && !coarse() && gx >= n.GetX()+n.GetW()-54 && gx <= n.GetX()+n.GetW()-6 && gy >= n.GetY()+n.GetH()-21 && gy <= n.GetY()+n.GetH()-5
						}
					}
					return nil, false
				}
				click := func(x, y float32) {
					n, pill := at(x, y)
					switch {
					case n == nil:
						if coarse() {
							selected.Set("")
						}
					case pill:
						openChild(n.GetSession())
					case coarse():
						selected.Set(n.GetId())
					case canJump(n):
						jump(n.GetItemId())
					case canOpen(n):
						openChild(n.GetSession())
					}
				}
				// A press that moves more than dragThreshold pans, one that does not
				// clicks; a touch pans with one finger and zooms with two.
				var press *struct{ x, y, dragged float32 }
				ui.Box().Ref(&canvas).Label("讨论树画布").Style(canvasBox).DragAxis(s.Horizontal | s.Vertical).OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button == 0 {
							press = &struct{ x, y, dragged float32 }{ev.X, ev.Y, 0}
						}
					case ui.PointerMove:
						if press == nil {
							return
						}
						press.dragged += float32(math.Hypot(float64(ev.X-press.x), float64(ev.Y-press.y)))
						if press.dragged > dragThreshold {
							v := xf.Peek()
							xf.Set(view{v.tx + ev.X - press.x, v.ty + ev.Y - press.y, v.scale})
						}
						press.x, press.y = ev.X, ev.Y
					case ui.PointerRelease:
						if press != nil && press.dragged <= dragThreshold {
							click(ev.X, ev.Y)
						}
						press = nil
					case ui.PointerCancel:
						press = nil
					}
				}).OnPinch(func(p ui.Pinch) {
					xf.Set(xf.Peek().zoomAt(p.X, p.Y, p.Scale))
				}).OnScroll(func(ev ui.ScrollEvent) bool {
					// The wheel pans; with Ctrl or Cmd, as a touchpad's pinch, it zooms
					// about the pointer.
					dx, dy := ev.Distance()
					v := xf.Peek()
					if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
						k := 0.002
						if math.Abs(float64(dy)) < 40 {
							k = 0.008
						}
						xf.Set(v.zoomAt(ev.X, ev.Y, float32(math.Exp(-float64(dy)*k))))
						return true
					}
					if ev.Mods&ui.Shift != 0 && dx == 0 {
						dx, dy = dy, 0
					}
					xf.Set(view{v.tx - dx, v.ty - dy, v.scale})
					return true
				}).Children(func() {
					// The tree's own room, and more where the edges bow past it.
					ui.Box().Style(world, s.Width(s.Px(max(g.GetWidth(), 1)+400)), s.Height(s.Px(max(g.GetHeight(), 1)+400)),
						s.X(func() float32 { return xf.Get().tx }), s.Y(func() float32 { return xf.Get().ty }), s.Scale(func() float32 { return xf.Get().scale })).Children(func() {
						edgeLayer(tree, byID, false)
						for _, n := range g.GetNodes() {
							nodeView(n, coarse, canOpen(n), func() bool { return selected.Get() == n.GetId() })
						}
						edgeLayer(cross, byID, true)
						for _, w := range cross {
							if w.label != nil {
								edgeLabelView(w)
							}
						}
					})
				})
				// The tree is fitted once, as the canvas first has a size.
				fitted := false
				ui.Watch(canvas.Size().Get, func(sz, _ ui.Size) {
					if !fitted && sz.Width > 0 && sz.Height > 0 {
						fitted = true
						refit()
					}
				})
				ui.DynamicOn(func() *nodev1.GraphNode {
					if coarse() {
						return byID[selected.Get()]
					}
					return nil
				}, func(n *nodev1.GraphNode) {
					if n != nil {
						tapView(n, canJump(n), canOpen(n), func() { selected.Set("") }, jump, openChild)
					}
				})
				ui.Row().Style(legend).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(12), s.Align(s.Center)).Children(func() {
						mark := func(label string, dot s.Attr, faded bool) {
							row := ui.Row().Style(legendItem).Children(func() {
								ui.Box().Style(dot)
								ui.Text(label)
							})
							if faded {
								row.Style(s.Opacity(0.55))
							}
						}
						mark("进行中 / 高亮", s.Of(legendDot, s.Background(theme.Clay)), false)
						mark("未到达", s.Of(s.Width(10), s.Height(10), s.Radius(2), s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.TextMuted.Alpha(0.7))), false)
						mark("胜出", s.Of(legendDot, s.Background(s.Palette.Success)), false)
						mark("失败", s.Of(legendDot, s.Background(s.Palette.Danger)), false)
						mark("淘汰", s.Of(legendDot, s.Background(s.Palette.TextMuted)), true)
					})
					ui.Text(func() string { return legendNote(coarse(), navigable) }).Hidden(func() bool { return !wide() })
				})
			})
		})
	})
}
