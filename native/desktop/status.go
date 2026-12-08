//go:build !js

package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

// What the program is doing, in the middle of the window.
var (
	statusPage = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(16), theme.Body, s.Background(s.Palette.Background))
	statusText = s.Of(s.TextColor(s.Palette.TextMuted))
)

func statusView(text *ui.Signal[string]) {
	ui.Column().Style(statusPage).Children(func() { ui.Text(text).Style(statusText) })
}
