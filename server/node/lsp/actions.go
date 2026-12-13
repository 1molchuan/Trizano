// Parts ported from github.com/Licoy/huncrow internal/lsp/code_actions.go
// (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano
// 2026-12-09.

package lsp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

// Code actions. A server's workspace edit, of an action or of its command
// (workspace/applyEdit), lands where the file is: in the buffer of the
// client that asked, when it has the document open, which the edits go back
// to; else on disk, written as a person's edit is, unless the file changed
// since it was read or another client holds other text of it.

// keptActions is how many of a lease's lists of code actions can be applied:
// the questions a client asks by itself as the caret rests may come between
// the one the user asked and its doing.
const keptActions = 4

// errFileOps refuses an edit that would create, rename or delete files,
// which the node does not offer servers (no resourceOperations).
var errFileOps = connect.NewError(connect.CodeFailedPrecondition, "这个代码操作要新建、改名或删除文件，Trizano 暂不支持")

// actionList is a lease's last list of code actions, kept to apply one.
type actionList struct {
	id      uint64
	d       *document
	r       *run
	version int64
	items   []wireAction
}

// wireAction is a code action as the server gave it.
type wireAction struct {
	// raw is what the server gave, to resolve; nil for a bare command.
	raw         json.RawMessage
	title, kind string
	preferred   bool
	// edit and command are nil when it has none; data says it carries
	// data, which resolving fills it in from.
	edit    json.RawMessage
	command *wireCommand
	data    bool
}

type wireCommand struct {
	Command   string          `json:"command"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

// applying is an ApplyCodeAction under way on a run: what came of it, to
// which the edits the server asks for meanwhile add. Owned by the loop.
type applying struct {
	l   *lease
	res *nodev1.ApplyCodeActionResponse
	// refused is why an edit the server asked for was refused.
	refused error
}

func (ap *applying) skip(path, reason string) {
	ap.res.Skipped = append(ap.res.Skipped, &nodev1.SkippedEdit{Path: path, Reason: reason})
}

// CodeActions asks what the server offers to do in a range of a document.
func (m *Manager) CodeActions(ctx context.Context, req *nodev1.CodeActionsRequest) (*nodev1.CodeActionsResponse, error) {
	q, err := m.ask(ctx, req.Doc, req.Version, func(q *question) (string, any, error) {
		if !q.r.caps.actions {
			return "", nil, unanswerable(q, "代码操作")
		}
		start, err := q.at(req.GetRange().GetStart())
		if err != nil {
			return "", nil, err
		}
		end, err := q.at(req.GetRange().GetEnd())
		span := protocolRange{start, end}
		about := map[string]any{"diagnostics": q.d.srv.diagnosticsIn(q.d, span), "triggerKind": 1}
		if len(req.Only) > 0 {
			about["only"] = req.Only
		}
		return "textDocument/codeAction", map[string]any{"textDocument": textDocument(q.d), "range": span, "context": about}, err
	})
	if err != nil {
		return nil, err
	}
	raw, err := q.answer()
	if err != nil {
		return nil, err
	}
	items, err := decodeActions(raw, req.Only)
	if err != nil {
		return nil, invalidAnswer(err)
	}
	res := &nodev1.CodeActionsResponse{}
	for _, a := range items {
		res.Actions = append(res.Actions, &nodev1.CodeAction{Title: a.title, Kind: a.kind, Preferred: a.preferred})
	}
	err = m.do(ctx, func() error {
		m.lists++
		res.List = m.lists
		q.l.actions = append(q.l.actions, &actionList{id: m.lists, d: q.d, r: q.r, version: req.Version, items: items})
		q.l.actions = q.l.actions[max(0, len(q.l.actions)-keptActions):]
		return nil
	})
	return res, err
}

// diagnosticsIn are the diagnostics s gave of d's text as it is that touch
// span, as s gave them: a quick fix needs them whole, data and all.
func (s *server) diagnosticsIn(d *document, span protocolRange) []json.RawMessage {
	out := []json.RawMessage{}
	if e := s.diags[d.path]; e != nil && e.doc == d && e.version == d.version {
		for _, w := range e.wire {
			if !before(w.Range.End, span.Start) && !before(span.End, w.Range.Start) {
				out = append(out, w.raw)
			}
		}
	}
	return out
}

func before(a, b Position) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Character < b.Character
}

// decodeActions reads a codeAction answer: the actions of the kinds asked
// for that are not disabled, those the server prefers first.
func decodeActions(raw json.RawMessage, only []string) ([]wireAction, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	var out []wireAction
	for i, item := range items {
		a, disabled, err := decodeAction(item)
		if err != nil {
			return nil, fmt.Errorf("code action %d: %w", i, err)
		}
		if !disabled && kindIn(a.kind, only) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b wireAction) int {
		return map[bool]int{true: 0, false: 1}[a.preferred] - map[bool]int{true: 0, false: 1}[b.preferred]
	})
	return out, nil
}

// decodeAction reads a CodeAction, or the bare Command of an older server.
func decodeAction(raw json.RawMessage) (a wireAction, disabled bool, err error) {
	var w struct {
		Title     *string         `json:"title"`
		Kind      string          `json:"kind"`
		Preferred bool            `json:"isPreferred"`
		Disabled  json.RawMessage `json:"disabled"`
		Edit      json.RawMessage `json:"edit"`
		Command   json.RawMessage `json:"command"`
		Arguments json.RawMessage `json:"arguments"`
		Data      json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return a, false, err
	}
	if w.Title == nil {
		return a, false, errors.New("missing title")
	}
	a = wireAction{raw: raw, title: *w.Title, kind: w.Kind, preferred: w.Preferred, data: present(w.Data)}
	switch cmd := bytes.TrimSpace(w.Command); {
	case len(cmd) > 0 && cmd[0] == '"':
		a.raw, a.command = nil, &wireCommand{Arguments: w.Arguments}
		err = json.Unmarshal(cmd, &a.command.Command)
	case present(cmd):
		a.command = &wireCommand{}
		err = json.Unmarshal(cmd, a.command)
	}
	if err == nil && a.command != nil && a.command.Command == "" {
		err = errors.New("command without a name")
	}
	if present(w.Edit) {
		a.edit = w.Edit
	}
	return a, present(w.Disabled), err
}

func present(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && !bytes.Equal(raw, []byte("null"))
}

// kindIn says an action of kind is one of only, or of a kind under one.
func kindIn(kind string, only []string) bool {
	return len(only) == 0 || slices.ContainsFunc(only, func(o string) bool { return kind == o || strings.HasPrefix(kind, o+".") })
}

// ApplyCodeAction does an action of the lease's last list.
func (m *Manager) ApplyCodeAction(ctx context.Context, req *nodev1.ApplyCodeActionRequest) (*nodev1.ApplyCodeActionResponse, error) {
	var a wireAction
	var r *run
	ap := &applying{res: &nodev1.ApplyCodeActionResponse{}}
	err := m.do(ctx, func() error {
		l, d, err := m.document(req.Doc)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(l.actions, func(a *actionList) bool { return a.id == req.List })
		if i < 0 {
			return connect.Errorf(connect.CodeFailedPrecondition, "这组代码操作已经过期")
		}
		list := l.actions[i]
		if list.d != d || list.version != d.version || d.srv.run != list.r || req.Index < 0 || int(req.Index) >= len(list.items) {
			return connect.Errorf(connect.CodeFailedPrecondition, "这组代码操作已经过期")
		}
		if list.r.applying != nil {
			return connect.Errorf(connect.CodeFailedPrecondition, "语言服务器 %s 正在做另一个代码操作", d.srv.spec.Name)
		}
		a, r, ap.l = list.items[req.Index], list.r, l
		r.applying = ap
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = m.apply(ctx, r, ap, a)
	m.do(context.WithoutCancel(ctx), func() error {
		r.applying = nil
		err = cmp.Or(err, ap.refused)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ap.res, nil
}

// apply resolves a, when the server fills it in late, lands its edit, then
// has the server run its command.
func (m *Manager) apply(ctx context.Context, r *run, ap *applying, a wireAction) error {
	if a.edit == nil && a.raw != nil && r.caps.resolveAction && (a.command == nil || a.data) {
		var resolved json.RawMessage
		if err := answerErr(r.rpc.call(ctx, "codeAction/resolve", a.raw, &resolved)); err != nil {
			return err
		}
		var err error
		if a, _, err = decodeAction(resolved); err != nil {
			return invalidAnswer(err)
		}
	}
	if a.edit != nil {
		if err := m.land(ctx, r, ap, a.edit); err != nil {
			return err
		}
	}
	if a.command != nil {
		return answerErr(r.rpc.call(ctx, "workspace/executeCommand", a.command, nil))
	}
	return nil
}

// serverEdit lands an edit the server asks for (workspace/applyEdit) as
// part of the action under way on r; at any other time it is refused.
func (m *Manager) serverEdit(r *run, params json.RawMessage) any {
	var ap *applying
	m.do(r.ctx, func() error {
		ap = r.applying
		return nil
	})
	var p struct {
		Edit json.RawMessage `json:"edit"`
	}
	if ap == nil {
		return refusal("Trizano applies edits only for the code action it runs")
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return refusal(err.Error())
	}
	if err := m.land(r.ctx, r, ap, p.Edit); err != nil {
		m.do(r.ctx, func() error {
			ap.refused = cmp.Or(ap.refused, err)
			return nil
		})
		return refusal(err.Error())
	}
	return map[string]any{"applied": true}
}

func refusal(reason string) map[string]any {
	return map[string]any{"applied": false, "failureReason": reason}
}

// fileEdit is what a workspace edit does to a file: its edits, in the
// server's encoding, of the version named, if any.
type fileEdit struct {
	abs     string
	version *int64
	edits   []wireTextEdit
}

type wireTextEdit struct {
	Range   protocolRange `json:"range"`
	NewText string        `json:"newText"`
}

// decodeWorkspaceEdit reads a WorkspaceEdit: its documentChanges, else its
// changes. One that would create, rename or delete a file is refused.
func decodeWorkspaceEdit(raw json.RawMessage) ([]*fileEdit, error) {
	var w struct {
		Changes         map[string][]wireTextEdit `json:"changes"`
		DocumentChanges []json.RawMessage         `json:"documentChanges"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, invalidAnswer(err)
	}
	var out []*fileEdit
	add := func(uri string, version *int64, edits []wireTextEdit) error {
		abs, err := uriPath(uri)
		if err != nil {
			return invalidAnswer(err)
		}
		i := slices.IndexFunc(out, func(f *fileEdit) bool { return f.abs == abs })
		if i < 0 {
			out = append(out, &fileEdit{abs: abs, version: version})
			i = len(out) - 1
		}
		out[i].edits = append(out[i].edits, edits...)
		return nil
	}
	if w.DocumentChanges != nil {
		for _, raw := range w.DocumentChanges {
			var c struct {
				Kind         string `json:"kind"`
				TextDocument struct {
					URI     string `json:"uri"`
					Version *int64 `json:"version"`
				} `json:"textDocument"`
				Edits []wireTextEdit `json:"edits"`
			}
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, invalidAnswer(err)
			}
			if c.Kind != "" {
				return nil, errFileOps
			}
			if err := add(c.TextDocument.URI, c.TextDocument.Version, c.Edits); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	for _, uri := range slices.Sorted(maps.Keys(w.Changes)) {
		if err := add(uri, nil, w.Changes[uri]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// diskEdit is a file to edit on disk; expect is the text of the document
// another client has open, which the file must have.
type diskEdit struct {
	path   string
	edits  []wireTextEdit
	expect *string
}

// land makes a workspace edit of r's server for ap's lease.
func (m *Manager) land(ctx context.Context, r *run, ap *applying, raw json.RawMessage) error {
	edits, err := decodeWorkspaceEdit(raw)
	if err != nil {
		return err
	}
	var jobs []diskEdit
	if err := m.do(ctx, func() error {
		// An edit the server asks for after its command answered.
		if r.applying != ap {
			return errors.New("no code action is under way")
		}
		jobs = m.plan(r, ap, edits)
		return nil
	}); err != nil {
		return err
	}
	sp := r.srv.space
	var written []string
	var skipped []*nodev1.SkippedEdit
	for _, j := range jobs {
		if reason := m.writeEdit(ctx, sp, j, r.caps.enc); reason != "" {
			skipped = append(skipped, &nodev1.SkippedEdit{Path: j.path, Reason: reason})
		} else {
			written = append(written, j.path)
		}
	}
	return m.do(context.WithoutCancel(ctx), func() error {
		if r.applying == ap {
			ap.res.Written = append(ap.res.Written, written...)
			ap.res.Skipped = append(ap.res.Skipped, skipped...)
		}
		changes := make([]FileChange, len(written))
		for i, p := range written {
			changes[i] = FileChange{Path: filepath.Join(sp.root, filepath.FromSlash(p)), Kind: FileChanged}
		}
		m.filesChanged(changes)
		return nil
	})
}

// plan sorts the files of a workspace edit: the edits of the documents ap's
// lease has open go into its response, in the lease's terms; the files to
// write on disk are returned.
func (m *Manager) plan(r *run, ap *applying, edits []*fileEdit) []diskEdit {
	sp := r.srv.space
	var jobs []diskEdit
	for _, f := range edits {
		p, d := sp.rel(f.abs), sp.docs[sp.rel(f.abs)]
		switch {
		case !sp.contains(f.abs):
			ap.skip(p, "不在工作区内")
		case d != nil && f.version != nil && *f.version != d.version:
			ap.skip(p, "文件在此期间改动了")
		case d != nil && ap.l.opens[d] > 0:
			if slices.ContainsFunc(ap.res.Edits, func(e *nodev1.DocumentEdits) bool { return e.Path == p }) {
				ap.skip(p, "语言服务器对同一文件给了第二组修改")
				continue
			}
			v := view{text: d.text, server: r.caps.enc, client: ap.l.enc}
			sorted, err := sortedEdits(f.edits, d.text, r.caps.enc)
			if err != nil {
				ap.skip(p, err.Error())
				continue
			}
			out := &nodev1.DocumentEdits{Path: p, Version: d.version}
			for _, e := range sorted {
				out.Edits = append(out.Edits, &nodev1.TextEdit{Range: v.span(e.Range), Text: e.Text})
			}
			ap.res.Edits = append(ap.res.Edits, out)
		case d != nil:
			text := d.text
			jobs = append(jobs, diskEdit{p, f.edits, &text})
		default:
			jobs = append(jobs, diskEdit{path: p, edits: f.edits})
		}
	}
	return jobs
}

// writeEdit makes a disk edit, in the server's encoding enc, and says why
// it did not, "" when it did.
func (m *Manager) writeEdit(ctx context.Context, sp *space, j diskEdit, enc PosEncoding) string {
	res, err := files.Read(sp.root, j.path, "")
	switch {
	case err != nil:
		return "读取失败：" + message(err)
	case res.Binary || res.Truncated:
		return "不是文本文件，或超过 1 MiB"
	case j.expect != nil && res.Text != *j.expect:
		return "在别处打开着，有未保存的改动"
	}
	edits, err := sortedEdits(j.edits, res.Text, enc)
	if err != nil {
		return err.Error()
	}
	var b strings.Builder
	at := 0
	for _, e := range edits {
		b.WriteString(res.Text[at:e.Range.Start])
		b.WriteString(e.Text)
		at = e.Range.End
	}
	b.WriteString(res.Text[at:])
	switch err := m.write(ctx, sp.name, j.path, b.String(), res.Sha256); {
	case connect.CodeOf(err) == connect.CodeFailedPrecondition:
		return "读取之后文件又被改动了"
	case err != nil:
		return "写入失败：" + message(err)
	}
	return ""
}

func message(err error) string {
	if ce := new(connect.Error); errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// sortedEdits are a server's edits of text, in enc, as offsets in the order
// of the text: inserts at one place keep their order, and edits that
// overlap are refused.
func sortedEdits(wire []wireTextEdit, text string, enc PosEncoding) ([]Edit, error) {
	edits := make([]Edit, len(wire))
	for i, w := range wire {
		edits[i] = Edit{w.Range.offsets(text, enc), w.NewText}
	}
	slices.SortStableFunc(edits, func(a, b Edit) int { return cmp.Compare(a.Range.Start, b.Range.Start) })
	for i := 1; i < len(edits); i++ {
		if edits[i].Range.Start < edits[i-1].Range.End {
			return nil, fmt.Errorf("语言服务器给的修改互相重叠")
		}
	}
	return edits, nil
}
