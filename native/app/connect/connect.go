//go:build !js

// Package connect pairs this device with a hub.
package connect

import (
	"context"
	"os"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
)

var (
	// The form is the web's sign-in card, max-w-md, on the page's face with
	// p-4 around it, which keeps it off the edges of a phone's screen.
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(16), theme.Body, s.Background(s.Palette.Background))
	card  = s.Of(s.Width(s.Fill), s.MaxWidth(448), s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	head  = s.Of(s.Padding(24, 24, 16, 24), s.Gap(6))
	brand = s.Of(s.Gap(8), s.Margin(0, 0, 8, 0), s.FontWeight(s.Semibold), s.LetterSpacing(-0.35))
	title = s.Of(s.FontSize(18), s.FixedLineHeight(18), s.FontWeight(s.Semibold))
	panel = s.Of(s.Padding(0, 24, 24, 24), s.Gap(14))
	// The address sits in a box of its own, as the web's remote mode.
	box   = s.Of(s.Gap(8), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.2)))
	label = s.Of(s.Gap(6), theme.TextXS, s.FontWeight(s.Medium))
	input = s.Of(theme.Field, theme.TextXS, s.FixedLineHeight(30))
	alert = s.Of(s.Padding(12, 14), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.32)), s.Background(s.Palette.Warning.Alpha(0.04)), theme.TextXS, muted)
)

// Pair pairs this device with the hub at the address, showing the code the
// owner compares through code, and returns the hub signed in. By default it
// pairs in the default vault under the name of this machine; a desktop app
// that keeps the hubs itself sets its own.
var Pair = pairHere

func pairHere(ctx context.Context, addr string, code func(string)) (*client.Hub, error) {
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	return client.Pair(ctx, client.DefaultVault(), addr, "Trizano Native · "+host, code)
}

// View makes the pairing screen, and calls done with the hub once it let this
// device in.
func View(done func(*client.Hub)) {
	if shell.Current != nil {
		desktopView(done)
		return
	}
	c := ui.Current()
	addr := ui.NewSignal("")
	// code is the pairing's code while the owner is to approve it.
	code := ui.NewSignal("")
	failure := ui.NewSignal("")
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	// submit pairs with the address typed, in place of a pairing still going.
	submit := func() {
		cancel()
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		code.Set("")
		failure.Set("")
		go func() {
			h, err := Pair(ctx, addr.Peek(), func(got string) {
				c.Post(func() { code.Set(got) })
			})
			c.Post(func() {
				switch {
				case ctx.Err() != nil: // replaced by a later submit, or the view went
				case err != nil:
					code.Set("")
					failure.Set(err.Error())
				default:
					done(h)
				}
			})
		}()
	}
	ui.Column().Style(page).Children(func() {
		ui.Column().Style(card).Children(func() {
			ui.Column().Style(head).Children(func() {
				ui.Row().Style(brand).Children(func() {
					ui.Image(icon.Logo).Style(s.Width(24), s.Height(24))
					ui.Text("Trizano")
				})
				ui.Text("连接 hub").Style(title)
				ui.Text("输入地址后按回车。").Style(muted)
			})
			ui.Column().Style(panel).Children(func() {
				ui.Column().Style(box).Children(func() {
					ui.Row().Style(label).Children(func() {
						icon.Of(icon.Globe, 14).Style(muted)
						ui.Text("hub 地址")
					})
					ui.TextInput(addr).Placeholder("https://hub.example.com").OnSubmit(submit).AutoFocus().Style(input).Label("hub 地址")
				})
				ui.Show(func() bool { return failure.Get() != "" }, func() {
					ui.Text(failure).Style(alert)
				})
				ui.Show(func() bool { return code.Get() != "" }, func() {
					pairingCode(code.Get, func() string { return "等待主人批准…" })
				})
			})
		})
	})
}
