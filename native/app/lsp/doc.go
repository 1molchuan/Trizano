package lsp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// keep is how many of the node's versions a document remembers, as the node
// keeps 16 old texts of a document for diagnostics that come late.
const keep = 16

// Doc is a file an editor of the window holds, open in its workspace's
// session while there is a lease: its text goes to the node as the buffer
// changes, one change at a time, and the node's versions of it are kept
// against the buffer's.
type Doc struct {
	sp   *Space
	path string
	buf  *editor.Buffer
	// Server is the server of the document, "" while it has none: not open
	// yet, or no server's language.
	Server *ui.Signal[string]
	// Rev counts the versions the document learned of, which place its
	// diagnostics.
	Rev *ui.Signal[int]
	// lease is the lease it is open under, "" while it is not; version is
	// the node's version of sent, the text sent last, and at the buffer's.
	lease   string
	version int64
	sent    string
	at      uint64
	// busy says a call of the text is under way, after which what changed
	// meanwhile goes; whole sends the whole text next, as another client
	// wrote the document since.
	busy, whole bool
	// waiting are the questions waiting for the node to hold the buffer's
	// text.
	waiting  []func()
	versions []version
	closed   bool
	// syms are the symbols last asked for (symbols.go).
	syms *symbolCache
}

// version is a version of the node's and the buffer's text it was.
type version struct {
	node int64
	snap editor.Snapshot
}

// Open opens a file of the workspace, whose text the buffer holds, under the
// lease now and under each one to come, until Close.
func (sp *Space) Open(path string, buf *editor.Buffer) *Doc {
	d := &Doc{sp: sp, path: path, buf: buf, Server: ui.NewSignal(""), Rev: ui.NewSignal(0)}
	sp.docs = append(sp.docs, d)
	sp.docRev.Set(sp.docRev.Peek() + 1)
	if sp.Lease.Peek() != "" {
		d.open()
	}
	return d
}

func (d *Doc) ref() *nodev1.DocumentRef { return &nodev1.DocumentRef{Lease: d.lease, Path: d.path} }

// open sends the whole text under the lease held.
func (d *Doc) open() {
	lease, snap := d.sp.Lease.Peek(), d.buf.Snapshot()
	text := textOf(snap)
	d.busy, d.versions = true, nil
	var res *nodev1.OpenDocumentResponse
	d.sp.do(func(ctx context.Context) (err error) {
		res, err = d.sp.Client().OpenDocument(ctx, &nodev1.OpenDocumentRequest{Doc: &nodev1.DocumentRef{Lease: lease, Path: d.path}, Text: text})
		return err
	}, func(err error) {
		if lease != d.sp.Lease.Peek() {
			// The next lease opens it again.
			return
		}
		d.busy = false
		switch {
		case err != nil:
			d.sp.fail(err)
			return
		case res.GetServer() == "":
			// No server's: nothing more goes.
			return
		case d.closed:
			d.lease = lease
			d.close()
			return
		}
		d.lease, d.version, d.sent, d.at = lease, res.GetVersion(), text, snap.Version()
		d.remember(res.GetVersion(), snap)
		d.Server.Set(res.GetServer())
		d.flush()
	})
}

// Changed sends what the buffer's text changed, after the change under way.
func (d *Doc) Changed() { d.flush() }

// flush sends the buffer's text as it changed since the text sent last,
// unless a call of the text is under way, after which it comes again; with
// nothing to send, the questions waiting go.
func (d *Doc) flush() {
	if d.busy || d.lease == "" || d.lease != d.sp.Lease.Peek() {
		return
	}
	snap := d.buf.Snapshot()
	if snap.Version() == d.at && !d.whole {
		waiting := d.waiting
		d.waiting = nil
		for _, fn := range waiting {
			fn()
		}
		return
	}
	text := textOf(snap)
	req := &nodev1.ChangeDocumentRequest{Doc: d.ref(), BaseVersion: d.version}
	if d.whole {
		req.Text = &text
	} else {
		req.Edits = []*nodev1.TextEdit{edit(d.sent, text)}
	}
	d.busy = true
	lease := d.lease
	var res *nodev1.ChangeDocumentResponse
	d.sp.do(func(ctx context.Context) (err error) {
		res, err = d.sp.Client().ChangeDocument(ctx, req)
		return err
	}, func(err error) {
		if lease != d.sp.Lease.Peek() || d.closed {
			return
		}
		d.busy = false
		switch {
		case connect.CodeOf(err) == connect.CodeFailedPrecondition && req.Text == nil:
			// Another client wrote the document since: all of it goes.
			d.whole = true
		case err != nil:
			d.sp.fail(err)
			return
		default:
			d.whole = false
			d.version, d.sent, d.at = res.GetVersion(), text, snap.Version()
			d.remember(res.GetVersion(), snap)
		}
		d.flush()
	})
}

// remember notes the node's version of a text of the buffer's.
func (d *Doc) remember(node int64, snap editor.Snapshot) {
	d.versions = append(d.versions, version{node, snap})
	if len(d.versions) > keep {
		d.versions = d.versions[len(d.versions)-keep:]
	}
	d.Rev.Set(d.Rev.Peek() + 1)
}

// Close closes the document, as its editor's buffer goes.
func (d *Doc) Close() {
	d.closed = true
	d.sp.docs = slices.DeleteFunc(slices.Clone(d.sp.docs), func(o *Doc) bool { return o == d })
	d.sp.docRev.Set(d.sp.docRev.Peek() + 1)
	if d.lease != "" && d.lease == d.sp.Lease.Peek() {
		d.close()
	}
}

func (d *Doc) close() {
	ref := d.ref()
	d.sp.do(func(ctx context.Context) error {
		_, err := d.sp.Client().CloseDocument(ctx, &nodev1.CloseDocumentRequest{Doc: ref})
		return err
	}, func(err error) {
		if err != nil {
			d.sp.fail(err)
		}
	})
}

// Ask asks the node about the buffer's text as it is now, in the caller's
// scope: once the node holds the text, call runs off the main thread with
// the document, the node's version of the text and the text, to make the
// call; a FailedPrecondition, as another client wrote the document since,
// sends the whole text and asks once more. done gets what call returned.
// cancel drops the answer.
func (d *Doc) Ask(scope state.Scope, call func(ctx context.Context, doc *nodev1.DocumentRef, version int64, snap editor.Snapshot) error, done func(error)) (cancel func()) {
	dropped, stop := false, func() {}
	var ask func(again bool)
	ask = func(again bool) {
		d.waiting = append(d.waiting, func() {
			if dropped {
				return
			}
			ref, at := d.ref(), d.versions[len(d.versions)-1]
			stop = scope.Do(func(ctx context.Context) error { return call(ctx, ref, at.node, at.snap) }, func(err error) {
				if connect.CodeOf(err) == connect.CodeFailedPrecondition && !again && ref.GetLease() == d.lease {
					d.whole = true
					ask(true)
					return
				}
				done(err)
			})
		})
		d.flush()
	}
	ask(false)
	return func() {
		dropped = true
		stop()
	}
}

// Snapshot is the buffer's text the node's version of the document was,
// false when it is not one of those kept.
func (d *Doc) Snapshot(node int64) (editor.Snapshot, bool) {
	d.Rev.Get()
	for _, v := range d.versions {
		if v.node == node {
			return v.snap, true
		}
	}
	return editor.Snapshot{}, false
}

// Place is the text of the buffer's diagnostics are about: the one of the
// version they name, else the buffer's now if it hashes as theirs; false
// for none, as diagnostics of a text another client holds. A binding
// calling it follows the versions learned.
func (d *Doc) Place(dd *nodev1.DocumentDiagnostics) (editor.Snapshot, bool) {
	if dd.GetVersion() != 0 {
		if snap, ok := d.Snapshot(dd.GetVersion()); ok {
			return snap, true
		}
	}
	snap := d.buf.Snapshot()
	return snap, Sha(textOf(snap)) == dd.GetSha256()
}

// ProblemText retrieves an older diagnostic's text while the document
// still holds the corresponding snapshot.
func (sp *Space) ProblemText(p Problem) (string, bool) {
	for _, d := range sp.docs {
		if d.path == p.Path {
			if snap, ok := d.Snapshot(p.Version); ok {
				return textOf(snap), true
			}
		}
	}
	return "", false
}

// textOf is a text with each line's own ending, as it is written.
func textOf(snap editor.Snapshot) string {
	var sb strings.Builder
	snap.WriteTo(&sb)
	return sb.String()
}

// Sha is the lowercase hex SHA-256 of a text, as the node hashes them.
func Sha(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// edit is what changed from old to new: the part between what they start
// and end with alike, on whole characters.
func edit(old, new string) *nodev1.TextEdit {
	pre := 0
	for pre < len(old) && pre < len(new) && old[pre] == new[pre] {
		pre++
	}
	for pre > 0 && pre < len(old) && !utf8.RuneStart(old[pre]) {
		pre--
	}
	suf := 0
	for suf < len(old)-pre && suf < len(new)-pre && old[len(old)-1-suf] == new[len(new)-1-suf] {
		suf++
	}
	for suf > 0 && !utf8.RuneStart(old[len(old)-suf]) {
		suf--
	}
	return &nodev1.TextEdit{Range: &nodev1.Range{Start: PositionOf(old, pre), End: PositionOf(old, len(old)-suf)}, Text: new[pre : len(new)-suf]}
}

// PositionOf is the position of a byte offset of a text, in UTF-8 bytes.
func PositionOf(text string, off int) *nodev1.Position {
	line := strings.Count(text[:off], "\n")
	return &nodev1.Position{Line: int32(line), Character: int32(off - strings.LastIndexByte(text[:off], '\n') - 1)}
}

// Status is the state of the document's server, nil while it has none; a
// binding calling it follows it.
func (d *Doc) Status() *nodev1.LanguageServerStatus {
	if server := d.Server.Get(); server != "" {
		return d.sp.Status(server)
	}
	return nil
}

// Space is the session of the document's workspace.
func (d *Doc) Space() *Space { return d.sp }
