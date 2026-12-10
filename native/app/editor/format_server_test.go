package editor_test

// Formatting a file with its language server (format.go), over the fixture's
// gopls, which takes the spaces off the ends of the lines.
//
//  1. With the node's settings choosing "lsp" for the file, 格式化文档 asks the
//     server, not the node's formatters, and its edits are one step of undo.
//     TestFormatByTheLanguageServer
//  2. Saving waits for the server no longer than before, then saves as it
//     is, saying why. TestFormatOnSaveWaitsForTheServerAsLong
//  3. "用…格式化" lists the server as 语言服务器（gopls）, which formats and
//     can become the default. TestFormatWithListsTheServer

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// spaced is a Go file whose lines end in spaces.
const spaced = "package main  \n\nfunc main() {\t\n}\n"

// serverFormatBench shows spaced with the language service, the node's
// settings choosing the language server for Go files when lsp.
func serverFormatBench(t *testing.T, lsp bool) *lsBench {
	b := openLanguage(t, mainPath, func(act state.Actions) { fixture.SetFile(act, node, workspace, mainPath, spaced) })
	if lsp {
		n := b.m.Nodes.Peek()[0]
		n.Settings.Set(&nodev1.NodeSettings{FormatDefault: map[string]string{".go": "lsp"}})
	}
	b.at(1, 1)
	b.synced()
	return b
}

// asked says the server was asked to format the file.
func (b *lsBench) asked() bool {
	calls, _ := fixture.LanguageCalls(b.act, node)
	return slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "formatting "+mainPath) })
}

func TestFormatByTheLanguageServer(t *testing.T) {
	b := serverFormatBench(t, true)
	b.p.Format(wsKey, mainPath, "")
	b.until("formatted", func() bool { return b.text() == "package main\n\nfunc main() {\n}\n" })
	if calls, _ := fixture.FormatCalls(b.act, node); !b.asked() || len(calls) != 0 {
		t.Fatalf("the server asked %v, the node's formatters %q", b.asked(), calls)
	}
	b.tt.Key(ui.Cmd, ui.KeyZ)
	b.tt.Frame()
	if b.text() != spaced {
		t.Fatalf("undone to %q", b.text())
	}
}

func TestFormatOnSaveWaitsForTheServerAsLong(t *testing.T) {
	b := serverFormatBench(t, true)
	b.set.FormatOnSave.Set(true)
	t.Cleanup(func() { b.set.FormatOnSave.Set(false) })
	fixture.SlowChanges(b.act, node, time.Second)
	b.tt.Type("// x  \n")
	b.tt.Key(ui.Cmd, ui.KeyS)
	b.tt.Frame()
	b.tt.Advance(3 * time.Second)
	b.until("saved as it is", func() bool { return b.disk(mainPath) == "// x  \n"+spaced })
	if !b.tt.HasText("保存时没能格式化，已照常保存") || !b.tt.HasText("语言服务器超过 3 秒没有格式化完") {
		t.Fatalf("not told: %q", b.tt.Texts())
	}
}

func TestFormatWithListsTheServer(t *testing.T) {
	b := serverFormatBench(t, false)
	b.p.FormatWith(wsKey, mainPath)
	b.until("the question", func() bool { return b.tt.HasText("语言服务器（gopls）") && b.tt.HasText("gofmt") })
	b.click("语言服务器（gopls）")
	b.click("设为 .go 文件的默认")
	b.click("格式化")
	b.until("formatted", func() bool { return b.text() == "package main\n\nfunc main() {\n}\n" })
	b.until("the default", func() bool { return b.m.Nodes.Peek()[0].Settings.Peek().GetFormatDefault()[".go"] == "lsp" })
	if calls, _ := fixture.FormatCalls(b.act, node); !b.asked() || len(calls) != 0 {
		t.Fatalf("the server asked %v, the node's formatters %q", b.asked(), calls)
	}
}
