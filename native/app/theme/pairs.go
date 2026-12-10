package theme

import (
	"sync"
	"sync/atomic"
	_ "unsafe" // for go:linkname

	s "github.com/egoist/mygo/style"
)

// MyGo gives a window's theme 20 colors that follow it (s.Palette). Every other
// color that follows light and dark is a pair of s.LightDark, interned in a
// table of the style package whose entries are written once, with no way to
// change one. This package has more than 20 tokens that a preset changes, so
// the pairs of those are written here, in that table, and the window's theme
// is set again, which repaints it all: a color of a pair is resolved as it
// paints, not kept by the style that holds it.
//
// adaptive is style's variable of that name, as of v1.0.0-beta.10; TestDynamic
// checks the layout still holds.
//
//go:linkname adaptive github.com/egoist/mygo/style.adaptive
var adaptive struct {
	sync.Mutex
	pairs [256 - 32][2]s.Color
	index map[[2]s.Color]uint8
	n     atomic.Uint32
}

// dynamic is a token of the palette that follows the preset: the pair of
// adaptive that holds it, and how it is read from a palette's properties.
type dynamic struct {
	slot uint32
	of   func(v Vars, dark bool) s.Color
}

var dynamics []dynamic

// dyn makes a color that shows of(vars) of the palette in use, light or dark.
// Its pair starts as two colors no other pair has, so that LightDark makes a
// pair of its own; apply writes what it shows.
func dyn(of func(v Vars, dark bool) s.Color) s.Color {
	i := uint8(len(dynamics))
	c := s.LightDark(s.RGBA(i, 1, 2, 0), s.RGBA(i, 3, 4, 0))
	dynamics = append(dynamics, dynamic{adaptive.n.Load() - 1, of})
	return c
}

// prop is a token that is a custom property of the palette.
func prop(name string) s.Color {
	return dyn(func(v Vars, _ bool) s.Color { return v.Color(name) })
}

// write sets what every dynamic token shows in a light and in a dark window.
func write(light, dark Vars, lightDark, darkDark bool) {
	adaptive.Lock()
	defer adaptive.Unlock()
	for _, d := range dynamics {
		adaptive.pairs[d.slot] = [2]s.Color{d.of(light, lightDark), d.of(dark, darkDark)}
	}
}
