package theme

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Fade is Tailwind's transition of d on the properties flagged in t: its
// default timing function, cubic-bezier(0.4, 0, 0.2, 1) (--default-transition-timing-function).
// The flags are those of t, whose Animation is replaced.
func Fade(d time.Duration, t ui.Transition) *ui.Transition {
	t.Animation = ui.Animation{Duration: d, Ease: ui.CubicBezier(0.4, 0, 0.2, 1)}
	return &t
}
