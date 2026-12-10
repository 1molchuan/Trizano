package editor_test

// The parameter hints (signature.go), over the fixture's gopls, whose
// signatures of a call are those of the lines "func name(params)" of the
// workspace's Go files.
//
//  1. Typing "(" shows the signature of the call above the line, the
//     parameter at the caret in bold; "," moves to the next; Down goes to
//     the next signature. TestHintsAsTyped
//  2. They close on Escape, on ")" typed, and as the caret leaves the call;
//     the command shows them again. TestHintsClose
//  3. They show above the line while the completions show below it.
//     TestHintsWithCompletions
//  4. With the setting off, or in Vim's Normal mode, typing shows none.
//     TestHintsOffAndInNormalMode

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// callFile has add on line 3 and an empty line 8 to type a call on; other.go
// has another add.
const callFile = "package main\n\nfunc add(a int, b string) int {\n\treturn a\n}\n\nfunc main() {\n\t\n}\n"

// hintBench shows callFile with the language service, and the window's
// language commands.
func hintBench(t *testing.T) (*lsBench, *editor.Actions) {
	var acts *editor.Actions
	b := openLanguage(t, mainPath, func(act state.Actions) {
		fixture.SetFile(act, node, workspace, mainPath, callFile)
		fixture.SetFile(act, node, workspace, "src/other.go", "package main\n\nfunc add(x float64) {\n}\n")
		acts = editor.CodeActions()
	})
	b.set.EditorParameterHints.Set(true)
	b.set.EditorVim.Set(false)
	b.at(8, 2)
	return b, acts
}

// hint waits for the hints to show label with bold in bold.
func (b *lsBench) hint(acts *editor.Actions, label, bold string) {
	b.t.Helper()
	b.until("the hint "+label+" with "+bold, func() bool {
		l, bb := editor.ShownHint(acts)
		return l == label && bb == bold && b.tt.HasText(label)
	})
}

// typeCall types text, and lets go of the completions of the words typed
// that show meanwhile, as Escape does.
func (b *lsBench) typeCall(text string) {
	b.tt.Type(text)
	b.synced()
	if b.tt.HasText("补全") {
		b.tt.Key(0, ui.KeyEscape)
		b.tt.Frame()
	}
}

// noHint waits for the node to answer what is asked, and says no hints show.
func (b *lsBench) noHint(acts *editor.Actions) bool {
	b.synced()
	for range 50 {
		b.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	l, _ := editor.ShownHint(acts)
	return l == "" && !b.tt.HasText("add(a int, b string) int")
}

func TestHintsAsTyped(t *testing.T) {
	b, acts := hintBench(t)
	b.typeCall("add(")
	b.hint(acts, "add(a int, b string) int", "a int")
	if !b.tt.HasText("1/2") || !b.tt.HasText("参数 a") {
		t.Fatalf("texts %q", b.tt.Texts())
	}
	b.typeCall("1, ")
	b.hint(acts, "add(a int, b string) int", "b string")
	if calls, _ := fixture.LanguageCalls(b.act, node); !slices.Contains(calls, "signatureHelp ( src/main.go 2") {
		t.Errorf("not asked as ( was typed: %q", calls)
	}
	b.tt.Key(0, ui.KeyDown)
	b.hint(acts, "add(x float64)", "")
	if !b.tt.HasText("2/2") || !b.tt.HasText("add 的说明。") {
		t.Fatalf("texts %q", b.tt.Texts())
	}
}

func TestHintsClose(t *testing.T) {
	b, acts := hintBench(t)
	b.typeCall("add(")
	b.hint(acts, "add(a int, b string) int", "a int")
	b.tt.Key(0, ui.KeyEscape)
	if !b.noHint(acts) {
		t.Fatal("Escape left them")
	}
	acts.ParameterHints()
	b.hint(acts, "add(a int, b string) int", "a int")
	b.typeCall("1)")
	if !b.noHint(acts) {
		t.Fatal(") left them")
	}
	b.tt.Key(0, ui.KeyLeft)
	acts.ParameterHints()
	b.hint(acts, "add(a int, b string) int", "a int")
	b.h.RevealPosition(1, 1)
	if !b.noHint(acts) {
		t.Fatal("leaving the call left them")
	}
}

func TestHintsWithCompletions(t *testing.T) {
	b, acts := hintBench(t)
	b.typeCall("add(")
	b.hint(acts, "add(a int, b string) int", "a int")
	b.tt.Type("al")
	b.until("the completions", func() bool { _, ok := b.tt.Find("alpha"); return ok })
	b.hint(acts, "add(a int, b string) int", "a int")
	hint, list := ui.Rect{}, ui.Rect{}
	for _, a := range b.tt.AccessAll() {
		switch {
		case a.Name == "参数提示":
			hint = a.Bounds
		case a.Name == "alpha":
			list = a.Bounds
		}
	}
	if hint.H == 0 || list.H == 0 || hint.Y+hint.H > list.Y {
		t.Fatalf("the hint at %v, the completions at %v", hint, list)
	}
}

func TestHintsOffAndInNormalMode(t *testing.T) {
	b, acts := hintBench(t)
	b.set.EditorParameterHints.Set(false)
	b.tt.Type("add(")
	if !b.noHint(acts) {
		t.Fatal("hints with the setting off")
	}
	b.set.EditorParameterHints.Set(true)
	b.set.EditorVim.Set(true)
	b.tt.Frame()
	// In Normal mode "," repeats a find, and nothing is typed.
	b.tt.Type(",")
	if !b.noHint(acts) {
		t.Fatal("hints in Normal mode")
	}
	b.tt.Type("a")
	b.tt.Type(",")
	b.until("the hint in Insert mode", func() bool { l, _ := editor.ShownHint(acts); return l != "" })
}
