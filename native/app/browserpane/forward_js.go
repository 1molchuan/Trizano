package browserpane

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/state"
)

// forwardHandle is what the pane asks of a forwarded page.
type forwardHandle struct{ nav func(op string) }

type forwardProps struct {
	m          *state.App
	act        state.Actions
	p          panes.Props
	tab        *ForwardTab
	container  ui.Reader[ui.Size]
	annotating *ui.Signal[bool]
	spaceHeld  func() bool
	handle     *forwardHandle
}

// forwardSurface is never made in a browser, which has no forwarded tabs.
func forwardSurface(forwardProps) {}
