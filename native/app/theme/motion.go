package theme

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Fade is Tailwind's transition of d on the properties flagged in t: its
// default timing function, cubic-bezier(0.4, 0, 0.2, 1) (--default-transition-timing-function).
// The flags are those of t, whose Animation is replaced.
func Fade(d time.Duration, t ui.Transition) *ui.Transition {
	t.Animation = ui.Animation{Duration: d, Ease: ui.CubicBezier(0.4, 0, 0.2, 1)}
	return &t
}

// The status pulse (the web's .status-pulse) holds whole for pulseHold, fades
// to half over pulseFade, holds there, and fades back, over and over: two
// seconds a round.
const (
	pulseHold = 800 * time.Millisecond
	pulseFade = 200 * time.Millisecond
)

// StatusPulse is the status pulse of the dot of work going on, while on says
// it is on screen (nil: always), from where it is made: each frame shows what
// keyframes playing it would. It draws frames only while it fades, a fifth of
// the time: through a hold, where keyframes would have the window draw one
// each refresh that changes nothing, a timer waits. Out of sight it waits
// whole, and starts again as it shows.
func StatusPulse(on func() bool) s.Attr {
	c := ui.Current()
	opacity := ui.NewSignal[float32](1)
	var start time.Time
	var cancel func()
	var loop *ui.FrameLoop
	// show sets the pulse at now, and reports whether it fades on: in a hold,
	// a timer starts the frames again at its end.
	show := func(now time.Time) bool {
		v, hold := statusPulseAt(now.Sub(start))
		opacity.Set(v)
		if hold == 0 {
			return true
		}
		cancel = c.After(hold, loop.Start)
		return false
	}
	loop = ui.OnFrame(func(f ui.Frame) bool { return show(f.Now) })
	loop.Stop()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	// begin starts it whole, which it holds first.
	begin := func() {
		start = c.Now()
		cancel = c.After(pulseHold, loop.Start)
	}
	ui.OnCleanup(stop)
	if on == nil {
		begin()
		return ui.LiveOpacity(opacity)
	}
	ui.Watch(on, func(now, _ bool) {
		stop()
		loop.Stop()
		opacity.Set(1)
		if now {
			begin()
		}
	})
	return ui.LiveOpacity(opacity)
}

// statusPulseAt is the status pulse's opacity d into it, worked out as MyGo's
// keyframes sample theirs, and how long it holds it from there (0 while it
// fades).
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
// otherwise shows whole and at opacity rest as it starts: 2 s of rest, half
// opacity in the middle, and rest again, on its cubic-bezier(0.4, 0, 0.6, 1).
// Give the style to the element once; it is made in a view.
func Pulse(rest float32, on func() bool) s.Attr {
	ease := ui.CubicBezier(0.4, 0, 0.6, 1)
	frames := []ui.Keyframe{{Value: rest}, {At: time.Second, Value: 0.5, Ease: ease}, {At: 2 * time.Second, Value: rest, Ease: ease}}
	opacity := ui.NewAnimated(1, ui.Animation{})
	ui.Watch(on, func(now, _ bool) {
		if now {
			opacity.Play(frames, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
			return
		}
		opacity.Stop()
		opacity.Jump(1)
	})
	return ui.LiveOpacity(opacity)
}
