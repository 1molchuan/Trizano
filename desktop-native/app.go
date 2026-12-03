package main

import (
	"context"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// app is the window's state: the workspace's tree, the tabs open on its
// files and what awaits review. It lives on the main thread, which also
// makes the calls to the node: they go to a socket on this machine.
type app struct {
	node node
	ws   *nodev1.Workspace
	// web shows the hub's page; nil until the window made it.
	web ui.NativeWebView
	// post runs a function on the main thread and draws the window again.
	post func(func())

	review  *nodev1.Review
	pending map[string]*nodev1.ReviewFile // review.files by path
	dirs    map[string]*dir               // by path, "" for the workspace
	tabs    []*tab
	active  *tab
	closing *tab // the tab with unsaved edits the person asked to close
	asking  bool
	err     error // shown once as a toast

	chatWidth, treeWidth float32
}

type dir struct {
	open, listed bool
	entries      []*nodev1.FileInfo
}

// tab is a file open in the editor: a plain editor, or a diff against its
// baseline while the file awaits review. Both edit buf.
type tab struct {
	path string
	buf  *editor.Buffer
	edit *editor.State
	diff *editor.DiffState
	// sha is the file's on disk as buf last read or wrote it, "" for none;
	// baseSha the baseline's diff.Old holds.
	sha, baseSha string
	// note tells why the file shows no editor: binary, or too long.
	note string
	// conflict: the last save found another file on disk.
	conflict bool
}

var ctx = context.Background()

// Keys the app takes from the editors: saving, and in a review keeping or
// reverting a hunk and accepting the file (Cmd+Enter opens a line below).
var (
	editKeys   = []editor.Binding{{Mods: ui.Cmd, Key: ui.KeyS, Command: editor.NoCommand}}
	reviewKeys = append([]editor.Binding{
		{Mods: ui.Cmd, Key: ui.KeyN, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyY, Command: editor.NoCommand},
		{Mods: ui.Cmd, Key: ui.KeyEnter, Command: editor.NoCommand},
	}, editKeys...)
)

func newApp(n node, ws *nodev1.Workspace) *app {
	a := &app{node: n, ws: ws, dirs: map[string]*dir{"": {open: true}}, chatWidth: 420, treeWidth: 260}
	a.refresh()
	return a
}

// check keeps err for the window to show, and reports whether there was none.
func (a *app) check(err error) bool {
	if err != nil {
		a.err = err
	}
	return err == nil
}

// refresh reads the review again, lists the directories anew as they show,
// and reads again the tabs without unsaved edits.
func (a *app) refresh() {
	res, err := a.node.review.GetReview(ctx, &nodev1.GetReviewRequest{Workspace: a.ws.Name})
	if !a.check(err) {
		return
	}
	a.setReview(res.Review)
	for _, d := range a.dirs {
		d.listed = false
	}
	for _, t := range a.tabs {
		if !t.buf.Modified() {
			a.load(t)
		}
	}
}

func (a *app) setReview(r *nodev1.Review) {
	a.review = r
	a.pending = make(map[string]*nodev1.ReviewFile, len(r.Files))
	for _, f := range r.Files {
		a.pending[f.Path] = f
	}
}

// entries lists a directory the first time it shows after a refresh.
func (a *app) entries(path string) []*nodev1.FileInfo {
	d := a.dir(path)
	if !d.listed {
		d.listed = true
		res, err := a.node.files.ListDirectory(ctx, &nodev1.ListDirectoryRequest{Workspace: a.ws.Name, Path: path})
		if a.check(err) {
			d.entries = res.Entries
		}
	}
	return d.entries
}

func (a *app) dir(path string) *dir {
	d := a.dirs[path]
	if d == nil {
		d = &dir{}
		a.dirs[path] = d
	}
	return d
}

func (a *app) open(path string) {
	if i := slices.IndexFunc(a.tabs, func(t *tab) bool { return t.path == path }); i >= 0 {
		a.active = a.tabs[i]
		return
	}
	buf := editor.NewBuffer("")
	buf.SetLanguage(editor.LanguageFor(path))
	t := &tab{path: path, buf: buf, edit: &editor.State{Buffer: buf, Font: mono, Bindings: editKeys}}
	if a.load(t) {
		a.tabs = append(a.tabs, t)
		a.active = t
	}
}

// load reads the tab's file, with its baseline while it awaits review. A
// side already holding what was read keeps its buffer, and so its undo
// history; unsaved edits go.
func (a *app) load(t *tab) bool {
	if a.pending[t.path] == nil {
		res, err := a.node.files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: a.ws.Name, Path: t.path})
		if !a.check(err) {
			return false
		}
		t.diff = nil
		t.show(res.Text, res.Sha256, res.Binary, res.Truncated)
		return true
	}
	res, err := a.node.review.GetReviewFile(ctx, &nodev1.GetReviewFileRequest{Workspace: a.ws.Name, Path: t.path})
	if !a.check(err) {
		return false
	}
	if t.diff == nil {
		old := editor.NewBuffer("")
		old.SetLanguage(t.buf.Language())
		t.diff = &editor.DiffState{Old: old, New: t.buf, Layout: editor.DiffUnified, Editable: true, HunkActions: true,
			ScrollPastEnd: true, Font: mono, Bindings: reviewKeys, RenderHunkActions: a.hunkActions(t)}
		t.baseSha = ""
	}
	if res.BaseSha256 != t.baseSha {
		t.diff.Old.Reset(res.BaseText)
		t.baseSha = res.BaseSha256
	}
	t.show(res.Text, res.Sha256, res.Binary, res.Truncated)
	return true
}

func (t *tab) show(text, sha string, binary, truncated bool) {
	t.note = ""
	if binary {
		t.note = "二进制文件，不能在这里编辑"
	} else if truncated {
		t.note = "文件超过 1 MiB，不能在这里编辑"
	}
	if sha != t.sha || t.buf.Modified() {
		t.buf.Reset(text)
		t.sha = sha
	}
}

// save writes the tab's text if the disk still holds what it last read,
// or over whatever is there when forced.
func (a *app) save(t *tab, force bool) bool {
	res, err := a.node.files.WriteFile(ctx, &nodev1.WriteFileRequest{Workspace: a.ws.Name, Path: t.path,
		Text: text(t.buf), ExpectedSha256: t.sha, Force: force})
	if t.conflict = connect.CodeOf(err) == connect.CodeFailedPrecondition; t.conflict || !a.check(err) {
		return false
	}
	t.sha = res.Sha256
	t.buf.MarkSaved()
	return true
}

// text is the buffer's text with each line's own ending, as saved.
func text(b *editor.Buffer) string {
	var s strings.Builder
	b.WriteTo(&s)
	return s.String()
}

// keep accepts hunk i: its new lines become the baseline's. The baseline
// takes only what is on disk, so unsaved edits are saved first.
func (a *app) keep(t *tab, i int) {
	if t.buf.Modified() && !a.save(t, false) {
		return
	}
	t.diff.Accept(i)
	res, err := a.node.review.SetReviewBase(ctx, &nodev1.SetReviewBaseRequest{Workspace: a.ws.Name, Path: t.path,
		BaseText: text(t.diff.Old), ExpectedBaseSha256: t.baseSha})
	if !a.check(err) {
		t.diff = nil // the node's baseline is not the one shown: read it again
		a.load(t)
		return
	}
	t.baseSha = res.BaseSha256
	a.setReview(res.Review)
	a.load(t)
}

// revert puts hunk i's baseline lines back, which undo takes back. A file
// without unsaved edits is saved at once; one with them stays unsaved.
func (a *app) revert(t *tab, i int) {
	clean := !t.buf.Modified()
	t.diff.Revert(i)
	if clean {
		a.save(t, false)
	}
}

func (a *app) acceptFile(t *tab) {
	if t.buf.Modified() && !a.save(t, false) {
		return
	}
	res, err := a.node.review.AcceptFiles(ctx, &nodev1.AcceptFilesRequest{Workspace: a.ws.Name, Paths: []string{t.path}})
	if a.check(err) {
		a.setReview(res.Review)
		a.load(t)
	}
}

// rejectFile puts the baseline back on disk, unsaved edits and all; a file
// the baseline lacks is removed, and its tab closed.
func (a *app) rejectFile(t *tab) {
	res, err := a.node.review.RejectFiles(ctx, &nodev1.RejectFilesRequest{Workspace: a.ws.Name, Paths: []string{t.path}})
	if !a.check(err) {
		return
	}
	a.setReview(res.Review)
	if t.baseSha == "" {
		a.close(t)
		return
	}
	a.load(t)
}

// nextFile is the file awaiting review after path, going round; "" when
// there is no other.
func (a *app) nextFile(path string) string {
	files := a.review.Files
	i, _ := slices.BinarySearchFunc(files, path, func(f *nodev1.ReviewFile, p string) int { return strings.Compare(f.Path, p) })
	for _, f := range slices.Concat(files[i:], files[:i]) {
		if f.Path != path {
			return f.Path
		}
	}
	return ""
}

func (a *app) close(t *tab) {
	i := slices.Index(a.tabs, t)
	a.tabs = slices.Delete(a.tabs, i, i+1)
	if a.active == t {
		a.active = nil
		if len(a.tabs) > 0 {
			a.active = a.tabs[min(i, len(a.tabs)-1)]
		}
	}
}
