package connect

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	muted = s.TextColor(s.Palette.TextMuted)
	// The code is text-3xl in the code font, its digits 0.35em apart.
	digits  = s.Of(theme.Text3XL, s.FontWeight(s.Semibold), s.LetterSpacing(10.5))
	waiting = s.Of(s.Gap(8), s.Justify(s.Center), theme.TextXS, muted)
	// The command box: rounded-lg border bg-muted/40 p-2.5 text-xs.
	approve = s.Of(s.Gap(4), s.Padding(10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), theme.TextXS)
)

// pairingCode shows the code the owner compares, what the pairing waits
// for, and how to approve it, as the web's PairingCode.
func pairingCode(code, status func() string) {
	ui.Column().Style(s.Gap(12)).Children(func() {
		ui.Row().Style(s.Justify(s.Center)).Children(func() { ui.Text(code).Label("验证码").Style(digits) })
		ui.Row().Style(waiting).Children(func() {
			icon.Spinner(12, "等待")
			ui.Text(status)
		})
		ui.Column().Style(approve).Children(func() {
			ui.Text("在已登录的设备上点「批准」，或在 hub 所在的机器上运行：").Style(muted)
			ui.Text(func() string { return "trizano-carbon approve " + code() }).Selectable()
		})
	})
}
