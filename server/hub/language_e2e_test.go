package hub_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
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
