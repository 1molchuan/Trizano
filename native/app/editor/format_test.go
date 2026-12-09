package editor_test

// Formatting a file with the formatter its node has (FormatService): the node
// is the fixture's, which applies the node's own rules for choosing a
// formatter and trims the lines' ends as gofmt, ruff and black do.
//
//  1. "格式化文档" (shift+alt+f) puts the formatted text back as one step of
//     undo and keeps the caret where it was. TestFormatIsOneStepOfUndo
//  2. A buffer edited while the node formats is left as it is, and the person is
//     told. TestFormatLetGoWhenEditedMeanwhile
//  3. A file with several formatters asks which one in "用…格式化", and the
//     choice can become the file type's default. TestFormatWithPicksAndSetsTheDefault
//  4. Saving formats first when the setting says so, and not otherwise.
//     TestFormatOnSave
//  5. A formatter too slow or failing leaves the save as it was, with one word
//     of why, once. TestFormatOnSaveFailsQuietly
//  6. A node too old: asked for, the formatting says so; saving says nothing.
//     TestFormatOnAnOldNode

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
)

// messy is a Go file whose lines end in spaces, which formatting trims.
const messy = "package messy   \n\nfunc a() {}\t\n\nvar x = 1  \n"

// formatBench shows a file of that text in a window whose node calls are held
// until let.
func formatBench(t *testing.T, path, text string) *bench {
	b := open(t, path, false, true)
	fixture.SetFile(b.fx, node, workspace, path, text)
	b.held.let()
	b.tt.Frame()
	b.focus()
	return b
}

// settle lets the node answer until nothing is waiting, as each answer may
// ask for another call.
func (b *bench) settle() {
	for len(b.held.queue) > 0 {
		b.held.let()
	}
	b.tt.Frame()
}

// formatKey presses shift+alt+f and lets the node answer.
func (b *bench) formatKey() {
	b.key(ui.Alt|ui.Shift, ui.KeyF)
	b.settle()
}

func (b *bench) text() string {
	text, _ := b.p.Text(wsKey, b.path.Peek())
	return text
}

func TestFormatIsOneStepOfUndo(t *testing.T) {
	b := formatBench(t, "pkg/messy.go", messy)
	// The caret is on the last line, past the edits above it.
	b.h.RevealPosition(5, 5)
	b.tt.Frame()
	b.formatKey()
	if want := "package messy\n\nfunc a() {}\n\nvar x = 1\n"; b.text() != want {
		t.Fatalf("formatted to %q", b.text())
	}
	if !b.dirty() {
		t.Error("formatting is no change")
	}
	if st := b.status(); st.Line != 5 || st.Column != 5 {
		t.Errorf("the caret is at %d:%d, not 5:5", st.Line, st.Column)
	}
	b.key(ui.Cmd, ui.KeyZ)
	if b.text() != messy || b.dirty() {
		t.Fatalf("one undo gives %q, dirty %v", b.text(), b.dirty())
	}
}

func TestFormatLetGoWhenEditedMeanwhile(t *testing.T) {
	b := formatBench(t, "pkg/messy.go", messy)
	b.key(ui.Alt|ui.Shift, ui.KeyF)
	b.tt.Type("// typed\n")
	b.tt.Frame()
	b.held.let()
	b.tt.Frame()
	if want := "// typed\n" + messy; b.text() != want {
		t.Fatalf("the buffer is %q", b.text())
	}
	if !b.tt.HasText("已放弃格式化") {
		t.Errorf("not told: %q", b.tt.Texts())
	}
}

func TestFormatWithPicksAndSetsTheDefault(t *testing.T) {
	b := formatBench(t, "pkg/app.py", "x = 'a'  \n")
	// Ruff and black both format Python: the node cannot choose.
	b.formatKey()
	if !b.tt.HasText("有多个格式化器可用") || b.text() != "x = 'a'  \n" {
		t.Fatalf("not told of the ambiguity: %q", b.tt.Texts())
	}
	b.p.FormatWith(wsKey, "pkg/app.py")
	b.settle()
	for _, s := range []string{"用…格式化", "Black", "Ruff", "设为 .py 文件的默认"} {
		if !b.tt.HasText(s) {
			t.Fatalf("no %q in the question: %q", s, b.tt.Texts())
		}
	}
	b.click("Ruff")
	b.click("设为 .py 文件的默认")
	b.click("格式化")
	b.settle()
	if b.text() != "x = 'a'\n" {
		t.Fatalf("formatted to %q", b.text())
	}
	if !b.tt.HasText("已设为 .py 文件的默认格式化器") {
		t.Errorf("the default was not set: %q", b.tt.Texts())
	}
	if got := b.m.Nodes.Peek()[0].Settings.Peek().GetFormatDefault()[".py"]; got != "ruff" {
		t.Fatalf("format_default of .py is %q", got)
	}
	// The default now chooses for the plain command, and not black, which
	// would write double quotes.
	b.tt.Type("y = 'b'  \n")
	b.tt.Frame()
	b.formatKey()
	if want := "y = 'b'\nx = 'a'\n"; b.text() != want {
		t.Errorf("formatted to %q", b.text())
	}
	if calls, lists := fixture.FormatCalls(b.fx, node); lists != 1 || !slices.Equal(calls, []string{"pkg/app.py ", "pkg/app.py ruff", "pkg/app.py "}) {
		t.Errorf("the node was asked %q, %d lists", calls, lists)
	}
}

func TestFormatOnSave(t *testing.T) {
	for _, on := range []bool{false, true} {
		b := formatBench(t, "pkg/messy.go", messy)
		b.set.FormatOnSave.Set(on)
		b.tt.Type("var y = 2  \n")
		b.key(ui.Cmd, ui.KeyS)
		b.settle()
		want := "var y = 2  \n" + messy
		if on {
			want = "var y = 2\npackage messy\n\nfunc a() {}\n\nvar x = 1\n"
		}
		if got := b.disk("pkg/messy.go"); got != want {
			t.Errorf("setting %v: written %q, want %q", on, got, want)
		}
		if b.dirty() {
			t.Errorf("setting %v: still unsaved", on)
		}
	}
}

func TestFormatOnSaveFailsQuietly(t *testing.T) {
	why := "保存时没能格式化，已照常保存"
	b := formatBench(t, "pkg/messy.go", messy)
	b.set.FormatOnSave.Set(true)
	fixture.SlowFormatters(b.fx, node, 5e9)
	save := func(typed string) {
		b.tt.Type(typed)
		b.key(ui.Cmd, ui.KeyS)
		b.settle()
	}
	save("// one  \n")
	if got := b.disk("pkg/messy.go"); got != "// one  \n"+messy {
		t.Fatalf("written %q", got)
	}
	// A toast's words are in the texts twice, as its own and its label's.
	told := b.count(why)
	if b.dirty() || told == 0 || !b.tt.HasText("超过 10 秒") {
		t.Fatalf("dirty %v, told %d: %q", b.dirty(), told, b.tt.Texts())
	}
	// The same reason is not told again, a file no formatter has is not a failure.
	save("// two  \n")
	if got := b.disk("pkg/messy.go"); !strings.HasPrefix(got, "// one  \n// two  \n") || b.count(why) != told {
		t.Errorf("written %q, told %d, then %d", got, told, b.count(why))
	}
	c := formatBench(t, "notes.txt", "a  \n")
	c.set.FormatOnSave.Set(true)
	c.tt.Type("b  \n")
	c.key(ui.Cmd, ui.KeyS)
	c.settle()
	if got := c.disk("notes.txt"); got != "b  \na  \n" || c.tt.HasText(why) {
		t.Errorf("written %q, told: %q", got, c.tt.Texts())
	}
}

func TestFormatOnAnOldNode(t *testing.T) {
	b := formatBench(t, "pkg/messy.go", messy)
	fixture.NoFormatService(b.fx, node)
	b.formatKey()
	if !b.tt.HasText("这台机器的节点版本过旧") || b.text() != messy {
		t.Fatalf("not told: %q", b.tt.Texts())
	}
	b.set.FormatOnSave.Set(true)
	b.tt.Type("// x\n")
	b.key(ui.Cmd, ui.KeyS)
	b.settle()
	if got := b.disk("pkg/messy.go"); got != "// x\n"+messy || b.count("保存时没能格式化，已照常保存") != 0 {
		t.Errorf("written %q, told: %q", got, b.tt.Texts())
	}
}
