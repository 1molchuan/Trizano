package fixture

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fixture-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestOpensWithoutOwnedWrites(t *testing.T) {
	tt := ui.NewTester(func() {
		theme.Use()
		m := state.New()
		app.View(m, NewInstant(m))
	}, 1200, 800)
	if w, e := tt.OwnedWrites(), tt.StaticEffects(); len(w)+len(e) != 0 || !tt.HasText("原生界面原型") {
		t.Errorf("owned writes %q, static effects %q, texts %q", w, e, tt.Texts())
	}
}

func TestSendAppendsTheReply(t *testing.T) {
	var m *state.App
	var act state.Actions
	key := state.SessionKey{Node: "mac-mini", Session: "s1"}
	tt := ui.NewTester(func() {
		m = state.New()
		act = NewInstant(m)
		act.Watch(key)
		ui.Show(m.Timeline(key).Loaded, func() {
			ui.Text(func() string {
				items := m.Timeline(key).Items.Get()
				return items[len(items)-2].Text.Get()
			})
		})
	}, 400, 300)
	tt.Frame()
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
