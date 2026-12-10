package ide

// 转到工作区中的符号… (outlinepick.go), over the fixture's gopls, whose symbols
// of the workspace are those of its Go files (fixture/hints.go).
//
//  1. mod+t lists the symbols of the workspace as typed: once typing rests,
//     a new query dropping the one under way; Enter goes to one, which the
//     history keeps. TestWorkspaceSymbolsAsTyped
//  2. "#" in 转到文件中的符号… finds the workspace's. TestHashFindsTheWorkspaces
//  3. With no server running, the list says to open a file of code.
//     TestWorkspaceSymbolsWithoutAServer
//  4. A node too old for them is told. TestWorkspaceSymbolsOfAnOldNode

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// utilFile has runAll on its line 3.
const utilFile = "package main\n\nfunc runAll() {}\n"

// symbolCalls are the searches of the workspace's symbols the node had.
func (r *rig) symbolCalls() []string {
	calls, _ := fixture.LanguageCalls(r.act, "mac-mini")
	return slices.DeleteFunc(calls, func(c string) bool { return !strings.Contains(c, "workspaceSymbols") })
}

func TestWorkspaceSymbolsAsTyped(t *testing.T) {
	r := codeRig(t, func(act state.Actions) {
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/util.go", utilFile)
		fixture.SlowAnswers(act, "mac-mini", 300*time.Millisecond)
	})
	r.waitFor("the symbols", func() bool { _, ok := r.row("Run"); return ok })
	r.focusEditor("src/main.go")
	r.tt.Key(ui.Ctrl, ui.KeyT)
	r.tt.Frame()
	if !r.exists("转到工作区中的符号") {
		t.Fatalf("no list; texts %q", r.tt.Texts())
	}
	// "#" waits as typed on; "#ru" goes once typing rests, and is dropped
	// as "n" comes.
	r.tt.Type("r")
	r.tt.Advance(100 * time.Millisecond)
	r.tt.Type("u")
	r.tt.Advance(250 * time.Millisecond)
	// The node holds it.
	time.Sleep(100 * time.Millisecond)
	r.tt.Type("nA")
	r.waitFor("runAll", func() bool { return r.exists("runAll · main") })
	if calls := r.symbolCalls(); !slices.Equal(calls, []string{"canceled workspaceSymbols ru", "workspaceSymbols runA"}) {
		t.Errorf("calls %q", calls)
	}
	if !r.tt.HasText("src/util.go") || r.exists("Run · Server") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.key(ui.KeyEnter)
	r.waitFor("util.go at runAll", func() bool {
		st := r.active.Status.Peek()
		return st != nil && st.Path == "src/util.go" && st.Line == 3
	})
	r.click("转到")
	r.click("返回")
	r.waitFor("back in main.go", func() bool { st := r.active.Status.Peek(); return st != nil && st.Path == "src/main.go" })
}

func TestHashFindsTheWorkspaces(t *testing.T) {
	r := codeRig(t, func(act state.Actions) {
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/util.go", utilFile)
	})
	r.waitFor("the symbols", func() bool { _, ok := r.row("Run"); return ok })
	r.click("转到")
	r.click("转到文件中的符号…")
	r.type_("#runa")
	r.waitFor("runAll", func() bool { return r.exists("runAll · main") })
	r.key(ui.KeyBackspace)
	r.key(ui.KeyBackspace)
	r.key(ui.KeyBackspace)
	r.key(ui.KeyBackspace)
	r.key(ui.KeyBackspace)
	r.type_("run")
	if !r.exists("Run · Server") || r.exists("runAll · main") {
		t.Fatalf("the file's symbols: %q", r.tt.Texts())
	}
}

func TestWorkspaceSymbolsWithoutAServer(t *testing.T) {
	r := languageRig(t, nil)
	r.openProject()
	r.click("转到")
	r.click("转到工作区中的符号…")
	r.type_("run")
	r.waitFor("the sentence", func() bool { return r.tt.HasText("打开一个代码文件，语言服务启动后可用") })
}

func TestWorkspaceSymbolsOfAnOldNode(t *testing.T) {
	r := codeRig(t, func(act state.Actions) { fixture.OldLanguageNode(act, "mac-mini") })
	r.click("转到")
	r.click("转到工作区中的符号…")
	r.type_("run")
	r.waitFor("told", func() bool { return r.tt.HasText("这台机器的节点版本过旧，升级节点后可用") })
	if r.m.Failure.Peek() != nil {
		t.Fatalf("failure %v", r.m.Failure.Peek())
	}
}
