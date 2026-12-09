package node

import (
	"context"
	"path/filepath"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The Connect handlers of LanguageService. They only translate requests;
// the behavior lives in lsp.

type languageService struct{ n *Node }

// writeForLanguages writes a file a code action edits that no client has
// open, as a person's save through WriteFile is written: the review takes
// it as theirs.
func (n *Node) writeForLanguages(ctx context.Context, workspace, path, text, sha string) error {
	dir, err := n.workspaces.Path(workspace)
	if err != nil {
		return err
	}
	if _, err := n.review.WriteFile(ctx, workspace, dir, path, text, "", sha, false); err != nil {
		return err
	}
	fileIndex.Invalidate(dir)
	return nil
}

func (s languageService) WatchLanguage(ctx context.Context, req *nodev1.WatchLanguageRequest, stream nodev1connect.LanguageServiceWatchLanguageServerStream) error {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return err
	}
	return s.n.languages.Watch(ctx, req.Workspace, filepath.FromSlash(dir), req.Encoding, stream.Send)
}

func (s languageService) RestartLanguageServer(ctx context.Context, req *nodev1.RestartLanguageServerRequest) (*nodev1.RestartLanguageServerResponse, error) {
	return &nodev1.RestartLanguageServerResponse{}, s.n.languages.RestartServer(ctx, req)
}

func (s languageService) OpenDocument(ctx context.Context, req *nodev1.OpenDocumentRequest) (*nodev1.OpenDocumentResponse, error) {
	return s.n.languages.OpenDocument(ctx, req)
}

func (s languageService) ChangeDocument(ctx context.Context, req *nodev1.ChangeDocumentRequest) (*nodev1.ChangeDocumentResponse, error) {
	return s.n.languages.ChangeDocument(ctx, req)
}

func (s languageService) CloseDocument(ctx context.Context, req *nodev1.CloseDocumentRequest) (*nodev1.CloseDocumentResponse, error) {
	return &nodev1.CloseDocumentResponse{}, s.n.languages.CloseDocument(ctx, req)
}

func (s languageService) Complete(ctx context.Context, req *nodev1.CompleteRequest) (*nodev1.CompleteResponse, error) {
	return s.n.languages.Complete(ctx, req)
}

func (s languageService) ResolveCompletion(ctx context.Context, req *nodev1.ResolveCompletionRequest) (*nodev1.ResolveCompletionResponse, error) {
	return s.n.languages.ResolveCompletion(ctx, req)
}

func (s languageService) Hover(ctx context.Context, req *nodev1.HoverRequest) (*nodev1.HoverResponse, error) {
	return s.n.languages.Hover(ctx, req)
}

func (s languageService) Definition(ctx context.Context, req *nodev1.DefinitionRequest) (*nodev1.DefinitionResponse, error) {
	return s.n.languages.Definition(ctx, req)
}

func (s languageService) DocumentSymbols(ctx context.Context, req *nodev1.DocumentSymbolsRequest) (*nodev1.DocumentSymbolsResponse, error) {
	return s.n.languages.DocumentSymbols(ctx, req)
}

func (s languageService) CodeActions(ctx context.Context, req *nodev1.CodeActionsRequest) (*nodev1.CodeActionsResponse, error) {
	return s.n.languages.CodeActions(ctx, req)
}

func (s languageService) ApplyCodeAction(ctx context.Context, req *nodev1.ApplyCodeActionRequest) (*nodev1.ApplyCodeActionResponse, error) {
	return s.n.languages.ApplyCodeAction(ctx, req)
}
