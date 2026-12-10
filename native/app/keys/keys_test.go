package keys

// What pressing keys does (keys.go); the table of their actions is in
// table_test.go. Of the user's changes:
//
//  1. A command of the window's given new keys runs on them, not on its
//     old ones.                       TestAChangedKeyRunsTheWindowsCommandAndTheOldNoLonger
//  2. A terminal with the focus keeps its rules for changed keys: those of
//     the commands that are not for a terminal do nothing in it, those of
//     the others work, and Control with a letter stays the shell's.
//                                     TestChangedKeysKeepTheTerminalsRules

import (
	"maps"
	"os"
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
)

// TestMain keeps the store the windows read in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "keys-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// on takes a browser on a Mac, or another system, for the test, the table's
// defaults with it. In a Mac's browser MyGo sends Command as Control and
// Control as Super.
func on(t *testing.T, onMac bool) {
	m, b := mac, macBrowser
	mac, macBrowser = onMac, onMac
	rebuild()
	t.Cleanup(func() {
		mac, macBrowser = m, b
		rebuild()
	})
}

// rebuild makes the table anew, as the platform taken.
func rebuild() { table.Set(build(table.Peek().user)) }

// Command and Control as a Mac's browser sends them, on this test's Linux.
const macCmd, macCtrl = ui.Ctrl, ui.Super

func key(k ui.Key, mods ui.Modifiers) ui.KeyEvent {
	return ui.KeyEvent{Key: k, Physical: k, Mods: mods}
}

func TestMatchReadsModAsCommandOnAMacAndControlElsewhere(t *testing.T) {
	on(t, true)
	if !Match(key(ui.KeyK, macCmd), "mod+k") || Match(key(ui.KeyK, macCtrl), "mod+k") {
		t.Error("mac")
	}
	on(t, false)
	if !Match(key(ui.KeyK, ui.Ctrl), "mod+k") || Match(key(ui.KeyK, ui.Ctrl|ui.Shift), "mod+k") {
		t.Error("windows")
	}
}

// MyGo names a key by the US key the layout types without Shift or Option,
// else by its place: ⌘⇧[ types "{" and ⌘⌥B "∫", and both keep their key.
func TestMatchKnowsTheKeyShiftOrOptionTurnedIntoAnotherCharacter(t *testing.T) {
	on(t, true)
	if !Match(key(ui.KeyBracketLeft, macCmd|ui.Shift), "mod+shift+[") || Match(key(ui.KeyBracketRight, macCmd|ui.Shift), "mod+shift+[") ||
		!Match(key(ui.KeyB, macCmd|ui.Alt), "mod+alt+b") {
		t.Error("mac")
	}
}

func TestMatchTellsTheBackquoteShortcutsApart(t *testing.T) {
	on(t, false)
	if !Match(key(ui.KeyBackquote, ui.Ctrl), "ctrl+`") || Match(key(ui.KeyBackquote, ui.Ctrl|ui.Shift), "ctrl+`") ||
		!Match(key(ui.KeyBackquote, ui.Ctrl|ui.Shift), "ctrl+shift+`") {
		t.Error("windows")
	}
}

// Of the web's AltGr case only what MyGo can tell is kept: AltGr comes as
// Control and Alt, which no field of a key event tells apart.
func TestMatchKeepsOptionAShortcutModifier(t *testing.T) {
	on(t, false)
	if !Match(key(ui.KeyE, ui.Ctrl|ui.Alt), "mod+alt+e") {
		t.Error("windows")
	}
	on(t, true)
	if !Match(key(ui.KeyE, macCmd|ui.Alt), "mod+alt+e") {
		t.Error("mac")
	}
}

func TestMatchFollowsTheLayoutsLettersAndThePlaceWhereItTypesNone(t *testing.T) {
	on(t, true)
	// Dvorak types x on QWERTY's B: ⌘X is cut, not the sidebar.
	if Match(ui.KeyEvent{Key: ui.KeyX, Physical: ui.KeyB, Mods: macCmd}, "mod+b") || !Match(ui.KeyEvent{Key: ui.KeyB, Physical: ui.KeyN, Mods: macCmd}, "mod+b") {
		t.Error("dvorak")
	}
	on(t, false)
	// A Cyrillic layout and a dead key type no US key: MyGo names them by
	// their place.
	if !Match(key(ui.KeyK, ui.Ctrl), "mod+k") || !Match(key(ui.KeyBackquote, ui.Ctrl), "ctrl+`") {
		t.Error("by place")
	}
}

func TestMatchesTheBackslashShortcutForTogglingTheWorkArea(t *testing.T) {
	on(t, true)
	if !Match(key(ui.KeyBackslash, macCmd), "mod+\\") || Label("mod+\\") != "⌘\\" {
		t.Error("mac")
	}
	on(t, false)
	if !Match(key(ui.KeyBackslash, ui.Ctrl), "mod+\\") || Label("mod+\\") != "Ctrl+\\" {
		t.Error("windows")
	}
}

func TestMatchesTheSplitShortcutsAcrossPlatforms(t *testing.T) {
	for _, onMac := range []bool{true, false} {
		on(t, onMac)
		mod := ui.Ctrl // ⌘ in a Mac's browser, Control elsewhere
		if !Match(key(ui.KeyD, mod|ui.Alt), KeysOf(SplitRight)) || !Match(key(ui.KeyD, mod|ui.Alt|ui.Shift), KeysOf(SplitDown)) ||
			!Match(key(ui.KeyX, mod|ui.Alt), KeysOf(SplitClose)) {
			t.Errorf("mac %v", onMac)
		}
	}
}

func TestLabelUsesSymbolsOnAMacAndNamesElsewhere(t *testing.T) {
	on(t, true)
	for keys, want := range map[string]string{"mod+shift+[": "⌘⇧[", "ctrl+`": "⌃`", "alt+arrowleft": "⌥←"} {
		if got := Label(keys); got != want {
			t.Errorf("mac %q: %q, want %q", keys, got, want)
		}
	}
	on(t, false)
	for keys, want := range map[string]string{"mod+shift+[": "Ctrl+Shift+[", "mod+alt+e": "Ctrl+Alt+E", "alt+arrowright": "Alt+→"} {
		if got := Label(keys); got != want {
			t.Errorf("windows %q: %q, want %q", keys, got, want)
		}
	}
}

// ran counts the runs of each command's handler.
type ran map[Command]int

func (r ran) handle(cmds ...Command) {
	for _, c := range cmds {
		Handle(c, func() { r[c]++ })
	}
}

// shown are the device settings of the window shell made last.
var shown *settings.Settings

// shell shows view, with a terminal, an editor and a box to put the focus
// in, and the window's shortcuts, from the defaults; palette.toggle and
// pane.terminal have handlers.
func shell(t *testing.T, view func(r ran)) (*ui.Tester, ran) {
	r := ran{}
	tt := ui.NewTester(func() {
		store.Use().Local.Remove("trizano:settings:v1")
		shown = settings.Use()
		r.handle(PaletteToggle, PaneTerminal)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			box := s.Of(s.Width(40), s.Height(20))
			Terminal(ui.Box().Style(box).Focusable().Label("终端"))
			Editor(ui.Box().Style(box).Focusable().Label("编辑器"))
			ui.Box().Style(box).Focusable().Label("别处")
			view(r)
		})
		Root()
	}, 400, 300)
	t.Cleanup(tt.Close)
	return tt, r
}

func focus(t *testing.T, tt *ui.Tester, label string) {
	if err := tt.Focus(label); err != nil {
		t.Fatal(err)
	}
}

func TestLeavesTheKeysToAModalDialogOverThePage(t *testing.T) {
	on(t, false)
	open := ui.NewSignal(false)
	dialog := 0
	tt, r := shell(t, func(ran) {
		ui.Show(open, func() {
			ui.Overlay(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Modal().Children(func() {
					ui.Box().Style(s.Width(40), s.Height(20)).Focusable().Label("对话框").OnKey(func(k ui.KeyEvent) bool {
						dialog++
						return false
					})
				})
			})
		})
	})
	open.Set(true)
	tt.Frame()
	focus(t, tt, "对话框")
	tt.Key(ui.Ctrl, ui.KeyK)
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	if r[PaletteToggle]+r[PaneTerminal] != 0 || dialog != 2 {
		t.Errorf("ran %v, the dialog got %d keys", r, dialog)
	}
}

func TestLeavesControlBackslashAndSlashToTheShellOutsideAMac(t *testing.T) {
	on(t, false)
	tt, r := shell(t, func(r ran) { r.handle(PaneToggleArea, ShortcutsShow) })
	focus(t, tt, "终端")
	tt.Key(ui.Ctrl, ui.KeyBackslash)
	tt.Key(ui.Ctrl, ui.KeySlash)
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	if r[PaneToggleArea]+r[ShortcutsShow] != 0 || r[PaneTerminal] != 1 {
		t.Errorf("windows: ran %v", r)
	}

	on(t, true)
	tt, r = shell(t, func(r ran) { r.handle(PaneToggleArea) })
	focus(t, tt, "终端")
	tt.Key(macCmd, ui.KeyBackslash)
	if r[PaneToggleArea] != 1 {
		t.Errorf("mac: ran %v", r)
	}
}

func TestRunsATerminalExcludedShortcutOnlyOutsideTheTerminal(t *testing.T) {
	on(t, false)
	tt, r := shell(t, func(ran) {})
	focus(t, tt, "终端")
	tt.Key(ui.Ctrl, ui.KeyK)
	if r[PaletteToggle] != 0 {
		t.Fatal("ran in the terminal")
	}
	focus(t, tt, "别处")
	tt.Key(ui.Ctrl, ui.KeyK)
	if r[PaletteToggle] != 1 {
		t.Errorf("ran %v", r)
	}
}

func TestRunsAnAlwaysShortcutInsideTheTerminalToo(t *testing.T) {
	on(t, false)
	tt, r := shell(t, func(ran) {})
	focus(t, tt, "终端")
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	if r[PaneTerminal] != 1 {
		t.Errorf("ran %v", r)
	}
}

// The keys pressed while an input method composes are its own: MyGo's
// backends keep them from the window (the browser's drops a keydown that
// isComposing or of keyCode 229), which a Tester does not stand for.
func TestRunsTheHandlerSaidLast(t *testing.T) {
	on(t, false)
	later := ui.NewSignal(true)
	laterRan := 0
	tt, r := shell(t, func(ran) {
		ui.Show(later, func() { Handle(PaletteToggle, func() { laterRan++ }) })
	})
	tt.Key(ui.Ctrl, ui.KeyK)
	if laterRan != 1 || r[PaletteToggle] != 0 {
		t.Fatalf("later ran %d, the first %d", laterRan, r[PaletteToggle])
	}
	later.Set(false)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyK)
	if laterRan != 1 || r[PaletteToggle] != 1 {
		t.Errorf("later ran %d, the first %d", laterRan, r[PaletteToggle])
	}
}

func TestLeavesShortcutsNobodyHandlesToThePage(t *testing.T) {
	on(t, false)
	page := 0
	tt, _ := shell(t, func(ran) { ui.Shortcut(ui.Ctrl, ui.KeyP, func() { page++ }) })
	tt.Key(ui.Ctrl, ui.KeyP)
	if page != 1 {
		t.Errorf("the page's Ctrl+P ran %d times", page)
	}
}

func TestYieldsTheEditorsKeysToItWhileKeepingTheShellsShortcuts(t *testing.T) {
	on(t, true)
	cmds := []Command{SessionSearch, ShortcutsShow, SessionNew, FilePicker, FileSave, SidebarToggle, SettingsOpen}
	tt, r := shell(t, func(r ran) { r.handle(cmds...) })
	focus(t, tt, "编辑器")
	tt.Key(macCmd, ui.KeyF)
	tt.Key(macCmd, ui.KeySlash)
	tt.Key(macCmd, ui.KeyK)
	tt.Key(macCmd|ui.Shift, ui.KeyO)
	if r[SessionSearch]+r[ShortcutsShow]+r[PaletteToggle]+r[SessionNew] != 0 {
		t.Fatalf("the editor's keys ran %v", r)
	}
	tt.Key(macCmd, ui.KeyP)
	tt.Key(macCmd, ui.KeyS)
	tt.Key(macCmd, ui.KeyB)
	tt.Key(macCmd, ui.KeyComma)
	for _, c := range []Command{FilePicker, FileSave, SidebarToggle, SettingsOpen} {
		if r[c] != 1 {
			t.Errorf("%s ran %d times", c, r[c])
		}
	}
}

// A control taking every key, as the rich text editor, gives Dispatch the
// keys it does not use: the same commands run as when they are pressed
// with the focus elsewhere.
func TestDispatchDoesWhatPressingTheKeysDoes(t *testing.T) {
	on(t, false)
	var took []bool
	tt, r := shell(t, func(r ran) {
		r.handle(SidebarToggle)
		ui.Box().Style(s.Width(40), s.Height(20)).Focusable().Label("富文本").OnKey(func(k ui.KeyEvent) bool {
			took = append(took, Dispatch(k))
			return true
		})
	})
	combos := []ui.KeyEvent{key(ui.KeyB, ui.Ctrl), key(ui.KeyK, ui.Ctrl), key(ui.KeyP, ui.Ctrl)}
	// press presses the combos with the focus at a box, and returns the runs
	// they made.
	press := func(at string) ran {
		focus(t, tt, at)
		before := maps.Clone(r)
		for _, k := range combos {
			tt.Key(k.Mods, k.Key)
		}
		runs := ran{}
		for c, n := range r {
			runs[c] = n - before[c]
		}
		return runs
	}
	pressed, dispatched := press("别处"), press("富文本")
	if !maps.Equal(pressed, dispatched) || pressed[SidebarToggle] != 1 || pressed[PaletteToggle] != 1 || !slices.Equal(took, []bool{true, true, false}) {
		t.Errorf("pressed %v, dispatched %v, took %v", pressed, dispatched, took)
	}
}

func TestAChangedKeyRunsTheWindowsCommandAndTheOldNoLonger(t *testing.T) {
	on(t, false)
	tt, r := shell(t, func(r ran) { r.handle(SidebarToggle) })
	shown.Keybindings.Set(Current().Set(SidebarToggle, "mod+shift+y"))
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyB)
	if r[SidebarToggle] != 0 {
		t.Fatal("the old keys ran it")
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyY)
	if r[SidebarToggle] != 1 {
		t.Errorf("ran %v", r)
	}
}

func TestChangedKeysKeepTheTerminalsRules(t *testing.T) {
	on(t, false)
	tt, r := shell(t, func(r ran) { r.handle(SidebarToggle) })
	shown.Keybindings.Set(Current().Set(SidebarToggle, "mod+alt+y"))
	shown.Keybindings.Set(Current().Set(PaneTerminal, "mod+alt+u"))
	tt.Frame()
	focus(t, tt, "终端")
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyY)
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyU)
	if r[SidebarToggle] != 0 || r[PaneTerminal] != 1 {
		t.Fatalf("in the terminal: ran %v", r)
	}
	shown.Keybindings.Set(Current().Set(PaneTerminal, "mod+u"))
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyU)
	if r[PaneTerminal] != 1 {
		t.Fatalf("Control and U ran it in the terminal: %v", r)
	}
	focus(t, tt, "别处")
	tt.Key(ui.Ctrl, ui.KeyU)
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyY)
	if r[PaneTerminal] != 2 || r[SidebarToggle] != 1 {
		t.Errorf("elsewhere: ran %v", r)
	}
}

// The window's zoom is the appearance's font size, 12 to 18: three commands
// step it, and it stays at the ends. The keys are those of a browser's own zoom,
// so a browser's window has none by default (zoom_js.go).
func TestZoomCommandsStepTheFontSizeAndStopAtTheEnds(t *testing.T) {
	on(t, false)
	tt, _ := shell(t, func(ran) {})
	focus(t, tt, "别处")
	size := func() int { return shown.UIFontSize.Peek() }
	tt.Key(ui.Ctrl, ui.KeyEqual)
	if size() != 15 {
		t.Fatalf("zoom in: %d", size())
	}
	tt.Key(ui.Ctrl, ui.KeyMinus)
	tt.Key(ui.Ctrl, ui.KeyMinus)
	if size() != 13 {
		t.Fatalf("zoom out twice: %d", size())
	}
	tt.Key(ui.Ctrl, ui.Key0)
	if size() != 14 {
		t.Fatalf("reset: %d", size())
	}
	for range 10 {
		tt.Key(ui.Ctrl, ui.KeyEqual)
	}
	if size() != 18 {
		t.Fatalf("past the top: %d", size())
	}
	for range 10 {
		tt.Key(ui.Ctrl, ui.KeyMinus)
	}
	if size() != 12 {
		t.Fatalf("past the bottom: %d", size())
	}
	// The menu and the palette list them with the keys.
	got := map[string]string{}
	for _, c := range IdeCommands(IdeContext{}) {
		got[c.ID] = c.Keys
	}
	if got["view.zoomIn"] != "mod+=" || got["view.zoomOut"] != "mod+-" || got["view.zoomReset"] != "mod+0" {
		t.Errorf("the commands' keys: %q", got)
	}
}
