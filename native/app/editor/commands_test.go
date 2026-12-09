package editor

// The commands of MyGo's editor in the IDE's command table: each one, run
// from the table, reaches the editor in use as the command it is named for
// (TestEveryEditorCommandOfTheTableReachesTheEditor).

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/keys"
)

func TestEveryEditorCommandOfTheTableReachesTheEditor(t *testing.T) {
	var got editor.Command
	h := &Handle{cur: &control{run: func(c editor.Command) { got = c }}}
	cmds := keys.IdeCommands(keys.IdeContext{HasWorkspace: true, HasActiveTab: true, HasEditor: true, Actions: keys.IdeActions{EditorAction: h.Trigger}})
	n := 0
	for _, c := range cmds {
		name, ok := strings.CutPrefix(c.ID, "editor.")
		if !ok {
			continue
		}
		n++
		want, found := editor.CommandNamed(name)
		got = editor.NoCommand
		c.Run()
		if !found || got != want || c.Disabled {
			t.Errorf("%s: ran %v, want %v (known %v, disabled %v)", c.ID, got, want, found, c.Disabled)
		}
	}
	if n < 40 {
		t.Errorf("%d editor commands in the table", n)
	}
}
