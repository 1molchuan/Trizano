package fixture

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
)

func TestSendAppendsTheReply(t *testing.T) {
	var m *state.App
	var act state.Actions
	key := state.SessionKey{Node: "mac-mini", Session: "s1"}
	tt := ui.NewTester(func() {
		m = state.New()
		act = NewInstant(m)
		act.Open(key)
		ui.Text(func() string {
			items := m.Timeline(key).Items.Get()
			return items[len(items)-2].Text.Get()
		})
	}, 400, 300)
	before := len(m.Timeline(key).Items.Peek())
	act.Send(key, "hi")
	tt.Frame()
	if got := len(m.Timeline(key).Items.Peek()); got != before+3 {
		t.Fatalf("items %d, want %d", got, before+3)
	}
	if !tt.HasText(Reply) {
		t.Errorf("texts %q", tt.Texts())
	}
}
