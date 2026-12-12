// Parts ported from github.com/Licoy/huncrow internal/lsp/documents.go
// (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano
// 2026-12-09.

package lsp

import (
	"cmp"
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

// Range is a half-open range of UTF-8 byte offsets in a document.
type Range struct{ Start, End int }

// Edit replaces a range of the text before the change.
type Edit struct {
	Range Range
	Text  string
}

// document is a file open in the language service: one per workspace and
// path, whichever clients opened it. Its text is what its writer, the last
// client to send text, has; the node numbers its versions.
type document struct {
	space   *space
	path    string
	abs     string
	lang    string
	srv     *server
	text    string
	version int64
	// history are earlier versions diagnostics may still be about.
	history []snapshot
	writer  *lease
	// opens counts leases' opens and temporary references held by searches.
	opens int

	resultID  string
	pullTimer Timer
	pullStop  context.CancelFunc
	pullGen   uint64
}

type snapshot struct {
	version int64
	text    string
}

func (d *document) snapshot(version *int64) (snapshot, bool) {
	if version == nil || *version == d.version {
		return snapshot{d.version, d.text}, true
	}
	for _, s := range d.history {
		if s.version == *version {
			return s, true
		}
	}
	return snapshot{}, false
}

// OpenDocument opens a document for a lease, starting its server if needed.
func (m *Manager) OpenDocument(ctx context.Context, req *nodev1.OpenDocumentRequest) (*nodev1.OpenDocumentResponse, error) {
	var res *nodev1.OpenDocumentResponse
	err := m.do(ctx, func() error {
		l, err := m.lease(req.GetDoc().GetLease())
		if err != nil {
			return err
		}
		p, err := cleanPath(req.GetDoc().GetPath())
		if err != nil {
			return err
		}
		res, err = m.open(l, p, req.Language, req.Text)
		return err
	})
	return res, err
}

func (m *Manager) open(l *lease, p, lang, text string) (*nodev1.OpenDocumentResponse, error) {
	sp := l.space
	if d := sp.docs[p]; d != nil {
		l.opens[d]++
		d.opens++
		d.srv.lastUsed = m.clock.Now()
		if d.text != text {
			m.change(d, text, nil, l)
		}
		return &nodev1.OpenDocumentResponse{Version: d.version, Server: d.srv.spec.Name, Language: d.lang}, nil
	}
	specs := m.specs()
	lang = cmp.Or(lang, LanguageFor(specs, p))
	spec, ok := pick(specs, lang)
	if !ok {
		return &nodev1.OpenDocumentResponse{Language: lang}, nil
	}
	s := sp.servers[spec.Name]
	if s == nil {
		s = &server{space: sp, spec: spec, changed: make(chan struct{}), watch: make(map[string]int), recent: make(map[[32]byte]time.Time)}
		sp.servers[spec.Name] = s
		sp.order = append(sp.order, s)
	}
	starting := s.run == nil && s.backoff == nil && startable(s.state)
	if starting {
		s.spec = spec
		if err := m.admit(s); err != nil {
			return nil, err
		}
	}
	d := m.attach(s, p, lang, text)
	d.writer = l
	l.opens[d] = 1
	if starting {
		s.firstPath = d.abs
		m.start(s)
	} else if r := s.ready(); r != nil {
		r.didOpen(d)
		m.pull(d, 0)
	}
	return &nodev1.OpenDocumentResponse{Version: 1, Server: s.spec.Name, Language: lang}, nil
}

func (m *Manager) attach(s *server, p, lang, text string) *document {
	sp := s.space
	d := &document{space: sp, path: p, abs: filepath.Join(sp.root, filepath.FromSlash(p)), lang: lang, srv: s, text: text, version: 1, opens: 1}
	sp.docs[p] = d
	s.docs++
	s.lastUsed = m.clock.Now()
	stopTimer(&s.idle)
	return d
}

// ChangeDocument applies a lease's edits, or its whole text, to a document.
func (m *Manager) ChangeDocument(ctx context.Context, req *nodev1.ChangeDocumentRequest) (*nodev1.ChangeDocumentResponse, error) {
	var version int64
	err := m.do(ctx, func() error {
		l, d, err := m.document(req.Doc)
		if err != nil {
			return err
		}
		if req.Text != nil {
			m.change(d, *req.Text, nil, l)
			version = d.version
			return nil
		}
		if req.BaseVersion != d.version {
			return connect.Errorf(connect.CodeFailedPrecondition, "%s 已改到版本 %d，不是 %d：请发送全文", d.path, d.version, req.BaseVersion)
		}
		text, edits, err := applyEdits(d.text, req.Edits, l.enc)
		if err != nil {
			return err
		}
		m.change(d, text, edits, l)
		version = d.version
		return nil
	})
	return &nodev1.ChangeDocumentResponse{Version: version}, err
}

// change gives d a new text from writer, or the disk's when writer is nil.
// edits, in the previous text, are how it came about when known.
func (m *Manager) change(d *document, text string, edits []Edit, writer *lease) {
	prev := d.text
	if len(d.history) == historySize {
		d.history = slices.Delete(d.history, 0, 1)
	}
	d.history = append(d.history, snapshot{d.version, d.text})
	d.version++
	d.text, d.writer = text, writer
	d.srv.lastUsed = m.clock.Now()
	if r := d.srv.ready(); r != nil {
		r.didChange(d, prev, edits)
		if r.caps.pull {
			m.schedulePull(d, pullDelay, 0)
		}
	}
}

// applyEdits applies a client's edits, in enc, to text.
func applyEdits(text string, wire []*nodev1.TextEdit, enc PosEncoding) (string, []Edit, error) {
	edits := make([]Edit, len(wire))
	for i, e := range wire {
		start, err := offset(text, e.GetRange().GetStart(), enc)
		if err != nil {
			return "", nil, err
		}
		end, err := offset(text, e.GetRange().GetEnd(), enc)
		if err != nil {
			return "", nil, err
		}
		if end < start {
			return "", nil, connect.Errorf(connect.CodeInvalidArgument, "第 %d 处改动的范围首尾颠倒", i+1)
		}
		edits[i] = Edit{Range{start, end}, e.Text}
	}
	sorted := slices.Clone(edits)
	slices.SortStableFunc(sorted, func(a, b Edit) int {
		return cmp.Or(cmp.Compare(a.Range.Start, b.Range.Start), cmp.Compare(a.Range.End, b.Range.End))
	})
	var b strings.Builder
	cursor := 0
	for _, e := range sorted {
		if e.Range.Start < cursor {
			return "", nil, connect.Errorf(connect.CodeInvalidArgument, "改动的范围互相重叠")
		}
		b.WriteString(text[cursor:e.Range.Start])
		b.WriteString(e.Text)
		cursor = e.Range.End
	}
	b.WriteString(text[cursor:])
	return b.String(), edits, nil
}

// offset is the byte offset of a client's position in text.
func offset(text string, p *nodev1.Position, enc PosEncoding) (int, error) {
	off, ok := positionToOffset(text, Position{Line: int(p.GetLine()), Character: int(p.GetCharacter())}, enc)
	if !ok {
		return 0, connect.Errorf(connect.CodeInvalidArgument, "位置 %d:%d 无效", p.GetLine(), p.GetCharacter())
	}
	return off, nil
}

// CloseDocument closes one open of a document by its lease.
func (m *Manager) CloseDocument(ctx context.Context, req *nodev1.CloseDocumentRequest) error {
	return m.do(ctx, func() error {
		l, d, err := m.document(req.Doc)
		if err != nil {
			return err
		}
		m.closeDoc(l, d, 1)
		return nil
	})
}

// closeDoc closes n opens of d by l. The last close closes the document for
// its server; when its writer closed it and others keep it open, the server
// sees the file on disk again, as the writer's unsaved text is gone.
func (m *Manager) closeDoc(l *lease, d *document, n int) {
	if l.opens[d] -= n; l.opens[d] == 0 {
		delete(l.opens, d)
	}
	if d.opens -= n; d.opens == 0 {
		m.drop(d)
		return
	}
	if d.writer == l && l.opens[d] == 0 {
		res, err := files.Read(d.space.root, d.path, "")
		if err != nil {
			slog.Warn("read a document back from disk", "path", d.abs, "err", err)
			d.writer = nil
			return
		}
		if res.Text != d.text {
			m.change(d, res.Text, nil, nil)
		}
		d.writer = nil
	}
}

func (m *Manager) drop(d *document) {
	delete(d.space.docs, d.path)
	d.stopPull()
	s := d.srv
	if r := s.ready(); r != nil {
		r.send(documentEvent{method: "textDocument/didClose", path: d.abs})
	}
	if s.docs--; s.docs == 0 && (s.run != nil || s.backoff != nil) {
		m.armIdle(s)
	}
}

// Saved tells that a file of the workspace was written with text, as through
// FileService.WriteFile: the server of the open document with that very text
// is told of a save, and the others of a changed file.
func (m *Manager) Saved(workspace, path, text string) {
	m.post(func() {
		sp := m.spaces[workspace]
		if sp == nil {
			return
		}
		d := sp.docs[path]
		if d == nil || d.text != text {
			m.filesChanged([]FileChange{{Path: filepath.Join(sp.root, filepath.FromSlash(path)), Kind: FileChanged}})
			return
		}
		r := d.srv.ready()
		if r == nil {
			return
		}
		r.send(documentEvent{method: "textDocument/didSave", path: d.abs, text: text})
		if r.caps.pull {
			m.pull(d, 0)
			if r.caps.pullAcross {
				for _, o := range m.docsOf(d.srv) {
					if o != d {
						m.schedulePull(o, pullDelay, 0)
					}
				}
			}
		}
	})
}

type documentEvent struct {
	method   string
	path     string
	lang     string
	previous string
	text     string
	version  int64
	edits    []Edit
}

func (r *run) didOpen(d *document) {
	r.send(documentEvent{method: "textDocument/didOpen", path: d.abs, lang: d.lang, version: d.version, text: d.text})
}

func (r *run) didChange(d *document, previous string, edits []Edit) {
	r.send(documentEvent{method: "textDocument/didChange", path: d.abs, version: d.version, previous: previous, text: d.text, edits: edits})
}

// send tells the server of a document event, as its sync options ask.
func (r *run) send(event documentEvent) {
	sync := r.caps.sync
	document := map[string]any{"uri": fileURI(event.path)}
	params := map[string]any{"textDocument": document}
	switch event.method {
	case "textDocument/didOpen", "textDocument/didClose":
		if !sync.OpenClose {
			return
		}
		if event.method == "textDocument/didOpen" {
			document["languageId"], document["version"], document["text"] = event.lang, event.version, event.text
		}
	case "textDocument/didChange":
		if sync.Change == 0 {
			return
		}
		document["version"] = event.version
		changes := []contentChange{{Text: event.text}}
		if sync.Change == 2 {
			changes = incrementalChanges(event.previous, event.text, event.edits, r.caps.enc)
		}
		params["contentChanges"] = changes
	case "textDocument/didSave":
		if !sync.didSave {
			return
		}
		if sync.saveText {
			params["text"] = event.text
		}
	}
	r.rpc.notify(event.method, params)
}

type contentChange struct {
	Range *protocolRange `json:"range,omitempty"`
	Text  string         `json:"text"`
}

// incrementalChanges are edits, in previous, as LSP content changes that
// turn previous into full; one whole replacement when they do not.
func incrementalChanges(previous, full string, edits []Edit, encoding PosEncoding) []contentChange {
	// Apply original ranges right-to-left so edits at a larger offset do not
	// move the coordinates of earlier edits. Equal-offset inserts retain their
	// input order in the resulting text.
	edits = slices.Clone(edits)
	slices.SortStableFunc(edits, func(a, b Edit) int {
		return cmp.Or(cmp.Compare(a.Range.Start, b.Range.Start), cmp.Compare(a.Range.End, b.Range.End))
	})
	changes := make([]contentChange, len(edits))
	remaining, cursor := full, 0
	for i, edit := range edits {
		r := edit.Range
		if r.Start < cursor || r.End < r.Start || r.End > len(previous) {
			return replaceDocument(previous, full, encoding)
		}
		var ok bool
		remaining, ok = strings.CutPrefix(remaining, previous[cursor:r.Start])
		if !ok {
			return replaceDocument(previous, full, encoding)
		}
		// A right-hand edit can combine a standalone CR with an LF. At a
		// shared boundary that would move the earlier edit's wire endpoint.
		if i > 0 && r.Start == cursor && cursor > 0 && previous[cursor-1] == '\r' && strings.HasPrefix(remaining, "\n") {
			return replaceDocument(previous, full, encoding)
		}
		remaining, ok = strings.CutPrefix(remaining, edit.Text)
		if !ok {
			return replaceDocument(previous, full, encoding)
		}
		wire := protocolRange{Start: OffsetToPosition(previous, r.Start, encoding), End: OffsetToPosition(previous, r.End, encoding)}
		if wire.offsets(previous, encoding) != r {
			return replaceDocument(previous, full, encoding)
		}
		changes[len(edits)-i-1] = contentChange{Range: &wire, Text: edit.Text}
		cursor = r.End
	}
	if len(changes) == 0 || remaining != previous[cursor:] {
		return replaceDocument(previous, full, encoding)
	}
	return changes
}

func replaceDocument(previous, full string, encoding PosEncoding) []contentChange {
	// A ranged replacement preserves incremental sync when the supplied edits
	// target a skipped version or cannot be represented as LSP positions.
	return []contentChange{{Range: &protocolRange{End: OffsetToPosition(previous, len(previous), encoding)}, Text: full}}
}
