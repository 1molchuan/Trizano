// Parts ported from github.com/Licoy/huncrow internal/lsp/diagnostics.go
// (v0.6.0, commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano
// 2026-12-09.

package lsp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// maxPullRetries bounds the pulls a server asks to repeat after
	// cancelling them, as huncrow does.
	maxPullRetries         = 3
	lspErrRequestCancelled = -32800
	lspErrContentModified  = -32801
	lspErrServerCancelled  = -32802
)

// pullDelay coalesces the pulls of diagnostics while one types.
var pullDelay = 250 * time.Millisecond

// diagEntry is what a server last said about a path, in both encodings
// clients count in.
type diagEntry struct {
	path string
	// doc is the open document they are about, nil for a file not open.
	doc         *document
	version     int64
	sha         string
	utf8, utf16 []*nodev1.Diagnostic
	// wire are the diagnostics as the server gave them, which code actions
	// are asked of.
	wire []wireDiagnostic
}

type wireDiagnostic struct {
	Range    protocolRange   `json:"range"`
	Severity int             `json:"severity"`
	Message  string          `json:"message"`
	Source   string          `json:"source"`
	Code     json.RawMessage `json:"code"`
	Tags     []int           `json:"tags"`
	// raw is the diagnostic as the server wrote it, data and all.
	raw json.RawMessage
}

func (w *wireDiagnostic) UnmarshalJSON(b []byte) error {
	type plain wireDiagnostic
	if err := json.Unmarshal(b, (*plain)(w)); err != nil {
		return err
	}
	w.raw = slices.Clone(b)
	return nil
}

func diagKey(s *server, path string) string { return "d/" + s.spec.Name + "\x00" + path }

func diagEvent(s *server, e *diagEntry, l *lease) *nodev1.WatchLanguageResponse {
	d := &nodev1.DocumentDiagnostics{Server: s.spec.Name, Path: e.path, Sha256: e.sha, Items: e.utf16}
	if e.doc != nil && s.space.docs[e.path] == e.doc {
		d.Version = e.version
	}
	if l.enc == PositionUTF8 {
		d.Items = e.utf8
	}
	return &nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Diagnostics{Diagnostics: d}}
}

func (m *Manager) notification(r *run, method string, params json.RawMessage) {
	if r.srv.run != r {
		return
	}
	var err error
	switch method {
	case "textDocument/publishDiagnostics":
		err = m.published(r, params)
	case "$/progress":
		err = m.workDoneProgress(r, params)
	case "window/showMessage", "window/showMessageRequest":
		err = m.messageNotification(r, params)
	case "language/status":
		err = m.languageStatus(r, params)
	}
	if err != nil {
		slog.Warn("language server notification", "server", r.srv.spec.Name, "method", method, "err", err)
	}
}

func (m *Manager) published(r *run, params json.RawMessage) error {
	var notice struct {
		URI         string           `json:"uri"`
		Version     *int64           `json:"version"`
		Diagnostics []wireDiagnostic `json:"diagnostics"`
	}
	if err := json.Unmarshal(params, &notice); err != nil {
		return err
	}
	abs, err := uriPath(notice.URI)
	if err != nil {
		return err
	}
	return m.applyDiagnostics(r, abs, notice.Version, notice.Diagnostics)
}

// applyDiagnostics stores what a server said about the file at abs and
// passes it on. Positions are placed in the version of the open document
// they name, or in the file on disk.
func (m *Manager) applyDiagnostics(r *run, abs string, version *int64, items []wireDiagnostic) error {
	s := r.srv
	p := s.space.rel(abs)
	if d := s.space.docs[p]; d != nil && d.srv == s {
		snap, ok := d.snapshot(version)
		if !ok {
			return nil // About a version too old to place them in.
		}
		m.storeDiagnostics(r, p, d, snap, items)
		return nil
	}
	var text string
	if len(items) != 0 {
		var err error
		if text, err = readDisk(abs); err != nil {
			return fmt.Errorf("place diagnostics: %w", err)
		}
	}
	m.storeDiagnostics(r, p, nil, snapshot{text: text}, items)
	return nil
}

func (m *Manager) storeDiagnostics(r *run, p string, d *document, snap snapshot, items []wireDiagnostic) {
	s := r.srv
	sum := sha256.Sum256([]byte(snap.text))
	e := &diagEntry{path: p, doc: d, version: snap.version, sha: hex.EncodeToString(sum[:]), wire: items}
	for _, enc := range []PosEncoding{PositionUTF8, PositionUTF16} {
		v := view{text: snap.text, server: r.caps.enc, client: enc}
		out := make([]*nodev1.Diagnostic, len(items))
		for i, w := range items {
			out[i] = w.decode(v)
		}
		if enc == PositionUTF8 {
			e.utf8 = out
		} else {
			e.utf16 = out
		}
	}
	if s.diags == nil {
		s.diags = make(map[string]*diagEntry)
	}
	if len(items) == 0 {
		delete(s.diags, p)
	} else {
		s.diags[p] = e
	}
	for l := range s.space.leases {
		l.out.push(diagEvent(s, e, l), diagKey(s, p))
	}
}

func (w wireDiagnostic) decode(v view) *nodev1.Diagnostic {
	d := &nodev1.Diagnostic{Range: v.rng(w.Range), Message: w.Message, Source: w.Source, Code: diagnosticCode(w.Code)}
	if w.Severity >= 1 && w.Severity <= 4 {
		d.Severity = nodev1.DiagnosticSeverity(w.Severity)
	}
	for _, t := range w.Tags {
		if t == 1 || t == 2 {
			d.Tags = append(d.Tags, nodev1.DiagnosticTag(t))
		}
	}
	return d
}

func diagnosticCode(raw json.RawMessage) string {
	var code string
	if json.Unmarshal(raw, &code) == nil {
		return code
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil {
		return number.String()
	}
	return ""
}

// readDisk is a file's text as a server reads it from disk.
func readDisk(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxDiskText {
		return "", fmt.Errorf("%s is no text file of at most %s", path, mib(maxDiskText))
	}
	data, err := io.ReadAll(f)
	return string(data), err
}

func (d *document) stopPull() {
	stopTimer(&d.pullTimer)
	if d.pullStop != nil {
		d.pullStop()
		d.pullStop = nil
	}
}

func (m *Manager) schedulePull(d *document, delay time.Duration, attempt int) {
	stopTimer(&d.pullTimer)
	var t Timer
	t = m.clock.AfterFunc(delay, func() {
		m.post(func() {
			if d.pullTimer == t {
				d.pullTimer = nil
				m.pull(d, attempt)
			}
		})
	})
	d.pullTimer = t
}

// pull asks a server that has diagnostics pulled (textDocument/diagnostic)
// for those of d.
func (m *Manager) pull(d *document, attempt int) {
	r := d.srv.ready()
	if r == nil || !r.caps.pull || d.space.docs[d.path] != d {
		return
	}
	d.stopPull()
	d.pullGen++
	gen, snap := d.pullGen, snapshot{d.version, d.text}
	params := map[string]any{"textDocument": map[string]string{"uri": fileURI(d.abs)}}
	if r.caps.pullID != "" {
		params["identifier"] = r.caps.pullID
	}
	if d.resultID != "" {
		params["previousResultId"] = d.resultID
	}
	ctx, stop := context.WithCancel(r.ctx)
	await, err := r.rpc.beginCall(ctx, "textDocument/diagnostic", params)
	if err != nil {
		stop() // The connection failed; the process's end is reported.
		return
	}
	d.pullStop = stop
	go func() {
		var raw json.RawMessage
		err := await(&raw)
		stop()
		m.post(func() { m.pulled(r, d, gen, snap, raw, err, attempt) })
	}()
}

type diagnosticReport struct {
	Kind             string           `json:"kind"`
	ResultID         string           `json:"resultId"`
	Items            []wireDiagnostic `json:"items"`
	RelatedDocuments map[string]struct {
		Kind     string           `json:"kind"`
		ResultID string           `json:"resultId"`
		Items    []wireDiagnostic `json:"items"`
	} `json:"relatedDocuments"`
}

func (m *Manager) pulled(r *run, d *document, gen uint64, snap snapshot, raw json.RawMessage, err error, attempt int) {
	if d.srv.run != r || d.pullGen != gen || d.space.docs[d.path] != d {
		return
	}
	d.pullStop = nil
	var rpcErr *rpcError
	switch {
	case errors.As(err, &rpcErr) && rpcErr.Code == lspErrServerCancelled:
		var data struct {
			RetriggerRequest bool `json:"retriggerRequest"`
		}
		if json.Unmarshal(rpcErr.Data, &data) == nil && data.RetriggerRequest && attempt < maxPullRetries {
			m.schedulePull(d, pullDelay, attempt+1)
		}
		return
	case errors.As(err, &rpcErr) && (rpcErr.Code == lspErrRequestCancelled || rpcErr.Code == lspErrContentModified):
		return
	case errors.Is(err, context.Canceled):
		return
	case err != nil:
		slog.Warn("pull diagnostics", "server", d.srv.spec.Name, "path", d.path, "err", err)
		return
	}
	var report diagnosticReport
	if err := json.Unmarshal(raw, &report); err != nil {
		slog.Warn("decode pulled diagnostics", "server", d.srv.spec.Name, "err", err)
		return
	}
	switch report.Kind {
	case "full":
		d.resultID = report.ResultID
		m.storeDiagnostics(r, d.path, d, snap, report.Items)
	case "unchanged":
		d.resultID = report.ResultID
	}
	for _, uri := range slices.Sorted(maps.Keys(report.RelatedDocuments)) {
		related := report.RelatedDocuments[uri]
		abs, err := uriPath(uri)
		if err != nil {
			slog.Warn("pulled diagnostics", "server", d.srv.spec.Name, "err", err)
			continue
		}
		if o := d.space.docs[d.space.rel(abs)]; o != nil && o.srv == d.srv {
			o.resultID = related.ResultID
		}
		if related.Kind == "full" {
			if err := m.applyDiagnostics(r, abs, nil, related.Items); err != nil {
				slog.Warn("pulled diagnostics", "server", d.srv.spec.Name, "err", err)
			}
		}
	}
}

// refresh pulls again the diagnostics of every document, as the server asks.
func (m *Manager) refresh(r *run) {
	if r.srv.run != r {
		return
	}
	for _, d := range m.docsOf(r.srv) {
		m.pull(d, 0)
	}
}
