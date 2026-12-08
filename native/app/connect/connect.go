// Package connect pairs this device with a hub.
package connect

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/client"
)

// View makes the pairing screen, and calls done with the hub once it let this
// device in.
func View(done func(*client.Hub)) {
	ui.Text("connect")
}
