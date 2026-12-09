package lsp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// outlineOf is a symbol tree as "name/kind" lines, children indented.
func outlineOf(symbols []*nodev1.DocumentSymbol, depth int) []string {
	var out []string
	for _, s := range symbols {
		out = append(out, fmt.Sprintf("%s%s/%02d", strings.Repeat("  ", depth), s.Name, s.Kind))
		out = append(out, outlineOf(s.Children, depth+1)...)
	}
	return out
}

func TestDocumentSymbols(t *testing.T) {
	const text = "class Server {\n  func handle()\n  func stop()\n}\nfunc main()\n"
	want := []string{"Server/05", "  handle/06", "  stop/06", "main/12"}
	for _, env := range []string{"FAKELSP_SYMBOLS=tree", "FAKELSP_SYMBOLS=flat"} {
		t.Run(env, func(t *testing.T) {
			h := newHarness(t, env)
			w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
			opened := w.open("a.fk", text)
			res, err := h.m.DocumentSymbols(context.Background(), &nodev1.DocumentSymbolsRequest{Doc: w.ref("a.fk"), Version: opened.Version})
			if err != nil {
				t.Fatal(err)
			}
			if got := outlineOf(res.Symbols, 0); !slices.Equal(got, want) {
				t.Errorf("symbols %q, want %q", got, want)
			}
			server := res.Symbols[0]
			if server.Range.Start.Line != 0 || server.Range.End.Line != 3 || server.Children[0].Range.Start.Line != 1 {
				t.Errorf("ranges %v", server)
			}
			if env == "FAKELSP_SYMBOLS=tree" && (server.Selection.Start.Character != 6 || server.Selection.End.Character != 12) {
				t.Errorf("selection %v", server.Selection)
			}
		})
	}
}

// actionsOf asks for the code actions of the first ERROR of a document,
// once the server said it is there.
func actionsOf(t *testing.T, w *watcher, path string, version int64) *nodev1.CodeActionsResponse {
	t.Helper()
	d := w.diagnostics(path).Items[0]
	res, err := w.h.m.CodeActions(context.Background(), &nodev1.CodeActionsRequest{Doc: w.ref(path), Version: version, Range: d.Range})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (w *watcher) apply(path string, list *nodev1.CodeActionsResponse, title string) (*nodev1.ApplyCodeActionResponse, error) {
	i := slices.IndexFunc(list.Actions, func(a *nodev1.CodeAction) bool { return a.Title == title })
	return w.h.m.ApplyCodeAction(context.Background(), &nodev1.ApplyCodeActionRequest{Doc: w.ref(path), List: list.List, Index: int32(i)})
}

func edit(l1, c1, l2, c2 int32, text string) *nodev1.TextEdit {
	return &nodev1.TextEdit{Range: &nodev1.Range{Start: &nodev1.Position{Line: l1, Character: c1}, End: &nodev1.Position{Line: l2, Character: c2}}, Text: text}
}

// TestCodeActionForms applies an action of each form: with its edit, filled
// in on resolve, with a command, and with a command after which the server
// asks for an edit.
func TestCodeActionForms(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	if err := os.WriteFile(filepath.Join(h.root, "b.fk"), []byte("b ERROR\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opened := w.open("a.fk", "x ERROR\nALSO b.fk\n")
	list := actionsOf(t, w, "a.fk", opened.Version)
	var titles []string
	for _, a := range list.Actions {
		titles = append(titles, a.Title)
	}
	if !slices.Equal(titles, []string{"Replace ERROR with OK", "Fix ERROR everywhere", "Run a command", "Add a header", "Create a file"}) || !list.Actions[0].Preferred || list.Actions[0].Kind != "quickfix" {
		t.Fatalf("actions %v", list.Actions)
	}
	mine := func(edits ...*nodev1.TextEdit) *nodev1.ApplyCodeActionResponse {
		return &nodev1.ApplyCodeActionResponse{Edits: []*nodev1.DocumentEdits{{Path: "a.fk", Version: opened.Version, Edits: edits}}}
	}

	res, err := w.apply("a.fk", list, "Replace ERROR with OK")
	if want := mine(edit(0, 2, 0, 7, "OK")); err != nil || !proto.Equal(res, want) {
		t.Errorf("with its edit: %v, %v", res, err)
	}
	res, err = w.apply("a.fk", list, "Fix ERROR everywhere")
	if want := mine(edit(0, 2, 0, 7, "OK")); err != nil || !proto.Equal(res.Edits[0], want.Edits[0]) || !slices.Equal(res.Written, []string{"b.fk"}) || h.count("codeAction/resolve") != 1 {
		t.Errorf("resolved: %v, %v", res, err)
	}
	res, err = w.apply("a.fk", list, "Run a command")
	if err != nil || !proto.Equal(res, &nodev1.ApplyCodeActionResponse{}) || h.count("workspace/executeCommand") != 1 {
		t.Errorf("with a command: %v, %v", res, err)
	}
	res, err = w.apply("a.fk", list, "Add a header")
	if want := mine(edit(0, 0, 0, 0, "// header\n")); err != nil || !proto.Equal(res, want) || h.count("applyEdit/answer") != 1 {
		t.Errorf("with a command asking for an edit: %v, %v", res, err)
	}
	for _, l := range h.logged() {
		if l.Method == "applyEdit/answer" && string(l.Params) != `{"applied":true}` {
			t.Errorf("the server was answered %s", l.Params)
		}
	}
}

// TestWorkspaceEditDestinations lands one edit of three files: the one the
// caller has open goes back to it, one no one has open is written, and one
// changed after the node read it is left as it is.
func TestWorkspaceEditDestinations(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	for name, text := range map[string]string{"b.fk": "b ERROR\n", "c.fk": "c ERROR\n"} {
		if err := os.WriteFile(filepath.Join(h.root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.meddle = func(path string) {
		if path == "c.fk" {
			os.WriteFile(filepath.Join(h.root, "c.fk"), []byte("c ERROR, changed\n"), 0o644)
		}
	}
	opened := w.open("a.fk", "x ERROR\nALSO b.fk\nALSO c.fk\n")
	res, err := w.apply("a.fk", actionsOf(t, w, "a.fk", opened.Version), "Fix ERROR everywhere")
	if err != nil {
		t.Fatal(err)
	}
	want := &nodev1.ApplyCodeActionResponse{
		Edits:   []*nodev1.DocumentEdits{{Path: "a.fk", Version: opened.Version, Edits: []*nodev1.TextEdit{edit(0, 2, 0, 7, "OK")}}},
		Written: []string{"b.fk"},
		Skipped: []*nodev1.SkippedEdit{{Path: "c.fk", Reason: "读取之后文件又被改动了"}},
	}
	if !proto.Equal(res, want) {
		t.Errorf("landed %v", res)
	}
	for name, text := range map[string]string{"a.fk": "", "b.fk": "b OK\n", "c.fk": "c ERROR, changed\n"} {
		data, _ := os.ReadFile(filepath.Join(h.root, name))
		if string(data) != text {
			t.Errorf("%s on disk %q, want %q", name, data, text)
		}
	}
}

// TestFileOperationsRefused refuses an action that would create a file.
func TestFileOperationsRefused(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	opened := w.open("a.fk", "x ERROR\n")
	res, err := w.apply("a.fk", actionsOf(t, w, "a.fk", opened.Version), "Create a file")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "新建、改名或删除文件") {
		t.Errorf("applied %v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(h.root, "new.fk")); !os.IsNotExist(err) {
		t.Errorf("new.fk: %v", err)
	}
}
