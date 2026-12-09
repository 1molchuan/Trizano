package ide

// The IDE's part of the language service (language.go), over the fixture's
// gopls, the nodes answering off the main thread.
//
//  1. The status bar tells the open file's server in each state; a click
//     shows its memory, the command that installs it, what it wrote as it
//     crashed, and 重启, which starts it anew. A file no server serves, and a
//     node without the service, show no item. TestServerStatusItem
//  2. The errors and warnings in the status bar open the problems, a tab of
//     the bottom panel, by file: a file folds away with a click, a problem's
//     click goes to it, and files no editor holds are among them.
//     TestProblemsPanel
//  3. Going to a definition in another file is a place of the history,
//     which 返回 comes back from. TestDefinitionIntoHistory
//  4. With 启用语言服务 off no lease is taken; turned on, one is.
//     TestLanguageServicesOff

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// languageRig is the IDE window, the nodes answering off the main thread;
// before readies the fixture.
func languageRig(t *testing.T, before func(state.Actions)) *rig {
	return newRig(t, 1200, 800, func(act state.Actions) state.Actions {
		act = fixture.Async(act)
		if before != nil {
			before(act)
		}
		return act
	})
}

// until runs frames, as the node's answers come, until cond holds.
func (r *rig) until(what string, cond func() bool) {
	r.t.Helper()
	for range 1000 {
		r.tt.Frame()
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	calls, _ := fixture.LanguageCalls(r.act, "mac-mini")
	r.t.Fatalf("%s never; texts %q, calls %q", what, r.tt.Texts(), calls)
}

// showFile opens a file of the workspace in the IDE shown.
func (r *rig) showFile(path string) {
	r.ps.ShowFile(trizanoWs, path, 0)
	r.until(path+" shows", func() bool { return r.exists(path) })
}

func gopls(state nodev1.LanguageServerState, change func(*nodev1.LanguageServerStatus)) *nodev1.LanguageServerStatus {
	st := &nodev1.LanguageServerStatus{Name: "gopls", Languages: []string{"go"}, State: state, Version: "v0.17.1", ResidentBytes: 182 << 20, MemoryLimitBytes: 2 << 30}
	if change != nil {
		change(st)
	}
	return st
}

func TestServerStatusItem(t *testing.T) {
	r := languageRig(t, nil)
	r.openProject()
	r.showFile("src/main.go")
	r.until("the server's item", func() bool { return r.tt.HasExactText("gopls") })
	r.click("语言服务器")
	r.until("its card", func() bool { return r.tt.HasText("内存 182 MB / 上限 2 GB") && r.tt.HasText("v0.17.1") })
	r.click("语言服务器")

	for _, c := range []struct {
		st   *nodev1.LanguageServerStatus
		item string
	}{
		{gopls(nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING, func(s *nodev1.LanguageServerStatus) {
			s.Progress = []*nodev1.LanguageServerProgress{{Title: "正在加载包", Percentage: new(int32(45))}}
		}), "gopls 启动中 · 正在加载包 45%"},
		{gopls(nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED, nil), "gopls 已停止"},
		{gopls(nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_OVER_MEMORY, nil), "gopls 超出内存上限"},
		{gopls(nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING, func(s *nodev1.LanguageServerStatus) {
			s.Error, s.InstallHint = "找不到 gopls", "go install golang.org/x/tools/gopls@latest"
		}), "gopls 未安装"},
	} {
		fixture.SetLanguageServer(r.act, "mac-mini", c.st)
		r.until(c.item, func() bool { return r.tt.HasExactText(c.item) })
	}
	r.click("语言服务器")
	r.until("how to install it", func() bool {
		return r.tt.HasText("go install golang.org/x/tools/gopls@latest") && r.exists("复制安装命令")
	})
	r.click("语言服务器")

	fixture.SetLanguageServer(r.act, "mac-mini", gopls(nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_CRASHED, func(s *nodev1.LanguageServerStatus) {
		s.Error, s.Stderr, s.Restarts = "重启 3 次后仍然退出", "line 1\nline 2\npanic: boom\ngoroutine 1 [running]:", 3
	}))
	r.until("gopls 已崩溃", func() bool { return r.tt.HasExactText("gopls 已崩溃") })
	r.click("语言服务器")
	r.until("what it wrote", func() bool { return r.tt.HasText("panic: boom") && r.tt.HasText("重启 3 次后仍然退出") })
	r.click("重启语言服务器")
	r.until("it ready again", func() bool {
		calls, _ := fixture.LanguageCalls(r.act, "mac-mini")
		return slices.Contains(calls, "restart gopls") && !r.tt.HasExactText("gopls 已崩溃")
	})

	r.showFile("README.md")
	r.until("no item for Markdown", func() bool { return !r.exists("语言服务器") })

	// A node without the service.
	r = languageRig(t, func(act state.Actions) { fixture.NoLanguageService(act, "mac-mini") })
	r.openProject()
	r.showFile("src/main.go")
	for range 50 {
		r.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if r.exists("语言服务器") || r.exists("问题") || r.m.Failure.Peek() != nil {
		t.Fatalf("an old node shows the language service: %q, failure %v", r.tt.Texts(), r.m.Failure.Peek())
	}
}

func TestProblemsPanel(t *testing.T) {
	problem := func(line int32, severity nodev1.DiagnosticSeverity, message string) *nodev1.Diagnostic {
		return &nodev1.Diagnostic{Range: &nodev1.Range{Start: &nodev1.Position{Line: line, Character: 1}, End: &nodev1.Position{Line: line, Character: 4}},
			Severity: severity, Message: message, Source: "compiler"}
	}
	r := languageRig(t, func(act state.Actions) {
		fixture.SeedDiagnostics(act, "mac-mini", "workspaces/trizano", "src/server.go",
			problem(9, nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_ERROR, "未定义：http"), problem(14, nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_WARNING, "可以简化"))
		fixture.SeedDiagnostics(act, "mac-mini", "workspaces/trizano", "src/util/helpers.go", problem(2, nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_ERROR, "缺少返回值"))
	})
	r.openProject()
	r.until("the counts", func() bool { return r.exists("问题") })
	r.click("问题")
	r.until("the problems", func() bool { return r.exists("src/server.go 未定义：http") })
	for _, s := range []string{"server.go", "helpers.go", "src/util", "可以简化", "缺少返回值", "[行 10，列 2]"} {
		if !r.tt.HasText(s) {
			t.Errorf("no %q among the problems: %q", s, r.tt.Texts())
		}
	}
	r.click("src/server.go")
	if r.exists("src/server.go 未定义：http") || !r.exists("src/util/helpers.go 缺少返回值") {
		t.Fatal("the file did not fold, or another did")
	}
	r.click("src/server.go")
	r.click("src/util/helpers.go 缺少返回值")
	r.until("the file with the problem", func() bool { return r.ps.Files(trizanoWs).Active == "src/util/helpers.go" })
	if f := r.ps.Files(trizanoWs); f.Line != 3 {
		t.Fatalf("at line %d, want 3", f.Line)
	}
}

func TestDefinitionIntoHistory(t *testing.T) {
	r := languageRig(t, func(act state.Actions) {
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/main.go", "package main\n\nfunc main() {\n\thelper()\n}\n")
		fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/other.go", "package main\n\nfunc helper() {}\n")
	})
	r.openProject()
	r.showFile("src/main.go")
	r.until("gopls", func() bool { return r.tt.HasExactText("gopls") })
	r.active.RevealPosition(4, 3)
	r.settle()
	r.tt.Key(0, ui.KeyF12)
	r.until("the definition's file", func() bool { return r.ps.Files(trizanoWs).Active == "src/other.go" })
	r.until("the caret at the definition", func() bool {
		st := r.active.Status.Peek()
		return st != nil && st.Path == "src/other.go" && st.Line == 3 && st.Column == 6
	})
	r.click("返回")
	r.until("back where it went from", func() bool { return r.ps.Files(trizanoWs).Active == "src/main.go" })
}

func TestLanguageServicesOff(t *testing.T) {
	r := languageRig(t, nil)
	r.set.EditorLanguageServices.Set(false)
	r.openProject()
	r.showFile("src/main.go")
	for range 50 {
		r.tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if calls, _ := fixture.LanguageCalls(r.act, "mac-mini"); len(calls) != 0 {
		t.Fatalf("calls %q with the language services off", calls)
	}
	r.set.EditorLanguageServices.Set(true)
	r.until("a lease and the file open", func() bool {
		calls, _ := fixture.LanguageCalls(r.act, "mac-mini")
		return slices.Contains(calls, "watch workspaces/trizano") && slices.Contains(calls, "open src/main.go")
	})
}
