//go:build !js

package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/titlebar"
)

// What the program is doing, in the middle of the window, as the web's
// Connecting screen: main gap-3 p-4, the mark of text-base semibold tracking-tight
// at size-7, and below it what is going on, text-xs muted.
var (
	statusPage = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16), theme.Body, s.Background(s.Palette.Background))
	statusMark = s.Of(s.Gap(8))
	statusName = s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.LetterSpacing(-0.4))
	statusText = s.Of(s.Gap(8), theme.TextXS, s.TextColor(s.Palette.TextMuted))
)

// dragStrip is the web's top-0 h-10 strip that drags the window.
const dragStrip = 40

func statusView(text *ui.Signal[string]) {
	ui.Column().Style(statusPage).Children(func() {
		titlebar.Strip(dragStrip)
		ui.Row().Style(statusMark).Children(func() {
			ui.Image(icon.Logo).Style(s.Width(28), s.Height(28))
			ui.Text("Trizano").Style(statusName)
		})
		ui.Row().Style(statusText).Children(func() {
			icon.Spinner(14, "进行中")
			ui.Text(text)
		})
	})
}
