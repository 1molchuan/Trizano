package main

import (
	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/client"
)

// A browser has no web views: its frames reach the hub as the page does.
func setHub(*client.Hub)     {}
func registerScheme()        {}
func useWindow(*mygo.Window) {}
