//go:build !js

package desktop

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestWindowPixelsAreAtItsDisplaysScale(t *testing.T) {
	displays := []mygo.Display{
		{Bounds: mygo.Rectangle{Width: 1536, Height: 960}, ScaleFactor: 1.25, Primary: true},
		{Bounds: mygo.Rectangle{X: 1536, Width: 1280, Height: 800}, ScaleFactor: 1.5},
	}
	scale, px := pixelsOn(mygo.Rectangle{X: 1600, Y: 10, Width: 1000, Height: 700}, displays)
	if scale != 1.5 || px != [2]int{1500, 1050} {
		t.Errorf("on the second display: %v, %v; want 1.5, [1500 1050]", scale, px)
	}
	scale, px = pixelsOn(mygo.Rectangle{Width: 1536, Height: 912}, displays)
	if scale != 1.25 || px != [2]int{1920, 1140} {
		t.Errorf("maximized on the first: %v, %v; want 1.25, [1920 1140]", scale, px)
	}
}
