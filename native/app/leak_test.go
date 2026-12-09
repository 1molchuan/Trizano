package app

// Leaks, a test: what a page or a pane made goes with it. Going to a
// session and back, and opening and closing its panes, round after round,
// leave the live heap as it was once the first rounds settled what is
// cached; a view something long-lived still holds (a composer in MyGo's
// touch handlers, a file pane or a terminal's screen in its drop handlers)
// leaves a hundred objects or more each round.

import (
	"runtime"
	"testing"
	"time"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
)

// leakRounds is how many rounds are counted, after as many that settle the
// caches; perRound is the live objects a round may leave. A round leaves
// some ten: MyGo keeps the few bytes of a gone element's touch handler and
// drag value until its node is reused, and its Tester a line for each
// signal a view's body writes. A view held whole left 145 to 270.
const (
	leakRounds = 12
	perRound   = 40
)

// grows returns the live objects that round leaves each time, on average.
func grows(round func()) float64 {
	live := func() int64 {
		// The fixture's terminals end their side of a socket on goroutines
		// of their own.
		time.Sleep(200 * time.Millisecond)
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return int64(ms.HeapObjects)
	}
	for range leakRounds {
		round()
	}
	before := live()
	for range leakRounds {
		round()
	}
	return float64(live()-before) / leakRounds
}

func TestPagesAndPanesLetGoOfWhatTheyMade(t *testing.T) {
	var ps *layout.Panes
	tt, _, n := win(t, 1400, 900, func() { ps = panes.Use() })
	show := func(route string) {
		n.Replace(nav.Parse(route))
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	const scope = "mac-mini/sessions/s1"
	for _, r := range []struct {
		name  string
		round func()
	}{
		{"home and a session waiting on an approval", func() { show("/"); show("/s/mac-mini/s1") }},
		{"a session's files and terminal opened and closed", func() {
			for _, k := range []layout.Kind{layout.Files, layout.Terminal} {
				ps.Open(scope, k)
				tt.Frame()
				tt.Advance(300 * time.Millisecond)
				ps.Close(scope, k)
				tt.Frame()
			}
		}},
	} {
		if got := grows(func() { r.round(); tt.Advance(time.Minute) }); got > perRound {
			t.Errorf("%s: %.1f objects stay each round, want %d at most", r.name, got, perRound)
		}
	}
}
