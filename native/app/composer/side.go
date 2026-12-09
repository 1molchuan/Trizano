package composer

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/state"
)

// Waiting follows whether the session of key has a prompt waiting for an
// answer, which Prompts shows a panel for. Read it in a binding.
func Waiting(m *state.App, key state.SessionKey) func() bool {
	t := m.Timeline(key)
	return func() bool {
		return slices.ContainsFunc(t.Items.Get(), func(it *state.Item) bool { return isPending(it.Value.Get()) })
	}
}

// Prompts is the panel of the prompts a session waits on, for a host with an
// input of its own, as the web's usePromptSlots serves the side chat: the
// host draws Panel over its input, takes Placeholder, lets Enter call Submit
// while TakesSubmit holds, and draws Primary in place of its send button
// while HasPrimary holds. The text typed is the draft of scope's, which the
// host keeps in step with its input, and so are the answers being written.
type Prompts struct{ p *prompts }

// NewPrompts makes the panel of the prompts se waits on, with its answers
// and the text typed kept in the draft of scope. md is what the Markdown of
// a plan opens. Call it while a view is made.
func NewPrompts(m *state.App, act state.Actions, se *state.Session, scope string, md markdown.Options) *Prompts {
	k := &composer{m: m, act: act, se: se, c: ui.Current(), drafts: UseDrafts(), scopeKey: scope, touch: ui.NewSignal(false)}
	k.draft = k.drafts.Reader(scope)
	k.raw = ui.NewMemoFunc(func() raw { return raw{text: k.draft.Get().Text} }, nil)
	return &Prompts{newPrompts(k, Hooks{Markdown: md, Away: func() bool { return false }, ToEnd: func() {}})}
}

// Input is the host's input, which Escape and Enter leave to its own keys
// while it has the keyboard. Call it once the input is made.
func (p *Prompts) Input(el ui.Element) { p.p.k.ed = el }

// Panel draws what shows over the input of the prompt shown.
func (p *Prompts) Panel() { p.p.panel() }

// Placeholder is what the empty input says beside the prompt, "" for the
// host's own.
func (p *Prompts) Placeholder() string { return p.p.placeholder() }

// TakesSubmit says Enter and the send button answer the prompt.
func (p *Prompts) TakesSubmit() bool { return p.p.takesSubmit() }

// Submit answers the prompt, as Enter does while TakesSubmit holds.
func (p *Prompts) Submit() { p.p.submit() }

// HasPrimary says the prompt puts its buttons in place of the send button.
func (p *Prompts) HasPrimary() bool { return p.p.hasPrimary() }

// Primary draws the prompt's buttons.
func (p *Prompts) Primary() { p.p.primary() }
