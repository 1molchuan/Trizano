//go:build !js

package desktop

// Leaks, a test: a terminal's window goes whole as it closes. Of the windows
// opened and closed, all but the last few, which a resize timer or the
// reactive graph's free list may hold a moment longer, are collected; one
// the tables kept for each window still held (its settings, history, keys
// and panes) stayed, its engine, elements and styles with it.

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

func TestClosedTerminalWindowsGoWhole(t *testing.T) {
	var m *state.App
	var act state.Actions
	main := ui.NewTester(func() {
		theme.Use()
		m = state.New()
		act = fixture.NewInstant(m)
	}, 1200, 800)
	t.Cleanup(main.Close)
	var gone atomic.Int32
	const windows, held = 12, 3
	for range windows {
		w := ui.NewTester(func() {
			popoutView(m, act, "mac-mini", "t1", func() {})
			runtime.AddCleanup(ui.Current(), func(*atomic.Int32) { gone.Add(1) }, &gone)
		}, 800, 500)
		w.Advance(time.Second)
		w.Close()
		main.Frame()
	}
	for deadline := time.Now().Add(5 * time.Second); gone.Load() < windows-held && time.Now().Before(deadline); {
		runtime.GC()
		time.Sleep(50 * time.Millisecond)
	}
	if n := gone.Load(); n < windows-held {
		t.Errorf("%d of %d windows closed were collected", n, windows)
	}
}
