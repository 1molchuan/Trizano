// Parts ported from github.com/Licoy/huncrow internal/lsp/features.go
// (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano
// 2026-12-09.

package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// view converts positions in one text from the server's encoding to a
// client's.
type view struct {
	text           string
	server, client PosEncoding
}

func (v view) pos(off int) *nodev1.Position {
	p := OffsetToPosition(v.text, off, v.client)
	return &nodev1.Position{Line: int32(p.Line), Character: int32(p.Character)}
}

func (v view) rng(r protocolRange) *nodev1.Range {
	o := r.offsets(v.text, v.server)
	return &nodev1.Range{Start: v.pos(o.Start), End: v.pos(o.End)}
}

// question is a request about a document, sent once its server was ready.
type question struct {
	l    *lease
	d    *document
	r    *run
	view view
	// await waits for the server's answer; nil when build sent nothing.
	await func(any) error
	// texts are the texts of files by the client's path: those of the
	// workspace's open documents, and those read from disk (place).
	texts map[string]fileText
}

// fileText is a file's text, or why it could not be read.
type fileText struct {
	text string
	err  error
}

// openTexts are the texts of a workspace's open documents.
func openTexts(sp *space) map[string]fileText {
	out := make(map[string]fileText, len(sp.docs))
	for p, d := range sp.docs {
		out[p] = fileText{text: d.text}
	}
	return out
}

// ask sends a question about the version of a document to its server,
// waiting while the server starts. build checks the server answers it and
// gives the method and params; no method sends nothing, as for a question
// the node answers itself.
func (m *Manager) ask(ctx context.Context, ref *nodev1.DocumentRef, version int64, build func(q *question) (string, any, error)) (*question, error) {
	for {
		var q *question
		var wait chan struct{}
		err := m.do(ctx, func() error {
			l, d, err := m.document(ref)
			if err != nil {
				return err
			}
			if d.version != version {
				return connect.Errorf(connect.CodeFailedPrecondition, "%s 已改到版本 %d，不是 %d", d.path, d.version, version)
			}
			s := d.srv
			switch s.state {
			case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY:
			case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_STARTING:
				wait = s.changed
				return nil
			case nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING:
				return connect.Errorf(connect.CodeFailedPrecondition, "节点上没有安装语言服务器 %s，可以这样安装：%s", s.spec.Name, s.spec.InstallHint)
			default:
				return connect.Errorf(connect.CodeUnavailable, "语言服务器 %s 没有在运行：%s", s.spec.Name, s.err)
			}
			s.lastUsed = m.clock.Now()
			q = &question{l: l, d: d, r: s.run, view: view{text: d.text, server: s.run.caps.enc, client: l.enc}}
			method, params, err := build(q)
			if err != nil || method == "" {
				return err
			}
			q.await, err = q.r.rpc.beginCall(ctx, method, params)
			return err
		})
		if err != nil || wait == nil {
			return q, answerErr(err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-wait:
		}
	}
}

// answer waits for the server's answer to q.
func (q *question) answer() (json.RawMessage, error) {
	var raw json.RawMessage
	return raw, answerErr(q.await(&raw))
}

// answerErr gives the errors of a server's connection and answers their
// Connect codes.
func answerErr(err error) error {
	var rpcErr *rpcError
	var connectErr *connect.Error
	switch {
	case err == nil, errors.As(err, &connectErr), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.As(err, &rpcErr):
		if rpcErr.Code == lspErrContentModified || rpcErr.Code == lspErrRequestCancelled || rpcErr.Code == lspErrServerCancelled {
			return connect.Errorf(connect.CodeAborted, "语言服务器放弃了这次请求：%s", rpcErr.Message)
		}
		return connect.Errorf(connect.CodeUnknown, "语言服务器出错：%s", rpcErr.Message)
	}
	return connect.Errorf(connect.CodeUnavailable, "语言服务器的连接断了：%v", err)
}

// unanswerable is the error for asking a server what it does not answer.
func unanswerable(q *question, what string) error {
	return connect.Errorf(connect.CodeFailedPrecondition, "语言服务器 %s 不提供%s", q.d.srv.spec.Name, what)
}

// at is the server's position for a client's position in q's text.
func (q *question) at(p *nodev1.Position) (Position, error) {
	off, err := offset(q.view.text, p, q.view.client)
	return OffsetToPosition(q.view.text, off, q.view.server), err
}

func textDocument(d *document) map[string]string { return map[string]string{"uri": fileURI(d.abs)} }

// completionList is a lease's last list of completions, kept to resolve.
type completionList struct {
	id    uint64
	d     *document
	r     *run
	view  view
	items []json.RawMessage
}

// Complete asks for the completions at a position.
func (m *Manager) Complete(ctx context.Context, req *nodev1.CompleteRequest) (*nodev1.CompleteResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.completion {
			return "", nil, unanswerable(q, "补全")
		}
		pos, err := q.at(req.Position)
		trigger := map[string]any{"triggerKind": 1}
		if req.TriggerCharacter != "" {
			trigger = map[string]any{"triggerKind": 2, "triggerCharacter": req.TriggerCharacter}
		}
		return "textDocument/completion", map[string]any{"textDocument": textDocument(q.d), "position": pos, "context": trigger}, err
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	items, wire, incomplete, err := decodeCompletion(raw, q.view)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	res := &nodev1.CompleteResponse{Items: items, Incomplete: incomplete, Resolvable: q.r.caps.resolve}
	err = m.do(ctx, func() error {
		m.lists++
		res.List = m.lists
		q.l.list = &completionList{id: m.lists, d: q.d, r: q.r, view: q.view, items: wire}
		return nil
	})
	return res, err
}

// ResolveCompletion fills in an item of the lease's last completions.
func (m *Manager) ResolveCompletion(ctx context.Context, req *nodev1.ResolveCompletionRequest) (*nodev1.ResolveCompletionResponse, error) {
	var list *completionList
	var await func(any) error
	err := m.do(ctx, func() error {
		l, d, err := m.document(req.Doc)
		if err != nil {
			return err
		}
		list = l.list
		if list == nil || list.id != req.List || list.d != d || d.version != req.Version || d.srv.run != list.r || req.Index < 0 || int(req.Index) >= len(list.items) {
			return connect.Errorf(connect.CodeFailedPrecondition, "这组补全已经过期")
		}
		if !list.r.caps.resolve {
			return connect.Errorf(connect.CodeFailedPrecondition, "语言服务器 %s 不补充补全项", d.srv.spec.Name)
		}
		await, err = list.r.rpc.beginCall(ctx, "completionItem/resolve", list.items[req.Index])
		return err
	})
	if err != nil {
		return nil, answerErr(err)
	}
	var item protocolCompletion
	if err := answerErr(await(&item)); err != nil {
		return nil, err
	}
	decoded, err := item.decode(list.view)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	return &nodev1.ResolveCompletionResponse{Item: decoded}, nil
}

func invalidAnswer(err error) error {
	return connect.Errorf(connect.CodeUnknown, "语言服务器的回答无法解析：%v", err)
}

type protocolCompletion struct {
	Label         *string         `json:"label"`
	Detail        string          `json:"detail"`
	Documentation json.RawMessage `json:"documentation"`
	Kind          int             `json:"kind"`
	InsertText    *string         `json:"insertText"`
	InsertFormat  int             `json:"insertTextFormat"`
	SortText      string          `json:"sortText"`
	FilterText    string          `json:"filterText"`
	TextEdit      *struct {
		Range   *protocolRange `json:"range"`
		Insert  *protocolRange `json:"insert"`
		Replace *protocolRange `json:"replace"`
		NewText *string        `json:"newText"`
	} `json:"textEdit"`
	AdditionalTextEdits []struct {
		Range   protocolRange `json:"range"`
		NewText string        `json:"newText"`
	} `json:"additionalTextEdits"`
}

// decodeCompletion reads a completion answer: the items for the client, the
// server's items to resolve them, and whether the list is incomplete.
func decodeCompletion(raw json.RawMessage, v view) ([]*nodev1.CompletionItem, []json.RawMessage, bool, error) {
	raw = bytes.TrimSpace(raw)
	var list struct {
		Incomplete bool              `json:"isIncomplete"`
		Items      []json.RawMessage `json:"items"`
	}
	if len(raw) > 0 && raw[0] == '{' {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, nil, false, err
		}
		if list.Items == nil {
			return nil, nil, false, fmt.Errorf("completion list is missing items")
		}
	} else if err := json.Unmarshal(raw, &list.Items); err != nil {
		return nil, nil, false, err
	}
	items := make([]*nodev1.CompletionItem, len(list.Items))
	for i, rawItem := range list.Items {
		var item protocolCompletion
		err := json.Unmarshal(rawItem, &item)
		if err == nil {
			items[i], err = item.decode(v)
		}
		if err != nil {
			return nil, nil, false, fmt.Errorf("decode completion item %d: %w", i, err)
		}
	}
	return items, list.Items, list.Incomplete, nil
}

func (item protocolCompletion) decode(v view) (*nodev1.CompletionItem, error) {
	if item.Label == nil {
		return nil, fmt.Errorf("missing label")
	}
	out := &nodev1.CompletionItem{
		Label: *item.Label, Detail: item.Detail, InsertText: *item.Label, Snippet: item.InsertFormat == 2,
		SortText: item.SortText, FilterText: item.FilterText,
	}
	if item.Kind >= 1 && item.Kind <= 25 {
		out.Kind = int32(item.Kind)
	}
	if item.InsertText != nil {
		out.InsertText = *item.InsertText
	}
	if e := item.TextEdit; e != nil {
		if e.NewText == nil {
			return nil, fmt.Errorf("incomplete text edit")
		}
		out.InsertText = *e.NewText
		switch {
		case e.Range != nil:
			out.Insert, out.Replace = v.rng(*e.Range), v.rng(*e.Range)
		case e.Insert != nil && e.Replace != nil:
			out.Insert, out.Replace = v.rng(*e.Insert), v.rng(*e.Replace)
		default:
			return nil, fmt.Errorf("incomplete text edit")
		}
	}
	for _, e := range item.AdditionalTextEdits {
		out.AdditionalEdits = append(out.AdditionalEdits, &nodev1.TextEdit{Range: v.rng(e.Range), Text: e.NewText})
	}
	if len(item.Documentation) > 0 && !bytes.Equal(item.Documentation, []byte("null")) {
		var err error
		if out.Documentation, out.Markdown, err = decodeContent(item.Documentation, false); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Hover asks what is at a position.
func (m *Manager) Hover(ctx context.Context, req *nodev1.HoverRequest) (*nodev1.HoverResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.hover {
			return "", nil, unanswerable(q, "悬停说明")
		}
		pos, err := q.at(req.Position)
		return "textDocument/hover", map[string]any{"textDocument": textDocument(q.d), "position": pos}, err
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	res, err := decodeHover(raw, q.view)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	return res, nil
}

func decodeHover(raw json.RawMessage, v view) (*nodev1.HoverResponse, error) {
	var hover *struct {
		Contents json.RawMessage `json:"contents"`
		Range    *protocolRange  `json:"range"`
	}
	if err := json.Unmarshal(raw, &hover); err != nil || hover == nil {
		return &nodev1.HoverResponse{}, err
	}
	contents, markdown, err := decodeHoverContent(hover.Contents)
	if err != nil {
		return nil, err
	}
	res := &nodev1.HoverResponse{Contents: contents, Markdown: markdown}
	if hover.Range != nil {
		res.Range = v.rng(*hover.Range)
	}
	return res, nil
}

func decodeHoverContent(raw json.RawMessage) (string, bool, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '[' {
		return decodeContent(raw, true)
	}
	var contents []json.RawMessage
	if err := json.Unmarshal(raw, &contents); err != nil {
		return "", false, err
	}
	sections := make([]string, len(contents))
	for i, content := range contents {
		value, _, err := decodeContent(content, true)
		if err != nil {
			return "", false, err
		}
		sections[i] = value
	}
	return strings.Join(sections, "\n\n"), true, nil
}

// decodeContent reads MarkupContent, or for marked the older MarkedString.
func decodeContent(raw json.RawMessage, marked bool) (string, bool, error) {
	if len(raw) > 0 && raw[0] == '"' {
		var value string
		err := json.Unmarshal(raw, &value)
		return value, marked, err
	}
	var content struct {
		Kind     string  `json:"kind"`
		Language *string `json:"language"`
		Value    *string `json:"value"`
	}
	if err := json.Unmarshal(raw, &content); err != nil {
		return "", false, err
	}
	if content.Value == nil {
		return "", false, fmt.Errorf("LSP content is missing a value")
	}
	switch content.Kind {
	case "markdown", "plaintext":
		return *content.Value, content.Kind == "markdown", nil
	case "":
		if marked && content.Language != nil && !strings.ContainsAny(*content.Language, "`\r\n") {
			return fencedCode(*content.Language, *content.Value), true, nil
		}
	}
	return "", false, fmt.Errorf("invalid LSP content format")
}

func fencedCode(language, code string) string {
	length, run := 3, 0
	for _, c := range code {
		if c == '`' {
			run++
			length = max(length, run+1)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", length)
	return fence + language + "\n" + code + "\n" + fence
}

// Definition asks where what is at a position is defined.
func (m *Manager) Definition(ctx context.Context, req *nodev1.DefinitionRequest) (*nodev1.DefinitionResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.definition {
			return "", nil, unanswerable(q, "跳到定义")
		}
		q.texts = openTexts(q.d.space)
		pos, err := q.at(req.Position)
		return "textDocument/definition", map[string]any{"textDocument": textDocument(q.d), "position": pos}, err
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	targets, err := decodeDefinition(raw)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	res := &nodev1.DefinitionResponse{}
	for _, t := range targets {
		loc, _, err := q.place(t)
		if err != nil {
			// Only files can be opened: a location in a server's own scheme
			// (jdt://) or a file gone since is left out.
			slog.Debug("definition target", "server", q.d.srv.spec.Name, "err", err)
			continue
		}
		res.Locations = append(res.Locations, loc)
	}
	return res, nil
}

// definitionTarget is a location of a definition answer.
type definitionTarget struct {
	uri  string
	span protocolRange
}

type protocolLocation struct {
	URI                  string         `json:"uri"`
	Range                *protocolRange `json:"range"`
	TargetURI            string         `json:"targetUri"`
	TargetSelectionRange *protocolRange `json:"targetSelectionRange"`
}

// decodeDefinition reads a Location, Location[] or LocationLink[] answer.
func decodeDefinition(raw json.RawMessage) ([]definitionTarget, error) {
	raw = bytes.TrimSpace(raw)
	var items []protocolLocation
	if len(raw) > 0 && raw[0] == '{' {
		var item protocolLocation
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		items = []protocolLocation{item}
	} else if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	targets := make([]definitionTarget, len(items))
	for i, item := range items {
		uri, span := item.URI, item.Range
		if item.TargetURI != "" {
			uri, span = item.TargetURI, item.TargetSelectionRange
		}
		if span == nil {
			return nil, fmt.Errorf("definition location is missing a range")
		}
		targets[i] = definitionTarget{uri, *span}
	}
	return targets, nil
}

// place is a definition target as the client names it, with its range in
// the target's text: the open document's, else the file's on disk, read
// once; and that text.
func (q *question) place(t definitionTarget) (*nodev1.Location, string, error) {
	return placeIn(q.d.space, q.texts, q.view, t)
}

// placeIn is place of a target of a workspace's, its range converted as v
// does, the texts of its files kept in texts.
func placeIn(sp *space, texts map[string]fileText, v view, t definitionTarget) (*nodev1.Location, string, error) {
	abs, err := uriPath(t.uri)
	if err != nil {
		return nil, "", err
	}
	p := sp.rel(abs)
	ft, ok := texts[p]
	if !ok {
		ft.text, ft.err = readDisk(abs)
		texts[p] = ft
	}
	if ft.err != nil {
		return nil, "", ft.err
	}
	v.text = ft.text
	return &nodev1.Location{Path: p, Range: v.rng(t.span)}, ft.text, nil
}
