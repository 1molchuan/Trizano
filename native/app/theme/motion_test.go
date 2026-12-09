package theme_test

import (
	"bytes"
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

// statusPulse is the status pulse as keyframes played it.
var statusPulse = []ui.Keyframe{{Value: 1}, {At: 800 * time.Millisecond, Value: 1}, {At: time.Second, Value: 0.5}, {At: 1800 * time.Millisecond, Value: 0.5}, {At: 2 * time.Second, Value: 1}}

// TestStatusPulseDrawsTheSame checks that StatusPulse draws what the keyframes
// drew, step by step over two rounds, and has the window draw no frame while
// it holds; that out of sight it waits whole with no frame and no timer; and
// that it starts again as it shows, as keyframes made then would.
func TestStatusPulseDrawsTheSame(t *testing.T) {
	const step = 40 * time.Millisecond
	// made is when the last view was made, as its context tells.
	var made func() time.Duration
	dot := func(pulse func() s.Attr) *ui.Tester {
		return ui.NewTester(func() {
			c := ui.Current()
			at := c.Now()
			made = func() time.Duration { return c.Now().Sub(at) }
			ui.Box().Style(s.Width(16), s.Height(16), s.Background(s.RGB(200, 90, 40)), pulse())
		}, 24, 24)
	}
	keyframes := func() s.Attr {
		return ui.LiveOpacity(ui.Keyframes(statusPulse, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))
	}
	// shots steps tt over two rounds, and tells at each step whether the
	// window asks for a frame after its last, how long since the pulse began.
	shots := func(tt *ui.Tester, since func() time.Duration) ([]*image.RGBA, map[time.Duration]bool) {
		var imgs []*image.RGBA
		asked := map[time.Duration]bool{}
		for range 4 * time.Second / step {
			tt.Advance(step)
			imgs = append(imgs, tt.Image())
			asked[since()] = tt.Animating() || tt.FrameRequested()
		}
		return imgs, asked
	}
	compare := func(what string, got, want []*image.RGBA) {
		for i := range want {
			if !bytes.Equal(got[i].Pix, want[i].Pix) {
				t.Errorf("%s: step %d draws other than the keyframes", what, i+1)
			}
		}
	}

	shown := ui.NewSignal(true)
	tt := dot(func() s.Attr { return theme.StatusPulse(shown.Get) })
	got, asked := shots(tt, made)
	want, _ := shots(dot(keyframes), made)
	compare("shown", got, want)
	for at, a := range asked {
		// Each fade, of 200 ms, starts 800 ms into a second; the frame
		// after its end sees it held.
		in := (at - 800*time.Millisecond) % time.Second
		if fading := in >= 0 && in <= 216*time.Millisecond; a && !fading {
			t.Errorf("%v in, while it holds, the window asks for frames", at)
		}
	}

	shown.Set(false)
	tt.Advance(time.Second)
	if tt.Animating() || tt.FrameRequested() || tt.Timers() != 0 {
		t.Error("out of sight, the pulse still asks for frames or waits on a timer")
	}
	whole := dot(func() s.Attr { return s.Of() }).Image()
	if !bytes.Equal(tt.Image().Pix, whole.Pix) {
		t.Error("out of sight, the dot is not whole")
	}
	// As a Tester's first frame follows the view it makes.
	shown.Set(true)
	tt.Frame()
	got, _ = shots(tt, made)
	compare("shown again", got, want)
}
