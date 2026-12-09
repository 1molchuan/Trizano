package theme

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
)

// Fade is Tailwind's transition of d on the properties flagged in t: its
// default timing function, cubic-bezier(0.4, 0, 0.2, 1) (--default-transition-timing-function).
// The flags are those of t, whose Animation is replaced.
func Fade(d time.Duration, t ui.Transition) *ui.Transition {
	t.Animation = ui.Animation{Duration: d, Ease: ui.CubicBezier(0.4, 0, 0.2, 1)}
	return &t
}

// ScrimMotion is the look of a dialog's backdrop (ui.DialogBase) of color,
// which fades in and out over a: its color does, while the backdrop, and the
// panel it holds, stay whole. DialogBase fades a backdrop with its panel as
// the panel comes and goes with a transition: faded, the backdrop holding the
// panel paints as a group, into a layer as large as the window, for which a
// window drawn on the CPU keeps a scratch image as large for good.
func ScrimMotion(color s.Color, a ui.Animation) s.Attr {
	clear := color.Alpha(0)
	return s.Of(s.Background(color), ui.Animate(&ui.Transition{Colors: true, Animation: a}),
		s.Enter(s.Opacity(1), s.Background(clear)), s.Exit(s.Opacity(1), s.Background(clear)))
}

// Veil is the look of a box laid last over an element on the page's
// background (s.Palette.Background) that shows the element as at opacity: the
// background over it at the rest, as s.Opacity over the background would. An
// element with children faded by its opacity paints as a group, into a layer
// as large as it, for which a window drawn on the CPU keeps a scratch image as
// large for good. A fade takes no input: give the box PassThrough.
func Veil(opacity float32) s.Attr {
	return s.Of(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Background(s.Palette.Background.Alpha(1-opacity)))
}

// Looping animations (a dot of work going on pulsing, a line shimmering, a
// spinner turning) step at LoopRate frames a second rather than at the
// display's, a window's all on the same ticks, and only while the window is
// active, in sight and attended (Attend): in the background, hidden, away in
// the tray or left alone each rests as it starts. Drawn on the CPU each frame
// sends the window to the screen, and at the display's rate they kept a core
// in ten busy while a session ran.
const LoopRate = 12

// LoopIdle is how long a window goes without input before its looping
// animations rest, as in the background: the window then draws no frame
// while nothing in it changes, which lets MyGo's Metal renderer give back,
// two seconds on, the drawables and textures any frame keeps (about 100 MB
// of a 4608×2880 window). 0, as the person chose, leaves them moving while
// the window is active and in sight.
const LoopIdle = 0 * time.Second

// attendeds are whether each window had input in the last LoopIdle (Attend),
// until it closes.
var attendeds = map[*ui.Context]*ui.Signal[bool]{}

func attendedOf(c *ui.Context) *ui.Signal[bool] {
	a, ok := attendeds[c]
	if !ok {
		a = ui.NewSignal(true)
		attendeds[c] = a
		screen.OnClose(c, func() { delete(attendeds, c) })
	}
	return a
}

// inSight reads whether the window of c is active and in sight.
func inSight(c *ui.Context) func() bool {
	active, hidden := c.WindowActive(), screen.Hidden(c)
	return func() bool { return active.Get() && !hidden.Get() }
}

// Attend has the looping animations of the window rest once it has gone
// LoopIdle without input in el, which holds what the window shows: a key
// pressed or text typed with the focus in it, or a press on it, as
// ui.Element.ObserveInput tells them. It does not tell the pointer's moves,
// the wheel, or the input of what opens over the window (menus, dialogs, the
// palette): a person only scrolling sees them rest. The window turning
// active or coming in sight counts as input. Call it once, as the window's
// view is made.
func Attend(el ui.Element) ui.Element {
	if LoopIdle == 0 {
		return el
	}
	c := ui.Current()
	attended := attendedOf(c)
	var last time.Time
	var cancel func()
	// wait has the animations rest once LoopIdle has passed since last.
	var wait func()
	wait = func() {
		cancel = c.After(LoopIdle-c.Now().Sub(last), func() {
			if c.Now().Sub(last) < LoopIdle {
				wait()
				return
			}
			cancel = nil
			attended.Set(false)
		})
	}
	touched := func() {
		last = c.Now()
		if cancel == nil {
			if !attended.Peek() {
				attended.Set(true)
			}
			wait()
		}
	}
	ui.Watch(inSight(c), func(in, _ bool) {
		if in {
			touched()
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return el.ObserveInput(func(ui.InputEvent) { touched() })
}

// loopStep is the time between a window's ticks.
const loopStep = time.Second / LoopRate

// NextTick is when the next tick after t comes: ticks fall on whole steps of
// the clock, so that the window's looping animations move in the same frames.
func NextTick(t time.Time) time.Time { return t.Truncate(loopStep).Add(loopStep) }

// Looping is whether the looping animations of the window of c move: it is
// active, in sight and attended (Attend). It is the one place that says.
func Looping(c *ui.Context) ui.Reader[bool] {
	return looping{c.WindowActive(), screen.Hidden(c), attendedOf(c)}
}

type looping struct{ active, hidden, attended ui.Reader[bool] }

func (l looping) Get() bool  { return l.active.Get() && !l.hidden.Get() && l.attended.Get() }
func (l looping) Peek() bool { return l.active.Peek() && !l.hidden.Peek() && l.attended.Peek() }

// Ticks is how often what moves on every d (a clock of seconds) does now:
// every d while the window's looping animations move (l, Looping), and else
// every minute at most often, so that a window left alone draws no frame
// most of the time. Watch l to move on at once as they move again.
func Ticks(l ui.Reader[bool], d time.Duration) time.Duration {
	if l.Peek() {
		return d
	}
	return max(d, time.Minute)
}

// Loop is the value of a looping animation, made in a view, while on says it
// runs (nil: always) and the window's looping animations move: at each tick,
// at(d) is its value d into it, and how long it holds that from there (0
// while it moves), over which no tick comes. Else it is rest, and it starts
// over as it runs again.
func Loop(on func() bool, rest float32, at func(d time.Duration) (float32, time.Duration)) *ui.Animated {
	c := ui.Current()
	v := ui.NewAnimated(rest, ui.Animation{})
	looping := Looping(c)
	var start time.Time
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	// tick shows the value at due, the time it was asked for, and asks for
	// the next once any hold is over, from now if the window's clock went
	// past it meanwhile.
	var tick func(due time.Time)
	tick = func(due time.Time) {
		x, hold := at(due.Sub(start))
		v.Jump(x)
		now := c.Now()
		next := NextTick(due.Add(hold))
		if next.Before(now) {
			next = NextTick(now)
		}
		cancel = c.After(next.Sub(now), func() { tick(next) })
	}
	ui.Watch(func() bool { return looping.Get() && (on == nil || on()) }, func(run, _ bool) {
		stop()
		v.Jump(rest)
		if run {
			start = c.Now()
			tick(start)
		}
	})
	ui.OnCleanup(stop)
	return v
}

// Wave is a looping value going from 1 to low and back, evenly, over period,
// after holding 1 for delay.
func Wave(period time.Duration, low float32, delay time.Duration) func(time.Duration) (float32, time.Duration) {
	return func(d time.Duration) (float32, time.Duration) {
		if d < delay {
			return 1, delay - d
		}
		t := 2 * float32((d-delay)%period) / float32(period)
		if t > 1 {
			t = 2 - t
		}
		return 1 + (low-1)*t, 0
	}
}

// The status pulse (the web's .status-pulse) holds whole for pulseHold, fades
// to half over pulseFade, holds there, and fades back, over and over: two
// seconds a round.
const (
	pulseHold = 800 * time.Millisecond
	pulseFade = 200 * time.Millisecond
)

// StatusPulse is the status pulse of the dot of work going on, a looping
// animation (Loop), while on says it is on screen (nil: always): no tick
// comes while it holds, and it moves only while it fades.
func StatusPulse(on func() bool) s.Attr {
	return ui.LiveOpacity(Loop(on, 1, statusPulseAt))
}

// statusPulseAt is the status pulse's opacity d into it, and how long it
// holds it from there (0 while it fades).
func statusPulseAt(d time.Duration) (float32, time.Duration) {
	fade := func(from, to float32, at time.Duration) float32 {
		return from + (to-from)*(float32(at)/float32(pulseFade))
	}
	switch at := d % (2 * (pulseHold + pulseFade)); {
	case at < pulseHold:
		return 1, pulseHold - at
	case at <= pulseHold+pulseFade:
		return fade(1, 0.5, at-pulseHold), 0
	case at < 2*pulseHold+pulseFade:
		return 0.5, 2*pulseHold + pulseFade - at
	default:
		return fade(0.5, 1, at-2*pulseHold-pulseFade), 0
	}
}

// Pulse is Tailwind's animate-pulse, while on says so, on an element that
// otherwise shows whole, a looping animation (Loop): 2 s from opacity rest to
// half and back to rest, on its cubic-bezier(0.4, 0, 0.6, 1). Give the style
// to the element once; it is made in a view.
func Pulse(rest float32, on func() bool) s.Attr {
	ease := ui.CubicBezier(0.4, 0, 0.6, 1)
	return ui.LiveOpacity(Loop(on, 1, func(d time.Duration) (float32, time.Duration) {
		t, from, to := float32(d%(2*time.Second))/float32(time.Second), rest, float32(0.5)
		if t > 1 {
			t, from, to = t-1, 0.5, rest
		}
		return from + (to-from)*ease(t), 0
	}))
}
