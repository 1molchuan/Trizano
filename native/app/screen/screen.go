// Package screen says how much room the window has, and whether it is in
// sight.
package screen

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// WideMin is the width in DIPs from which the sessions and the open session
// show side by side: the web's md breakpoint (useIsMobile is max-md, which the
// sidebar and the panes both follow, so a window is a phone under it for
// both), and a hardware keyboard is likely.
const WideMin = 768

var (
	awayMu sync.Mutex
	// aways are whether the shell of each window has it out of sight.
	aways = map[*ui.Context]*ui.Signal[bool]{}
)

func awayOf(c *ui.Context) *ui.Signal[bool] {
	awayMu.Lock()
	defer awayMu.Unlock()
	if _, ok := aways[c]; !ok {
		aways[c] = ui.NewSignal(false)
		OnClose(c, func() {
			awayMu.Lock()
			defer awayMu.Unlock()
			delete(aways, c)
		})
	}
	return aways[c]
}

var (
	closeMu sync.Mutex
	// closers are what each window's tables do as it closes, and closed
	// how many windows closed.
	closers = map[*ui.Context][]func(){}
	closed  int
)

// OnClose has fn run as the window of c closes (Close): what keeps something
// for each window, by its context, lets go of the window's then.
func OnClose(c *ui.Context, fn func()) {
	closeMu.Lock()
	defer closeMu.Unlock()
	closers[c] = append(closers[c], fn)
}

// Close says the window of c closed, and runs what OnClose was given for it.
// The view of a window that comes and goes, as a terminal's own, calls it in
// a cleanup at its top; the program's first window lasts as long as it does.
func Close(c *ui.Context) {
	closeMu.Lock()
	fns := closers[c]
	delete(closers, c)
	closed++
	closeMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// Windows is how many windows keep state by their contexts that they let go
// of as they close (OnClose), and how many closed: one that closed and is
// still counted leaks.
func Windows() (keeping, closedSoFar int) {
	closeMu.Lock()
	defer closeMu.Unlock()
	return len(closers), closed
}

// SetAway tells that the desktop's shell has hidden the window of c, as
// closing it to the tray does, or shown it again. The system does not say so:
// what c.WindowHidden reports is a window minimized or covered.
func SetAway(c *ui.Context, away bool) { awayOf(c).Set(away) }

// Hidden is whether the window of c is out of sight, by the system's word or
// the shell's: what polls or draws for the eye alone waits while it holds.
func Hidden(c *ui.Context) ui.Reader[bool] { return hidden{c.WindowHidden(), awayOf(c)} }

type hidden struct{ system, away ui.Reader[bool] }

func (h hidden) Get() bool  { return h.system.Get() || h.away.Get() }
func (h hidden) Peek() bool { return h.system.Peek() || h.away.Peek() }
