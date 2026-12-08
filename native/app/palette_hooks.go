package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// paletteHooks are what the command palette asks of the parts of the client
// still to come: the actions on a session, its scripts, the panes, the IDE's
// commands. Those that show something say so; the lists are empty.
func paletteHooks(c *ui.Context) palette.Hooks {
	soon := func() { toast.Show(c, toast.Toast{Title: "这个功能还在迁移中"}) }
	return palette.Hooks{
		SessionActions: func(state.SessionKey, func()) []palette.Action { return nil },
		Rename:         func(state.SessionKey, string) { soon() },
		Scripts:        func(state.SessionKey) []palette.Script { return nil },
		OpenPane:       func(state.SessionKey, layout.Kind) { soon() },
		ToggleArea:     func(state.SessionKey) { soon() },
		CloseAllPanes:  func(state.SessionKey) { soon() },
		ShowContext:    func(state.SessionKey) { soon() },
		IDE:            func(nav.Route) []keys.IdeCommand { return nil },
	}
}
