package editor

import (
	"context"
	"errors"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The plain editor's part of the language service (package lsp): the file's
// document in its workspace's session, which the pool's entry keeps; the
// problems the servers find, underlined, in the hover and the scroll bar,
// and the worst of the caret's line at its end; what a word is (hover.go),
// where it is defined (definition.go) and how it goes on (complete.go).

// rankProblems puts the problems of the caret's line before its blame.
const rankProblems = 5

// session is the language service of the file a plain editor shows.
type session struct {
	v   *view
	e   *Entry
	st  *editor.State
	sp  *lsp.Space
	doc *lsp.Doc
	// stopHover, stopDefinition and stopComplete drop the answers of the
	// last questions; list is the completions shown of the server's, nil for
	// the words'.
	stopHover, stopDefinition, stopComplete func()
	list                                    *shownList
	// extra are the diagnostics of the caret's line its end's hover shows
	// besides those where it rests; said is what the server says of the
	// word the hover is of, nil for nothing.
	extra []editor.Diagnostic
	said  *ui.Signal[*nodev1.HoverResponse]
	// menu is the list of completions while it shows, docs whether the
	// documentation of the one chosen shows beside it.
	menu *editor.CompletionMenu
	docs *ui.Signal[bool]
	// focus gives the editor the keyboard.
	focus func()
	// acts are its code actions (codeactions.go), ren its renaming
	// (rename.go), hints its signatures (signature.go).
	acts  *fixes
	ren   *renaming
	hints *hinting
	// inlays are its inlay hints (inlayhints.go).
	inlays *inlaying
}

// errStale is a question about a text the buffer has moved on from, which a
// newer one follows.
var errStale = errors.New("stale")

// language opens the file in its workspace's language session, nil for a
// file no session holds: the settings document, a file outside the
// workspace, or one too large to highlight.
func (v *view) language(e *Entry, st *editor.State) *session {
	if e.large || settings.IsDocument(e.Path) || strings.HasPrefix(e.Path, "/") || strings.Contains(e.Path, ":") {
		return nil
	}
	ls := &session{v: v, e: e, st: st, sp: lsp.For(v.m, v.act).Of(e.Node, e.Workspace), stopHover: func() {}, stopDefinition: func() {}, stopComplete: func() {}, docs: ui.NewSignal(false),
		said: ui.NewSignalFunc[*nodev1.HoverResponse](nil, nil)}
	ui.Watch(func() bool { return true }, func(bool, bool) {
		if e.doc == nil {
			e.doc = ls.sp.Open(e.Path, e.Buffer)
		}
	})
	ls.doc = e.doc
	ui.OnCleanup(func() {
		ls.stopHover()
		ls.stopDefinition()
		ls.stopComplete()
	})
	return ls
}

// status is the state of the file's server, nil for none; a binding calling
// it follows it.
func (ls *session) status() *nodev1.LanguageServerStatus {
	if server := ls.doc.Server.Get(); server != "" {
		return ls.sp.Status(server)
	}
	return nil
}

// answers says the file's server answers a kind of question, read once.
func (ls *session) answers(kind func(*nodev1.LanguageServerStatus) bool) bool {
	st := ui.Untrack(ls.status)
	return st != nil && kind(st)
}

// failed tells why a question failed: one the person asked for always, one
// asked as the pointer rests or as they type only when it is none of those
// the node gives as it goes or starts (a server that crashed or started
// anew, a text changed since).
func (ls *session) failed(err error, asked bool) {
	switch code := connect.CodeOf(err); {
	case errors.Is(err, errStale), code == connect.CodeCanceled:
	case asked && code == connect.CodeUnimplemented:
		toast.Show(ls.v.c, toast.Toast{Title: "这台机器的节点版本过旧，升级节点后可用", Tone: toast.Error})
	case asked:
		toastError(ls.v.c, "语言服务没有回答", err)
	case code == connect.CodeAborted, code == connect.CodeUnavailable, code == connect.CodeFailedPrecondition, code == connect.CodeDeadlineExceeded:
	default:
		ls.v.m.Report(err)
	}
}

// ask asks the file's server, in the view's scope, about the buffer's text
// as it is now (version): call gets the document, the node's version and
// the text, which is false when the buffer moved on from version.
func (ls *session) ask(version uint64, call func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) error, done func(error)) func() {
	return ls.doc.Ask(ls.v.scope, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) error {
		if snap.Version() != version {
			return errStale
		}
		return call(ctx, doc, node, snap)
	}, done)
}

// mount hooks the session up to its editor: the problems, going to
// definitions where the server finds them and the window goes to places.
func (ls *session) mount() {
	ls.diagnostics(ls.v.ends)
	ls.codeActions()
	ls.renames()
	ls.signatures()
	ls.inlayHints()
	st := ls.st
	ui.Watch(func() bool {
		s := ls.status()
		return s != nil && s.GetDefinition() && navigationOf(ls.v.c) != nil
	}, func(on, _ bool) {
		st.OnDefinition = nil
		if on {
			st.OnDefinition = ls.definitions
		}
		st.Refresh()
	})
}

// contextMenu adds the language service's items to the editor's own, after
// its "转到定义": the places of the symbol at the caret, renaming it, its
// hover, and the completions.
func contextMenu(st *editor.State, ls *session) {
	st.ContextMenu = func(m *ui.Menu) {
		if ls != nil {
			ls.placeItems(m)
		}
		if ls != nil && ls.answers(func(s *nodev1.LanguageServerStatus) bool { return s.GetHover() }) {
			m.Item("显示悬停").OnClick(func() { st.Run(editor.ShowHover) })
		}
		it := m.Item("触发补全").OnClick(func() { st.Run(editor.ShowCompletions) })
		if mods, key, ok := keys.Stroke("editor.showCompletions"); ok {
			it.Shortcut(mods, key)
		}
	}
}

// positionAt is where an offset of a text is, as the node counts.
func positionAt(snap editor.Snapshot, off int) *nodev1.Position {
	p := snap.Pos(off)
	return &nodev1.Position{Line: int32(p.Line), Character: int32(p.Col)}
}

// offsetOf is the offset of a position of the node's in a text.
func offsetOf(snap editor.Snapshot, p *nodev1.Position) int {
	return snap.Offset(editor.Pos{Line: int(p.GetLine()), Col: int(p.GetCharacter())})
}

// severities are how the editor shows the servers' severities; one given
// none shows as an error.
var severities = map[nodev1.DiagnosticSeverity]editor.Severity{
	nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_WARNING:     editor.SeverityWarning,
	nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_INFORMATION: editor.SeverityInfo,
	nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_HINT:        editor.SeverityHint,
}

// SourceOf is where a diagnostic comes from, as "compiler(UndeclaredName)".
func SourceOf(d *nodev1.Diagnostic) string {
	if d.GetCode() != "" {
		return d.GetSource() + "(" + d.GetCode() + ")"
	}
	return d.GetSource()
}

// diagnostics shows what the servers say of the file: those of a version the
// buffer has moved on from where that version had them, moved with the edits
// since; those of no version known only on the text they hash as.
func (ls *session) diagnostics(ends *lineEnds) {
	st := ls.st
	ui.Effect(func() {
		sets := ls.sp.DiagnosticsOf(ls.e.Path)
		ls.doc.Rev.Get()
		ui.Untrack(func() struct{} {
			var all []editor.Diagnostic
			for _, set := range sets {
				snap, ok := ls.doc.Place(set)
				if !ok {
					continue
				}
				ds := make([]editor.Diagnostic, len(set.GetItems()))
				for i, d := range set.GetItems() {
					ds[i] = editor.Diagnostic{Start: offsetOf(snap, d.GetRange().GetStart()), End: offsetOf(snap, d.GetRange().GetEnd()),
						Severity: severities[d.GetSeverity()], Message: d.GetMessage(), Source: SourceOf(d)}
				}
				// Each set moves from its own version; those the buffer no
				// longer has the edits since are left out.
				st.SetDiagnostics(st.Buffer.Version(), nil)
				st.SetDiagnostics(snap.Version(), ds)
				all = append(all, st.Diagnostics()...)
			}
			st.SetDiagnostics(st.Buffer.Version(), all)
			ends.refresh()
			return struct{}{}
		})
	})
	ends.add(rankProblems, ls.worstOf)
	ui.Watch(func() int { return st.CursorPos().Line }, func(int, int) { ends.refresh() })
	// A hover asked for at the caret is of no use once it moved.
	ui.Watch(st.Selection, func(editor.Selection, editor.Selection) { ls.stopHover() })
}

// lineDiagnostics are the diagnostics shown on a line, worst first.
func (ls *session) lineDiagnostics(line int) []editor.Diagnostic {
	var out []editor.Diagnostic
	for _, d := range ls.st.Diagnostics() {
		if ls.e.Buffer.Pos(d.Start).Line == line {
			out = append(out, d)
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Severity < out[j-1].Severity; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// worstOf is the first line of the worst problem of a line, for its end.
func (ls *session) worstOf(line int) string {
	ds := ls.lineDiagnostics(line)
	if len(ds) == 0 {
		return ""
	}
	first, _, _ := strings.Cut(ds[0].Message, "\n")
	return first
}
