package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/state"
)

// paletteHooks are what the command palette asks of the window's other
// parts: the panes of a session, and of those still to come, the actions on
// a session, its scripts and the IDE's commands. Of the latter, those that
// show something say so; the lists are empty.
func paletteHooks(c *ui.Context) palette.Hooks {
	soon := func() { migrating(c) }
	ps := panes.Use()
	// scope is the session's key in the panes' state.
	scope := func(key state.SessionKey) string { return key.Node + "/sessions/" + key.Session }
	return palette.Hooks{
		SessionActions: func(state.SessionKey, func()) []palette.Action { return nil },
		Rename:         func(state.SessionKey, string) { soon() },
		Scripts:        func(state.SessionKey) []palette.Script { return nil },
		OpenPane:       func(key state.SessionKey, kind layout.Kind) { ps.Open(scope(key), kind) },
		ToggleArea:     func(key state.SessionKey) { ps.ToggleArea(scope(key)) },
		CloseAllPanes:  func(key state.SessionKey) { ps.CloseAll(scope(key)) },
		ShowContext:    func(state.SessionKey) { soon() },
		IDE:            func(nav.Route) []keys.IdeCommand { return nil },
	}
}
