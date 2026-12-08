package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/state"
)

// paletteHooks are what the command palette asks of the window's other
// parts: the actions on a session, its scripts and its panes, and of those
// still to come, the IDE's commands, whose list is empty.
func paletteHooks(c *ui.Context) palette.Hooks {
	ps := panes.Use()
	// scope is the session's key in the panes' state.
	scope := func(key state.SessionKey) string { return key.Node + "/sessions/" + key.Session }
	return palette.Hooks{
		SessionActions: func(key state.SessionKey, rename func()) []palette.Action {
			var out []palette.Action
			for _, a := range session.Actions(c, key, session.Opts{Rename: rename}) {
				out = append(out, palette.Action{ID: a.ID, Label: a.Label, Icon: a.Icon, Disabled: a.Disabled, Run: a.Run})
			}
			return out
		},
		Rename: func(key state.SessionKey, title string) { session.Rename(c, key, title) },
		Scripts: func(key state.SessionKey) []palette.Script {
			var out []palette.Script
			for _, sc := range session.Scripts(c, key) {
				out = append(out, palette.Script{ID: sc.GetId(), Name: sc.GetName(), Command: sc.GetCommand(), Source: keys.ScriptSourceLabels[sc.GetSource()],
					Icon: scripts.Icons[sc.GetIcon()], Run: func() { session.RunScript(c, key, sc) }})
			}
			return out
		},
		OpenPane:      func(key state.SessionKey, kind layout.Kind) { ps.Open(scope(key), kind) },
		ToggleArea:    func(key state.SessionKey) { ps.ToggleArea(scope(key)) },
		CloseAllPanes: func(key state.SessionKey) { ps.CloseAll(scope(key)) },
		ShowContext:   func(key state.SessionKey) { session.ShowContext(c, key) },
		IDE:           func(nav.Route) []keys.IdeCommand { return nil },
	}
}
