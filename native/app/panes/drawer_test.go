package panes

import (
	"math"
	"testing"
)

// The cases of web/src/hooks/useSwipeDrawers.test.ts but ignoresTouch's:
// what takes the finger sideways itself, a field, a selectable text, a
// terminal, keeps it here as the innermost element taking it.
func TestSwipeRules(t *testing.T) {
	t.Run("leaves the screen's sides to the system's Back gesture", func(t *testing.T) {
		for _, c := range []struct {
			x    float32
			want bool
		}{{EdgeWidth - 1, true}, {390 - EdgeWidth + 1, true}, {EdgeWidth, false}, {200, false}} {
			if got := InEdge(c.x, 390); got != c.want {
				t.Errorf("InEdge(%v) = %v", c.x, got)
			}
		}
	})
	t.Run("measures over the last 80 ms only", func(t *testing.T) {
		if v := VelocityOf([]Sample{{0, 0}, {10, 100}, {30, 140}, {50, 180}}); math.Abs(float64(v)-0.5) > 1e-6 {
			t.Errorf("velocity %v", v)
		}
	})
	t.Run("is still for a finger that rested before letting go", func(t *testing.T) {
		if v := VelocityOf([]Sample{{0, 0}, {100, 50}, {100, 300}}); v != 0 {
			t.Errorf("velocity %v", v)
		}
		if v := VelocityOf([]Sample{{40, 10}}); v != 0 {
			t.Errorf("velocity %v", v)
		}
	})
	t.Run("follows the finger 1:1 between shut and open", func(t *testing.T) {
		for _, c := range []struct {
			side            Side
			from, dx, width float32
			want            float32
		}{{Left, 0, 120, 300, 120}, {Left, 300, -100, 300, 200}, {Right, 0, -120, 390, 120}, {Right, 390, 100, 390, 290}} {
			if got := Openness(c.side, c.from, c.dx, c.width); got != c.want {
				t.Errorf("Openness(%+v) = %v", c, got)
			}
		}
	})
	t.Run("stops at either end", func(t *testing.T) {
		if Openness(Left, 0, -50, 300) != 0 || Openness(Left, 300, 80, 300) != 300 || Openness(Right, 0, 80, 390) != 0 {
			t.Error("past an end")
		}
	})
	t.Run("goes by distance when let go slowly", func(t *testing.T) {
		if !SettlesOpen(Left, 160, 300, 0) || SettlesOpen(Left, 140, 300, 0.1) || !SettlesOpen(Right, 200, 390, -0.1) {
			t.Error("by distance")
		}
	})
	t.Run("goes the way a fling went whatever the distance, back when reversed", func(t *testing.T) {
		if !SettlesOpen(Left, 40, 300, Fling) || SettlesOpen(Left, 280, 300, -Fling) || !SettlesOpen(Right, 40, 390, -Fling) || SettlesOpen(Right, 380, 390, Fling) {
			t.Error("by the fling")
		}
	})
}
