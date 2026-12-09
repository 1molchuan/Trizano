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
