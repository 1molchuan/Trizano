package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// -lsp: the nodes answer off the main thread, as a hub's do, so that the
// workspace trizano holds a language session: src/main.go has an error and a
// warning, and two files no editor holds have problems of their own. Its
// steps (-do) can also put the caret at "caret 12:8", "type" text, press a
// "key" (f12, f8, enter, escape, ctrl+space), "trigger" an editor's action,
// set gopls to a "server" state (starting, missing, crashed, over-memory,
// stopped) and "wait" for the answers.

// lspMain is the sample's main.go with a problem of each kind.
const lspMain = `package main

import (
	"fmt"
	"os"
)

// greeting is what the program says first.
const greeting = "你好，Trizano"

// main prints the greeting and the arguments.
func main() {
	fmt.Println(greeting)
	for i, arg := range os.Args[1:] {
		fmt.Printf("%d: %s\n", i, ERROR)
	}
	WARN := len(os.Args)
}
`

// lspSample readies the fixture's language service.
func lspSample(act state.Actions) state.Actions {
	act = fixture.Async(act)
	ws := "workspaces/trizano"
	fixture.SetFile(act, "mac-mini", ws, "src/main.go", lspMain)
	// A second main, for the list of definitions.
	fixture.SetFile(act, "mac-mini", ws, "src/tools/main.go", "package main\n\nfunc main() { run() }\n")
	problem := func(line, from, to int32, severity nodev1.DiagnosticSeverity, message, source string) *nodev1.Diagnostic {
		return &nodev1.Diagnostic{Range: &nodev1.Range{Start: &nodev1.Position{Line: line, Character: from}, End: &nodev1.Position{Line: line, Character: to}},
			Severity: severity, Message: message, Source: source}
	}
	fixture.SeedDiagnostics(act, "mac-mini", ws, "src/server.go",
		problem(20, 1, 4, nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_WARNING, "log.Printf 的格式里没有对应 err 的动词", "vet"))
	fixture.SeedDiagnostics(act, "mac-mini", ws, "src/util/helpers.go",
		problem(4, 5, 10, nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_ERROR, "函数缺少 return 语句", "compiler"),
		problem(8, 1, 6, nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_INFORMATION, "可以改用 strings.Cut", "simplifycompositelit"))
	return act
}

// lspWait lets the answers of the nodes come.
func lspWait(tt *ui.Tester) {
	for range 200 {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
}

// lspKeys are the keys a step presses.
var lspKeys = map[string][2]int{
	"f12": {0, int(ui.KeyF12)}, "f8": {0, int(ui.KeyF8)}, "enter": {0, int(ui.KeyEnter)}, "escape": {0, int(ui.KeyEscape)},
	"down": {0, int(ui.KeyDown)}, "ctrl+space": {int(ui.Ctrl), int(ui.KeySpace)},
}

// lspStates are the states a step sets gopls to.
var lspStates = map[string]*nodev1.LanguageServerStatus{
	"starting": {Name: "gopls", Languages: []string{"go"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING,
		Progress: []*nodev1.LanguageServerProgress{{Title: "正在加载包", Percentage: new(int32(45))}}},
	"missing": {Name: "gopls", Languages: []string{"go"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING,
		Error: "在 PATH 里找不到 gopls", InstallHint: "go install golang.org/x/tools/gopls@latest"},
	"crashed": {Name: "gopls", Languages: []string{"go"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_CRASHED, Restarts: 3, MemoryLimitBytes: 2 << 30,
		Error: "重启 3 次后仍然退出", Stderr: "gopls: loading packages\npanic: runtime error: invalid memory address\n\ngoroutine 1 [running]:\nmain.main()\n\t/go/src/gopls/main.go:42 +0x1d"},
	"over-memory": {Name: "gopls", Languages: []string{"go"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_OVER_MEMORY, ResidentBytes: 2300 << 20, MemoryLimitBytes: 2 << 30,
		Error: "常驻内存 2.2 GB 超过上限 2 GB，已停止"},
	"stopped": {Name: "gopls", Languages: []string{"go"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STOPPED, MemoryLimitBytes: 2 << 30},
}

// lspStep does a step of -lsp's, and reports whether it was one.
func lspStep(tt *ui.Tester, c *ui.Context, act state.Actions, verb, arg string) bool {
	switch verb {
	case "caret":
		line, col, _ := strings.Cut(arg, ":")
		l, _ := strconv.Atoi(line)
		n, _ := strconv.Atoi(col)
		c.Post(func() { editor.Active().RevealPosition(l, n) })
	case "type":
		tt.Type(arg)
	case "key":
		k := lspKeys[arg]
		tt.Key(ui.Modifiers(k[0]), ui.Key(k[1]))
	case "trigger":
		c.Post(func() { editor.Active().Trigger(arg) })
	case "server":
		fixture.SetLanguageServer(act, "mac-mini", lspStates[arg])
	case "wait":
	default:
		return false
	}
	lspWait(tt)
	return true
}
