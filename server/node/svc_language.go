package node

import (
	"context"
	"path/filepath"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/node/files"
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
	files.WorkspaceIndex.Invalidate(dir)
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

func (s languageService) PrepareRename(ctx context.Context, req *nodev1.PrepareRenameRequest) (*nodev1.PrepareRenameResponse, error) {
	return s.n.languages.PrepareRename(ctx, req)
}

func (s languageService) Rename(ctx context.Context, req *nodev1.RenameRequest) (*nodev1.RenameResponse, error) {
	return s.n.languages.Rename(ctx, req)
}

func (s languageService) References(ctx context.Context, req *nodev1.ReferencesRequest) (*nodev1.ReferencesResponse, error) {
	return s.n.languages.References(ctx, req)
}

func (s languageService) Implementation(ctx context.Context, req *nodev1.ImplementationRequest) (*nodev1.ImplementationResponse, error) {
	return s.n.languages.Implementation(ctx, req)
}

func (s languageService) TypeDefinition(ctx context.Context, req *nodev1.TypeDefinitionRequest) (*nodev1.TypeDefinitionResponse, error) {
	return s.n.languages.TypeDefinition(ctx, req)
}

func (s languageService) SignatureHelp(ctx context.Context, req *nodev1.SignatureHelpRequest) (*nodev1.SignatureHelpResponse, error) {
	return s.n.languages.SignatureHelp(ctx, req)
}

func (s languageService) Formatting(ctx context.Context, req *nodev1.FormattingRequest) (*nodev1.FormattingResponse, error) {
	return s.n.languages.Formatting(ctx, req)
}

func (s languageService) RangeFormatting(ctx context.Context, req *nodev1.RangeFormattingRequest) (*nodev1.RangeFormattingResponse, error) {
	return s.n.languages.RangeFormatting(ctx, req)
}

func (s languageService) InlayHints(ctx context.Context, req *nodev1.InlayHintsRequest) (*nodev1.InlayHintsResponse, error) {
	return s.n.languages.InlayHints(ctx, req)
}

func (s languageService) WorkspaceSymbols(ctx context.Context, req *nodev1.WorkspaceSymbolsRequest) (*nodev1.WorkspaceSymbolsResponse, error) {
	return s.n.languages.WorkspaceSymbols(ctx, req)
}
