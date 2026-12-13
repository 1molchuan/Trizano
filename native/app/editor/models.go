package editor

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/snippets"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// maxModels is how many files the pool keeps, as the web's
// DEFAULT_MAX_MODELS: past it the one used longest ago with nothing unsaved
// goes as another comes.
const maxModels = 32

// scriptsFile is the workspace's scripts, which saving loads again.
const scriptsFile = ".trizano/scripts.json"

// Conflict is how the buffer and the file on disk disagree.
type Conflict uint8

const (
	NoConflict Conflict = iota
	// DiskChanged: the file changed on disk under unsaved edits.
	DiskChanged
	// SaveConflict: a save found the file changed since it was read.
	SaveConflict
	// DiskDeleted: the file is gone from disk; saving makes it again.
	DiskDeleted
)

// Hooks are what saving asks of other parts of the window.
type Hooks struct {
	// ReloadScripts loads a workspace's scripts again, as saving its
	// .trizano/scripts.json asks (reloadWorkspaceScripts).
	ReloadScripts func(node, workspace string)
	// Dirty tells, as it turns, whether any file has unsaved edits, for the
	// desktop's shell to ask before it closes (desktopSetDirty).
	Dirty func(bool)
}

// Entry is one open file: its buffer, which outlives the views showing it,
// with its undo history, its unsaved edits and its conflict. It belongs to
// the main thread.
type Entry struct {
	Node, Workspace, WsKey, Path string
	Buffer                       *editor.Buffer
	// Base is the review's baseline while a view reviews the file, nil
	// otherwise; BaseExists is false for a file the review adds.
	Base       *editor.Buffer
	BaseExists bool
	BaseSha    string
	// Sha is the SHA-256 of the file as last read or written, and Disk its
	// text.
	Sha  string
	Disk string
	// Conflict, and the disk's text and its SHA-256 once read for it.
	Conflict Conflict
	DiskText *string
	DiskSha  string

	// Encoding is the encoding the file is in, as ReadFile names it, "" for
	// a file not read from the node, such as the settings document; Lossy
	// says bytes of it were not valid in it and are replacement characters
	// in the buffer, which saving loses.
	Encoding string
	Lossy    bool
	// DiskEncoding and DiskLossy are those of DiskText.
	DiskEncoding string
	DiskLossy    bool

	// SaveError is why the settings document was not saved, "" when it was;
	// Notice is what is wrong with a snippet file, which saving does not stop.
	SaveError, Notice string

	dirty bool
	// edits wakes quote bindings even while the file stays dirty.
	edits *ui.Signal[uint64]
	// quiet is the buffer's version after the last edit a view made itself,
	// which is not the user's typing.
	quiet uint64
	// written is what a save wrote while the buffer went on changing: the
	// buffer is clean again once it holds that text, and MarkSaved, which
	// marks the text as it is now, could not say so.
	written *string
	// picked says the user chose the encoding, which saves and reads then
	// name; until then the node is left to keep the one the file has.
	picked bool
	// large turns highlighting and wrapping off.
	large bool
	// language is the language picked for the file, "" while detected.
	language string
	// detected is the indentation the text showed as it loaded, and indent
	// the one picked for the file, nil while it follows that and the
	// settings.
	detected editor.Indentation
	indent   *indentation
	cursor   int
	view     viewState
	// marks is what the file's git is, once a plain editor looked.
	marks *fileGit
	used  int
	// doc is the file in its workspace's language session, once a plain
	// editor opened it; trailing is what shows at the end of its caret's
	// line.
	doc      *lsp.Doc
	trailing string
}

// indentation is the size of a tab and whether indenting inserts spaces.
type indentation struct {
	tabSize int
	spaces  bool
}

// viewState is where a view left the file, which the next view of it takes
// up: its selections, scroll and folds.
type viewState struct {
	sels  []editor.Selection
	y     float64
	folds []int
	set   bool
}

// Models are a window's open files, which outlive the views showing them,
// as the web's editorModels. Make them with Host; get them with For.
type Models struct {
	m       *state.App
	act     state.Actions
	scope   state.Scope
	hooks   Hooks
	entries map[string]*Entry
	tick    int
	// rev counts the changes of what views read of the pool, which they
	// follow: dirty, conflict, the disk's text.
	rev     *ui.Signal[int]
	onSaved []*func(wsKey, path string)
	// anyDirty is what Hooks.Dirty was last told.
	anyDirty bool
	// fmt is the window's formatting (format.go).
	fmt *formatHost
	// shown are the files views show, by modelKey; onDisk are told of the
	// workspaces a check found changed (disk.go); git is the window's git
	// state, fetched again then.
	shown  map[string]*showing
	onDisk []*func(wsKey string)
	git    *git.Git
	// checking are the workspaces a check asks about now, by wsKey.
	checking map[string]bool
}

var (
	poolsMu sync.Mutex
	pools   = map[*state.App]*Models{}
)

// Host makes the pool of the window's model, with what saving asks of the
// window. Call it once, in the window's view: saves run in its scope, so
// that one ends though the view that asked for it went.
func Host(m *state.App, act state.Actions, hooks Hooks) *Models {
	poolsMu.Lock()
	defer poolsMu.Unlock()
	p := &Models{m: m, act: act, scope: act.Scope(), hooks: hooks, entries: map[string]*Entry{}, rev: ui.NewSignal(0),
		shown: map[string]*showing{}, git: git.For(m, act), checking: map[string]bool{}}
	pools[m] = p
	p.hostFormat()
	p.followWindow(ui.Current())
	// A check asked of a hub before the model reset tells nothing.
	ui.Watch(m.Epoch.Get, func(int, int) { clear(p.checking) })
	ui.OnCleanup(func() {
		poolsMu.Lock()
		defer poolsMu.Unlock()
		delete(pools, m)
	})
	return p
}

// For returns the pool Host made for the window's model.
func For(m *state.App) *Models {
	poolsMu.Lock()
	defer poolsMu.Unlock()
	return pools[m]
}

// Len is how many files the pool holds.
func (p *Models) Len() int { return len(p.entries) }

// Close drops a file's buffer, and what was not saved of it, from every
// window's pool: for the panes, as no tab holds the file any more.
func Close(wsKey, path string) {
	poolsMu.Lock()
	ps := slices.Collect(maps.Values(pools))
	poolsMu.Unlock()
	for _, p := range ps {
		p.Close(wsKey, path)
	}
}

// modelKey names an open file; the settings document is one buffer for every
// workspace (modelKey).
func modelKey(wsKey, path string) string {
	if settings.IsDocument(path) {
		return path
	}
	return wsKey + "\x00" + path
}

// get returns an open file, marking it used now.
func (p *Models) get(wsKey, path string) *Entry {
	e := p.entries[modelKey(wsKey, path)]
	if e != nil {
		p.tick++
		e.used = p.tick
	}
	return e
}

// register opens a file read from the node, letting the clean file used
// longest ago go if the pool is full.
func (p *Models) register(e *Entry) *Entry {
	if len(p.entries) >= maxModels {
		var oldest *Entry
		for _, o := range p.entries {
			if !o.dirty && (oldest == nil || o.used < oldest.used) {
				oldest = o
			}
		}
		if oldest != nil {
			delete(p.entries, modelKey(oldest.WsKey, oldest.Path))
			oldest.closeDoc()
		}
	}
	p.tick++
	e.used = p.tick
	e.edits = ui.NewSignal(e.Buffer.Version())
	p.entries[modelKey(e.WsKey, e.Path)] = e
	p.emit()
	return e
}

// emit wakes the views following the pool, and tells the shell as the pool
// turns dirty or clean.
func (p *Models) emit() {
	p.rev.Set(p.rev.Peek() + 1)
	any := false
	for _, e := range p.entries {
		any = any || e.dirty
	}
	if any != p.anyDirty {
		p.anyDirty = any
		p.hooks.Dirty(any)
	}
}

// textOf is a buffer's text with each line's own ending, as it is written.
func textOf(b *editor.Buffer) string {
	var sb strings.Builder
	b.WriteTo(&sb)
	return sb.String()
}

// refresh works out again whether the file has unsaved edits: its text is
// not the one saved last. Undoing back to that text makes it clean, as does
// typing it again.
func (p *Models) refresh(e *Entry) {
	dirty := e.Buffer.Modified()
	if e.written != nil {
		dirty = textOf(e.Buffer) != *e.written
		if !dirty {
			e.Buffer.MarkSaved()
			e.written = nil
		}
	}
	if dirty != e.dirty {
		e.dirty = dirty
		p.emit()
	}
}

// Dirty reports whether the file has unsaved edits (useDirty): a binding
// reading it follows them.
func (p *Models) Dirty(wsKey, path string) bool {
	p.rev.Get()
	e := p.entries[modelKey(wsKey, path)]
	return e != nil && e.dirty
}

// DirtyText is the unsaved text of the file, and false when it has none or is
// not open.
func (p *Models) DirtyText(wsKey, path string) (string, bool) {
	e := p.entries[modelKey(wsKey, path)]
	if e == nil || !e.dirty {
		return "", false
	}
	return textOf(e.Buffer), true
}

// Text is the file's text as its buffer holds it, with each line's own
// ending, and false when it is not open.
func (p *Models) Text(wsKey, path string) (string, bool) {
	e := p.entries[modelKey(wsKey, path)]
	if e == nil {
		return "", false
	}
	return textOf(e.Buffer), true
}

// DirtyPaths are the workspace's files with unsaved edits.
func (p *Models) DirtyPaths(wsKey string) []string {
	var out []string
	for _, e := range p.entries {
		if (e.WsKey == wsKey || settings.IsDocument(e.Path)) && e.dirty {
			out = append(out, e.Path)
		}
	}
	slices.Sort(out)
	return out
}

// CursorLine is the line, from 1, the file's caret is on, 0 when it is not
// open.
func (p *Models) CursorLine(wsKey, path string) int {
	if e := p.entries[modelKey(wsKey, path)]; e != nil {
		return e.cursor
	}
	return 0
}

// OnSaved calls fn after every file saved, until stop is called.
func (p *Models) OnSaved(fn func(wsKey, path string)) (stop func()) {
	f := &fn
	p.onSaved = append(p.onSaved, f)
	return func() {
		p.onSaved = slices.DeleteFunc(slices.Clone(p.onSaved), func(x *func(string, string)) bool { return x == f })
	}
}

// Close drops the file's buffer and what was not saved of it.
func (p *Models) Close(wsKey, path string) {
	if e, ok := p.entries[modelKey(wsKey, path)]; ok {
		delete(p.entries, modelKey(wsKey, path))
		e.closeDoc()
		p.emit()
	}
}

// Save writes an open file to the node; done gets the error WriteFile answered
// with, but for a FailedPrecondition, which puts the file in a save
// conflict. Edits made while it saves stay unsaved.
func (p *Models) Save(wsKey, path string, done func(error)) {
	e := p.entries[modelKey(wsKey, path)]
	p.save(e, false, e.sentEncoding(), done)
}

// SaveAs writes an open file in an encoding, which is then the file's. A
// character it cannot hold is the error done gets, and the file stays as it
// was, unsaved.
func (p *Models) SaveAs(wsKey, path, encoding string, done func(error)) {
	p.save(p.entries[modelKey(wsKey, path)], false, encoding, done)
}

// Reopen reads an open file again as an encoding, which is then the file's,
// its text taking the place of the buffer's, unsaved edits and all.
func (p *Models) Reopen(wsKey, path, encoding string, done func(error)) {
	e := p.entries[modelKey(wsKey, path)]
	var res *nodev1.ReadFileResponse
	p.scope.Do(func(ctx context.Context) (err error) {
		res, err = p.act.Node(e.Node).Files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: e.Workspace, Path: e.Path, Encoding: encoding})
		return err
	}, func(err error) {
		if err == nil {
			p.sync(e, res.GetText(), res.GetSha256())
			e.Encoding, e.Lossy, e.picked = res.GetEncoding(), res.GetLossy(), true
			p.emit()
		}
		done(err)
	})
}

// sentEncoding is the encoding a save names: the user's pick, else none, which
// leaves the file in the one it has.
func (e *Entry) sentEncoding() string {
	if e.picked {
		return e.Encoding
	}
	return ""
}

// write writes the buffer's text to the node (the pool's save, once formatted).
func (p *Models) write(e *Entry, force bool, encoding string, done func(error)) {
	switch e.Path {
	case settings.IDEJSONPath:
		p.saveSettings(e, done)
		return
	case settings.SnippetsPath:
		p.saveSnippets(e, done)
		return
	}
	// A file gone from disk is made again, as a new one.
	text, expected := textOf(e.Buffer), e.Sha
	if force || e.Conflict == DiskDeleted {
		expected = ""
	}
	var res *nodev1.WriteFileResponse
	p.scope.Do(func(ctx context.Context) (err error) {
		res, err = p.act.Node(e.Node).Files.WriteFile(ctx, &nodev1.WriteFileRequest{
			Workspace: e.Workspace, Path: e.Path, Text: text, ExpectedSha256: expected, Force: force, Encoding: encoding,
		})
		return err
	}, func(err error) {
		switch {
		case connect.CodeOf(err) == connect.CodeFailedPrecondition:
			e.Conflict = SaveConflict
			p.emit()
			done(nil)
			return
		case err != nil:
			done(err)
			return
		}
		e.Sha, e.Disk = res.GetSha256(), text
		e.written = &text
		e.Lossy = false
		if encoding != "" {
			e.Encoding, e.picked = encoding, true
		}
		e.Conflict, e.DiskText, e.DiskSha = NoConflict, nil, ""
		p.check(e)
		p.refresh(e)
		p.emit()
		for _, fn := range slices.Clone(p.onSaved) {
			(*fn)(e.WsKey, e.Path)
		}
		if e.Path == scriptsFile {
			p.hooks.ReloadScripts(e.Node, e.Workspace)
		}
		done(nil)
	})
}

// sync puts the disk's text in a clean or reloaded buffer, keeping the
// views' carets and scroll, and ends its conflict (syncFromDisk).
func (p *Models) sync(e *Entry, text, sha string) {
	if textOf(e.Buffer) != text {
		e.Buffer.Reset(text)
	} else {
		e.Buffer.MarkSaved()
	}
	e.Sha, e.Disk, e.written, e.quiet = sha, text, nil, e.Buffer.Version()
	e.Conflict, e.DiskText, e.DiskSha = NoConflict, nil, ""
	e.dirty = false
	p.emit()
}

// conflict puts the file in a conflict, with the disk's text when it was
// read.
func (p *Models) conflict(e *Entry, c Conflict, disk *string, sha string) {
	e.Conflict = c
	if disk != nil || c == NoConflict {
		e.DiskText, e.DiskSha = disk, sha
	}
	p.emit()
}

// saveSettings applies the settings document to the device's settings, which
// is saving it: what is wrong with it is the entry's banner, not an error of
// the save (saveIdeSettingsJson).
func (p *Models) saveSettings(e *Entry, done func(error)) {
	text := textOf(e.Buffer)
	if err := settings.Use().ApplyIDEJSON(text); err != nil {
		e.SaveError = err.Error()
		p.emit()
		done(nil)
		return
	}
	e.SaveError = ""
	e.written = &text
	p.refresh(e)
	p.emit()
	done(nil)
}

// saveSnippets keeps the user's snippets document on this device, which is
// saving it: what is wrong with it shows over the editor, and what in it is
// right is in the snippets at once.
func (p *Models) saveSnippets(e *Entry, done func(error)) {
	text := textOf(e.Buffer)
	settings.Use().SetUserSnippets(text)
	e.written = &text
	p.check(e)
	p.refresh(e)
	p.emit()
	done(nil)
}

// check tells what is wrong with a file that is a snippet file, as the buffer
// holds it now.
func (p *Models) check(e *Entry) {
	if e.Path == settings.SnippetsPath || snippets.Applies(e.Path) {
		e.Notice = snippets.Problems(textOf(e.Buffer), e.Path)
	}
}

// SavePaths saves those of a workspace's files in paths that have unsaved
// edits, and SaveAll every file of the pool that has: done gets, once every
// write ended, the paths still unsaved (a conflict with the disk, or a write
// that failed), sorted, and the first error that was no conflict.
func (p *Models) SavePaths(wsKey string, paths []string, done func(unsaved []string, err error)) {
	var es []*Entry
	for _, path := range paths {
		if e := p.entries[modelKey(wsKey, path)]; e != nil && e.dirty {
			es = append(es, e)
		}
	}
	p.saveEach(es, done)
}

// SaveAll is SavePaths for every file with unsaved edits.
func (p *Models) SaveAll(done func(unsaved []string, err error)) {
	var es []*Entry
	for _, e := range p.entries {
		if e.dirty {
			es = append(es, e)
		}
	}
	p.saveEach(es, done)
}

func (p *Models) saveEach(es []*Entry, done func(unsaved []string, err error)) {
	if len(es) == 0 {
		done(nil, nil)
		return
	}
	pending := len(es)
	var left []string
	var first error
	for _, e := range es {
		p.save(e, false, e.sentEncoding(), func(err error) {
			if first == nil {
				first = err
			}
			if e.dirty {
				left = append(left, e.Path)
			}
			if pending--; pending == 0 {
				slices.Sort(left)
				done(left, first)
			}
		})
	}
}

// closeDoc closes the file in its language session, as it leaves the pool.
func (e *Entry) closeDoc() {
	if e.doc != nil {
		e.doc.Close()
		e.doc = nil
	}
}
