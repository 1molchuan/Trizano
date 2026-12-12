package editor_test

// How the plain editor shows its text and takes a file, as the device's settings
// say (display.go, edit.go, the save in format.go):
//
//  1. With every new setting at its default, the editor's State has what it had
//     before them. TestDisplayDefaultsAreWhatTheEditorHad
//  2. Each of the settings of how the text shows reaches the editor already
//     open; the carets' shape is Vim's while the mode is on, but for Insert.
//     TestDisplaySettingsReachTheOpenEditor, TestVimDecidesTheCaretsShape
//  3. Indentation: the width is 1 to 16 and is the settings' once the file's own
//     is not looked at. TestIndentWidthFollowsTheSettings
//  4. "将缩进转换为空格" and "…制表符" change the lines' indentation alone, in
//     one step of undo. TestConvertIndentation
//  5. Saving takes the spaces off the lines' ends (not a Markdown file's), ends
//     a file with a line break in its own kind, in the order the settings
//     say with formatting, as one step of undo, and leaves the documents of
//     the device alone. TestSaveTrimsAndEndsTheFile and the ones after it.
//  6. A document of settings written with comments keeps them as saved.
//     TestSettingsDocumentKeepsItsComments

import (
	"context"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	mygo "github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

func TestDisplayDefaultsAreWhatTheEditorHad(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	st := editor.ShownState(b.h)
	// What the State was given before the settings of display were: the carets
	// bars, the lines numbered and the spaces shown in the selection, one
	// ruler of none, wrapping at the window, no room past the last line, the
	// levels of indentation drawn.
	if st.LineNumbers != mygo.LineNumbersOn || st.Whitespace != mygo.WhitespaceSelection || st.CursorShape != mygo.CursorBar ||
		st.WrapGuides != nil || st.SoftWrap || st.WrapColumn != 0 || !st.NoScrollPastEnd || st.NoIndentGuides || st.GutterDigits != 4 {
		t.Errorf("the State: %+v", st)
	}
	// Go files were indented with tabs, whose width the file's own says.
	if st.Indent != mygo.IndentTabs || st.TabSize != 2 {
		t.Errorf("indentation %v, tab size %d", st.Indent, st.TabSize)
	}
	// A new file is ended with LF, as it always was.
	fixture.SetFile(b.fx, node, workspace, "new.txt", "")
	b.path.Set("new.txt")
	b.tt.Frame()
	if b.text() != "" || b.dirty() {
		t.Fatalf("new file: %q, dirty %v", b.text(), b.dirty())
	}
	b.focus()
	b.tt.Type("a")
	b.key(0, ui.KeyEnter)
	b.tt.Type("b")
	if b.text() != "a\nb" {
		t.Errorf("a new file's lines end %q", b.text())
	}
}

func TestLanguageSettingsFollowTheOpenFile(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	if err := b.set.ApplyIDEJSON(`{
		"editor.fontSize": 18,
		"editor.detectIndentation": false,
		"editor.tokenColorCustomizations": {"comments": "#778899"},
		"[go]": {
			"editor.tabSize": 4,
			"editor.lineHeight": 27,
			"editor.wordWrap": "on",
			"editor.tokenColorCustomizations": {"comments": "#123456"}
		}
	}`); err != nil {
		t.Fatal(err)
	}
	st := editor.ShownState(b.h)
	if st.TabSize != 4 || !st.SoftWrap || st.LineHeight != 1.5 || st.Theme.Tokens[mygo.TokenComment].Color != s.Hex("#123456") {
		t.Fatal("Go overrides did not reach the open file")
	}
	b.h.SetLanguage("java")
	b.tt.Frame()
	if st.TabSize != 2 || st.SoftWrap || st.Font.Size != 18 || st.Theme.Tokens[mygo.TokenComment].Color != s.Hex("#778899") {
		t.Fatal("switching languages did not restore the global settings")
	}
}

func TestDisplaySettingsReachTheOpenEditor(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	st := editor.ShownState(b.h)
	set := b.set
	if err := set.ApplyIDEJSON(`{"trizano.editor.colorScheme":"soft","editor.tokenColorCustomizations":{"comments":{"foreground":"#123456","fontStyle":"bold italic"}},"workbench.colorCustomizations":{"editor.background":"#234567"}}`); err != nil {
		t.Fatal(err)
	}
	if tk := st.Theme.Tokens[mygo.TokenComment]; tk.Color != s.Hex("#123456") || !tk.Bold || !tk.Italic || st.Theme.Background != s.Hex("#234567") {
		t.Fatal("colors did not reach the open editor")
	}
	set.SetColor(settings.SchemeKey, "plain")
	if st.Theme.Tokens[mygo.TokenKeyword].Color != st.Theme.Text {
		t.Fatal("plain scheme not applied")
	}
	set.Reset()
	set.EditorLineNumbers.Set(settings.LinesRelative)
	if st.LineNumbers != mygo.LineNumbersRelative {
		t.Error("relative line numbers")
	}
	set.EditorLineNumbers.Set(settings.LinesOff)
	if st.LineNumbers != mygo.LineNumbersOff {
		t.Error("no line numbers")
	}
	for set, want := range map[settings.Whitespace]mygo.Whitespace{
		settings.SpaceNone: mygo.WhitespaceNone, settings.SpaceAll: mygo.WhitespaceAll, settings.SpaceTrailing: mygo.WhitespaceTrailing,
		settings.SpaceBoundary: mygo.WhitespaceBoundary, settings.SpaceSelection: mygo.WhitespaceSelection,
	} {
		b.set.EditorWhitespace.Set(set)
		if st.Whitespace != want {
			t.Errorf("whitespace %q: %v", set, st.Whitespace)
		}
	}
	for shape, want := range map[settings.CaretShape]mygo.CursorShape{
		settings.CaretBlock: mygo.CursorBlock, settings.CaretUnderline: mygo.CursorUnderline, settings.CaretLine: mygo.CursorBar,
	} {
		b.set.EditorCursorShape.Set(shape)
		if st.CursorShape != want {
			t.Errorf("caret %q: %v", shape, st.CursorShape)
		}
	}
	b.set.EditorRuler.Set(80)
	if len(st.WrapGuides) != 1 || st.WrapGuides[0] != 80 {
		t.Errorf("ruler: %v", st.WrapGuides)
	}
	b.set.EditorRuler.Set(0)
	if st.WrapGuides != nil {
		t.Errorf("ruler of 0: %v", st.WrapGuides)
	}
	b.set.CodeWrap.Set(true)
	if !st.SoftWrap || st.WrapColumn != 0 {
		t.Errorf("wrap at the window: %v %d", st.SoftWrap, st.WrapColumn)
	}
	b.set.EditorWrapColumn.Set(100)
	if !st.SoftWrap || st.WrapColumn != 100 {
		t.Errorf("wrap at a column: %v %d", st.SoftWrap, st.WrapColumn)
	}
	b.set.CodeWrap.Set(false)
	if st.SoftWrap {
		t.Error("wrap off")
	}
	b.set.EditorScrollPastEnd.Set(true)
	if st.NoScrollPastEnd {
		t.Error("scroll past the last line")
	}
	b.set.EditorIndentGuides.Set(false)
	if !st.NoIndentGuides {
		t.Error("indentation guides off")
	}
}

func TestVimDecidesTheCaretsShape(t *testing.T) {
	b := vimBench(t)
	b.set.EditorCursorShape.Set(settings.CaretUnderline)
	b.tt.Frame()
	if shape, _ := editor.VimShape(b.h); shape != "block" {
		t.Fatalf("Normal mode with a setting of underlines: %s", shape)
	}
	b.keys("i")
	if shape, _ := editor.VimShape(b.h); shape != "underline" {
		t.Fatalf("Insert mode takes the setting's: %s", shape)
	}
	b.set.EditorCursorShape.Set(settings.CaretBlock)
	if shape, _ := editor.VimShape(b.h); shape != "block" {
		t.Fatalf("the setting changed in Insert mode: %s", shape)
	}
	b.key(0, ui.KeyEscape)
	b.set.EditorCursorShape.Set(settings.CaretLine)
	if shape, _ := editor.VimShape(b.h); shape != "block" {
		t.Fatalf("back in Normal mode: %s", shape)
	}
	b.set.EditorVim.Set(false)
	b.set.EditorCursorShape.Set(settings.CaretUnderline)
	if shape, no := editor.VimShape(b.h); shape != "underline" || no {
		t.Fatalf("without Vim: %s", shape)
	}
}

func TestIndentWidthFollowsTheSettings(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	st := editor.ShownState(b.h)
	// The file's own is looked at first: tabs, and a width from the settings.
	b.set.EditorTabSize.Set(16)
	if st.TabSize != 16 || st.Indent != mygo.IndentTabs {
		t.Errorf("looking at the file: %d %v", st.TabSize, st.Indent)
	}
	// Not looking at it, the settings' spaces.
	b.set.EditorDetectIndent.Set(false)
	b.set.EditorTabSize.Set(1)
	if st.TabSize != 1 || st.Indent != mygo.IndentSpaces {
		t.Errorf("not looking at the file: %d %v", st.TabSize, st.Indent)
	}
}

func TestConvertIndentation(t *testing.T) {
	// Each line: its indentation as a tab takes it to the next multiple of 4;
	// what is after it is left as it is.
	text := "a\n\tb\n  \tc\n        d\n\t\te\tf  g\n   \n x"
	if got, want := editor.IndentEdits(text, 4, false), "a\n    b\n    c\n        d\n        e\tf  g\n   \n x"; got != want {
		t.Errorf("to spaces\n%q\nwant\n%q", got, want)
	}
	if got, want := editor.IndentEdits(text, 4, true), "a\n\tb\n\tc\n\t\td\n\t\te\tf  g\n   \n x"; got != want {
		t.Errorf("to tabs\n%q\nwant\n%q", got, want)
	}
	b := formatBench(t, "pkg/mixed.txt", "top\n\tone\n  \ttwo\n")
	b.set.EditorDetectIndent.Set(false)
	b.set.EditorTabSize.Set(4)
	b.h.ConvertIndent(false)
	b.tt.Frame()
	if want := "top\n    one\n    two\n"; b.text() != want || !b.dirty() {
		t.Fatalf("to spaces: %q, dirty %v", b.text(), b.dirty())
	}
	b.h.ConvertIndent(true)
	b.tt.Frame()
	if want := "top\n\tone\n\ttwo\n"; b.text() != want {
		t.Fatalf("to tabs: %q", b.text())
	}
	b.key(ui.Cmd, ui.KeyZ)
	if want := "top\n    one\n    two\n"; b.text() != want {
		t.Fatalf("one undo of the second: %q", b.text())
	}
	b.key(ui.Cmd, ui.KeyZ)
	if b.text() != "top\n\tone\n  \ttwo\n" || b.dirty() {
		t.Fatalf("one undo of the first: %q, dirty %v", b.text(), b.dirty())
	}
}

// savedAs is the sample's text after saving it with the settings of save.
func saved(t *testing.T, path, text string, trim, final, format bool) (b *bench, disk string) {
	b = formatBench(t, path, text)
	b.set.TrimOnSave.Set(trim)
	b.set.FinalNewlineOnSave.Set(final)
	b.set.FormatOnSave.Set(format)
	b.key(ui.Cmd, ui.KeyS)
	b.settle()
	return b, b.disk(path)
}

func TestSaveTrimsAndEndsTheFile(t *testing.T) {
	text := "one  \n\ttwo \t\n  \nthree  "
	for _, c := range []struct {
		name        string
		path, text  string
		trim, final bool
		want        string
	}{
		{"nothing set", "a.txt", text, false, false, text},
		{"trim", "a.txt", text, true, false, "one\n\ttwo\n\nthree"},
		{"final newline", "a.txt", text, false, true, text + "\n"},
		{"both", "a.txt", text, true, true, "one\n\ttwo\n\nthree\n"},
		{"already ends", "a.txt", "x\n", false, true, "x\n"},
		{"an empty file gets none", "a.txt", "", true, true, ""},
		{"a Markdown file keeps its breaks", "a.md", "one  \ntwo  ", true, true, "one  \ntwo  \n"},
	} {
		b, disk := saved(t, c.path, c.text, c.trim, c.final, false)
		if disk != c.want {
			t.Errorf("%s: written %q, want %q", c.name, disk, c.want)
		}
		if b.dirty() {
			t.Errorf("%s: unsaved after", c.name)
		}
	}
}

func TestSaveEndsACRLFFileInCRLF(t *testing.T) {
	b, disk := saved(t, "a.txt", "one \r\ntwo", true, true, false)
	if want := "one\r\ntwo\r\n"; disk != want {
		t.Errorf("written %q, want %q", disk, want)
	}
	if b.status().EOL != "CRLF" {
		t.Errorf("the file is %s", b.status().EOL)
	}
}

func TestSaveIsOneStepOfUndo(t *testing.T) {
	text := "package a  \n\nvar x = 1"
	b, disk := saved(t, "pkg/a.go", text, true, true, true)
	if want := "package a\n\nvar x = 1\n"; disk != want {
		t.Fatalf("written %q", disk)
	}
	b.key(ui.Cmd, ui.KeyZ)
	if b.text() != text || !b.dirty() {
		t.Fatalf("one undo gives %q, dirty %v", b.text(), b.dirty())
	}
}

// formatSpy is a node whose formatter tells what it was given and answers it
// without its line breaks at the end.
type formatSpy struct {
	nodev1connect.FormatServiceClient
	got *[]string
}

func (f formatSpy) FormatFile(ctx context.Context, req *nodev1.FormatFileRequest) (*nodev1.FormatFileResponse, error) {
	*f.got = append(*f.got, req.GetText())
	res, err := f.FormatServiceClient.FormatFile(ctx, req)
	if err != nil {
		return nil, err
	}
	res.Text = strings.TrimRight(res.GetText(), "\n")
	return res, nil
}

type spyActions struct {
	state.Actions
	got *[]string
}

func (s spyActions) Node(id string) *state.NodeClients {
	n := *s.Actions.Node(id)
	n.Format = formatSpy{n.Format, s.got}
	return &n
}

func TestSaveTrimsThenFormatsThenEndsTheFile(t *testing.T) {
	b := formatBench(t, "pkg/a.go", "package a  ")
	var got []string
	b.held.Actions = spyActions{b.held.Actions, &got}
	b.set.TrimOnSave.Set(true)
	b.set.FormatOnSave.Set(true)
	b.set.FinalNewlineOnSave.Set(true)
	b.key(ui.Cmd, ui.KeyS)
	b.settle()
	// The formatter was given the text trimmed and not yet ended, and its
	// answer, which has no break at its end, was ended with one.
	if len(got) != 1 || got[0] != "package a" {
		t.Errorf("the formatter was given %q", got)
	}
	if want := "package a\n"; b.disk("pkg/a.go") != want {
		t.Errorf("written %q, want %q", b.disk("pkg/a.go"), want)
	}
}

func TestSaveLeavesTheDocumentsOfTheDeviceAlone(t *testing.T) {
	for _, path := range []string{settings.IDEJSONPath, settings.SnippetsPath} {
		b := open(t, path, false, false)
		b.set.TrimOnSave.Set(true)
		b.set.FinalNewlineOnSave.Set(true)
		b.focus()
		b.key(ui.Cmd, ui.KeyA)
		b.tt.Type("{} // ")
		b.key(ui.Cmd, ui.KeyS)
		if got := b.text(); got != "{} // " {
			t.Errorf("%s: saved as %q", path, got)
		}
	}
}

func TestSettingsDocumentKeepsItsComments(t *testing.T) {
	b := open(t, settings.IDEJSONPath, false, false)
	b.focus()
	b.key(ui.Cmd, ui.KeyA)
	doc := "{\n  // the width\n  \"editor.tabSize\": 6, /* and */\n}\n"
	b.tt.Type(doc)
	b.key(ui.Cmd, ui.KeyS)
	b.tt.Frame()
	if b.set.EditorTabSize.Peek() != 6 {
		t.Fatalf("not applied: %d", b.set.EditorTabSize.Peek())
	}
	if b.text() != doc || b.dirty() {
		t.Fatalf("the document is %q, dirty %v", b.text(), b.dirty())
	}
	// A setting changed from its page is the document's again, the comments gone.
	b.set.EditorMinimap.Set(true)
	b.tt.Frame()
	if !strings.Contains(b.text(), `"editor.minimap.enabled": true`) || strings.Contains(b.text(), "the width") {
		t.Errorf("after a change elsewhere: %q", b.text())
	}
}
