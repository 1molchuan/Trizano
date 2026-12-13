//go:build !js

// Trizano-native is the Trizano client drawn by MyGo itself, with no webview:
// one program for desktops and, compiled to WebAssembly, for browsers (main_js.go).
package main

import (
	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/desktop"
)

func main() {
	if subcommand() {
		return
	}
	desktop.Main(mygo.WindowOptions{Title: "Trizano", Width: 1200, Height: 800}, &desktop.Program{Saved: client.Saved})
}
