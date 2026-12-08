// Trizano-native is the Trizano client drawn by MyGo itself, with no webview:
// one program for desktops and, compiled to WebAssembly, for browsers.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/live"
	"github.com/1molchuan/trizano/native/state"
)

func view() {
	theme.Use()
	st, split, ps := store.Use(), layout.UseSplit(), panes.Use()
	// What waits to be written goes to the file before the program ends:
	// the split and the panes' a moment after their last change, then the
	// store's.
	mygo.App.OnQuit(func() {
		split.Flush()
		ps.Flush()
		if err := st.Flush(); err != nil {
			log.Print(err)
		}
	})
	m := state.New()
	if useFixture() {
		app.View(m, fixture.New(m))
		return
	}
	hub := ui.NewSignalFunc(client.Saved(), nil)
	ui.DynamicOn(hub.Get, func(h *client.Hub) {
		if h == nil {
			connect.View(hub.Set)
			return
		}
		setHub(h)
		app.Window(m, live.Start(m, h), func() { connect.View(hub.Set) })
	})
}

func main() {
	if subcommand() {
		return
	}
	mygo.App.SetLanguages(theme.Locale)
	registerScheme()
	mygo.App.WhenReady(func() {
		useWindow(mygo.NewWindow(mygo.WindowOptions{Title: "Trizano", Width: 1200, Height: 800, Content: ui.View(view)}))
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
