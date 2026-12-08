package main

import (
	"fmt"
	"testing"

	"github.com/1molchuan/trizano/native/desktop"
	"github.com/1molchuan/trizano/native/state"
)

// TestTrayListsFiveWaiting: the tray lists the first five sessions that wait
// and says how many more do.
func TestTrayListsFiveWaiting(t *testing.T) {
	waiting := func(n int) []desktop.Waiting {
		var items []desktop.Waiting
		for i := range n {
			items = append(items, desktop.Waiting{Key: state.SessionKey{Node: "n", Session: fmt.Sprint("s", i)}})
		}
		return items
	}
	for _, c := range []struct{ n, shown, extra int }{{0, 0, 0}, {3, 3, 0}, {5, 5, 0}, {8, 5, 3}} {
		shown, extra := trayWaiting(waiting(c.n))
		if len(shown) != c.shown || extra != c.extra {
			t.Errorf("%d wait: shown %d, %d more; want %d, %d", c.n, len(shown), extra, c.shown, c.extra)
		}
		if c.n > 0 && shown[0].Key.Session != "s0" {
			t.Errorf("the first is not first: %v", shown[0].Key)
		}
	}
}
