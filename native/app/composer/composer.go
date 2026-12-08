// Package composer is where the user writes to the open session.
package composer

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
)

// View makes the composer.
func View(m *state.App, act state.Actions) {
	ui.Text("composer")
}
