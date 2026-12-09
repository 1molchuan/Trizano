package editor_test

// The plain editor's part of the language service (diagnostics.go,
// hover.go, definition.go, completions.go), over the fixture's gopls, which
// errs on each ERROR, names the word under the caret, finds each "func
// <word>(" and completes alpha, beta and gamma. Each line is tested by the
// test named after it.
//
//  1. A problem shows where the server says, and moves with what is typed
//     before the server says again; one about a text the buffer has moved on
//     from shows where that text had it. TestDiagnosticsFollowTheText
//  2. Problems of no version show only on the text they hash as.
//     TestDiagnosticsOfAnotherText
//  3. The end of the caret's line says its worst problem before its blame.
//     TestProblemsBeforeBlame
//  4. The hover says, in Markdown, what the server says of the word.
//     TestHoverSaysWhatAWordIs
//  5. F12 goes to the one definition, lists several to choose from, and says
//     why one outside the workspace cannot be read. TestDefinitions
//  6. The server's completions go before the file's words, which show when
//     it has none. TestServerCompletionsFirst
//  7. A snippet's field is typed over; resolving adds an import.
//     TestSnippetAndImport

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// lsBench is a bench whose window holds the workspace's lease, as the IDE
// does, and goes to the places definitions are at.
type lsBench struct {
	*bench
	sp     *lsp.Space
	places []editor.Place
}

// openLanguage shows path with the language service, the fixture answering
// off the main thread; before readies the fixture.
func openLanguage(t *testing.T, path string, before func(act state.Actions)) *lsBench {
	b := &lsBench{bench: &bench{t: t}}
	b.tt = ui.NewTester(func() {
		st := store.Use()
		for _, key := range []string{"trizano:theme", "trizano:theme-variant", "trizano:custom-colors", "trizano:settings:v1"} {
			st.Local.Remove(key)
		}
		theme.Use()
		b.m, b.set = state.New(), settings.Use()
		b.act = fixture.Async(fixture.NewInstant(b.m))
		b.fx = b.act
		if before != nil {
			before(b.act)
		}
		b.path, b.reviewing, b.rev, b.line = ui.NewSignal(path), ui.NewSignal(false), ui.NewSignal(uint64(0)), ui.NewSignal(editor.Reveal{})
		b.p = editor.Host(b.m, b.act, editor.Hooks{ReloadScripts: func(string, string) {}, Dirty: func(bool) {}})
		b.h = editor.Active()
		b.sp = lsp.For(b.m, b.act).Watch(node, workspace)
		editor.ServeNavigation(editor.Navigation{
			GoTo:    func(_ string, at editor.Place) { b.places = append(b.places, at) },
			Problem: func(bool) {},
		})
		ui.DynamicOn(b.path.Get, func(p string) { editor.View(b.m, b.act, b.tab(p)) })
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, 900, 800)
	t.Cleanup(b.tt.Close)
	b.tt.SetLocale(theme.Locale)
	b.until("gopls serves the file", func() bool { return b.sp.ServerOf(path) == "gopls" })
	return b
}

// until runs frames, as the node's answers come, until cond holds.
func (b *lsBench) until(what string, cond func() bool) {
	b.t.Helper()
	for range 1000 {
		b.tt.Frame()
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	calls, _ := fixture.LanguageCalls(b.act, node)
	b.t.Fatalf("%s never; texts %q, calls %q", what, b.tt.Texts(), calls)
}

// at puts the caret at a line and a column from 1.
func (b *lsBench) at(line, col int) {
	b.tt.Key(0, ui.KeyEscape)
	b.h.RevealPosition(line, col)
	b.tt.Frame()
}

// hovers asks for the hover at the caret, and reports whether it shows text.
func (b *lsBench) hovers(text string) bool {
	b.h.Trigger("showHover")
	for range 50 {
		b.tt.Frame()
		if b.tt.HasText(text) {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// synced waits for the node to hold the buffer's text.
func (b *lsBench) synced() {
	b.t.Helper()
	b.until("the node holds the text", func() bool {
		text, _ := fixture.DocumentText(b.act, node, workspace, b.path.Peek())
		buf, _ := b.p.Text(wsKey, b.path.Peek())
		return text == buf
	})
}

func (b *lsBench) text() string {
	text, _ := b.p.Text(wsKey, b.path.Peek())
	return text
}

const errorFile = "package main\n\nfunc main() {\n\tx := ERROR\n}\n"

func TestDiagnosticsFollowTheText(t *testing.T) {
	b := openLanguage(t, mainPath, func(act state.Actions) {
		fixture.SetFile(act, node, workspace, mainPath, errorFile)
		fixture.SlowChanges(act, node, 300*time.Millisecond)
	})
	// "\tx := ERROR": ERROR is at the columns 7 to 11.
	b.at(4, 2)
	if b.hovers("未定义：ERROR") {
		t.Fatal("the problem shows off its word")
	}
	b.at(4, 8)
	if !b.hovers("未定义：ERROR") {
		t.Fatalf("no problem on its word: %q", b.tt.Texts())
	}
	// Typed before it, as the server is yet to say again: it moves on.
	b.at(4, 1)
	b.tt.Type("yy")
	b.at(4, 4)
	if b.hovers("未定义：ERROR") {
		t.Fatal("the problem stayed where the text left it")
	}
	b.at(4, 10)
	if !b.hovers("未定义：ERROR") {
		t.Fatalf("the problem did not move with the text: %q", b.tt.Texts())
	}

	// Late, of the text before "yy": it shows where that text had it.
	b.synced()
	fixture.PublishDiagnostics(b.act, node, workspace, mainPath, 1, &nodev1.Diagnostic{
		Range: &nodev1.Range{Start: &nodev1.Position{Line: 3, Character: 6}, End: &nodev1.Position{Line: 3, Character: 11}}, Message: "晚到的诊断",
	})
	b.until("the late problem came", func() bool { return b.sp.DiagnosticsOf(mainPath)[0].GetItems()[0].GetMessage() == "晚到的诊断" })
	b.at(4, 10)
	if !b.hovers("晚到的诊断") {
		t.Fatalf("the late problem is not where its text had it: %q", b.tt.Texts())
	}
	b.at(4, 8)
	if b.hovers("晚到的诊断") {
		t.Fatal("the late problem shows where its text did not have it")
	}
}

// seeded is a problem of the first line of src/main.go.
var seeded = &nodev1.Diagnostic{Range: &nodev1.Range{Start: &nodev1.Position{}, End: &nodev1.Position{Character: 7}}, Message: "种下的问题"}

func TestDiagnosticsOfAnotherText(t *testing.T) {
	b := openLanguage(t, mainPath, nil)
	b.at(1, 1)
	fixture.SeedDiagnostics(b.act, node, workspace, mainPath, seeded)
	b.until("the problem of the disk's text", func() bool { return strings.HasPrefix(b.lineEnd(), "种下的问题") })

	b.at(2, 1)
	b.tt.Type("\n")
	b.synced()
	b.until("the server said the text has none", func() bool { return len(b.sp.DiagnosticsOf(mainPath)) == 0 })
	b.at(1, 1)
	fixture.SeedDiagnostics(b.act, node, workspace, mainPath, seeded)
	b.until("the server said it", func() bool { return len(b.sp.DiagnosticsOf(mainPath)) == 1 })
	for range 20 {
		b.tt.Frame()
	}
	if strings.Contains(b.lineEnd(), "种下的问题") || b.hovers("种下的问题") {
		t.Fatal("a problem of the disk's text shows on the buffer's other text")
	}
}

func TestProblemsBeforeBlame(t *testing.T) {
	b := openLanguage(t, mainPath, nil)
	fixture.SeedDiagnostics(b.act, node, workspace, mainPath, seeded)
	b.at(1, 1)
	b.until("the problem and the blame", func() bool {
		b.tt.Advance(idle)
		return b.lineEnd() == "种下的问题 • "+firstBlame
	})
}

func TestHoverSaysWhatAWordIs(t *testing.T) {
	b := openLanguage(t, mainPath, nil)
	// "func main() {" at line 12.
	b.at(12, 8)
	if !b.hovers("main 的说明。") || !b.tt.HasText("func main()") {
		t.Fatalf("the hover does not say what main is: %q", b.tt.Texts())
	}
}

func TestDefinitions(t *testing.T) {
	// One: "func main() {" at line 12.
	b := openLanguage(t, mainPath, nil)
	b.at(12, 8)
	b.key(0, ui.KeyF12)
	b.until("the definition", func() bool { return len(b.places) > 0 })
	if b.places[0] != (editor.Place{Path: mainPath, Line: 12, Column: 6}) {
		t.Fatalf("went to %+v", b.places)
	}
	// Outside the workspace, where the node reads nothing: "\tfmt.Println".
	b.at(13, 8)
	b.key(0, ui.KeyF12)
	b.until("why it cannot go", func() bool { return b.tt.HasText("定义在工作区之外，这台机器不允许读取") })
	if len(b.places) != 1 {
		t.Fatalf("went to %+v", b.places)
	}

	// Several: listed with their lines, to choose from.
	b = openLanguage(t, mainPath, func(act state.Actions) {
		fixture.SetFile(act, node, workspace, "src/other.go", "package main\n\nfunc main() {}\n")
	})
	b.at(12, 8)
	b.key(0, ui.KeyF12)
	b.until("the list", func() bool { return b.tt.HasText("2 处定义") })
	for _, s := range []string{"main.go:12", "other.go:3", "func main() {}"} {
		if !b.tt.HasText(s) {
			t.Errorf("no %q in the list: %q", s, b.tt.Texts())
		}
	}
	b.click("src/other.go:3")
	if len(b.places) != 1 || b.places[0] != (editor.Place{Path: "src/other.go", Line: 3, Column: 6}) {
		t.Fatalf("went to %+v", b.places)
	}
}

// typeAtEnd types on the last line of src/main.go, empty, and waits for the
// list of completions to show label.
func (b *lsBench) typeAtEnd(text, label string) {
	b.t.Helper()
	b.at(99, 1)
	b.tt.Type(text)
	b.until("the completion "+label, func() bool { _, ok := b.tt.Find(label); return ok })
}

func TestServerCompletionsFirst(t *testing.T) {
	b := openLanguage(t, mainPath, nil)
	// The file has "arg", which the server's alpha goes before.
	b.typeAtEnd("a", "alpha")
	if _, ok := b.tt.Find("arg"); ok {
		t.Fatal("the file's words show with the server's completions")
	}
	b.key(0, ui.KeyEscape)
	b.key(0, ui.KeyEnter)
	b.typeAtEnd("gree", "greeting")
}

func TestSnippetAndImport(t *testing.T) {
	b := openLanguage(t, mainPath, nil)
	b.typeAtEnd("be", "beta")
	b.key(0, ui.KeyEnter)
	b.tt.Type("5")
	b.tt.Frame()
	if !strings.HasSuffix(b.text(), "}\nbeta(5)") {
		t.Fatalf("the snippet's field was not typed over: %q", b.text())
	}

	// Tab goes to the end of the snippet.
	b.key(0, ui.KeyTab)
	b.key(0, ui.KeyEnter)
	b.typeAtEnd("ga", "gamma")
	b.key(0, ui.KeyEnter)
	b.until("the import", func() bool { return strings.Contains(b.text(), "import (\n\t\"strings\"\n\t\"fmt\"") })
	if !strings.HasSuffix(b.text(), "beta(5)\ngamma") {
		t.Fatalf("the completion went in elsewhere: %q", b.text())
	}
}
