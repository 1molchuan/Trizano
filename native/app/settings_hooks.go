package app

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/hubupdate"
	"github.com/1molchuan/trizano/native/app/ide"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/settingsui"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// settingsHooks are what the settings ask of the other parts of the client:
// the composer's pickers, the IDE's settings.json, and the sound and the
// system notification of the notifications' test.
func settingsHooks(c *ui.Context, m *state.App, act state.Actions) settingsui.Hooks {
	n := nav.Use()
	// The pickers are in no composer's footer: they keep their words, and
	// nothing they choose is on its way.
	free := composer.Footer{Width: func() float32 { return math.MaxFloat32 }, Touch: func() bool { return false }}
	idle := func() bool { return false }
	hooks := settingsui.Hooks{
		Pickers: func(n *state.Node, value func() *settings.NewSessionPrefs, choose func(*settings.NewSessionPrefs)) {
			composer.ModelPicker(act, n, func() composer.Choice {
				v := value()
				return composer.Choice{Agent: v.Agent, Model: v.Model, Options: v.Options}
			}, func(next composer.Choice) {
				v := *value()
				v.Agent, v.Model, v.Options = next.Agent, next.Model, next.Options
				choose(&v)
			}, composer.PickerOptions{Busy: idle, Footer: free})
			ui.DynamicOn(func() string { return value().Agent }, func(id string) {
				agents := n.Agents.Peek()
				a := agents[slices.IndexFunc(agents, func(a *nodev1.Agent) bool { return a.GetId() == id })]
				composer.ModeMenu(a, func() string { return value().Mode }, func(mode string) {
					v := *value()
					v.Mode = mode
					choose(&v)
				}, idle, free)
				composer.PlanToggle(a, func() bool { return value().Plan }, func(plan bool) {
					v := *value()
					v.Plan = plan
					choose(&v)
				}, idle, free)
			})
		},
		OpenSettingsJSON: func() { ide.OpenSettingsJSON(c, m, n) },
		OpenUserSnippets: func() { ide.OpenUserSnippets(c, m, n) },
		Beep:             func() { notify.PlaySound(notify.Completed) },
		Notify:           func(title, body string, fail func(error)) { notify.Show(c, title, body, fail) },
	}
	if appshell.Current != nil {
		hooks.DesktopVersion = func() (string, hubupdate.Mode) {
			st := appshell.Current.State()
			return st.Version, hubupdate.Mode(st.Mode)
		}
	}
	return hooks
}
