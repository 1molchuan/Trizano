package ide

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/nav"
)

// The Vim mode in the status bar: its mode, and the line a command is typed
// in; a command that closes a tab with unsaved edits asks as closing it does.
func TestVimInTheStatusBar(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.set.EditorVim.Set(true)
	t.Cleanup(func() { r.set.EditorVim.Set(false) })
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", File: "src/main.go", Line: 2})
	r.focusEditor("src/main.go")
	r.has("NORMAL", true)
	r.has("Vim 命令行", false)
	r.type_("i")
	r.has("INSERT", true)
	r.type_("// edited\n")
	r.key(ui.KeyEscape)
	r.has("NORMAL", true)
	r.type_(":")
	r.has("Vim 命令行", true)
	r.type_("q")
	r.key(ui.KeyEnter)
	r.has("Vim 命令行", false)
	r.has("是否保存对「main.go」的修改？", true)
	r.key(ui.KeyEscape)
	// The command to toggle the mode, which has no key of its own, from the
	// View menu.
	r.click("查看")
	r.click("切换 Vim 模式")
	if r.set.EditorVim.Peek() {
		t.Error("the command leaves the mode on")
	}
	r.has("NORMAL", false)
}
