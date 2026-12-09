package ide

// The outline, the symbol picker and the breadcrumb of a file of code, and
// its code actions, over the fixture's gopls (fixture/codeintel.go).
//
//  1. A Go file's outline is its symbols, nested, following the caret, and
//     made again after an edit once the text rests. TestOutlineOfCode
//  2. 转到文件中的符号… lists the symbols with the names of those they are
//     in, found by typing; Enter goes to one. TestGoToSymbol
//  3. The breadcrumb follows the path with the symbols the caret is in; one
//     lists those beside it, to go to. TestSymbolBreadcrumb
//  4. A line with quick fixes shows the bulb; its menu (a click, mod+.)
//     lists them first and the other kinds in groups; applying one is one
//     edit, which an undo takes back. TestLightbulb
//  5. 整理 import (shift+alt+o) sorts the imports. TestOrganizeImports
//  6. An action changing other files tells how many, and why it left one.
//     TestOtherFilesTold
//  7. A node without the outline's and the actions' calls: no outline, no
//     bulb, no error. TestOldNodeWithoutSymbolsOrActions

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// codeFile is the Go file the tests show: Server holds addr and Run (lines 9
// to 17), Run has an ERROR on line 15, helper is on line 19.
const codeFile = `package main

import (
	"os"
	"fmt"
)

// Server serves.
type Server struct {
	addr string
}

// Run serves until it fails.
func (s *Server) Run() error {
	fmt.Println(s.addr, os.Args, ERROR)
	return nil
}

func helper() {}
`

// codeRig shows codeFile in the IDE, the outline open, before readying the
// fixture as well.
func codeRig(t *testing.T, before func(state.Actions)) *rig {
	r := languageRig(t, func(act state.Actions) {
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/main.go", codeFile)
		if before != nil {
			before(act)
		}
	})
	r.st.Local.Set(outlineKey, `{"open":true,"height":400}`)
	t.Cleanup(func() { r.st.Local.Remove(outlineKey) })
	r.openProject()
	r.showFile("src/main.go")
	return r
}

// waitFor runs the window's time, as the node's answers come off the main
// thread, until cond holds, for ten seconds at most of the clock's: a busy
// machine answers late.
func (r *rig) waitFor(what string, cond func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		r.tt.Advance(50 * time.Millisecond)
		if cond() {
			return
		}
	}
	r.t.Fatalf("%s never; texts %q", what, r.tt.Texts())
}

// caretAt puts the caret at the start of a line from 1.
func (r *rig) caretAt(line int) {
	r.c.Post(func() { r.active.GoToLine(line) })
	r.settle()
}

// clickRole clicks the element of a role and a name.
func (r *rig) clickRole(role ui.AccessRole, name string) {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Role == role && a.Name == name && a.Bounds.W > 0 {
			r.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			r.settle()
			return
		}
	}
	r.t.Fatalf("no %v %q; texts %q", role, name, r.tt.Texts())
}

func (r *rig) hasRole(role ui.AccessRole, name string) bool {
	for _, a := range r.tt.AccessAll() {
		if a.Role == role && a.Name == name && a.Bounds.W > 0 {
			return true
		}
	}
	return false
}

func TestOutlineOfCode(t *testing.T) {
	r := codeRig(t, nil)
	r.waitFor("the symbols", func() bool { _, ok := r.row("Run"); return ok })
	for _, name := range []string{"Server", "addr", "helper"} {
		r.hasRow(name, true)
	}
	r.caretAt(15)
	r.waitFor("Run the caret's", func() bool { return r.selectedRow() == "Run" })
	r.caretAt(19)
	r.waitFor("helper the caret's", func() bool { return r.selectedRow() == "helper" })

	r.focusEditor("src/main.go")
	r.tt.Key(ui.Cmd, ui.KeyEnd)
	r.tt.Type("\nfunc added() {}\n")
	r.waitFor("the symbol added", func() bool { _, ok := r.row("added"); return ok })
}

func TestGoToSymbol(t *testing.T) {
	r := codeRig(t, nil)
	r.waitFor("the symbols", func() bool { _, ok := r.row("Run"); return ok })
	r.click("转到")
	r.click("转到文件中的符号…")
	r.type_("run")
	if !r.exists("Run · Server") {
		t.Fatalf("picks %q", r.tt.Texts())
	}
	r.key(ui.KeyEnter)
	if st := r.active.Status.Peek(); st == nil || st.Line != 14 {
		t.Fatalf("status %+v, want line 14", st)
	}
}

func TestSymbolBreadcrumb(t *testing.T) {
	r := codeRig(t, nil)
	r.caretAt(15)
	r.waitFor("the trail", func() bool { return r.hasRole(ui.RoleMenuButton, "Server") && r.hasRole(ui.RoleMenuButton, "Run") })
	r.caretAt(19)
	r.waitFor("the trail of helper", func() bool { return r.hasRole(ui.RoleMenuButton, "helper") && !r.hasRole(ui.RoleMenuButton, "Run") })
	r.clickRole(ui.RoleMenuButton, "helper")
	if !r.hasRole(ui.RoleMenuItem, "Server") {
		t.Fatalf("the symbols beside helper: %q", r.tt.Texts())
	}
	r.clickRole(ui.RoleMenuItem, "Server")
	if st := r.active.Status.Peek(); st == nil || st.Line != 9 {
		t.Fatalf("status %+v, want line 9", st)
	}
}

func TestLightbulb(t *testing.T) {
	r := codeRig(t, nil)
	r.caretAt(19)
	r.settle()
	if r.exists("快速修复") {
		t.Fatal("a bulb on a line without problems")
	}
	r.caretAt(15)
	r.waitFor("the bulb", func() bool { return r.exists("快速修复") })
	r.click("快速修复")
	for _, item := range []string{"Replace ERROR with OK", "Fix ERROR in every file", "重构", "源代码操作"} {
		if !r.exists(item) {
			t.Fatalf("no %q in the menu: %q", item, r.tt.Texts())
		}
	}
	r.click("Replace ERROR with OK")
	r.waitFor("the fix", func() bool { return strings.Contains(r.active.Text(), "os.Args, OK)") })
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.settle()
	if r.active.Text() != codeFile {
		t.Fatalf("undone to %q", r.active.Text())
	}

	r.waitFor("the bulb again", func() bool { return r.exists("快速修复") })
	r.tt.Key(ui.Cmd, ui.KeyPeriod)
	r.waitFor("the menu by its key", func() bool { return r.exists("Replace ERROR with OK") })
}

func TestOrganizeImports(t *testing.T) {
	r := codeRig(t, nil)
	r.waitFor("the symbols", func() bool { _, ok := r.row("Run"); return ok })
	r.focusEditor("src/main.go")
	r.tt.Key(ui.Shift|ui.Alt, ui.KeyO)
	r.waitFor("the imports in order", func() bool { return strings.Contains(r.active.Text(), "\t\"fmt\"\n\t\"os\"\n") })
	if r.tt.HasText("另外修改了") {
		t.Fatal("a toast for the file itself")
	}
}

func TestOtherFilesTold(t *testing.T) {
	r := codeRig(t, func(act state.Actions) {
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/a.go", "package main\n\nvar a = ERROR\n")
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/b.go", "package main\n\nvar b = ERROR // STALE\n")
	})
	r.caretAt(15)
	r.waitFor("the bulb", func() bool { return r.exists("快速修复") })
	r.click("快速修复")
	r.click("Fix ERROR in every file")
	r.waitFor("the toast", func() bool { return r.tt.HasText("另外修改了 1 个文件") })
	if !r.tt.HasText("没有修改 src/b.go：读取之后文件又被改动了") || strings.Contains(r.active.Text(), "ERROR") {
		t.Fatalf("texts %q, the file %q", r.tt.Texts(), r.active.Text())
	}
}

func TestOldNodeWithoutSymbolsOrActions(t *testing.T) {
	r := codeRig(t, func(act state.Actions) { fixture.OldLanguageNode(act, "mac-mini") })
	r.waitFor("gopls", func() bool { return r.tt.HasExactText("gopls") })
	r.caretAt(15)
	for range 20 {
		r.tt.Advance(50 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
	if !r.tt.HasText("当前文件没有大纲") || r.exists("快速修复") || r.hasRole(ui.RoleMenuButton, "Run") || r.m.Failure.Peek() != nil || r.tt.HasText("节点版本过旧") {
		t.Fatalf("an old node: texts %q, failure %v", r.tt.Texts(), r.m.Failure.Peek())
	}
}
