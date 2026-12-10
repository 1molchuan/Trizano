package keys

// The table of the actions and their keys (table.go):
//
//  1. The defaults are the window's and MyGo's; a change gives an action new
//     keys, or none, and restoring drops it; keys the same as the defaults
//     leave no change.                TestTableChangesAndRestores
//  2. The same keys are in conflict where both work, not where one of them
//     does not.                       TestConflictsAreTheSameKeysWhereBothWork
//  3. The conflicts of the defaults are those the last package measured
//     (save1's table): the window's shortcuts, and the editor's quote, take
//     the keys from MyGo's table, on a PC and on a Mac.
//                                     TestDefaultConflictsAreThoseMeasured

import (
	"cmp"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/settings"
)

// changed has the test start from the defaults, and leave them.
func changed(t *testing.T) {
	use(nil)
	t.Cleanup(func() { use(nil) })
}

// titles are the actions' titles.
func titles(as []*Action) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.Title
	}
	return out
}

func TestTableChangesAndRestores(t *testing.T) {
	on(t, false)
	changed(t)
	if KeysOf(SidebarToggle) != "mod+b" || KeysOf("editor.toggleComment") != "mod+/" || KeysOf("editor.foldAll") != "mod+k mod+0" {
		t.Fatalf("defaults %q %q %q", KeysOf(SidebarToggle), KeysOf("editor.toggleComment"), KeysOf("editor.foldAll"))
	}
	use(Current().Set(SidebarToggle, "mod+shift+y"))
	if KeysOf(SidebarToggle) != "mod+shift+y" || !Current().Changed(SidebarToggle) {
		t.Errorf("changed: %q", KeysOf(SidebarToggle))
	}
	use(Current().Set("editor.toggleComment", ""))
	if KeysOf("editor.toggleComment") != "" || len(Current().Keys("editor.toggleComment")) != 0 {
		t.Errorf("taken away: %q", KeysOf("editor.toggleComment"))
	}
	want := []settings.Keybinding{{Key: "mod+shift+y", Command: "sidebar.toggle", When: "!terminalFocus"}, {Key: "", Command: "editor.toggleComment", When: "editorTextFocus"}}
	if got := Current().User(); !slices.Equal(got, want) {
		t.Errorf("changes %+v, want %+v", got, want)
	}
	use(Current().Restore(SidebarToggle))
	if KeysOf(SidebarToggle) != "mod+b" || Current().Changed(SidebarToggle) {
		t.Errorf("restored: %q", KeysOf(SidebarToggle))
	}
	use(Current().Set("editor.toggleComment", "mod+/"))
	if Current().Changed("editor.toggleComment") || KeysOf("editor.toggleComment") != "mod+/" || len(Current().User()) != 0 {
		t.Errorf("the defaults again: %+v", Current().User())
	}
}

func TestConflictsAreTheSameKeysWhereBothWork(t *testing.T) {
	on(t, false)
	changed(t)
	tb := Current()
	// Ctrl+F is the session's search but in an editor, which finds with it;
	// Ctrl+K the palette but in an editor, whose chords start with it.
	for _, c := range []struct {
		id   Command
		keys string
	}{{"editor.find", "mod+f"}, {"editor.toggleComment", "mod+k"}, {SessionSearch, "mod+f"}} {
		if got := tb.ConflictsWith(c.id, c.keys); len(got) != 0 {
			t.Errorf("%s given %s: in conflict with %q", c.id, c.keys, titles(got))
		}
	}
	// The same focus: the window's, or an editor, where the window's
	// shortcuts work too.
	for _, c := range []struct {
		id   Command
		keys string
		with []string
	}{
		{SessionNew, "mod+b", []string{"显示/隐藏侧栏"}},
		{"editor.toggleComment", "mod+alt+d", []string{"向右分屏"}},
		{SidebarToggle, "mod+d", []string{"选择下一个相同词"}},
	} {
		if got := titles(tb.ConflictsWith(c.id, c.keys)); !slices.Equal(got, c.with) {
			t.Errorf("%s given %s: in conflict with %q, want %q", c.id, c.keys, got, c.with)
		}
	}
	// What the defaults yield is no conflict on the page.
	if got := tb.Conflicts(SessionSearch); len(got) != 0 {
		t.Errorf("the session's search is in conflict with %q", titles(got))
	}
}

// conflict is keys an action takes first, and one that lost them.
type conflict struct {
	keys        string
	wins, loses Command
}

func conflicts() []conflict {
	var out []conflict
	tb := Current()
	for _, a := range tb.Actions {
		for _, k := range tb.Keys(a.ID) {
			if k.Lost != nil {
				out = append(out, conflict{canon(k.Keys), k.Lost.ID, a.ID})
			}
		}
	}
	return out
}

// onMacDesktop takes the desktop app on a Mac, whose MyGo has the Mac's
// table of keys and Command as Cmd.
func onMacDesktop(t *testing.T) {
	cmd, m, b := ui.Cmd, mac, macBrowser
	ui.Cmd, mac, macBrowser = ui.Super, true, false
	rebuild()
	t.Cleanup(func() {
		ui.Cmd, mac, macBrowser = cmd, m, b
		rebuild()
	})
}

func TestDefaultConflictsAreThoseMeasured(t *testing.T) {
	changed(t)
	// save1's table, its PC column: what the window takes from the editor,
	// and the quote from selecting the line.
	on(t, false)
	pc := []conflict{
		{"mod+shift+k", PaneSidechat, "editor.deleteLine"},
		{"mod+shift+a", ComposerMode, "editor.toggleBlockComment"},
		{"mod+l", EditorQuote, "editor.selectLine"},
		{"alt+arrowleft", NavBack, "editor.moveSubwordLeft"},
		{"alt+arrowright", NavForward, "editor.moveSubwordRight"},
	}
	byKeys := func(a, b conflict) int { return cmp.Compare(a.keys+string(a.loses), b.keys+string(b.loses)) }
	slices.SortFunc(pc, byKeys)
	if got := slices.SortedFunc(slices.Values(conflicts()), byKeys); !slices.Equal(got, pc) {
		t.Errorf("a PC's conflicts\n%v\nwant\n%v", got, pc)
	}
	if KeysOf("editor.deleteLine") != "" || KeysOf("editor.selectLine") != "" || KeysOf(PaneSidechat) != "mod+shift+k" {
		t.Errorf("the keys lost show: %q %q", KeysOf("editor.deleteLine"), KeysOf("editor.selectLine"))
	}
	// Its Mac column, which the script found: no Control and Shift with A,
	// and Command and Shift with G, Option and Command with [ and ].
	onMacDesktop(t)
	macs := []conflict{
		{"mod+shift+k", PaneSidechat, "editor.deleteLine"},
		{"mod+shift+g", PaneDiff, "editor.findPrevious"},
		{"mod+alt+[", SessionPrev, "editor.fold"},
		{"mod+alt+]", SessionNext, "editor.unfold"},
		{"mod+l", EditorQuote, "editor.selectLine"},
		{"alt+arrowleft", NavBack, "editor.moveWordLeft"},
		{"alt+arrowright", NavForward, "editor.moveWordRight"},
	}
	slices.SortFunc(macs, byKeys)
	if got := slices.SortedFunc(slices.Values(conflicts()), byKeys); !slices.Equal(got, macs) {
		t.Errorf("a Mac's conflicts\n%v\nwant\n%v", got, macs)
	}
}

// TestWorkspaceSymbolKeys: 转到工作区中的符号… is VS Code's mod+t on the
// desktop, which no other action has there, and has no key in a browser,
// which keeps mod+t to itself for a new tab.
func TestWorkspaceSymbolKeys(t *testing.T) {
	want := map[bool]string{false: "mod+t", true: ""}[runtime.GOOS == "js"]
	for _, onMac := range []bool{false, true} {
		on(t, onMac)
		if got := KeysOf(GoWorkspaceSymbol); got != want {
			t.Errorf("keys %q, want %q (Mac %v)", got, want, onMac)
		}
		if c := Current().Conflicts(GoWorkspaceSymbol); len(c) != 0 {
			t.Errorf("in conflict with %v (Mac %v)", c[0].ID, onMac)
		}
		if a := Current().Action(InlayHintsToggle); a == nil || len(a.Defaults) != 0 {
			t.Errorf("the inlay hints' toggle %+v", a)
		}
	}
}
