package editor_test

// The commands of MyGo's editor offered by the IDE's menus, in a real editor:
//
//  1. A command of the table does what its name says to the file in the
//     editor (TestEditorCommandsOfTheTableEditTheFile).
//  2. Every key of MyGo's table is pressed with the focus in the editor: the
//     commands that show a key are those one of whose keys reaches the editor,
//     and the others have every key taken by the window's shortcuts or by the
//     editor's own (TestKeysOfMyGosTableAgainstTheWindowsShortcuts); the
//     table of who gets each key is logged with -v.
//  3. A command given new keys in the settings runs on them in the editor,
//     not on its old ones: a comment, and the language service's
//     definition, hover and completions
//     (TestAChangedKeyOfTheEditorsCommandRunsItAndTheOldNoLonger).

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

func TestEditorCommandsOfTheTableEditTheFile(t *testing.T) {
	for _, c := range []struct {
		name string
		// selects the first line, or the first three, before the command.
		lines int
		want  func(lines []string) bool
	}{
		{"toggleComment", 0, func(l []string) bool { return l[0] == "// package main" }},
		{"moveLinesDown", 0, func(l []string) bool { return l[0] == "" && l[1] == "package main" }},
		{"duplicateLinesDown", 0, func(l []string) bool { return l[0] == "package main" && l[1] == "package main" }},
		{"deleteLine", 0, func(l []string) bool { return l[0] == "" && l[1] == "import (" }},
		{"newlineAbove", 0, func(l []string) bool { return l[0] == "" && l[1] == "package main" }},
		{"indent", 0, func(l []string) bool {
			return strings.TrimLeft(l[0], " \t") == "package main" && l[0] != "package main"
		}},
		{"uppercase", 1, func(l []string) bool { return l[0] == "PACKAGE MAIN" }},
		{"titleCase", 1, func(l []string) bool { return l[0] == "Package Main" }},
		{"snakeCase", 1, func(l []string) bool { return l[0] == "package_main" }},
		{"camelCase", 1, func(l []string) bool { return l[0] == "packageMain" }},
		{"joinLines", 3, func(l []string) bool { return l[0] == "package main import (" || l[0] == "package main  import (" }},
		{"reverseLines", 3, func(l []string) bool { return l[0] == "import (" && l[2] == "package main" }},
	} {
		b := open(t, "src/main.go", false, false)
		b.focus()
		b.key(ui.Ctrl, ui.KeyHome)
		for range c.lines - 1 {
			b.key(ui.Shift, ui.KeyDown)
		}
		if c.lines == 1 {
			b.key(ui.Shift, ui.KeyEnd)
		} else if c.lines > 1 {
			b.key(ui.Shift, ui.KeyEnd)
		}
		var run func()
		for _, cmd := range keys.IdeCommands(keys.IdeContext{HasWorkspace: true, HasActiveTab: true, HasEditor: true, Actions: keys.IdeActions{EditorAction: b.h.Trigger}}) {
			if cmd.ID == "editor."+c.name {
				run = cmd.Run
			}
		}
		run()
		b.tt.Frame()
		if lines := strings.Split(b.h.Text(), "\n"); !c.want(lines) {
			t.Errorf("%s: the file begins %q", c.name, lines[:min(4, len(lines))])
		}
	}
}

func TestKeysOfMyGosTableAgainstTheWindowsShortcuts(t *testing.T) {
	// Whichever of the window's commands a key runs.
	var fired keys.Command
	b := openWithKeys(t, func() {
		for _, bind := range keys.Bindings {
			keys.Handle(bind.Command, func() { fired = bind.Command })
		}
	})
	press := func(bind uieditor.Binding) keys.Command {
		b.focus()
		// Out of a find bar, and a selection, from an earlier key.
		b.key(0, ui.KeyEscape)
		b.focus()
		fired = ""
		b.key(bind.Mods, bind.Key)
		if bind.ThenKey != 0 {
			b.key(bind.ThenMods, bind.ThenKey)
		}
		return fired
	}
	free := map[uieditor.Command]int{}
	taken := map[uieditor.Command][]string{}
	for _, bind := range uieditor.DefaultBindings() {
		who := press(bind)
		switch {
		case bind.Command == uieditor.SelectLine && bind.ThenKey == 0:
			// The editor's own quote of the selection into the chat takes it:
			// no window command, and the line is not selected.
			b.focus()
			b.key(ui.Ctrl, ui.KeyHome)
			b.key(0, ui.KeyRight)
			from := b.tt.TextInputState()
			b.key(bind.Mods, bind.Key)
			if to := b.tt.TextInputState(); to.Start != from.Start || to.End != from.End {
				t.Errorf("%v: the editor selects the line, which the chat's quote should take", bind)
			}
			who = "quote"
		case who == "":
			free[bind.Command]++
		}
		if who != "" {
			taken[bind.Command] = append(taken[bind.Command], fmt.Sprintf("%s → %s", describe(bind), who))
		}
	}
	for cmd, lines := range taken {
		t.Logf("taken %-26s %s", cmd, strings.Join(lines, "; "))
	}
	for _, c := range keys.IdeCommands(keys.IdeContext{HasWorkspace: true, HasActiveTab: true, HasEditor: true, Actions: keys.IdeActions{EditorAction: func(string) {}}}) {
		name, ok := strings.CutPrefix(c.ID, "editor.")
		if !ok {
			continue
		}
		cmd, _ := uieditor.CommandNamed(name)
		if bound := free[cmd] + len(taken[cmd]); bound > 0 && (c.Keys != "") != (free[cmd] > 0) {
			t.Errorf("%s shows %q, but %d of its %d keys reach the editor", c.ID, c.Keys, free[cmd], bound)
		}
	}
}

func TestAChangedKeyOfTheEditorsCommandRunsItAndTheOldNoLonger(t *testing.T) {
	type stroke struct {
		mods ui.Modifiers
		key  ui.Key
	}
	for _, c := range []struct {
		cmd      keys.Command
		keys     string
		old, now []stroke
		// line and col are where the caret is, from 1.
		line, col int
		did       func(b *lsBench) bool
	}{
		{"editor.toggleComment", "mod+alt+shift+c", []stroke{{ui.Ctrl, ui.KeySlash}}, []stroke{{ui.Ctrl | ui.Alt | ui.Shift, ui.KeyC}}, 1, 1,
			func(b *lsBench) bool { return strings.HasPrefix(b.h.Text(), "// package main") }},
		// "func main() {" at line 12, which the server knows.
		{"editor.goToDefinition", "mod+alt+shift+j", []stroke{{0, ui.KeyF12}}, []stroke{{ui.Ctrl | ui.Alt | ui.Shift, ui.KeyJ}}, 12, 8,
			func(b *lsBench) bool { return len(b.places) > 0 }},
		{"editor.showHover", "mod+alt+shift+h", []stroke{{ui.Ctrl, ui.KeyK}, {ui.Ctrl, ui.KeyI}}, []stroke{{ui.Ctrl | ui.Alt | ui.Shift, ui.KeyH}}, 12, 8,
			func(b *lsBench) bool { return b.tt.HasText("main 的说明。") }},
		// The last line, empty.
		{"editor.showCompletions", "mod+alt+shift+n", []stroke{{ui.Ctrl, ui.KeySpace}}, []stroke{{ui.Ctrl | ui.Alt | ui.Shift, ui.KeyN}}, 99, 1,
			func(b *lsBench) bool { _, ok := b.tt.Find("alpha"); return ok }},
	} {
		b := openLanguage(t, mainPath, nil)
		t.Cleanup(func() { b.set.Keybindings.Set(nil) })
		b.set.Keybindings.Set(keys.Current().Set(c.cmd, c.keys))
		press := func(strokes []stroke) {
			b.at(c.line, c.col)
			for _, k := range strokes {
				b.key(k.mods, k.key)
			}
		}
		press(c.old)
		for range 50 {
			b.tt.Frame()
			time.Sleep(time.Millisecond)
		}
		if c.did(b) {
			t.Fatalf("%s: its old keys ran it", c.cmd)
		}
		press(c.now)
		b.until(string(c.cmd)+" on its new keys", func() bool { return c.did(b) })
	}
}

// describe is a binding as modifiers and key, for the log.
func describe(b uieditor.Binding) string {
	mods := func(m ui.Modifiers) string {
		var s []string
		for _, x := range []struct {
			m    ui.Modifiers
			name string
		}{{ui.Ctrl, "Ctrl"}, {ui.Super, "Super"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}} {
			if m&x.m != 0 {
				s = append(s, x.name)
			}
		}
		return strings.Join(append(s, ""), "+")
	}
	out := mods(b.Mods) + keyText(b.Key)
	if b.ThenKey != 0 {
		out += " " + mods(b.ThenMods) + keyText(b.ThenKey)
	}
	return out
}

func keyText(k ui.Key) string {
	named := map[ui.Key]string{ui.KeyLeft: "←", ui.KeyRight: "→", ui.KeyUp: "↑", ui.KeyDown: "↓", ui.KeyHome: "Home", ui.KeyEnd: "End",
		ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown", ui.KeyEnter: "Enter", ui.KeyEscape: "Esc", ui.KeyTab: "Tab", ui.KeySpace: "Space",
		ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyF2: "F2", ui.KeyF3: "F3", ui.KeyF5: "F5", ui.KeyF8: "F8", ui.KeyF12: "F12",
		ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeySlash: "/", ui.KeySemicolon: ";"}
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return string(rune('A' + k - ui.KeyA))
	case k >= ui.Key0 && k <= ui.Key9:
		return string(rune('0' + k - ui.Key0))
	}
	return named[k]
}

// openWithKeys is open's window over a file, with what makes the window's
// handlers too.
func openWithKeys(t *testing.T, handlers func()) *bench {
	b := &bench{t: t}
	b.tt = ui.NewTester(func() {
		st := store.Use()
		for _, key := range []string{"trizano:theme", "trizano:theme-variant", "trizano:custom-colors", "trizano:settings:v1"} {
			st.Local.Remove(key)
		}
		theme.Use()
		b.m, b.set = state.New(), settings.Use()
		b.act = fixture.NewInstant(b.m)
		b.path, b.reviewing, b.rev, b.line = ui.NewSignal("src/main.go"), ui.NewSignal(false), ui.NewSignal(uint64(0)), ui.NewSignal(editor.Reveal{})
		b.p = editor.Host(b.m, b.act, editor.Hooks{ReloadScripts: func(string, string) {}, Dirty: func(bool) {}})
		b.h = editor.Active()
		handlers()
		ui.DynamicOn(b.path.Get, func(p string) { editor.View(b.m, b.act, b.tab(p)) })
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, 900, 800)
	t.Cleanup(b.tt.Close)
	b.tt.SetLocale(theme.Locale)
	b.tt.Frame()
	return b
}
