package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"unicode"
	"unicode/utf8"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Renaming a symbol: what a rename would take, asked ahead, and the rename,
// whose workspace edit lands as a code action's does (land).

// noSymbol is why nothing can be renamed where the server gave no reason.
const noSymbol = "这里没有可以重命名的符号"

// PrepareRename says what renaming at a position would rename, or why
// nothing can be: the server's answer, or the word at the position when the
// server does not say ahead.
func (m *Manager) PrepareRename(ctx context.Context, req *nodev1.PrepareRenameRequest) (*nodev1.PrepareRenameResponse, error) {
	var off int
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.rename {
			return "", nil, unanswerable(q, "重命名")
		}
		var err error
		off, err = offset(q.view.text, req.Position, q.view.client)
		if !q.r.caps.prepareRename {
			return "", nil, err
		}
		pos := OffsetToPosition(q.view.text, off, q.view.server)
		return "textDocument/prepareRename", map[string]any{"textDocument": textDocument(q.d), "position": pos}, err
	})
	if err != nil {
		return nil, err
	}
	if q.await == nil {
		return wordAt(q.view, off), nil
	}
	var raw json.RawMessage
	if err := q.await(&raw); err != nil {
		if reason, ok := refused(err); ok {
			return &nodev1.PrepareRenameResponse{Refusal: reason}, nil
		}
		return nil, answerErr(err)
	}
	var w *struct {
		Start           *Position      `json:"start"`
		End             Position       `json:"end"`
		Range           *protocolRange `json:"range"`
		Placeholder     string         `json:"placeholder"`
		DefaultBehavior bool           `json:"defaultBehavior"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, invalidAnswer(err)
	}
	switch {
	case w == nil:
		return &nodev1.PrepareRenameResponse{Refusal: noSymbol}, nil
	case w.DefaultBehavior:
		return wordAt(q.view, off), nil
	case w.Start != nil:
		o := protocolRange{*w.Start, w.End}.offsets(q.view.text, q.view.server)
		return &nodev1.PrepareRenameResponse{Range: q.view.span(o), Placeholder: q.view.text[o.Start:o.End]}, nil
	case w.Range != nil:
		return &nodev1.PrepareRenameResponse{Range: q.view.rng(*w.Range), Placeholder: w.Placeholder}, nil
	}
	return nil, invalidAnswer(errors.New("prepareRename answer without a range"))
}

// wordAt is what renaming at off renames without the server's say: the
// identifier there, letters, digits, '_' and '$'.
func wordAt(v view, off int) *nodev1.PrepareRenameResponse {
	isWord := func(r rune) bool { return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	start, end := off, off
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(v.text[:start])
		if !isWord(r) {
			break
		}
		start -= size
	}
	for end < len(v.text) {
		r, size := utf8.DecodeRuneInString(v.text[end:])
		if !isWord(r) {
			break
		}
		end += size
	}
	if start == end {
		return &nodev1.PrepareRenameResponse{Refusal: noSymbol}
	}
	return &nodev1.PrepareRenameResponse{Range: v.span(Range{start, end}), Placeholder: v.text[start:end]}
}

// refused is the server's reason for an error it answered, false for one
// it gave up on (the text changed, it was cancelled) or of the connection.
func refused(err error) (string, bool) {
	var rpcErr *rpcError
	if !errors.As(err, &rpcErr) || rpcErr.Code == lspErrContentModified || rpcErr.Code == lspErrRequestCancelled || rpcErr.Code == lspErrServerCancelled {
		return "", false
	}
	return rpcErr.Message, true
}

// Rename renames the symbol at a position, landing the server's edit for the
// lease as a code action's.
func (m *Manager) Rename(ctx context.Context, req *nodev1.RenameRequest) (*nodev1.RenameResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.rename {
			return "", nil, unanswerable(q, "重命名")
		}
		pos, err := q.at(req.Position)
		return "textDocument/rename", map[string]any{"textDocument": textDocument(q.d), "position": pos, "newName": req.NewName}, err
	})
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if err := q.await(&raw); err != nil {
		if reason, ok := refused(err); ok {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "语言服务器 %s 不能这样重命名：%s", q.d.srv.spec.Name, reason)
		}
		return nil, answerErr(err)
	}
	r, ap := q.r, &applying{l: q.l, res: &nodev1.ApplyCodeActionResponse{}}
	if err := m.do(ctx, func() error {
		if r.applying != nil {
			return connect.Errorf(connect.CodeFailedPrecondition, "语言服务器 %s 正在做另一个代码操作", q.d.srv.spec.Name)
		}
		r.applying = ap
		return nil
	}); err != nil {
		return nil, err
	}
	err = m.land(ctx, r, ap, raw)
	m.do(context.WithoutCancel(ctx), func() error {
		r.applying = nil
		return nil
	})
	switch {
	case err == errFileOps:
		return nil, connect.NewError(connect.CodeFailedPrecondition, "这次重命名要新建、改名或删除文件，Trizano 暂不支持")
	case err != nil:
		return nil, err
	}
	return &nodev1.RenameResponse{Edits: ap.res.Edits, Written: ap.res.Written, Skipped: ap.res.Skipped}, nil
}
