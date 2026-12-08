// Package sidebar lists the sessions of every node, and opens the one clicked.
package sidebar

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
)

// View makes the sidebar.
func View(m *state.App, act state.Actions) {
	ui.Text("sidebar")
}
