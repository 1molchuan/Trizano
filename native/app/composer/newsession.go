package composer

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Start is what the composer of a session still to be made (the web's
// Composer as NewSession uses it) is given: the machine it uploads to, where
// its draft is kept, and what sending does, in place of sending a message.
type Start struct {
	// Node is the machine attachments upload to.
	Node string
	// Scope is the draft's key; its text is kept by the scope Drafts.Link
	// linked it to, if any.
	Scope string
	// Hooks let the IDE attach the same pending quotes as an existing chat.
	Hooks Hooks
	// Workspace and Agent are the ones the / and @ menus draw from.
	Workspace, Agent func() string
	// Placeholder is what the empty input says.
	Placeholder func() string
	// Disabled says the input is not ready: no machine, workspace or agent.
	Disabled func() bool
	// Send makes the session of the text and the uploaded attachments, and
	// tells done whether it was made; the text then leaves the composer.
	Send func(text string, attachments []string, done func(ok bool))
}

// StartView makes the composer of a session still to be made, with the
// pickers of the footer in slots (their session is a stand-in). The page
// around it gives it its column, as the new session page's .chat-content.
func StartView(m *state.App, act state.Actions, st *Start, slots Slots) {
	// The menus read a session's workspace and agent: a stand-in session
	// holds the ones of the page.
	se := &state.Session{Key: state.SessionKey{Node: st.Node}, Info: ui.NewSignalFunc[*nodev1.Session](nil, nil)}
	ui.Watch(func() [2]string { return [2]string{st.Workspace(), st.Agent()} }, func(v, _ [2]string) {
		se.Info.Set(&nodev1.Session{Workspace: v[0], Agent: v[1]})
	})
	panel(m, act, se, slots, st.Hooks, st)
}

// StartSlots supplies the same model, mode and plan controls to embedded drafts.
func StartSlots(act state.Actions, node *state.Node, choice *ui.Memo[*settings.NewSessionPrefs], picked *ui.Signal[*settings.NewSessionPrefs], agent *ui.Memo[*nodev1.Agent]) Slots {
	change := func(edit func(*settings.NewSessionPrefs)) {
		v := *choice.Peek()
		edit(&v)
		picked.Set(&v)
	}
	idle := func() bool { return false }
	return Slots{
		Model: func(_ *state.Session, f Footer) {
			ui.Show(func() bool { return agent.Get() != nil }, func() {
				ModelPicker(act, node, func() Choice {
					v := choice.Get()
					return Choice{Agent: v.Agent, Model: v.Model, Options: v.Options}
				}, func(next Choice) {
					change(func(v *settings.NewSessionPrefs) {
						if next.Agent != v.Agent {
							// Another agent starts in its own default mode, not planning.
							for _, a := range node.Agents.Peek() {
								if a.GetId() == next.Agent {
									v.Mode, v.Plan = a.GetDefaultMode(), false
								}
							}
						}
						v.Agent, v.Model, v.Options = next.Agent, next.Model, next.Options
					})
				}, PickerOptions{Busy: idle, Footer: f})
			})
		},
		Mode: func(_ *state.Session, f Footer) {
			ui.DynamicOn(agent.Get, func(a *nodev1.Agent) {
				if a != nil {
					ModeMenu(a, func() string { return choice.Get().Mode }, func(mode string) { change(func(v *settings.NewSessionPrefs) { v.Mode = mode }) }, idle, f)
				}
			})
		},
		Plan: func(_ *state.Session, f Footer) {
			ui.DynamicOn(agent.Get, func(a *nodev1.Agent) {
				if a != nil {
					PlanToggle(a, func() bool { return choice.Get().Plan }, func(plan bool) { change(func(v *settings.NewSessionPrefs) { v.Plan = plan }) }, idle, f)
				}
			})
		},
	}
}
