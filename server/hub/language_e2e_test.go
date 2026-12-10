package hub_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestLanguageThroughHub opens a Go file through the hub with the fake
// language server as gopls: its diagnostics arrive on the lease's stream,
// then a hover, completions and a resolved one, and the file closes.
func TestLanguageThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "gopls"+exe), "./testdata/fakelsp")
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	api := th.client("/nodes/" + th.local)
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	lang := nodev1connect.NewLanguageServiceClient(api)
	ctx, cancel := context.WithCancel(th.ctx)
	defer cancel()
	stream, err := lang.WatchLanguage(ctx, &nodev1.WatchLanguageRequest{Workspace: ws.Workspace.Name, Encoding: nodev1.PositionEncoding_POSITION_ENCODING_UTF8})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	first, err := stream.Receive()
	if err != nil || first.GetLease() == "" {
		t.Fatalf("first message %v, %v", first, err)
	}
	doc := &nodev1.DocumentRef{Lease: first.GetLease(), Path: "main.go"}

	text := "package main\n\nfunc main() { ERROR }\n"
	opened, err := lang.OpenDocument(th.ctx, &nodev1.OpenDocumentRequest{Doc: doc, Text: text})
	if err != nil || opened.Server != "gopls" || opened.Language != "go" || opened.Version != 1 {
		t.Fatalf("open %v, %v", opened, err)
	}
	var diags *nodev1.DocumentDiagnostics
	for diags == nil {
		msg, err := stream.Receive()
		if err != nil {
			t.Fatal(err)
		}
		if d := msg.GetDiagnostics(); d.GetPath() == "main.go" && len(d.GetItems()) > 0 {
			diags = d
		}
	}
	sum := sha256.Sum256([]byte(text))
	if diags.Version != 1 || diags.Sha256 != hex.EncodeToString(sum[:]) || diags.Items[0].Range.Start.Line != 2 || diags.Items[0].Range.Start.Character != 14 {
		t.Errorf("diagnostics %v", diags)
	}

	hover, err := lang.Hover(th.ctx, &nodev1.HoverRequest{Doc: doc, Version: 1, Position: &nodev1.Position{Line: 2, Character: 6}})
	if err != nil || hover.Contents != "**main**" || !hover.Markdown {
		t.Errorf("hover %v, %v", hover, err)
	}
	completions, err := lang.Complete(th.ctx, &nodev1.CompleteRequest{Doc: doc, Version: 1, Position: &nodev1.Position{Line: 2, Character: 9}})
	if err != nil || len(completions.Items) != 2 || completions.Items[0].Label != "alpha" || !completions.Resolvable ||
		completions.Items[0].Replace.Start.Character != 5 || completions.Items[0].Replace.End.Character != 9 {
		t.Fatalf("completions %v, %v", completions, err)
	}
	resolved, err := lang.ResolveCompletion(th.ctx, &nodev1.ResolveCompletionRequest{Doc: doc, Version: 1, List: completions.List, Index: 0})
	if err != nil || resolved.Item.Documentation != "docs for alpha" || len(resolved.Item.AdditionalEdits) != 1 {
		t.Errorf("resolved %v, %v", resolved, err)
	}
	if _, err := lang.CloseDocument(th.ctx, &nodev1.CloseDocumentRequest{Doc: doc}); err != nil {
		t.Fatal(err)
	}
}

// TestSymbolsAndQuickFixThroughHub lists a Go file's symbols through the
// hub, then applies a quick fix that edits it and a file no one has open:
// the open one's edits come back, the other is written as a person's edit,
// which the review takes as the baseline.
func TestSymbolsAndQuickFixThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "gopls"+exe), "./testdata/fakelsp")
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	api := th.client("/nodes/" + th.local)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "other.go"), []byte("package main\n\nvar x = ERROR\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	review := nodev1connect.NewReviewServiceClient(api)
	if _, err := review.GetReview(th.ctx, &nodev1.GetReviewRequest{Workspace: ws.Workspace.Name}); err != nil {
		t.Fatal(err)
	}
	lang := nodev1connect.NewLanguageServiceClient(api)
	ctx, cancel := context.WithCancel(th.ctx)
	defer cancel()
	stream, err := lang.WatchLanguage(ctx, &nodev1.WatchLanguageRequest{Workspace: ws.Workspace.Name, Encoding: nodev1.PositionEncoding_POSITION_ENCODING_UTF8})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	first, err := stream.Receive()
	if err != nil {
		t.Fatal(err)
	}
	doc := &nodev1.DocumentRef{Lease: first.GetLease(), Path: "main.go"}
	opened, err := lang.OpenDocument(th.ctx, &nodev1.OpenDocumentRequest{Doc: doc, Text: "package main\n\nfunc main() { ERROR }\n\nALSO other.go\n"})
	if err != nil {
		t.Fatal(err)
	}
	var problem *nodev1.Diagnostic
	for problem == nil {
		msg, err := stream.Receive()
		if err != nil {
			t.Fatal(err)
		}
		if d := msg.GetDiagnostics(); d.GetPath() == "main.go" && len(d.GetItems()) > 0 {
			problem = d.Items[0]
		}
	}

	symbols, err := lang.DocumentSymbols(th.ctx, &nodev1.DocumentSymbolsRequest{Doc: doc, Version: opened.Version})
	if err != nil || len(symbols.Symbols) != 1 || symbols.Symbols[0].Name != "main" || symbols.Symbols[0].Kind != 12 || symbols.Symbols[0].Selection.Start.Line != 2 {
		t.Fatalf("symbols %v, %v", symbols, err)
	}
	actions, err := lang.CodeActions(th.ctx, &nodev1.CodeActionsRequest{Doc: doc, Version: opened.Version, Range: problem.Range})
	if err != nil {
		t.Fatal(err)
	}
	fix := slices.IndexFunc(actions.Actions, func(a *nodev1.CodeAction) bool { return a.Title == "Fix ERROR everywhere" })
	res, err := lang.ApplyCodeAction(th.ctx, &nodev1.ApplyCodeActionRequest{Doc: doc, List: actions.List, Index: int32(fix)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Edits) != 1 || res.Edits[0].Path != "main.go" || res.Edits[0].Edits[0].Text != "OK" || !slices.Equal(res.Written, []string{"other.go"}) || len(res.Skipped) != 0 {
		t.Errorf("applied %v", res)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "other.go")); string(data) != "package main\n\nvar x = OK\n" {
		t.Errorf("other.go %q", data)
	}
	rev, err := review.GetReview(th.ctx, &nodev1.GetReviewRequest{Workspace: ws.Workspace.Name})
	if err != nil || len(rev.Review.Files) != 0 {
		t.Errorf("review %v, %v", rev, err)
	}
}

// TestRenameAndReferencesThroughHub finds where a function is used through
// the hub, in the open Go file and in one on disk, then renames it: the open
// file's edits come back, the other is written as a person's edit, which
// the review takes as the baseline.
func TestRenameAndReferencesThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "gopls"+exe), "./testdata/fakelsp")
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	api := th.client("/nodes/" + th.local)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "other.go"), []byte("package main\n\nvar x = helper\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	review := nodev1connect.NewReviewServiceClient(api)
	if _, err := review.GetReview(th.ctx, &nodev1.GetReviewRequest{Workspace: ws.Workspace.Name}); err != nil {
		t.Fatal(err)
	}
	lang := nodev1connect.NewLanguageServiceClient(api)
	ctx, cancel := context.WithCancel(th.ctx)
	defer cancel()
	stream, err := lang.WatchLanguage(ctx, &nodev1.WatchLanguageRequest{Workspace: ws.Workspace.Name, Encoding: nodev1.PositionEncoding_POSITION_ENCODING_UTF8})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	first, err := stream.Receive()
	if err != nil {
		t.Fatal(err)
	}
	doc := &nodev1.DocumentRef{Lease: first.GetLease(), Path: "main.go"}
	opened, err := lang.OpenDocument(th.ctx, &nodev1.OpenDocumentRequest{Doc: doc, Text: "package main\n\nfunc helper() {}\n\nfunc main() { helper() }\n\nALSO other.go\n"})
	if err != nil {
		t.Fatal(err)
	}
	use := &nodev1.Position{Line: 4, Character: 16}

	refs, err := lang.References(th.ctx, &nodev1.ReferencesRequest{Doc: doc, Version: opened.Version, Position: use})
	if err != nil || len(refs.Locations) != 2 || refs.Locations[0].Path != "main.go" || refs.Locations[0].Line != "func main() { helper() }" ||
		refs.Locations[1].Path != "other.go" || refs.Locations[1].Line != "var x = helper" || refs.Locations[1].Range.Start.Character != 8 {
		t.Fatalf("references %v, %v", refs, err)
	}
	res, err := lang.Rename(th.ctx, &nodev1.RenameRequest{Doc: doc, Version: opened.Version, Position: use, NewName: "assist"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Edits) != 1 || res.Edits[0].Path != "main.go" || len(res.Edits[0].Edits) != 2 || res.Edits[0].Edits[1].Text != "assist" || !slices.Equal(res.Written, []string{"other.go"}) || len(res.Skipped) != 0 {
		t.Errorf("renamed %v", res)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "other.go")); string(data) != "package main\n\nvar x = assist\n" {
		t.Errorf("other.go %q", data)
	}
	rev, err := review.GetReview(th.ctx, &nodev1.GetReviewRequest{Workspace: ws.Workspace.Name})
	if err != nil || len(rev.Review.Files) != 0 {
		t.Errorf("review %v, %v", rev, err)
	}
}

// languageThroughHub opens a Go file of a new workspace through the hub, the
// fake language server as gopls, and waits until the server is ready: the
// client, the document and its version.
func languageThroughHub(t *testing.T, text string) (nodev1connect.LanguageServiceClient, context.Context, *nodev1.DocumentRef, int64) {
	bin := tools(t)
	build(t, filepath.Join(bin, "gopls"+exe), "./testdata/fakelsp")
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	api := th.client("/nodes/" + th.local)
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	lang := nodev1connect.NewLanguageServiceClient(api)
	ctx, cancel := context.WithCancel(th.ctx)
	t.Cleanup(cancel)
	stream, err := lang.WatchLanguage(ctx, &nodev1.WatchLanguageRequest{Workspace: ws.Workspace.Name, Encoding: nodev1.PositionEncoding_POSITION_ENCODING_UTF8})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Close() })
	first, err := stream.Receive()
	if err != nil {
		t.Fatal(err)
	}
	doc := &nodev1.DocumentRef{Lease: first.GetLease(), Path: "main.go"}
	opened, err := lang.OpenDocument(th.ctx, &nodev1.OpenDocumentRequest{Doc: doc, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	for {
		msg, err := stream.Receive()
		if err != nil {
			t.Fatal(err)
		}
		if st := msg.GetStatus(); st.GetName() == "gopls" && st.GetState() == nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY {
			if !st.InlayHints || !st.WorkspaceSymbols {
				t.Errorf("state %v", st)
			}
			return lang, th.ctx, doc, opened.Version
		}
	}
}

// TestInlayHintsThroughHub asks for the hints of a Go file's lines through
// the hub.
func TestInlayHintsThroughHub(t *testing.T) {
	lang, ctx, doc, version := languageThroughHub(t, "package main\n\nfunc main() {\n\tx := add(1)\n}\n")
	res, err := lang.InlayHints(ctx, &nodev1.InlayHintsRequest{Doc: doc, Version: version, Range: &nodev1.Range{Start: &nodev1.Position{}, End: &nodev1.Position{Line: 5}}})
	if err != nil || len(res.Hints) != 2 || res.Hints[0].Label != ": int" || res.Hints[0].Position.Line != 3 || res.Hints[0].Position.Character != 2 ||
		res.Hints[1].Label != "n:" || res.Hints[1].Kind != nodev1.InlayHintKind_INLAY_HINT_KIND_PARAMETER || res.Hints[1].Position.Character != 10 {
		t.Errorf("hints %v, %v", res, err)
	}
}

// TestWorkspaceSymbolsThroughHub searches the symbols of a workspace through
// the hub.
func TestWorkspaceSymbolsThroughHub(t *testing.T) {
	lang, ctx, doc, _ := languageThroughHub(t, "package main\n\nfunc main() {}\n\nfunc mainly() {}\n")
	res, err := lang.WorkspaceSymbols(ctx, &nodev1.WorkspaceSymbolsRequest{Lease: doc.Lease, Query: "main"})
	if err != nil || len(res.Symbols) != 2 || res.Symbols[1].Name != "mainly" || res.Symbols[1].Location.Path != "main.go" ||
		res.Symbols[1].Location.Range.Start.Line != 4 || res.Symbols[1].Location.Line != "func mainly() {}" || res.More || res.NoServer {
		t.Errorf("symbols %v, %v", res, err)
	}
}
