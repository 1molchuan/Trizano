package editor_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/fixture"
)

// What the editor does as the file it shows changes on disk other than
// through it (disk.go):
//
//  1. A clean buffer takes the disk's text, keeping its caret and scroll.
//     TestCleanBufferTakesTheDisk
//  2. One with unsaved edits shows "磁盘上的文件已变化". TestDirtyBufferConflicts
//  3. The window active again, the window in sight again and a file shown
//     again each ask the node once, and read nothing unchanged.
//     TestChecksAsTheWindowComesBack
//  4. A file gone says so, its tab is struck through, and "重新创建" writes it
//     again. TestDeletedFile
//  5. A node without StatFiles is left as it was, quietly, and a file shown
//     again is read as before. TestOldNodeQuietly

// back has the window lose and get back the focus.
func (b *bench) back() {
	b.tt.SetWindowActive(false)
	b.tt.Frame()
	b.tt.SetWindowActive(true)
	b.tt.Frame()
}

func (b *bench) calls() []string { return fixture.FileCalls(b.fx) }

func TestCleanBufferTakesTheDisk(t *testing.T) {
	b := open(t, "src/long.go", false, false)
	b.h.RevealPosition(200, 5)
	b.tt.Frame()
	st := editor.ShownState(b.h)
	y, pos := st.ScrollY(), st.CursorPos()
	if y == 0 {
		t.Fatal("the editor did not scroll")
	}
	text := b.disk("src/long.go") + "func added() {}\n"
	fixture.SetFile(b.fx, node, workspace, "src/long.go", text)
	b.back()
	got, _ := b.p.Text(wsKey, "src/long.go")
	st = editor.ShownState(b.h)
	if got != text || b.dirty() || st.ScrollY() != y || st.CursorPos() != pos {
		t.Fatalf("taken %v, dirty %v, scroll %v (was %v), caret %v (was %v)", got == text, b.dirty(), st.ScrollY(), y, st.CursorPos(), pos)
	}
}

func TestDirtyBufferConflicts(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.tt.Type("mine ")
	b.tt.Frame()
	fixture.SetFile(b.fx, node, workspace, "src/main.go", "theirs\n")
	b.back()
	if !b.tt.HasExactText("磁盘上的文件已变化") || !b.dirty() {
		t.Fatalf("no conflict: %q", b.tt.Texts())
	}
	if got, _ := b.p.Text(wsKey, "src/main.go"); !strings.HasPrefix(got, "mine ") {
		t.Fatalf("the unsaved edits went: %q", got[:20])
	}
}

func TestChecksAsTheWindowComesBack(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	fixture.ClearFileCalls(b.fx)
	b.back()
	if c := b.calls(); !slices.Equal(c, []string{"StatFiles src/main.go"}) {
		t.Fatalf("the window back: %q", c)
	}
	fixture.ClearFileCalls(b.fx)
	b.tt.SetWindowHidden(true)
	b.tt.Frame()
	b.tt.SetWindowHidden(false)
	b.tt.Frame()
	if c := b.calls(); !slices.Equal(c, []string{"StatFiles src/main.go"}) {
		t.Fatalf("the window in sight again: %q", c)
	}
	b.path.Set("src/server.go")
	b.tt.Frame()
	fixture.ClearFileCalls(b.fx)
	b.path.Set("src/main.go")
	b.tt.Frame()
	if c := b.calls(); !slices.Equal(c, []string{"StatFiles src/main.go"}) {
		t.Fatalf("shown again: %q", c)
	}
	// Changed meanwhile, it is read.
	b.path.Set("src/server.go")
	b.tt.Frame()
	fixture.SetFile(b.fx, node, workspace, "src/main.go", "// changed\n")
	fixture.ClearFileCalls(b.fx)
	b.path.Set("src/main.go")
	b.tt.Frame()
	got, _ := b.p.Text(wsKey, "src/main.go")
	if c := b.calls(); !slices.Equal(c, []string{"StatFiles src/main.go", "ReadFile src/main.go"}) || got != "// changed\n" {
		t.Fatalf("shown again, changed: %q, text %q", c, got)
	}
}

func TestDeletedFile(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	text := b.disk("src/main.go")
	fixture.RemoveFile(b.fx, node, workspace, "src/main.go")
	b.back()
	if !b.tt.HasExactText("磁盘上的文件已被删除") || !b.p.Deleted(wsKey, "src/main.go") {
		t.Fatalf("not told: %q", b.tt.Texts())
	}
	b.click("关闭")
	if !b.logged("close") {
		t.Fatalf("not closed: %q", b.log)
	}
	b.click("重新创建")
	if got, ok := fixture.File(b.fx, node, workspace, "src/main.go"); !ok || got != text {
		t.Fatalf("not made again: %v %q", ok, got)
	}
	if b.tt.HasExactText("磁盘上的文件已被删除") || b.p.Deleted(wsKey, "src/main.go") {
		t.Fatalf("still told: %q", b.tt.Texts())
	}
}

func TestOldNodeQuietly(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	fixture.NoStatFiles(b.fx)
	fixture.SetFile(b.fx, node, workspace, "src/main.go", "// changed\n")
	fixture.ClearFileCalls(b.fx)
	b.back()
	if c := b.calls(); len(c) != 0 || b.m.Failure.Peek() != nil || b.tt.HasText("核对打开的文件失败") {
		t.Fatalf("calls %q, failure %v, texts %q", c, b.m.Failure.Peek(), b.tt.Texts())
	}
	b.path.Set("src/server.go")
	b.tt.Frame()
	fixture.ClearFileCalls(b.fx)
	b.path.Set("src/main.go")
	b.tt.Frame()
	got, _ := b.p.Text(wsKey, "src/main.go")
	if c := b.calls(); !slices.Equal(c, []string{"ReadFile src/main.go"}) || got != "// changed\n" || b.m.Failure.Peek() != nil {
		t.Fatalf("shown again: %q, text %q, failure %v", c, got, b.m.Failure.Peek())
	}
}
