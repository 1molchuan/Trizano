package lsp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func at(line, char int32) *nodev1.Position { return &nodev1.Position{Line: line, Character: char} }

func span(l1, c1, l2, c2 int32) *nodev1.Range {
	return &nodev1.Range{Start: at(l1, c1), End: at(l2, c2)}
}

// TestPrepareRename asks what a rename would take: the server's range and
// name, its reason where nothing can be renamed, and the word at the
// position from a server that does not say ahead.
func TestPrepareRename(t *testing.T) {
	const text = "func helper()\n  \n"
	prepare := func(w *watcher, version int64, pos *nodev1.Position) *nodev1.PrepareRenameResponse {
		t.Helper()
		res, err := w.h.m.PrepareRename(context.Background(), &nodev1.PrepareRenameRequest{Doc: w.ref("a.fk"), Version: version, Position: pos})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	v := w.open("a.fk", text).Version
	if res := prepare(w, v, at(0, 7)); !proto.Equal(res, &nodev1.PrepareRenameResponse{Range: span(0, 5, 0, 11), Placeholder: "helper"}) {
		t.Errorf("on a name: %v", res)
	}
	if res := prepare(w, v, at(0, 1)); res.Refusal != "the keyword func cannot be renamed" || res.Range != nil {
		t.Errorf("on a keyword: %v", res)
	}
	if res := prepare(w, v, at(1, 1)); res.Refusal != noSymbol {
		t.Errorf("on nothing: %v", res)
	}

	h = newHarness(t, "FAKELSP_PREPARE=0")
	w = h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	v = w.open("a.fk", text).Version
	if res := prepare(w, v, at(0, 11)); !proto.Equal(res, &nodev1.PrepareRenameResponse{Range: span(0, 5, 0, 11), Placeholder: "helper"}) {
		t.Errorf("without prepare: %v", res)
	}
	if res := prepare(w, v, at(1, 1)); res.Refusal != noSymbol {
		t.Errorf("without prepare, on nothing: %v", res)
	}
	if n := h.count("textDocument/prepareRename"); n != 0 {
		t.Errorf("the server was asked ahead %d times", n)
	}
}

// TestRenameDestinations renames a name of three files: the edits of the
// one the caller has open come back, the one no one has open is written,
// and the one changed after the node read it is left as it is.
func TestRenameDestinations(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	for name, text := range map[string]string{"b.fk": "helper()\n", "c.fk": "helper()\n"} {
		if err := os.WriteFile(filepath.Join(h.root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.meddle = func(path string) {
		if path == "c.fk" {
			os.WriteFile(filepath.Join(h.root, "c.fk"), []byte("helper(), changed\n"), 0o644)
		}
	}
	opened := w.open("a.fk", "func helper()\nhelper()\nALSO b.fk\nALSO c.fk\n")
	res, err := h.m.Rename(context.Background(), &nodev1.RenameRequest{Doc: w.ref("a.fk"), Version: opened.Version, Position: at(1, 2), NewName: "assist"})
	if err != nil {
		t.Fatal(err)
	}
	want := &nodev1.RenameResponse{
		Edits:   []*nodev1.DocumentEdits{{Path: "a.fk", Version: opened.Version, Edits: []*nodev1.TextEdit{edit(0, 5, 0, 11, "assist"), edit(1, 0, 1, 6, "assist")}}},
		Written: []string{"b.fk"},
		Skipped: []*nodev1.SkippedEdit{{Path: "c.fk", Reason: "读取之后文件又被改动了"}},
	}
	if !proto.Equal(res, want) {
		t.Errorf("renamed %v", res)
	}
	for name, text := range map[string]string{"a.fk": "", "b.fk": "assist()\n", "c.fk": "helper(), changed\n"} {
		data, _ := os.ReadFile(filepath.Join(h.root, name))
		if string(data) != text {
			t.Errorf("%s on disk %q, want %q", name, data, text)
		}
	}
}

// TestRenameWithFileOperationsRefused refuses a rename that would rename a
// file, writing nothing.
func TestRenameWithFileOperationsRefused(t *testing.T) {
	h := newHarness(t)
	w := h.watch(nodev1.PositionEncoding_POSITION_ENCODING_UTF8)
	if err := os.WriteFile(filepath.Join(h.root, "b.fk"), []byte("helper()\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opened := w.open("a.fk", "helper()\nALSO b.fk\n")
	res, err := h.m.Rename(context.Background(), &nodev1.RenameRequest{Doc: w.ref("a.fk"), Version: opened.Version, Position: at(0, 0), NewName: "RENAMEFILE"})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "新建、改名或删除文件") {
		t.Errorf("renamed %v, %v", res, err)
	}
	if data, _ := os.ReadFile(filepath.Join(h.root, "b.fk")); string(data) != "helper()\n" {
		t.Errorf("b.fk %q", data)
	}
	if _, err := os.Stat(filepath.Join(h.root, "renamed.fk")); !os.IsNotExist(err) {
		t.Errorf("renamed.fk: %v", err)
	}
}
