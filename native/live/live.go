// Package live keeps a model in step with a hub: it follows the hub's event
// stream, loads what views open, and sends what they ask for.
package live

import (
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
)

// Start follows the hub into m for as long as the view it is called in lasts,
// and returns the actions that reach the hub. Call it while a view is made.
func Start(m *state.App, hub *client.Hub) state.Actions { panic("live.Start: not implemented") }
