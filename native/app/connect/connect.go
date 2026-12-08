//go:build !js

// Package connect pairs this device with a hub.
package connect

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/client"
)

var (
	// The padding keeps the form off the edges of a phone's screen.
	page = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24))
	// 360 DIPs is a phone's width, which a small form needs no more than.
	form  = s.Of(s.Width(s.Fill), s.MaxWidth(360), s.Gap(16))
	muted = s.TextColor(s.Palette.TextMuted)
)

// View makes the pairing screen, and calls done with the hub once it let this
// device in.
func View(done func(*client.Hub)) {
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
			h, err := client.Pair(ctx, addr.Peek(), func(got string) {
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
		ui.Column().Style(form).Children(func() {
			ui.Text("连接 hub").Style(s.FontWeight(s.Semibold), s.FontSize(func() float32 { return c.Theme().Rem(1.5) }))
			ui.Field("hub 地址", func() {
				ui.TextInput(addr).Placeholder("https://hub.example.com").OnSubmit(submit).AutoFocus()
			}).Description("输入地址后按回车。").Error(failure)
			ui.Show(func() bool { return code.Get() != "" }, func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text(code).Style(s.FontWeight(s.Bold), s.LetterSpacing(4), s.FontSize(func() float32 { return c.Theme().Rem(2.5) }))
					ui.Column().Style(muted).Children(func() {
						ui.Text("在已登录的设备上批准，或在 hub 上运行")
						ui.Textf("trizano-carbon approve %s", code)
					})
				})
			})
		})
	})
}
