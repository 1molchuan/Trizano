package palette

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// A key cap: h-5 min-w-5 rounded-md border bg-muted px-1.5, text-xs
	// medium at 75% of the text's color, centered.
	keycap = s.Of(s.Height(20), s.MinWidth(20), s.Padding(0, 6), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text.Alpha(0.75)))
	caps = s.Of(s.Gap(4), s.NoShrink(true))
)

// Kbd shows a shortcut ("mod+k") as one cap for each key, in this
// platform's names, as the web's Kbd.
func Kbd(shortcut string) {
	ui.Row().Style(caps).Label(keys.Label(shortcut)).Children(func() {
		for _, k := range keys.Caps(shortcut) {
			ui.Box().Style(keycap).Children(func() { ui.Text(k) })
		}
	})
}
