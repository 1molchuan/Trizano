//go:build !js

package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
)

// hiddenGrace is how long the window stays hidden before what can be built
// again is let go: a window hidden for a moment, as in switching between
// apps, is not worth a rebuild, one hidden for half a minute is not coming
// back at once. awayGrace is how long it is in the background or hidden
// before the memory the program does not use goes back to the system: a
// person who turned to another app for a few seconds is done for now, and
// what they last did left garbage, and the room the collector keeps for
// more, which a quiet program keeps for minutes. Variables for the test.
var hiddenGrace, awayGrace = 30 * time.Second, 5 * time.Second

// trimWhenHidden calls trim, once the window has been hidden for hiddenGrace,
// whether the system says so or the shell does (screen.Hidden), and gives the
// memory back with it. Call it while a view is made.
func trimWhenHidden(c *ui.Context, trim func()) {
	after(c, screen.Hidden(c).Get, &hiddenGrace, func() {
		trim()
		go release()
	})
}

// releaseWhenAway gives the memory the program does not use back to the
// system once the window has been in the background or hidden for
// awayGrace. Call it while a view is made.
func releaseWhenAway(c *ui.Context) {
	active, hidden := c.WindowActive(), screen.Hidden(c)
	after(c, func() bool { return !active.Get() || hidden.Get() }, &awayGrace, func() { go release() })
}

// after calls fn, on the window's thread, each time cond has held for grace
// since it came to. The wait is the clock's, not the window's: a hidden
// window draws no frames, so its own timers (Context.After) do not come due.
func after(c *ui.Context, cond func() bool, grace *time.Duration, fn func()) {
	var timer *time.Timer
	ui.Watch(cond, func(on, _ bool) {
		if timer != nil {
			timer.Stop()
			timer = nil
		}
		if on {
			timer = time.AfterFunc(*grace, func() { c.Post(fn) })
		}
	})
	ui.OnCleanup(func() {
		if timer != nil {
			timer.Stop()
		}
	})
}
