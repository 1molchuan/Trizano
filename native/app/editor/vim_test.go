package editor_test

// The editor's Vim mode, in a real editor: off by default and when turned
// off again; the commands of each kind through the keys (movement, operators
// with counts and motions, Visual, open line, undo and redo, search, the Ex
// commands); the carets' shape and the input methods; the order of Escape;
// who gets the keys with Control; the window's shortcuts; keys of an input
// method's composition; and a review's diff, which has no Vim.

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
)

// vimBench is the sample file in the editor with the Vim mode on, the caret at
// its start in Normal mode. The file is
//
//	package main / (blank) / import ( / "fmt" / "os" / ) / (blank) / // greeting is ...
func vimBench(t *testing.T) *vimB {
	b := open(t, mainPath, false, false)
	b.set.EditorVim.Set(true)
	t.Cleanup(func() { b.set.EditorVim.Set(false) })
	b.tt.Frame()
	b.focus()
	b.rest()
	return &vimB{b}
}

type vimB struct{ *bench }

// keys types each of the words as the keyboard's text, one key a character.
func (b *vimB) keys(words ...string) {
	b.t.Helper()
	for _, w := range words {
		for _, r := range w {
			b.tt.Type(string(r))
		}
	}
	b.tt.Frame()
}

func (b *vimB) mode() string {
	b.t.Helper()
	v := b.h.Vim.Peek()
	if v == nil {
		return ""
	}
	return v.Mode
}

// at is the caret's line and column, from 1.
func (b *vimB) at() [2]int { st := b.status(); return [2]int{st.Line, st.Column} }

func (b *vimB) lines() []string { return strings.Split(b.h.Text(), "\n") }

func (b *vimB) is(line, col int) {
	b.t.Helper()
	if got := b.at(); got != [2]int{line, col} {
		b.t.Fatalf("the caret is at %v, want %v", got, [2]int{line, col})
	}
}

// command types a command or a search into the command bar, as the status
// bar does, and enters it.
func (b *vimB) command(prefix, line string) {
	b.t.Helper()
	b.keys(prefix)
	b.h.VimDraft(line)
	b.h.VimSubmit()
	b.tt.Frame()
}

func TestVimModeIsOffUntilTurnedOn(t *testing.T) {
	b := opened(t)
	b.tt.Type("d")
	b.tt.Frame()
	if !strings.HasPrefix(b.h.Text(), "dpackage") || b.h.Vim.Peek() != nil {
		t.Fatalf("with Vim off a key types: %q", b.h.Text()[:12])
	}
	b.set.EditorVim.Set(true)
	b.tt.Frame()
	if shape, no := editor.VimShape(b.h); shape != "block" || !no || b.h.Vim.Peek().Mode != "NORMAL" {
		t.Fatalf("Normal mode: %s, input methods off %v, %+v", shape, no, b.h.Vim.Peek())
	}
	b.tt.Type("x")
	b.tt.Frame()
	if !strings.HasPrefix(b.h.Text(), "dackage") {
		t.Fatalf("x in Normal mode deletes the caret's character: %q", b.h.Text()[:12])
	}
	b.set.EditorVim.Set(false)
	b.tt.Frame()
	b.tt.Type("e")
	b.tt.Frame()
	if !strings.HasPrefix(b.h.Text(), "deackage") || b.h.Vim.Peek() != nil {
		t.Fatalf("with Vim off again a key types: %q", b.h.Text()[:12])
	}
	if active, noIME := b.tt.TextInputActive(); !active || noIME {
		t.Fatalf("input methods after turning Vim off: %v, off %v", active, noIME)
	}
}

func TestVimMovements(t *testing.T) {
	b := vimBench(t)
	b.keys("j")
	b.is(2, 1)
	b.keys("jj")
	b.is(4, 1)
	b.keys("ll")
	b.is(4, 3)
	b.keys("0")
	b.is(4, 1)
	b.keys("$")
	b.is(4, 6)
	b.keys("G")
	b.is(len(b.lines()), 1)
	b.keys("gg")
	b.is(1, 1)
	b.keys("w")
	b.is(1, 9)
	b.keys("e")
	b.is(1, 12)
	b.keys("b")
	b.is(1, 9)
}

func TestVimOperatorsWithCountsAndMotions(t *testing.T) {
	b := vimBench(t)
	b.keys("d", "w")
	if got := b.lines()[0]; got != "main" {
		t.Fatalf("dw: %q", got)
	}
	b.keys("2", "x")
	if got := b.lines()[0]; got != "in" {
		t.Fatalf("2x: %q", got)
	}
	b.keys("3", "d", "d")
	if got := b.lines(); got[0] != `	"fmt"` {
		t.Fatalf("3dd: %q", got[:3])
	}
	b.keys("y", "y", "p")
	if got := b.lines(); got[0] != `	"fmt"` || got[1] != `	"fmt"` {
		t.Fatalf("yyp: %q", got[:3])
	}
	if clip := b.tt.Clipboard(); clip != "\t\"fmt\"\n" {
		t.Fatalf("the clipboard after yy: %q", clip)
	}
}

func TestVimVisualThenOperate(t *testing.T) {
	b := vimBench(t)
	b.keys("v", "e")
	if b.mode() != "VISUAL" {
		t.Fatalf("mode %s", b.mode())
	}
	b.keys("d")
	if got := b.lines()[0]; got != " main" || b.mode() != "NORMAL" {
		t.Fatalf("ved: %q in %s", got, b.mode())
	}
	b.keys("V", "j", "y")
	if b.tt.Clipboard() != " main\n\n" || b.mode() != "NORMAL" {
		t.Fatalf("Vjy: clipboard %q in %s", b.tt.Clipboard(), b.mode())
	}
}

func TestVimOpenLineUndoAndRedo(t *testing.T) {
	b := vimBench(t)
	n := len(b.lines())
	b.keys("o")
	if b.mode() != "INSERT" {
		t.Fatalf("mode %s", b.mode())
	}
	if shape, no := editor.VimShape(b.h); shape != "bar" || no {
		t.Fatalf("Insert mode: %s, input methods off %v", shape, no)
	}
	b.tt.Type("// hi")
	b.key(0, ui.KeyEscape)
	if b.mode() != "NORMAL" || b.lines()[1] != "// hi" {
		t.Fatalf("after Esc: %s %q", b.mode(), b.lines()[:3])
	}
	// The new line and the text typed in it are two steps of undo.
	b.keys("u")
	if got := b.lines(); got[1] != "" || len(got) != n+1 {
		t.Fatalf("u: %q", got[:3])
	}
	b.keys("u")
	if got := b.lines(); got[1] != "" || got[0] != "package main" || len(got) != n {
		t.Fatalf("uu: %q", got[:3])
	}
	b.key(ui.Ctrl, ui.KeyR)
	b.key(ui.Ctrl, ui.KeyR)
	if got := b.lines(); got[1] != "// hi" {
		t.Fatalf("Ctrl+R: %q", got[:3])
	}
}

func TestVimSearchAndRepeat(t *testing.T) {
	b := vimBench(t)
	b.command("/", "fmt")
	b.is(4, 3)
	b.command("/", "main")
	b.is(11, 4)
	b.keys("n")
	b.is(12, 6)
	b.keys("n")
	b.is(1, 9)
	b.keys("N")
	b.is(12, 6)
	b.command("/", "no such text")
	if b.h.Vim.Peek().Message != "没有找到：no such text" {
		t.Fatalf("%+v", b.h.Vim.Peek())
	}
}

func TestVimExCommands(t *testing.T) {
	b := vimBench(t)
	b.command(":", "9")
	b.is(9, 1)
	b.command(":", "5")
	b.is(5, 2)
	b.keys("x")
	if !b.dirty() {
		t.Fatal("x edits the file")
	}
	b.command(":", "w")
	if b.dirty() || !strings.Contains(b.disk(mainPath), "\tos\"\n") {
		t.Fatalf(":w saves: dirty %v", b.dirty())
	}
	b.command(":", "q")
	if !b.logged("close") {
		t.Fatalf(":q closes the tab: %q", b.log)
	}
	b.log = nil
	b.keys("x")
	b.command(":", "wq")
	if b.dirty() || !b.logged("close") {
		t.Fatalf(":wq saves and closes: dirty %v, %q", b.dirty(), b.log)
	}
	b.command(":", "nope")
	if b.h.Vim.Peek().Message != "不是编辑器命令：nope" {
		t.Fatalf("%+v", b.h.Vim.Peek())
	}
	b.tt.Advance(4 * 1e9)
	if b.h.Vim.Peek().Message != "" {
		t.Fatalf("the message stays: %+v", b.h.Vim.Peek())
	}
}

func TestVimEscapeClosesWhatIsOpenFirst(t *testing.T) {
	b := vimBench(t)
	b.keys("i")
	b.tt.Type("gre")
	b.tt.Frame()
	if len(b.menu()) == 0 {
		t.Fatalf("no completions to close: %q", b.tt.Texts())
	}
	b.key(0, ui.KeyEscape)
	if len(b.menu()) != 0 || b.mode() != "INSERT" {
		t.Fatalf("the first Esc closes the completions: %q in %s", b.menu(), b.mode())
	}
	b.key(0, ui.KeyEscape)
	if b.mode() != "NORMAL" {
		t.Fatalf("the second Esc is Vim's: %s", b.mode())
	}
	// A count not yet done is dropped by Esc, and Esc in Normal mode with
	// nothing to drop is left to the window.
	b.keys("2", "d")
	if p := b.h.Vim.Peek().Pending; p != "2d" {
		t.Fatalf("pending %q", p)
	}
	b.key(0, ui.KeyEscape)
	if p := b.h.Vim.Peek().Pending; p != "" {
		t.Fatalf("pending %q after Esc", p)
	}
	b.keys("v")
	b.key(0, ui.KeyEscape)
	if b.mode() != "NORMAL" {
		t.Fatalf("Esc ends Visual: %s", b.mode())
	}
}

// Who gets the keys with Control in Normal mode, as they are on a PC, where
// Control is the window's modifier too: Vim takes d, u and r, whatever else
// they do; the others stay with the window or the editor, whose they were.
func TestVimKeysWithControl(t *testing.T) {
	for _, c := range []struct {
		key  ui.Key
		name string
		prep []string
		want string
	}{
		{ui.KeyD, "ctrl+d", nil, "vim"},
		{ui.KeyU, "ctrl+u", []string{"G"}, "vim"},
		{ui.KeyR, "ctrl+r", []string{"x", "u"}, "vim"},
		{ui.KeyF, "ctrl+f", nil, "editor: find"},
		{ui.KeyB, "ctrl+b", nil, "window: sidebar"},
		{ui.KeyO, "ctrl+o", nil, "window: open"},
		{ui.KeyI, "ctrl+i", nil, "nobody"},
		{ui.KeyV, "ctrl+v", nil, "editor: paste"},
	} {
		b := vimBench(t)
		b.keys(c.prep...)
		b.tt.SetClipboard("PASTED")
		b.log = nil
		text, line := b.h.Text(), b.at()[0]
		b.key(ui.Ctrl, c.key)
		got := "nobody"
		switch {
		case b.logged("sidebar"):
			got = "window: sidebar"
		case b.logged("run"):
			got = "window: run"
		case b.logged("open"):
			got = "window: open"
		case b.finding():
			got = "editor: find"
		case strings.Contains(b.h.Text(), "PASTED"):
			got = "editor: paste"
		case b.h.Text() != text || b.at()[0] != line || b.h.Vim.Peek().Message != "":
			got = "vim"
		}
		if got != c.want {
			t.Errorf("%s in Normal mode goes to %s, want %s", c.name, got, c.want)
		}
	}
	// In Insert mode every key is its owner's: Ctrl+R is the window's.
	b := vimBench(t)
	b.keys("i")
	b.key(ui.Ctrl, ui.KeyR)
	if !b.logged("run") {
		t.Errorf("ctrl+r in Insert mode: %q", b.log)
	}
}

func (b *vimB) finding() bool {
	_, ok := b.tt.Find("查找")
	return ok
}

func TestVimLeavesTheWindowsShortcuts(t *testing.T) {
	b := vimBench(t)
	b.keys("x")
	if !b.dirty() {
		t.Fatal("x edits the file")
	}
	b.key(ui.Ctrl, ui.KeyS)
	if b.dirty() {
		t.Fatal("Ctrl+S saves in Normal mode")
	}
	b.key(ui.Ctrl, ui.KeyB)
	if !b.logged("sidebar") {
		t.Fatalf("Ctrl+B reaches the window: %q", b.log)
	}
}

func TestVimComposingKeysAreNotCommands(t *testing.T) {
	b := vimBench(t)
	// Normal mode: input methods are off, nothing composes.
	b.tt.Compose("nihao", 5)
	b.tt.Frame()
	if b.mode() != "NORMAL" || !strings.HasPrefix(b.h.Text(), "package") {
		t.Fatalf("composing in Normal mode: %s %q", b.mode(), b.h.Text()[:12])
	}
	// Insert mode: input methods are on, and the keys of a composition are
	// the input method's: Esc gives the composition up and stays in Insert.
	b.keys("i")
	b.tt.Compose("ni", 2)
	b.key(0, ui.KeyEscape)
	if b.mode() != "INSERT" {
		t.Fatalf("Esc in a composition: %s", b.mode())
	}
	b.tt.Type("你")
	// The text may offer words to complete, which the first Esc closes.
	b.key(0, ui.KeyEscape)
	b.key(0, ui.KeyEscape)
	if b.mode() != "NORMAL" || !strings.HasPrefix(b.h.Text(), "你package") {
		t.Fatalf("after the composition: %s %q", b.mode(), b.h.Text()[:12])
	}
}

func TestVimHasNoPartInAReview(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	b.set.EditorVim.Set(true)
	t.Cleanup(func() { b.set.EditorVim.Set(false) })
	b.tt.Frame()
	b.focus()
	before := b.h.Text()
	b.tt.Type("d")
	b.tt.Frame()
	if b.h.Vim.Peek() != nil || b.h.Text() == before {
		t.Fatalf("a key in a review's diff types: Vim %+v", b.h.Vim.Peek())
	}
}
