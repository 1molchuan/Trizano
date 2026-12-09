package theme_test

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

// TestLoopsTickAtTheirRate checks a looping animation: at each tick it shows
// its curve at that time, at LoopRate frames a second at most; in a window in
// the background or hidden it rests with no frame and no timer, and starts
// over as the window is active again.
func TestLoopsTickAtTheirRate(t *testing.T) {
	wave := theme.Wave(3*time.Second, 0.45, 0)
	var c *ui.Context
	var v *ui.Animated
	var made time.Time
	tt := ui.NewTester(func() {
		c = ui.Current()
		made = c.Now()
		v = theme.Loop(nil, 1, wave)
		ui.Box().Style(s.Width(16), s.Height(16), s.Background(s.RGB(200, 90, 40)), ui.LiveOpacity(v))
	}, 24, 24)
	// at is the curve at the last tick, from start.
	at := func(start time.Time) float32 {
		tick := theme.NextTick(c.Now()).Add(-time.Second / theme.LoopRate)
		x, _ := wave(tick.Sub(start))
		return x
	}
	frames, from := tt.Stats().Frames, c.Now()
	for range 20 {
		tt.Advance(100 * time.Millisecond)
		if got, want := v.Peek(), at(made); got != want {
			t.Fatalf("%v in, the loop is %v, want %v", c.Now().Sub(made), got, want)
		}
	}
	if n, most := tt.Stats().Frames-frames, int(c.Now().Sub(from)*theme.LoopRate/time.Second)+1; n > most {
		t.Errorf("in %v the loop drew %d frames, more than %d", c.Now().Sub(from), n, most)
	}

	tt.SetWindowActive(false)
	tt.Frame()
	frames = tt.Stats().Frames
	tt.Advance(time.Second)
	if v.Peek() != 1 || tt.Stats().Frames != frames || tt.Timers() != 0 {
		t.Errorf("in the background the loop is %v, drew %d frames, waits on %d timers", v.Peek(), tt.Stats().Frames-frames, tt.Timers())
	}
	again := c.Now()
	tt.SetWindowActive(true)
	tt.Advance(500 * time.Millisecond)
	if got, want := v.Peek(), at(again); got != want {
		t.Errorf("active again, the loop is %v, want %v as started over", got, want)
	}
	tt.SetWindowHidden(true)
	tt.Frame()
	frames = tt.Stats().Frames
	tt.Advance(time.Second)
	if v.Peek() != 1 || tt.Stats().Frames != frames || tt.Timers() != 0 {
		t.Errorf("hidden, the loop is %v, drew %d frames, waits on %d timers", v.Peek(), tt.Stats().Frames-frames, tt.Timers())
	}
}

// TestStatusPulseDrawsNothingWhileItHolds checks that the status pulse asks
// for no frame through its holds, and moves while it fades.
func TestStatusPulseDrawsNothingWhileItHolds(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.Background(s.RGB(200, 90, 40)), theme.StatusPulse(nil))
	}, 24, 24)
	frames := tt.Stats().Frames
	tt.Advance(700 * time.Millisecond)
	if n := tt.Stats().Frames - frames; n != 0 {
		t.Errorf("holding whole, the pulse drew %d frames", n)
	}
	tt.Advance(400 * time.Millisecond)
	if n := tt.Stats().Frames - frames; n == 0 || n > 4 {
		t.Errorf("fading to half over 200 ms, the pulse drew %d frames", n)
	}
	frames = tt.Stats().Frames
	tt.Advance(600 * time.Millisecond)
	if n := tt.Stats().Frames - frames; n != 0 {
		t.Errorf("holding at half, the pulse drew %d frames", n)
	}
}
