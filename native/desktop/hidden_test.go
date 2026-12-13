//go:build !js

package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
)

func TestHiddenWindowTrimsAfterTheGraceOnly(t *testing.T) {
	trimmed := 0
	var c *ui.Context
	tt := ui.NewTester(func() {
		c = ui.Current()
		trimWhenHidden(c, func() { trimmed++ })
	}, 400, 300)
	hiddenGrace = 300 * time.Millisecond
	screen.SetAway(c, true)
	tt.Frame()
	screen.SetAway(c, false)
	tt.Frame()
	time.Sleep(500 * time.Millisecond)
	tt.Frame()
	if trimmed != 0 {
		t.Fatalf("trimmed %d times in a window shown again before the grace", trimmed)
	}
	hiddenGrace = 20 * time.Millisecond
	screen.SetAway(c, true)
	tt.Frame()
	time.Sleep(200 * time.Millisecond)
	tt.Frame()
	if trimmed != 1 {
		t.Errorf("trimmed %d times after the grace, want 1", trimmed)
	}
}
