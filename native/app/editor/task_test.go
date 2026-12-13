package editor_test

// The check boxes of a Markdown preview write into the file's buffer
// (Models.SetTask).
//
//  1. A box of a file no view opened is read into the pool and edited: only
//     that line's mark changes, in the file's other tasks, nested ones and
//     ordered ones too, and the file is unsaved. TestTaskBoxesEditTheFile
//  2. A line that is no task, one in a code block as well, is refused and
//     leaves the file as it was. TestTaskBoxesEditTheFile
//  3. The edit is one step of undo. TestTaskEditIsOneStepOfUndo

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
)

const todo = "# Todo\n\n- [ ] milk\n- [x] eggs\n  - [ ] free range\n    1. [X] a dozen\n\n```md\n- [ ] in code\n```\n\n> - [ ] quoted\n"

// setTask asks for the box of a line and lets the node answer; it returns
// what the edit said.
func (b *bench) setTask(path string, line int, checked bool) error {
	var got error
	called := false
	b.p.SetTask(node, workspace, wsKey, path, line, checked, func(err error) { got, called = err, true })
	b.settle()
	if !called {
		b.t.Fatal("SetTask never answered")
	}
	return got
}

func TestTaskBoxesEditTheFile(t *testing.T) {
	b := formatBench(t, "pkg/messy.go", messy)
	fixture.SetFile(b.fx, node, workspace, "todo.md", todo)
	text := func() string { s, _ := b.p.Text(wsKey, "todo.md"); return s }
	if _, open := b.p.Text(wsKey, "todo.md"); open || b.p.Dirty(wsKey, "todo.md") {
		t.Fatal("the file is open")
	}
	for _, c := range []struct {
		line    int
		checked bool
		want    string
	}{
		{3, true, "- [x] milk"}, {4, false, "- [ ] eggs"}, {5, true, "  - [x] free range"}, {6, false, "    1. [ ] a dozen"}, {12, true, "> - [x] quoted"},
	} {
		if err := b.setTask("todo.md", c.line, c.checked); err != nil {
			t.Fatalf("line %d: %v", c.line, err)
		}
		if got := strings.Split(text(), "\n")[c.line-1]; got != c.want {
			t.Errorf("line %d is %q, want %q", c.line, got, c.want)
		}
	}
	want := "# Todo\n\n- [x] milk\n- [ ] eggs\n  - [x] free range\n    1. [ ] a dozen\n\n```md\n- [ ] in code\n```\n\n> - [x] quoted\n"
	if text() != want || !b.p.Dirty(wsKey, "todo.md") || b.disk("todo.md") != todo {
		t.Fatalf("the file is %q, dirty %v, disk %q", text(), b.p.Dirty(wsKey, "todo.md"), b.disk("todo.md"))
	}
	// Not a task, the code block's, the one already as asked and one past the end.
	for _, line := range []int{1, 9, 3, 40} {
		if err := b.setTask("todo.md", line, line == 3); err == nil || text() != want {
			t.Errorf("line %d: %v, file %q", line, err, text())
		}
	}
}

func TestTaskEditIsOneStepOfUndo(t *testing.T) {
	b := formatBench(t, "todo.md", todo)
	if err := b.setTask("todo.md", 3, true); err != nil {
		t.Fatal(err)
	}
	if !b.dirty() || !strings.Contains(b.text(), "- [x] milk") {
		t.Fatalf("file %q, dirty %v", b.text(), b.dirty())
	}
	b.key(ui.Cmd, ui.KeyZ)
	if b.text() != todo || b.dirty() {
		t.Fatalf("after undo %q, dirty %v", b.text(), b.dirty())
	}
}
