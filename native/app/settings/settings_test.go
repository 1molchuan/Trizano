package settings

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/store"
)

// open makes the settings of a window on top of st, with a text bound to each
// of two settings.
func open(st *store.Store) (*ui.Tester, *Settings) {
	var s *Settings
	tt := ui.NewTester(func() {
		s = New(st)
		ui.Column().Children(func() {
			ui.Text(func() string { return strconv.Itoa(s.UIFontSize.Get()) })
			ui.Text(func() string { return string(s.ChatWidth.Get()) })
		})
	}, 200, 100)
	tt.Frame()
	return tt, s
}

func local(st *store.Store) string {
	v, _ := st.Local.Get(storageKey)
	return v
}

// defaults is every setting with the default of lib/settings.ts, as JSON; but
// editorBlame, editorChangeMarks, editorLanguageServices, editorParameterHints, editorInlayHints, formatOnSave, ideCloseUnsaved,
// ideConfirmFileDelete, idePreviewImageSide, terminalFollowTitle, ideMarkdownWidth, keybindings and the editor's display
// settings (editorLineNumbers to editorNewFileEOL, trimOnSave, finalNewlineOnSave),
// which the web has not.
var defaults = map[string]string{
	"notifications": `"both"`, "inAppNotifications": `true`, "sessionSort": `"activity"`, "hideChildSessions": `false`,
	"sidebarShowChildren": `5`, "sidebarGroup": `"machine"`, "sidebarShowTime": `true`, "sidebarShowWorkspace": `false`, "sidebarShowMachine": `false`,
	"sidebarShowBranch": `false`, "confirmArchive": `false`, "confirmDelete": `true`, "confirmTerminalClose": `true`,
	"timeFormat": `"system"`, "chatWidth": `"comfortable"`, "uiFontSize": `14`, "codeFontSize": `13`,
	"codeFontFamily": `""`, "codeWrap": `false`, "sendShortcut": `"enter"`, "showReasoning": `true`,
	"expandWorkGroups": `false`, "terminalFontSize": `13`, "terminalFontFamily": `""`, "terminalCursorStyle": `"block"`,
	"terminalCursorBlink": `true`, "terminalScrollback": `5000`, "terminalFollowTitle": `false`, "diffLayout": `"unified"`, "diffIgnoreWhitespace": `false`,
	"diffWordDiff": `true`, "diffCollapsed": `false`, "editorTabSize": `2`, "editorInsertSpaces": `true`,
	"editorMinimap": `false`, "editorStickyScroll": `true`, "editorBlame": `true`, "editorChangeMarks": `true`, "editorLanguageServices": `true`, "editorSnippets": `true`, "editorParameterHints": `true`, "editorInlayHints": `false`, "formatOnSave": `false`, "editorVim": `false`,
	"editorLineHeight": `0`, "editorBracketColors": `true`, "editorLineNumbers": `"on"`, "editorWhitespace": `"selection"`, "editorCursorShape": `"line"`, "editorRuler": `0`, "editorWrapColumn": `0`,
	"editorScrollPastEnd": `false`, "editorIndentGuides": `true`, "editorDetectIndent": `true`, "editorNewFileEOL": `"\n"`,
	"trimOnSave": `false`, "finalNewlineOnSave": `false`, "ideActivityBarLocation": `"top"`, "ideSideBarLocation": `"left"`,
	"ideStatusBarVisible": `true`, "ideMenuBarVisibility": `"classic"`, "ideAuxDefaultVisible": `true`,
	"idePanelDefaultVisible": `false`, "ideCloseUnsaved": `"ask"`, "ideConfirmFileDelete": `true`, "idePreviewImageSide": `4096`, "ideMarkdownWidth": `720`, "editor": `"vscode"`, "editorHosts": `{}`,
	"keybindings": `[]`,
}

func TestDefaultsAreTheWebPages(t *testing.T) {
	_, s := open(store.NewMemory())
	if len(s.entries) != len(defaults) {
		t.Fatalf("%d settings, the page has %d", len(s.entries), len(defaults))
	}
	for _, e := range s.entries {
		if want, ok := defaults[e.storeKey()]; !ok || e.stored() != want || !e.IsDefault() {
			t.Errorf("%s is %s, want %s", e.storeKey(), e.stored(), want)
		}
	}
}

func TestWritesWhatThePageWrites(t *testing.T) {
	st := store.NewMemory()
	_, s := open(st)
	s.EditorHosts.Set(map[string]string{"local": "devbox"})
	s.SendShortcut.Set(SendOnModEnter)
	s.CodeWrap.Set(true)
	s.CodeFontFamily.Set("A \"B\"\n<x>\u0001é")
	s.UIFontSize.Set(16)
	// What JSON.stringify makes of the same object, the keys in the page's order.
	want := `{"uiFontSize":16,"codeFontFamily":"A \"B\"\n<x>\u0001é","codeWrap":true,"sendShortcut":"mod-enter","editorHosts":{"local":"devbox"}}`
	if got := local(st); got != want {
		t.Fatalf("stored %s, want %s", got, want)
	}
	s.CodeWrap.Set(false)
	s.CodeFontFamily.Set("")
	s.UIFontSize.Set(14)
	s.SendShortcut.Set(SendOnEnter)
	if got := local(st); got != `{"editorHosts":{"local":"devbox"}}` {
		t.Fatalf("stored %s after four went back to their defaults", got)
	}
	s.Reset()
	if _, ok := st.Local.Get(storageKey); ok || len(s.EditorHosts.Peek()) != 0 {
		t.Fatalf("stored %q after a reset, hosts %v", local(st), s.EditorHosts.Peek())
	}
}

func TestReadsWhatThePageWrote(t *testing.T) {
	st := store.NewMemory()
	st.Local.Set(storageKey, `{"uiFontSize":16,"sendShortcut":"mod-enter","codeWrap":true,"terminalScrollback":50000,"editorHosts":{"a":"b"}}`)
	_, s := open(st)
	if s.UIFontSize.Peek() != 16 || s.SendShortcut.Peek() != SendOnModEnter || !s.CodeWrap.Peek() ||
		s.TerminalScrollback.Peek() != 50000 || s.EditorHosts.Peek()["a"] != "b" || s.CodeFontSize.Peek() != 13 {
		t.Fatalf("read %d %q %v %d %v, %d", s.UIFontSize.Peek(), s.SendShortcut.Peek(), s.CodeWrap.Peek(),
			s.TerminalScrollback.Peek(), s.EditorHosts.Peek(), s.CodeFontSize.Peek())
	}
}

func TestInvalidStoredValues(t *testing.T) {
	for _, stored := range []string{`{oops`, `[1]`, `"x"`, `null`, `{"uiFontSize":"big","codeWrap":1,"chatWidth":5,"editorHosts":[],"diffLayout":null,"codeFontSize":13.5,"nope":1}`} {
		st := store.NewMemory()
		st.Local.Set(storageKey, stored)
		_, s := open(st)
		for _, e := range s.entries {
			if !e.IsDefault() {
				t.Errorf("%s: %s is %s, not the default", stored, e.storeKey(), e.stored())
			}
		}
	}
	// The page takes a value of the right type whatever it is: out of range, or
	// not one of the choices.
	st := store.NewMemory()
	st.Local.Set(storageKey, `{"uiFontSize":99,"chatWidth":"huge"}`)
	_, s := open(st)
	if s.UIFontSize.Peek() != 99 || s.ChatWidth.Peek() != "huge" {
		t.Fatalf("read %d %q", s.UIFontSize.Peek(), s.ChatWidth.Peek())
	}
}

func TestOneSettingWakesItsReadersAlone(t *testing.T) {
	tt, s := open(store.NewMemory())
	before := tt.Stats()
	s.UIFontSize.Set(16)
	tt.Frame()
	if d := tt.Stats().Bindings - before.Bindings; d != 1 || !tt.HasExactText("16") {
		t.Fatalf("%d bindings ran, texts %q", d, tt.Texts())
	}
}

func TestAnotherPageChangesFollow(t *testing.T) {
	st := store.NewMemory()
	tt, s := open(st)
	st.Local.(*store.Memory).Elsewhere("unrelated", "x")
	st.Local.(*store.Memory).Elsewhere(storageKey, `{"sendShortcut":"mod-enter"}`)
	tt.Frame()
	if s.SendShortcut.Peek() != SendOnModEnter {
		t.Fatalf("send shortcut %q", s.SendShortcut.Peek())
	}
}

// The longest side of an image looked at large: 4096 unless set, one of four
// values, 0 for no limit, kept as the number.
func TestPreviewImageSide(t *testing.T) {
	st := store.NewMemory()
	_, s := open(st)
	side := s.IDEPreviewImageSide
	if side.Peek() != 4096 || !reflect.DeepEqual(side.Choices, []ImageSide{2048, 4096, 8192, 0}) {
		t.Fatalf("starts at %d among %v", side.Peek(), side.Choices)
	}
	for _, v := range side.Choices {
		side.Set(v)
		want := `{"idePreviewImageSide":` + strconv.Itoa(int(v)) + `}`
		if v == 4096 {
			want = ""
		}
		if got := local(st); got != want {
			t.Errorf("set to %d: stored %q, want %q", v, got, want)
		}
	}
}
