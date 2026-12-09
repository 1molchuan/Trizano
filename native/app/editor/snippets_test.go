package editor_test

// Code snippets in the editor (snippets.go): the files of the workspace and the
// user's document offer them as completions, and the commands put one in.
//
//  1. A snippet's prefix is a completion with its description, Enter puts the
//     snippet in with its fields to type over, and Tab goes to the next.
//     TestSnippetExpandsAndTabsThroughFields
//  2. A choice is its first option, which is typed over. TestChoiceIsItsFirstOption
//  3. A snippet beside the server's and the file's words: that of the exact
//     prefix first, a word a prefix repeats left out. TestSnippetsAmongServerAndWords
//  4. With the setting off the completions have no snippets and the commands
//     still put them in; wrapping puts the selection in. TestSettingOffKeepsTheCommands
//  5. A workspace's snippet file saved is read again. TestSavedWorkspaceFileIsReread
//  6. The user's document shows an example while empty, is in force as it is
//     saved, and says what is wrong with it. TestUserSnippetsDocument

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/snippets"
)

// user keeps the snippets text on this device for the test.
func (b *bench) user(text string) {
	b.set.SetUserSnippets(text)
	b.t.Cleanup(func() { b.set.SetUserSnippets("") })
}

// paste replaces the whole text of the focused editor.
func (b *bench) paste(text string) {
	b.tt.SetClipboard(text)
	b.key(ui.Cmd, ui.KeyA)
	b.key(ui.Cmd, ui.KeyV)
}

func TestSnippetExpandsAndTabsThroughFields(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.tt.Type("tdt")
	b.tt.Frame()
	if !b.tt.HasExactText("tdt") || !b.tt.HasExactText("表驱动测试") {
		t.Fatalf("the snippet is not in the menu: %q", b.tt.Texts())
	}
	b.key(0, ui.KeyEnter)
	if text, _ := b.p.Text(wsKey, "src/main.go"); !strings.HasPrefix(text, "func TestName(t *testing.T) {\n\ttests := []struct{ name string }{\n\t\t{name: \"case\"},\n") {
		t.Fatalf("expanded to %q", text)
	}
	b.tt.Type("Greet")
	b.key(0, ui.KeyTab)
	b.tt.Type("empty")
	b.key(0, ui.KeyTab)
	b.tt.Type("done()")
	b.tt.Frame()
	text, _ := b.p.Text(wsKey, "src/main.go")
	if !strings.Contains(text, "func TestGreet(") || !strings.Contains(text, `{name: "empty"},`) || !strings.Contains(text, "\t\t\tdone()\n\t\t})") {
		t.Fatalf("fields were not typed over: %q", text)
	}
}

func TestChoiceIsItsFirstOption(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.user(`{"Verb": {"prefix": "verb", "body": "method: '${1|GET,POST|}'"}}`)
	b.focus()
	b.tt.Type("verb")
	b.tt.Frame()
	b.key(0, ui.KeyEnter)
	b.tt.Type("PUT")
	b.tt.Frame()
	if text, _ := b.p.Text(wsKey, "src/main.go"); !strings.HasPrefix(text, "method: 'PUT'package main") {
		t.Fatalf("got %q", text[:40])
	}
}

// above says label is higher in the menu than other.
func (b *bench) above(label, other string) bool {
	b.t.Helper()
	l, ok1 := b.tt.Find(label)
	o, ok2 := b.tt.Find(other)
	if !ok1 || !ok2 {
		b.t.Fatalf("%q and %q are not both in the menu: %q", label, other, b.tt.Texts())
	}
	return l.Y < o.Y
}

func TestSnippetsAmongServerAndWords(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.user(`{"Short": {"prefix": "greet", "body": "hello", "description": "say hello"}, "Same": {"prefix": "greeting", "body": "x"}}`)
	b.focus()
	b.tt.Type("greet")
	b.tt.Frame()
	// The exact prefix goes first, and the word the other prefix repeats is
	// the snippet's alone.
	if !b.above("greet", "greeting") {
		t.Fatalf("the snippet of the exact prefix is not first: %q", b.tt.Texts())
	}
	if b.count("greeting") != b.count("greet") || !b.tt.HasExactText("Same") {
		t.Fatalf("the word is not the snippet's alone: %q", b.tt.Texts())
	}

	// With the server's completions beside them.
	l := openLanguage(t, mainPath, nil)
	l.user(`{"Alp": {"prefix": "alp", "body": "from-snippet", "description": "a snippet"}}`)
	l.typeAtEnd("alp", "alpha")
	if _, ok := l.tt.Find("alp"); !ok || !l.above("alp", "alpha") {
		t.Fatalf("the snippet is not before the server's alpha: %q", l.tt.Texts())
	}
	l.key(0, ui.KeyEnter)
	if !strings.HasSuffix(l.text(), "from-snippet") {
		t.Fatalf("Enter did not put the snippet in: %q", l.text())
	}
}

func TestSettingOffKeepsTheCommands(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.set.EditorSnippets.Set(false)
	b.t.Cleanup(func() { b.set.EditorSnippets.Set(true) })
	b.focus()
	b.tt.Type("hdr")
	b.tt.Frame()
	if b.tt.HasExactText("文件头注释，所有语言") {
		t.Fatalf("the menu has the snippet with the setting off: %q", b.tt.Texts())
	}
	b.key(0, ui.KeyEscape)
	b.focus()

	// The commands still work: the snippet goes in, the variables read.
	sns, problems := snippets.ParseFile(`{"Wrap": {"prefix": "wif", "body": ["if ${1:ok} {", "\t$TM_SELECTED_TEXT", "}"]}}`, "x.code-snippets", snippets.User)
	if len(problems) > 0 || !b.h.CanInsertSnippet() || !sns[0].WrapsSelection() {
		t.Fatalf("problems %v, can %v", problems, b.h.CanInsertSnippet())
	}
	b.key(ui.Cmd, ui.KeyA)
	b.h.InsertSnippet(sns[0])
	b.tt.Frame()
	text, _ := b.p.Text(wsKey, "src/main.go")
	if !strings.HasPrefix(text, "if ok {\n\thdrpackage main") || !strings.Contains(text, "\n}") {
		t.Fatalf("wrapped to %q", text[:60])
	}
}

func TestSavedWorkspaceFileIsReread(t *testing.T) {
	const file = ".vscode/demo.code-snippets"
	b := open(t, file, false, false)
	b.focus()
	b.paste(`{"Fresh": {"prefix": "rld", "body": "reloaded", "description": "fresh one"}}`)
	b.key(ui.Cmd, ui.KeyS)
	if got := b.disk(file); !strings.Contains(got, "rld") {
		t.Fatalf("not saved: %q", got)
	}
	b.path.Set("src/main.go")
	b.tt.Frame()
	b.focus()
	b.tt.Type("rld")
	b.tt.Frame()
	if !b.tt.HasExactText("fresh one") {
		t.Fatalf("the saved snippet is not offered: %q", b.tt.Texts())
	}
	if b.tt.HasExactText("文件头注释，所有语言") {
		t.Fatalf("the snippets of the file before are still offered: %q", b.tt.Texts())
	}
}

func TestUserSnippetsDocument(t *testing.T) {
	b := open(t, settings.SnippetsPath, false, false)
	b.t.Cleanup(func() { b.set.SetUserSnippets("") })
	// Empty, it shows the example, which is all comment.
	if text, _ := b.p.Text(wsKey, settings.SnippetsPath); text != snippets.Example {
		t.Fatalf("shows %q", text)
	}
	if b.tt.HasText("片段文件有问题") {
		t.Fatalf("the example has a problem: %q", b.tt.Texts())
	}

	// Saved, it is in force at once.
	b.focus()
	b.paste(`{"Mine": {"prefix": "usr", "body": "user-made", "description": "mine"}}`)
	b.key(ui.Cmd, ui.KeyS)
	if !strings.Contains(b.set.UserSnippets(), "usr") || b.dirty() {
		t.Fatalf("kept %q, dirty %v", b.set.UserSnippets(), b.dirty())
	}
	b.path.Set("src/main.go")
	b.tt.Frame()
	b.focus()
	b.tt.Type("usr")
	b.tt.Frame()
	if !b.tt.HasExactText("mine") {
		t.Fatalf("the user's snippet is not offered: %q", b.tt.Texts())
	}
	b.key(0, ui.KeyEscape)

	// What is wrong with it is said over the editor, and the others stay.
	b.path.Set(settings.SnippetsPath)
	b.tt.Frame()
	b.focus()
	b.paste(`{"Bad": {"prefix": 3, "body": "x"}, "Good": {"prefix": "gd", "body": "y"}}`)
	b.key(ui.Cmd, ui.KeyS)
	if !b.tt.HasText("片段文件有问题：「Bad」：prefix 必须是字符串") {
		t.Fatalf("no notice: %q", b.tt.Texts())
	}
	b.paste(`{"a": `)
	b.key(ui.Cmd, ui.KeyS)
	if !b.tt.HasText("JSON 语法错误") {
		t.Fatalf("no notice for broken JSON: %q", b.tt.Texts())
	}
}
