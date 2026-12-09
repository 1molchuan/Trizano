//go:build !js

package desktop

import (
	"runtime/debug"
	"time"

	"github.com/egoist/mygo/ui"
)

// hiddenGrace is how long the window stays hidden before what can be built
// again is let go: a window hidden for a moment, as in switching between
// apps, is not worth a rebuild, one hidden for half a minute is not coming
// back at once. A variable for the test.
var hiddenGrace = 30 * time.Second

// trimWhenHidden calls trim, once the window has been hidden for hiddenGrace,
// whether the system says so (c.WindowHidden) or the shell does (away), and
// gives the memory back with it. Call it while a view is made. The wait
// is the clock's, not the window's: a hidden window draws no frames, so its
// own timers (Context.After) do not come due.
func trimWhenHidden(c *ui.Context, away ui.Reader[bool], trim func()) {
	var timer *time.Timer
	hidden := c.WindowHidden()
	ui.Watch(func() bool { return hidden.Get() || away.Get() }, func(hidden, _ bool) {
		if timer != nil {
			timer.Stop()
			timer = nil
		}
		if hidden {
			timer = time.AfterFunc(hiddenGrace, func() {
				c.Post(func() {
					trim()
					go debug.FreeOSMemory()
				})
			})
		}
	})
	ui.OnCleanup(func() {
		if timer != nil {
			timer.Stop()
		}
	})
}
