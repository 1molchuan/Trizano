// Package timeline shows the timeline of the open session.
package timeline

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
)

// View makes the timeline.
func View(m *state.App, act state.Actions) {
	ui.Text("timeline")
}
