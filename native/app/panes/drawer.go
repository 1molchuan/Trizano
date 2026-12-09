package panes

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Swiping sideways on a phone pulls the drawers out from the screen's sides
// and pushes them back (web/src/hooks/useSwipeDrawers.ts): the sidebar from
// the left, the panes from the right. The drawer follows the finger 1:1, and
// on release springs open or shut by how far and how fast it went.

const (
	// EdgeWidth is how close to a side of the screen a touch starting is the
	// system's Back gesture.
	EdgeWidth = 24
	// lockDistance is how far the finger goes before the swipe counts as
	// sideways or as a scroll.
	lockDistance = 10
	// Fling is the speed, in DIPs a millisecond, past which a release settles
	// the way it was going whatever the distance.
	Fling = 0.4
	// velocitySpan is the span of the last moves the release's speed is
	// measured over.
	velocitySpan = 80
	// settleTime is the spring's, and enterTime a drawer's coming and going
	// by a tap.
	settleTime = 280 * time.Millisecond
	enterTime  = 200 * time.Millisecond
	// enterShift is how far a drawer comes in from as it shows, translate-x-8.
	enterShift = 32
)

// Side is the side of the screen a drawer comes out of.
type Side uint8

const (
	Left Side = iota
	Right
)

// spring is the settling's curve, cubic-bezier(.32,.72,0,1).
var spring = ui.Animation{Duration: settleTime, Ease: ui.CubicBezier(0.32, 0.72, 0, 1)}

// InEdge reports whether x, on a screen width wide, is where the system
// takes the swipe.
func InEdge(x, width float32) bool { return x < EdgeWidth || x > width-EdgeWidth }

// Sample is where the finger was, and when, in milliseconds.
type Sample struct{ X, T float32 }

// VelocityOf is how fast the finger went over the last velocitySpan of
// samples, in DIPs a millisecond, rightward positive.
func VelocityOf(samples []Sample) float32 {
	last := samples[len(samples)-1]
	first := last
	for _, sm := range samples {
		if last.T-sm.T <= velocitySpan {
			first = sm
			break
		}
	}
	if last.T == first.T {
		return 0
	}
	return (last.X - first.X) / (last.T - first.T)
}

// Openness is how far out of width the drawer of side is, from shut (0) to
// open (width), from out once the finger moved dx.
func Openness(side Side, from, dx, width float32) float32 {
	if side == Right {
		dx = -dx
	}
	return min(width, max(0, from+dx))
}

// SettlesOpen reports whether the drawer of side, let go out of width out
// with the finger at velocity (rightward positive), springs open.
func SettlesOpen(side Side, out, width, velocity float32) bool {
	opening := velocity
	if side == Right {
		opening = -velocity
	}
	if opening >= Fling || opening <= -Fling {
		return opening > 0
	}
	return out >= width/2
}

// drawer is a drawer on screen: whether a finger holds it, or it springs
// where it was let go, how far out it is then, and its width.
type drawer struct {
	held  *ui.Signal[bool]
	out   *ui.Animated
	width func() float32
	close func()
}

// drawers are a window's drawers on screen, by side, and the swipe of the
// finger on it.
type drawers struct {
	c       *ui.Context
	shown   [2]*drawer
	g       *gesture
	holding [2]bool
	// settling ends the spring under way early, nil with none.
	settling func()
}

// gesture is a finger's swipe.
type gesture struct {
	// side is the drawer pulled: known from the start when pushing an open
	// one back, as the swipe takes hold when pulling one out.
	side     Side
	sideSet  bool
	wasOpen  bool
	x0, y0   float32
	x, lockX float32
	locked   bool
	samples  []Sample
	// open opens the drawer of each side, nil for none.
	open [2]func()
}

var drawerWins = map[*ui.Context]*drawers{}

func drawersOf() *drawers {
	c := ui.Current()
	r, ok := drawerWins[c]
	if !ok {
		r = &drawers{c: c}
		drawerWins[c] = r
		screen.OnClose(c, func() { delete(drawerWins, c) })
	}
	return r
}

var (
	drawerLayer = s.Of(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Direction(s.Horizontal))
	drawerFade  = ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: enterTime, Ease: ui.EaseInOut}})
	backdropBox = s.Of(s.Position(s.Absolute), s.ZIndex(-1), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Background(theme.Scrim))
	backdropIn  = s.Of(drawerFade, s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
	panelBox    = s.Of(s.Height(s.Fill), s.MinWidth(0), theme.ShadowLG)
	// The panel slides in and out whole: faded, it would paint as a group,
	// into a layer as large as it, which a window drawn on the CPU keeps a
	// scratch image as large for; the backdrop under it fades.
	panelLeft  = s.Of(drawerFade, s.Enter(s.X(-enterShift)), s.Exit(s.X(-enterShift)))
	panelRight = s.Of(drawerFade, s.Enter(s.X(enterShift)), s.Exit(s.X(enterShift)))
	pushRight  = s.Margin(0, 0, 0, s.AutoMargin)
)

// Drawer makes a drawer of side over the window, for as long as the
// component calling it lasts (make it in a Show of whether it is open): a
// panel of look over a backdrop that, pressed, closes it, as Escape does. A
// finger swiping on it pushes it back.
func Drawer(side Side, label string, look s.Attr, close func(), content func()) {
	r := drawersOf()
	held := r.holding[side]
	d := &drawer{held: ui.NewSignal(held), out: ui.NewAnimated(0, spring), close: close}
	r.shown[side] = d
	ui.OnCleanup(func() {
		if r.shown[side] == d {
			r.shown[side] = nil
		}
	})
	overlay.Cover()
	enter := panelLeft
	if side == Right {
		enter = panelRight
	}
	if held {
		enter = s.Of()
	}
	ui.Overlay(func() {
		ui.Row().Style(drawerLayer).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
			panel := ui.Column().Style(panelBox, look, enter, s.When(side == Right, pushRight)).Label(label)
			size := panel.Size()
			d.width = func() float32 { return size.Peek().Width }
			panel.Style(ui.LivePose(func() s.Transform {
				if !d.held.Get() {
					return s.Transform{}
				}
				w := d.width()
				if side == Left {
					return s.Transform{X: d.out.Get() - w}
				}
				return s.Transform{X: w - d.out.Get()}
			})).DragAxis(s.Horizontal).OnPointer(func(ev ui.PointerEvent) { r.pointer(ev, &side, [2]func(){}) }).Children(content)
			// The backdrop, under the panel, as dark as the panel is far out.
			fade := backdropIn
			if held {
				fade = s.Of()
			}
			ui.Box().Style(backdropBox, fade, ui.LiveOpacity(func() float32 {
				if w := d.width(); d.held.Get() && w > 0 {
					return d.out.Get() / w
				}
				return 1
			})).DragAxis(s.Horizontal).OnPointer(func(ev ui.PointerEvent) {
				if !r.pointer(ev, &side, [2]func(){}) && ev.Kind == ui.PointerRelease {
					close()
				}
			})
		})
	})
}

// Swipe has a finger swiping sideways on el, on a phone, pull a drawer out:
// rightward the left one, which openLeft opens, leftward the right one
// (openRight, nil for none). A swipe on an open drawer pushes it back. A
// swipe on what takes the finger sideways itself, as a selectable text,
// does neither. on says whether swipes work now.
func Swipe(el ui.Element, on func() bool, openLeft, openRight func()) ui.Element {
	r := drawersOf()
	return el.DragAxis(s.Horizontal).OnPointer(func(ev ui.PointerEvent) {
		if on() {
			r.pointer(ev, nil, [2]func(){openLeft, openRight})
		}
	})
}

// pointer takes a finger's event on el, or on the drawer of open, and
// reports whether it is part of a swipe.
func (r *drawers) pointer(ev ui.PointerEvent, open *Side, pulls [2]func()) bool {
	if ev.Pointer != ui.PointerTouch {
		return false
	}
	now := float32(r.c.Now().UnixNano()) / 1e6
	at := Sample{ev.Window.X, now}
	g := r.g
	switch ev.Kind {
	case ui.PointerPress:
		if g != nil && g.locked {
			r.settle(g, g.wasOpen)
		}
		r.g = nil
		width := r.c.Size().Peek().Width
		if r.settling != nil || width >= PhoneMax || InEdge(ev.Window.X, width) {
			return false
		}
		g = &gesture{wasOpen: open != nil, x0: ev.Window.X, y0: ev.Window.Y, x: ev.Window.X, samples: []Sample{at}, open: pulls}
		if open != nil {
			g.side, g.sideSet = *open, true
		}
		r.g = g
		return false
	case ui.PointerMove:
		if g == nil {
			return false
		}
		g.x = ev.Window.X
		kept := g.samples[:0:0]
		for _, sm := range g.samples {
			if now-sm.T <= velocitySpan {
				kept = append(kept, sm)
			}
		}
		g.samples = append(kept, at)
		if !g.locked && !r.lock(g, ev.Window.X-g.x0, ev.Window.Y-g.y0) {
			return false
		}
		r.follow(g)
		return true
	case ui.PointerRelease:
		r.g = nil
		if g == nil || !g.locked {
			return false
		}
		width := r.c.Size().Peek().Width
		out := float32(0)
		if d := r.shown[g.side]; d != nil && d.width() > 0 {
			width, out = d.width(), d.out.Peek()
		}
		r.settle(g, SettlesOpen(g.side, out, width, VelocityOf(g.samples)))
		return true
	case ui.PointerCancel:
		r.g = nil
		if g != nil && g.locked {
			r.settle(g, g.wasOpen)
		}
	}
	return false
}

// lock decides, once the finger moved dx and dy, whether the swipe is
// sideways and takes hold: an open drawer only goes back, and a shut one
// comes out of the side the finger moves away from.
func (r *drawers) lock(g *gesture, dx, dy float32) bool {
	if abs(dy) > abs(dx) && abs(dy) > lockDistance {
		r.g = nil
		return false
	}
	if abs(dx) < lockDistance {
		return false
	}
	side := g.side
	if !g.sideSet {
		side = Right
		if dx > 0 {
			side = Left
		}
	}
	if g.wasOpen && (side == Left) == (dx > 0) || !g.wasOpen && g.open[side] == nil {
		r.g = nil
		return false
	}
	g.side, g.locked, g.lockX = side, true, g.x
	r.holding[side] = true
	if g.wasOpen {
		d := r.shown[side]
		d.out.Jump(d.width())
		d.held.Set(true)
	} else {
		g.open[side]()
	}
	return true
}

// follow puts the drawer where the finger is, once it shows.
func (r *drawers) follow(g *gesture) {
	d := r.shown[g.side]
	if d == nil || d.width() == 0 {
		return
	}
	from := float32(0)
	if g.wasOpen {
		from = d.width()
	}
	d.held.Set(true)
	d.out.Jump(Openness(g.side, from, g.x-g.lockX, d.width()))
}

// settle springs the drawer open or shut; let go before it showed, it opens
// as a tap would open it, or not at all.
func (r *drawers) settle(g *gesture, open bool) {
	side := g.side
	r.holding[side] = false
	d := r.shown[side]
	if d == nil || d.width() == 0 {
		if !open && d != nil {
			d.close()
		}
		return
	}
	to := float32(0)
	if open {
		to = d.width()
	}
	d.out.Animate(to, spring)
	r.settling = r.c.After(settleTime, func() {
		r.settling = nil
		d.held.Set(false)
		if !open {
			d.close()
		}
	})
}

func abs(v float32) float32 { return max(v, -v) }
