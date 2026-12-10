package ide

// Renaming a symbol and the places of one, in the IDE, over the fixture's
// gopls (fixture/refactor.go), and an old node.
//
//  1. F2 shows a box over the name, the name in it selected; Enter renames
//     it in each file the window holds, each one step of undo, and tells of
//     the other file. TestRenameBox
//  2. Where nothing can be renamed, the box says why, and nothing else
//     shows. TestRenameRefused
//  3. 转到引用 (shift+F12) lists the places by file, filtered by typing;
//     Enter goes to one, which 返回 comes back from. TestReferencesPicker
//  4. One place found is gone to at once. TestOneImplementationGoneTo
//  5. A node without the calls: typing shows no hints and says nothing; F2
//     says the node is too old. TestOldNodeQuietAndTold

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

const (
	// renamedMain calls helper, which it defines on line 3, on line 6; T's
	// Leap is on line 10.
	renamedMain  = "package main\n\nfunc helper() {}\n\nfunc main() {\n\thelper()\n}\n\ntype T struct{}\nfunc (t *T) Leap() {}\n"
	renamedOther = "package main\n\nfunc use() {\n\thelper()\n\tnew(T).Leap()\n}\n"
)

// renameRig shows main.go, other.go shown before it, both open in the
// language service.
func renameRig(t *testing.T, before func(state.Actions)) *rig {
	r := languageRig(t, func(act state.Actions) {
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/main.go", renamedMain)
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/other.go", renamedOther)
		if before != nil {
			before(act)
		}
	})
	r.openProject()
	r.showFile("src/other.go")
	r.showFile("src/main.go")
	r.until("gopls", func() bool { return r.tt.HasExactText("gopls") })
	return r
}

func (r *rig) textOf(path string) string {
	text, _ := editor.For(r.m).Text(trizanoWs, path)
	return text
}

// renameBox is the value of the rename's box, false while none shows.
func (r *rig) renameBox() (string, bool) {
	for _, a := range r.tt.AccessAll() {
		if a.Name == "重命名为" && a.Bounds.W > 0 {
			return a.Value, true
		}
	}
	return "", false
}

func TestRenameBox(t *testing.T) {
	r := renameRig(t, nil)
	r.active.RevealPosition(6, 4)
	r.settle()
	r.tt.Key(0, ui.KeyF2)
	r.until("the box", func() bool { v, ok := r.renameBox(); return ok && v == "helper" })
	// The name is selected: what is typed takes its place.
	r.tt.Type("assist")
	r.tt.Key(0, ui.KeyEnter)
	r.until("renamed", func() bool {
		return r.textOf("src/main.go") == strings.ReplaceAll(renamedMain, "helper", "assist") && r.textOf("src/other.go") == strings.ReplaceAll(renamedOther, "helper", "assist")
	})
	r.until("the toast", func() bool { return r.tt.HasText("另外修改了 1 个文件") })
	if _, ok := r.renameBox(); ok {
		t.Fatal("the box stayed")
	}
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.settle()
	if r.textOf("src/main.go") != renamedMain || r.textOf("src/other.go") == renamedOther {
		t.Fatalf("one undo of main.go: %q, other.go %q", r.textOf("src/main.go"), r.textOf("src/other.go"))
	}
	r.showFile("src/other.go")
	r.focusEditor("src/other.go")
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.settle()
	if r.textOf("src/other.go") != renamedOther {
		t.Fatalf("one undo of other.go: %q", r.textOf("src/other.go"))
	}
}

func TestRenameRefused(t *testing.T) {
	r := renameRig(t, nil)
	r.active.RevealPosition(3, 2)
	r.settle()
	r.tt.Key(0, ui.KeyF2)
	r.until("why", func() bool { return r.tt.HasText("无法重命名：不能重命名关键字 func") })
	if _, ok := r.renameBox(); ok || r.m.Failure.Peek() != nil {
		t.Fatalf("a box, or a failure %v", r.m.Failure.Peek())
	}
}

func TestReferencesPicker(t *testing.T) {
	r := renameRig(t, nil)
	r.active.RevealPosition(6, 4)
	r.settle()
	r.tt.Key(ui.Shift, ui.KeyF12)
	r.until("the places", func() bool { return r.tt.HasText("3 处引用") })
	for _, row := range []string{"src/main.go:3", "src/main.go:6", "src/other.go:4"} {
		if !r.exists(row) {
			t.Fatalf("no %s: %q", row, r.tt.Texts())
		}
	}
	if !r.tt.HasExactText("main.go") || !r.tt.HasExactText("other.go") {
		t.Fatalf("not by file: %q", r.tt.Texts())
	}
	r.tt.Type("other")
	r.tt.Frame()
	if r.exists("src/main.go:6") || !r.exists("src/other.go:4") {
		t.Fatalf("filtered: %q", r.tt.Texts())
	}
	r.tt.Key(0, ui.KeyEnter)
	r.until("the place", func() bool {
		st := r.active.Status.Peek()
		return r.ps.Files(trizanoWs).Active == "src/other.go" && st != nil && st.Path == "src/other.go" && st.Line == 4 && st.Column == 2
	})
	r.click("返回")
	r.until("back where it went from", func() bool { return r.ps.Files(trizanoWs).Active == "src/main.go" })
}

func TestOneImplementationGoneTo(t *testing.T) {
	r := renameRig(t, nil)
	r.showFile("src/other.go")
	r.focusEditor("src/other.go")
	r.active.RevealPosition(5, 10)
	r.settle()
	r.tt.Key(ui.Cmd, ui.KeyF12)
	r.until("the implementation", func() bool {
		st := r.active.Status.Peek()
		return st != nil && st.Path == "src/main.go" && st.Line == 10 && st.Column == 13
	})
	if r.tt.HasText("处实现") {
		t.Fatal("a list of one")
	}
}

func TestOldNodeQuietAndTold(t *testing.T) {
	r := renameRig(t, func(act state.Actions) { fixture.OldLanguageNode(act, "mac-mini") })
	r.active.RevealPosition(6, 2)
	r.settle()
	r.focusEditor("src/main.go")
	r.tt.Type("helper(")
	for range 20 {
		r.tt.Advance(50 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
	if r.exists("参数提示") || r.m.Failure.Peek() != nil || r.tt.HasText("节点版本过旧") {
		t.Fatalf("typing on an old node: texts %q, failure %v", r.tt.Texts(), r.m.Failure.Peek())
	}
	r.tt.Key(0, ui.KeyF2)
	r.until("told", func() bool { return r.tt.HasText("这台机器的节点版本过旧，升级节点后可用") })
}
