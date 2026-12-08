// Trizano-native is the Trizano client drawn by MyGo itself, with no webview:
// one program for desktops and, compiled to WebAssembly, for browsers.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/live"
	"github.com/1molchuan/trizano/native/state"
)

func view() {
	theme.Use()
	m := state.New()
	if useFixture() {
		app.View(m, fixture.New(m))
		return
	}
	hub := ui.NewSignalFunc(client.Saved(), nil)
	ui.Dynamic(func() {
		h := hub.Get()
		if h == nil {
			connect.View(hub.Set)
			return
		}
		app.View(m, live.Start(m, h))
	})
}

func main() {
	if subcommand() {
		return
	}
	mygo.App.SetLanguages(theme.Locale)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Trizano", Width: 1200, Height: 800, Content: ui.View(view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
