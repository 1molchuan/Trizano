// Package editor is the code editor of the files pane and the IDE, over
// MyGo's ui/editor: the web client's components/editor (EditorView,
// models.ts, bridge.ts and the rest), which the panes call instead of the
// editor itself.
//
// Three things make it, as on the web: View shows one file (EditorTab), the
// pool of open files outlives the views (Host, For: editorModels), and the
// handle of the editor shown last lets the IDE's chrome act on it (Active:
// activeEditor).
//
// A file shows in one of four modes (Mode): the plain editor; the review, the
// file against its baseline inline, each change with its actions under it
// and a bar of the review's at the foot; a file the review adds, all of it
// one change; and the diff against the disk in a conflict.
package editor

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode/utf16"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/snippets"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Past these a text is shown without highlighting or wrapping, as the web's
// LARGE_TEXT_LENGTH and MAX_LINE_LENGTH (in UTF-16 units, as JavaScript
// counts).
const (
	largeText = 256 * 1024
	longLine  = 4000
)

// foldLimit is how many changes the review folds the lines between, as
// FOLD_HUNK_LIMIT.
const foldLimit = 50

// Tab is a view of a file and what it tells (EditorTabProps). The fields
// that are functions are followed as they change; the others make the view,
// which is made anew for another file.
type Tab struct {
	Node string
	// Workspace is the workspace's resource name, as FileService takes it;
	// WsKey tells the workspaces of every node apart.
	Workspace, WsKey string
	// Path is relative to the workspace's directory.
	Path string
	// Line is a line to reveal, from 1, and a nonce that changes as the same
	// line is asked for again; Line 0 asks for none.
	Line func() Reveal
	// RevealHunk counts the asks to show the review's first change, as
	// following the agent to a file without a line.
	RevealHunk func() int
	// Reviewing says the file awaits review; ReviewRev is the review's rev,
	// as it changes the file is read again.
	Reviewing func() bool
	ReviewRev func() uint64
	// HasNextReviewFile says another file awaits review, which the review's
	// bar then offers (OnNextReviewFile).
	HasNextReviewFile func() bool
	// Fallback shows instead of the editor what it does not edit: a binary
	// file, an image, a video, a sound or a PDF, and a file longer than
	// ReadFile returns, read only (Large).
	Fallback func(large bool)
	// OnQuote takes lines picked to quote, by mod+L or the button over a
	// selection.
	OnQuote func(Quote)
	// OnNextReviewFile opens the next file awaiting review.
	OnNextReviewFile func()
	// OnRejectWithReason takes a change "拒绝并说明原因" rejected, to quote;
	// nil offers no such item.
	OnRejectWithReason func(RejectedHunk)
	// OnUserEdit is called as the user types in the file.
	OnUserEdit func()
	// OnClose closes the tab, as Vim's :q does; it asks about unsaved edits as
	// closing it otherwise does.
	OnClose func()
	// OnCursor gets the caret's line and column, from 1, as the editor shows
	// and as the caret moves.
	OnCursor func(line, column int)
	// OnCopyPath copies the file's path, from the workspace's directory or
	// whole, and OnReveal shows the file in the tree; the editor's context
	// menu offers both, and neither when OnCopyPath is nil.
	OnCopyPath func(relative bool)
	OnReveal   func()
}

// Reveal is a line to reveal and the nonce of the ask; Col and End, when End
// is not 0, are the byte columns of the text on the line to select.
type Reveal struct{ Line, Nonce, Col, End int }

// Quote is lines picked to quote, from 1, both included.
type Quote struct {
	Path               string
	StartLine, EndLine int
	Text               string
}

// RejectedHunk is a change rejected to tell the agent why: the lines it
// had, from 1, both included, the baseline's lines put back (empty for an
// addition) and the agent's taken away (empty for a deletion).
type RejectedHunk struct {
	Path               string
	StartLine, EndLine int
	Original, Modified string
}

// status is how far loading the file got.
type status uint8

const (
	loading status = iota
	ready
	largeFile
	fallback
	failed
)

// view is one view of a file.
type view struct {
	m     *state.App
	act   state.Actions
	c     *ui.Context
	tab   Tab
	p     *Models
	set   *settings.Settings
	scope state.Scope
	key   string

	status  *ui.Signal[status]
	err     error
	disk    *ui.Signal[bool] // viewing the diff against the disk
	busy    *ui.Signal[bool]
	finding *ui.Signal[bool] // the find bar shows
	cursor  *ui.Signal[editor.Pos]
	opts    *ui.Signal[int] // counts the changes of indentation and language
	cancel  func()
	reveals int // the RevealHunk taken
	// pendingHunk asks the review to show its first change once it has one.
	pendingHunk bool

	// ends is the end of the caret's line of the plain editor shown, and
	// blameDetail the hover of its commit, nil without blame; lang is its
	// language service, nil for none; snips is the snippets it offers.
	ends        *lineEnds
	blameDetail func(line int) string
	lang        *session
	snips       *snippetSource
}

// View shows a file of a workspace: read from the node, or from the pool
// that kept it, in the editor or in the review. Host must have made the
// window's pool.
func View(m *state.App, act state.Actions, tab Tab) ui.Element {
	v := &view{
		m: m, act: act, c: ui.Current(), tab: tab, p: For(m), set: settings.Use(), scope: act.Scope(),
		key: modelKey(tab.WsKey, tab.Path), status: ui.NewSignal(loading), disk: ui.NewSignal(false),
		busy: ui.NewSignal(false), finding: ui.NewSignal(false), cursor: ui.NewSignal(editor.Pos{}), opts: ui.NewSignal(0), cancel: func() {},
	}
	if e := v.p.get(tab.WsKey, tab.Path); e != nil && (!ui.Untrack(tab.Reviewing) || e.Base != nil) {
		v.status = ui.NewSignal(ready)
	}
	v.reveals = ui.Untrack(tab.RevealHunk)
	v.pendingHunk = v.reveals > 0 && !v.entryOrNil().viewSet()

	// The file is read again as the review or its rev changes, and as it is
	// found changed on disk; what is not saved stays. Shown again, a file
	// already open is read only if the node says it changed.
	disk := func() int { return 0 }
	if !settings.IsDocument(tab.Path) {
		disk = v.p.Shown(tab.Node, tab.Workspace, tab.WsKey, tab.Path, func() string {
			if e := v.entryOrNil(); e != nil {
				return e.Sha
			}
			return ""
		})
	}
	type ask struct {
		reviewing bool
		rev       uint64
		disk      int
	}
	first := true
	ui.Watch(func() ask { return ask{tab.Reviewing(), tab.ReviewRev(), disk()} }, func(a, _ ask) {
		v.load(a.reviewing, first)
		first = false
	})
	// The baseline goes as the review ends and with the view.
	ui.Watch(tab.Reviewing, func(on, _ bool) {
		if !on {
			v.dropBase()
		}
	})
	ui.OnCleanup(v.dropBase)
	// The diff against the disk closes as the conflict ends.
	ui.Watch(func() bool {
		v.p.rev.Get()
		e := v.entryOrNil()
		return e == nil || e.Conflict == NoConflict
	}, func(none, _ bool) {
		if none {
			v.disk.Set(false)
		}
	})

	return ui.Column().Style(host).Children(func() {
		ui.DynamicOn(v.status.Get, func(st status) {
			switch st {
			case loading:
				ui.Column().Style(skeleton).Children(func() {
					for _, w := range []float32{60, 80, 40} {
						ui.Box().Style(bone, s.Width(s.Percent(w)))
					}
				})
			case largeFile, fallback:
				tab.Fallback(st == largeFile)
			case failed:
				msg := toast.Message(v.err)
				if connect.CodeOf(v.err) == connect.CodeNotFound {
					msg = "文件不存在或已被删除。"
				}
				ui.Column().Style(empty).Children(func() {
					icon.Of(icon.FileQuestionMark, 24).Style(s.Opacity(0.6))
					ui.Text(msg).Style(s.TextAlign(s.Center))
				})
			case ready:
				v.ready()
			}
		})
	})
}

// entryOrNil is the file's entry in the pool, nil while it is not open.
func (v *view) entryOrNil() *Entry { return v.p.entries[v.key] }

// viewSet reports whether a view left the file somewhere to take up.
func (e *Entry) viewSet() bool { return e != nil && e.view.set }

// fileData is what the node says of a file, read or reviewed.
type fileData struct {
	binary, truncated   bool
	lossy               bool
	mime, text, sha     string
	encoding            string
	baseText, baseSha   string
	baseExists, reviews bool
}

// load reads the file, or the review's pair, and puts what it read in the
// pool: a clean buffer takes the disk's text, keeping its view; one with
// unsaved edits goes into a conflict if the file changed under it; a file
// gone is DiskDeleted. With verify, a file the pool holds is read only if
// StatFiles says it changed, which also has its workspace's git status and
// folders fetched again. Only the last load counts.
func (v *view) load(reviewing, verify bool) {
	t := v.tab
	e := v.p.get(t.WsKey, t.Path)
	already := e != nil && (!reviewing || e.Base != nil)
	verify = verify && already && !reviewing && e.Sha != ""
	if already {
		v.status.Set(ready)
	} else if v.status.Peek() != largeFile {
		v.status.Set(loading)
	}
	v.cancel()
	switch t.Path {
	case settings.IDEJSONPath:
		v.take(fileData{mime: "application/json", text: v.set.IDEJSON()})
		return
	case settings.SnippetsPath:
		v.take(fileData{mime: "application/json", text: cmp.Or(v.set.UserSnippets(), snippets.Example)})
		return
	}
	var d fileData
	pickedEncoding, sha := "", ""
	if e != nil && e.picked {
		pickedEncoding = e.Encoding
	}
	if verify {
		sha = e.Sha
	}
	// What StatFiles said: a node without it has the file read.
	same, changed, gone := false, false, false
	v.cancel = v.scope.Do(func(ctx context.Context) error {
		if verify {
			res, err := v.act.Node(t.Node).Files.StatFiles(ctx, &nodev1.StatFilesRequest{Workspace: t.Workspace, Files: []*nodev1.FileStamp{{Path: t.Path, Sha256: sha}}})
			switch st := res.GetFiles(); {
			case connect.CodeOf(err) == connect.CodeUnimplemented:
			case err != nil:
				return err
			case !st[0].GetExists():
				changed, gone = true, true
				return nil
			case st[0].GetSha256() == sha:
				same = true
				return nil
			default:
				changed = true
			}
		}
		if reviewing {
			res, err := v.act.Node(t.Node).Review.GetReviewFile(ctx, &nodev1.GetReviewFileRequest{Workspace: t.Workspace, Path: t.Path})
			d = fileData{binary: res.GetBinary(), truncated: res.GetTruncated(), text: res.GetText(), sha: res.GetSha256(),
				baseText: res.GetBaseText(), baseSha: res.GetBaseSha256(), baseExists: res.GetBaseExists(), reviews: true}
			return err
		}
		res, err := v.act.Node(t.Node).Files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: t.Workspace, Path: t.Path, Encoding: pickedEncoding})
		d = fileData{binary: res.GetBinary(), truncated: res.GetTruncated(), mime: res.GetMimeType(), text: res.GetText(), sha: res.GetSha256(),
			encoding: res.GetEncoding(), lossy: res.GetLossy()}
		return err
	}, func(err error) {
		if changed {
			v.p.diskChanged(t.Node, t.Workspace, t.WsKey, true)
		}
		switch {
		case gone || already && connect.CodeOf(err) == connect.CodeNotFound:
			e.Conflict, e.DiskText, e.DiskSha = DiskDeleted, nil, ""
			v.disk.Set(false)
			v.p.emit()
		case already && err != nil:
			toast.Show(v.c, toast.Toast{Title: "刷新文件失败", Description: toast.Message(err), Tone: toast.Error})
		case err != nil:
			v.err = err
			v.status.Set(failed)
		case !same:
			v.take(d)
		}
	})
}

// take puts what load read in the pool.
func (v *view) take(d fileData) {
	t := v.tab
	if d.binary || !d.reviews && media(d.mime) {
		v.p.Close(t.WsKey, t.Path)
		v.status.Set(fallback)
		return
	}
	if d.truncated {
		v.p.Close(t.WsKey, t.Path)
		v.status.Set(largeFile)
		return
	}
	large := isLarge(d.text) || d.reviews && isLarge(d.baseText)
	e := v.p.get(t.WsKey, t.Path)
	if e == nil {
		e = &Entry{Node: t.Node, Workspace: t.Workspace, WsKey: t.WsKey, Path: t.Path, Buffer: editor.NewBuffer(d.text), Sha: d.sha, Disk: d.text,
			Encoding: d.encoding, Lossy: d.lossy, detected: editor.DetectIndent(d.text)}
		v.newFile(e)
		v.p.register(e)
	} else if !e.dirty {
		if d.text != textOf(e.Buffer) || d.sha != e.Sha || e.Conflict == DiskDeleted {
			v.p.sync(e, d.text, d.sha)
		}
		// The review's file has no encoding to tell.
		if !d.reviews {
			e.Encoding, e.Lossy = d.encoding, d.lossy
		}
	} else if d.sha != e.Sha {
		e.DiskEncoding, e.DiskLossy = d.encoding, d.lossy
		v.p.conflict(e, DiskChanged, &d.text, d.sha)
	} else if e.Conflict == DiskDeleted {
		// Back as it was, as a branch switched back brings it.
		v.p.conflict(e, NoConflict, nil, "")
	}
	if d.reviews {
		if e.Base == nil {
			e.Base = editor.NewBuffer(d.baseText)
		} else if textOf(e.Base) != d.baseText {
			e.Base.Reset(d.baseText)
		}
		e.BaseExists, e.BaseSha = d.baseExists, d.baseSha
	}
	e.large = large
	v.applyLanguage(e)
	v.p.check(e)
	v.p.emit()
	v.status.Set(ready)
}

// dropBase lets the review's baseline go.
func (v *view) dropBase() {
	if e := v.entryOrNil(); e != nil && e.Base != nil {
		e.Base, e.BaseExists, e.BaseSha = nil, false, ""
		v.p.emit()
	}
}

// media is a type the files pane previews rather than edits.
func media(mime string) bool {
	return strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "video/") || strings.HasPrefix(mime, "audio/") || mime == "application/pdf"
}

// isLarge reports whether a text is past the thresholds of highlighting and
// wrapping, counted in UTF-16 units.
func isLarge(text string) bool {
	n, line := 0, 0
	for _, r := range text {
		w := utf16.RuneLen(r)
		n, line = n+w, line+w
		if r == '\n' {
			line = 0
		}
		if n > largeText || line > longLine {
			return true
		}
	}
	return false
}

// languageOf is the language the file shows in: the one picked, else plain
// text for a large file, else the one its path or shebang says, as far as
// the web or MyGo knows it.
func (e *Entry) languageOf() string {
	switch {
	case e.language != "":
		return e.language
	case e.large:
		return "plaintext"
	}
	id := Detect(e.Path, e.Buffer.Line(0))
	if !slices.ContainsFunc(Languages, func(l Language) bool { return l.ID == canonical(id) }) && syntaxOf(id) == nil {
		return "plaintext"
	}
	return id
}

// applyLanguage highlights the buffers as the file's language.
func (v *view) applyLanguage(e *Entry) {
	l := syntaxOf(e.languageOf())
	e.Buffer.SetLanguage(l)
	if e.Base != nil {
		e.Base.SetLanguage(l)
	}
}

// indentationOf is the file's indentation: the one picked, else what the
// text showed (unless the settings ask not to look), else the settings, as
// Monaco detects it before the defaults.
func (v *view) indentationOf(e *Entry) indentation {
	v.opts.Get()
	switch {
	case e.indent != nil:
		return *e.indent
	case !v.set.EditorDetectIndent.Get():
	case e.detected.Style == editor.IndentSpaces:
		return indentation{e.detected.Width, true}
	case e.detected.Style == editor.IndentTabs:
		return indentation{v.set.EditorTabSize.Get(), false}
	}
	return indentation{v.set.EditorTabSize.Get(), v.set.EditorInsertSpaces.Get()}
}

// look is what the settings and the theme make of the editor's options.
type look struct {
	font   editor.Font
	line   float32
	wrap   bool
	indent indentation
	theme  *editor.Theme
	bar    editor.ScrollbarStyle
}

// lookOf follows the settings and the palette.
func (v *view) lookOf(e *Entry) func() look {
	plain := ui.NewMemo(func() bool {
		v.opts.Get()
		v.p.rev.Get()
		return e.languageOf() == "plaintext"
	})
	brackets := ui.NewMemo(func() bool {
		v.opts.Get()
		v.p.rev.Get()
		return hasBrackets(syntaxOf(e.languageOf()))
	})
	colorsOf := ui.NewMemo(func() *editor.Theme {
		vs, dark := vars()
		return colors(vs, dark, plain.Get(), brackets.Get())
	})
	barOf := ui.NewMemo(func() editor.ScrollbarStyle { v, _ := vars(); return scrollbar(v) })
	return func() look {
		size := float32(v.set.CodeFontSize.Get())
		// Monaco's line height: its golden ratio of the size, rounded.
		ratio := float32(1.35)
		if strings.HasPrefix(keys.Label("mod+a"), "⌘") {
			ratio = 1.5
		}
		line := float32(int(size*ratio+0.5)) / size
		v.p.rev.Get()
		return look{
			font: editor.Font{Family: theme.Current().CodeFont.Get(), Size: size}, line: line,
			wrap: v.set.CodeWrap.Get() && !e.large, indent: v.indentationOf(e), theme: colorsOf.Get(), bar: barOf.Get(),
		}
	}
}

// column16 is the column, from 1, of a byte column of a line, in UTF-16
// units.
func column16(line string, col int) int {
	n := 1
	for _, r := range line[:col] {
		n += utf16.RuneLen(r)
	}
	return n
}

// byteColumn is the byte column of a column from 1 in UTF-16 units, as far
// as the line has it.
func byteColumn(line string, col int) int {
	n := 1
	for i, r := range line {
		if n >= col {
			return i
		}
		n += utf16.RuneLen(r)
	}
	return len(line)
}
