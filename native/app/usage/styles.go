package usage

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

// The widths of the web's breakpoints, which Tailwind measures on the viewport.
const (
	// sm is where the page's padding grows, the small buttons shrink and
	// show their words, and the dialog stops being a sheet.
	sm = 640
	// md is where the quota cards go two to a row, and the IDE button shows.
	md = 768
	// lg is where the KPI cards go four to a row, and the tables two.
	lg = 1024
)

var (
	muted   = s.TextColor(s.Palette.TextMuted)
	oneLine = s.Of(s.SingleLine(true), s.MinWidth(0))
	// h2 is a section's heading: font-medium text-sm.
	h2 = s.Of(theme.TextSM, s.FontWeight(s.Medium))
	// surface is .surface-card with rounded-card: the card's face, a border
	// and a faint shadow.
	surface = s.Of(theme.CardBox, s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.04)}))
)

// from reports whether the window is as wide as width, for a binding.
func from(width float32) func() bool {
	size := ui.Current().Size()
	return func() bool { return size.Get().Width >= width }
}

// either is the style yes while on holds and no while it does not.
func either(on func() bool, yes, no s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		if on() {
			return yes
		}
		return no
	})
}

// not negates a condition.
func not(f func() bool) func() bool { return func() bool { return !f() } }
