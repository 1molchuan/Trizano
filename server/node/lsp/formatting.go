// Parts ported from github.com/Licoy/huncrow internal/lsp/formatting.go
// (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano
// 2026-12-10.

package lsp

import (
	"context"
	"encoding/json"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Formatting asks for the edits that format a document.
func (m *Manager) Formatting(ctx context.Context, req *nodev1.FormattingRequest) (*nodev1.FormattingResponse, error) {
	edits, err := m.format(ctx, req.Doc, req.Version, nil, req.TabSize, req.InsertSpaces)
	if err != nil {
		return nil, err
	}
	return &nodev1.FormattingResponse{Edits: edits}, nil
}

// RangeFormatting asks for the edits that format a range of a document.
func (m *Manager) RangeFormatting(ctx context.Context, req *nodev1.RangeFormattingRequest) (*nodev1.RangeFormattingResponse, error) {
	edits, err := m.format(ctx, req.Doc, req.Version, req.Range, req.TabSize, req.InsertSpaces)
	if err != nil {
		return nil, err
	}
	return &nodev1.RangeFormattingResponse{Edits: edits}, nil
}

// format asks for the edits that format a document, or the range r of it
// when r is set, in the order of its text.
func (m *Manager) format(ctx context.Context, ref *nodev1.DocumentRef, version int64, r *nodev1.Range, tabSize int32, spaces bool) ([]*nodev1.TextEdit, error) {
	if tabSize < 1 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "缩进宽度至少为 1，不是 %d", tabSize)
	}
	q, err := m.ask(ctx, ref, version, func(q *question) (string, any, error) {
		params := map[string]any{"textDocument": textDocument(q.d), "options": map[string]any{"tabSize": tabSize, "insertSpaces": spaces}}
		if r == nil {
			if !q.r.caps.formatting {
				return "", nil, unanswerable(q, "格式化")
			}
			return "textDocument/formatting", params, nil
		}
		if !q.r.caps.rangeFormatting {
			return "", nil, unanswerable(q, "选区格式化")
		}
		start, err := q.at(r.GetStart())
		if err != nil {
			return "", nil, err
		}
		end, err := q.at(r.GetEnd())
		params["range"] = protocolRange{start, end}
		return "textDocument/rangeFormatting", params, err
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	var wire []wireTextEdit
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, invalidAnswer(err)
	}
	edits, err := sortedEdits(wire, q.view.text, q.view.server)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	out := make([]*nodev1.TextEdit, len(edits))
	for i, e := range edits {
		out[i] = &nodev1.TextEdit{Range: q.view.span(e.Range), Text: e.Text}
	}
	return out, nil
}
