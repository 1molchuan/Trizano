package gitpane

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// splitMin is the width below which side by side would leave too little
	// of each line (SPLIT_MIN_PX).
	splitMin = 768
	// treeMin is the width above which the file tree shows beside the diff
	// until hidden (TREE_DEFAULT_MIN_PX).
	treeMin = 660
	// sm is Tailwind's sm breakpoint, under which buttons and badges are
	// a phone's, larger.
	sm = 640
	// jumpNote is how long the note of a jump to a file the diff lacks shows.
	jumpNote = 3 * time.Second
)

// scopeChoice is a scope of the changes: what it compares, and what shows
// when that is nothing.
type scopeChoice struct {
	value        layout.DiffScope
	label, empty string
}

var scopes = []scopeChoice{
	{"all", "未提交的全部改动", "没有未提交的改动"},
	{"staged", "已暂存", "没有已暂存的改动"},
	{"unstaged", "未暂存", "没有未暂存的改动"},
	{"branch", "分支", "当前分支相对基线没有改动"},
	{"session", "待审阅", "没有待审阅的改动"},
}

func emptyText(scope layout.DiffScope) string {
	if i := slices.IndexFunc(scopes, func(c scopeChoice) bool { return c.value == scope }); i != -1 {
		return scopes[i].empty
	}
	return "这个提交没有改动文件"
}

// commitOf is the commit a "commit:<sha>" scope shows, "" for another scope.
func commitOf(scope layout.DiffScope) string {
	sha, _ := strings.CutPrefix(string(scope), "commit:")
	if sha == string(scope) {
		return ""
	}
	return sha
}

// treeFile is a file as the tree lists it: its change and its lines.
type treeFile struct {
	change     string
	adds, dels int
}

// summary is the files of a diff before its patches, in order, and their
// lines.
type summary struct {
	paths      []string
	files      map[string]treeFile
	adds, dels int
}

func (sm *summary) add(path string, f treeFile) {
	sm.paths = append(sm.paths, path)
	sm.files[path] = f
}

// result is what the changes show: the files of a diff and its patch, or
// why it failed.
type result struct {
	files     []*git.DiffFile
	patch     string
	truncated bool
	err       string
}

// none is a diff of no files.
var none = &result{}

func changeKind(c nodev1.GitChange) string {
	switch c {
	case nodev1.GitChange_GIT_CHANGE_ADDED:
		return "added"
	case nodev1.GitChange_GIT_CHANGE_DELETED:
		return "deleted"
	case nodev1.GitChange_GIT_CHANGE_RENAMED, nodev1.GitChange_GIT_CHANGE_COPIED:
		return "renamed"
	case nodev1.GitChange_GIT_CHANGE_UNTRACKED:
		return "untracked"
	}
	return "modified"
}

// statusChange is a file's change in a scope of the work tree's.
func statusChange(f *nodev1.GitFile, scope layout.DiffScope) string {
	switch {
	case scope == "staged":
		return changeKind(f.GetStaged())
	case scope == "unstaged":
		return changeKind(f.GetUnstaged())
	case f.GetStaged() != 0:
		return changeKind(f.GetStaged())
	}
	return changeKind(f.GetUnstaged())
}

func toGitScope(scope layout.DiffScope) nodev1.GitDiffScope {
	switch scope {
	case "staged":
		return nodev1.GitDiffScope_GIT_DIFF_SCOPE_STAGED
	case "unstaged":
		return nodev1.GitDiffScope_GIT_DIFF_SCOPE_UNSTAGED
	case "branch":
		return nodev1.GitDiffScope_GIT_DIFF_SCOPE_BRANCH
	}
	return nodev1.GitDiffScope_GIT_DIFF_SCOPE_UNSPECIFIED
}

// isExternal reports whether a path is absolute, as the node writes them.
func isExternal(p string) bool {
	return strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~/") || len(p) > 2 && p[1] == ':' && p[2] == '/'
}

// gitApplyCommand is the patch as a command that applies it.
func gitApplyCommand(patch string) string {
	marker := "EOF"
	for slices.Contains(strings.Split(patch, "\n"), marker) {
		marker += "_EOF"
	}
	if !strings.HasSuffix(patch, "\n") {
		patch += "\n"
	}
	return "git apply <<'" + marker + "'\n" + patch + marker
}

// firstLine is the line of a file the diff starts at: its first change.
func firstLine(f *git.DiffFile) int {
	if len(f.Hunks) == 0 || len(f.Hunks[0].Lines) == 0 {
		return 0
	}
	for _, l := range f.Hunks[0].Lines {
		if l.Kind != git.KindCtx {
			return l.New
		}
	}
	return f.Hunks[0].Lines[0].New
}

// located is a path of the diff as absolute, as the files pane takes it,
// and as the pane shows it.
type located struct{ absolute, relative, shown string }

// fold is which files are folded: all of them as all says, but those
// flipped by hand.
type fold struct {
	all     bool
	flipped map[string]bool
}

// changes is the changes view of a work tree (DiffPane).
type changes struct {
	// flash is the line a jump went to while it flashes, and flashStop ends
	// the flash early.
	flash     *ui.Signal[flashAt]
	flashStop func()
	p         panes.Props
	h         Hooks
	c         *ui.Context
	ps        *layout.Panes
	set       *settings.Settings
	g         *git.Git
	key       git.Key
	wsKey     string
	scope     state.Scope
	tree      *git.Tree
	sync      *Sync
	wts       *git.WorktreeList
	// refreshWTs loads the work trees again.
	refreshWTs func()
	review     *review.Entry
	tick       *ui.Signal[int]
	w          *writes
	// restoring is the dialog of the files discarded, open.
	restoring *ui.Signal[bool]

	outside, writable, single *ui.Memo[bool]
	diffScope                 *ui.Memo[layout.DiffScope]
	baseRef                   *ui.Memo[string]
	staged, unstaged          *ui.Memo[[]*nodev1.GitFile]
	remote                    *ui.Signal[*summary]
	remoteErr                 *ui.Signal[string]
	gitSum                    *ui.Memo[*summary]
	ordered                   *ui.Memo[[]string]
	picked                    *ui.Signal[string]
	active                    *ui.Memo[string]
	diffRes, reviewRes        *ui.Signal[*result]
	shown                     *ui.Memo[*result]
	fold                      *ui.Signal[fold]
	asked                     *ui.Signal[map[string]bool]
	width                     *ui.Signal[ui.Size]
	treePref                  *ui.Signal[*bool]
	filter, msg               *ui.Signal[string]
	comment                   *ui.Signal[*comment]
	// tfiles are the files the tree names, and top the one at the top of
	// the diff, which it marks.
	tfiles *ui.Memo[*summary]
	top    *ui.Signal[string]
	// files is the list of the diff's files while it shows.
	files *fileList
	// pending is a jump in single-file mode waiting for its file to load,
	// and line one waiting for its file's diff to be drawn.
	pending, line *layout.DiffJump
}

// changesView is the changes of a work tree: "" the workspace's own, the
// only one with files awaiting review, else a Worktree.path.
func changesView(p panes.Props, h Hooks, worktree string) {
	m, act := p.M, p.Act
	ws := p.Workspace.Peek().GetName()
	ch := &changes{
		p: p, h: h, c: ui.Current(), ps: panes.Use(), set: settings.Use(), g: git.For(m, act),
		key: git.Key{Node: p.Key.Node, Workspace: ws, Worktree: worktree}, wsKey: p.WsKey(), scope: act.Scope(),
		tick: ui.NewSignal(0), picked: ui.NewSignal(""), filter: ui.NewSignal(""), msg: ui.NewSignal(""),
		remote: ui.NewSignalFunc[*summary](nil, nil), remoteErr: ui.NewSignal(""),
		diffRes: ui.NewSignalFunc[*result](nil, nil), reviewRes: ui.NewSignalFunc[*result](nil, nil),
		asked: ui.NewSignalFunc(map[string]bool{}, nil), treePref: ui.NewSignal[*bool](nil),
		comment: ui.NewSignalFunc[*comment](nil, nil), width: ui.NewSignal(ui.Size{}), top: ui.NewSignal(""),
		flash: ui.NewSignal(flashAt{}), flashStop: func() {}, restoring: ui.NewSignal(false),
	}
	ch.w = &writes{scope: ch.scope, busy: ui.NewSignal(0)}
	ch.tree = ch.g.Watch(ch.key, true)
	ch.sync = NewSync(ch.c, ch.g, ch.key, ch.tree, func(command string) { ch.ps.RunTerminalCommand(ch.p.Scope, ch.wsKey, command, layout.CommandInsert) })
	ch.wts, ch.refreshWTs = ch.g.Worktrees(p.Key.Node, ws)
	ch.review = review.For(m, act).Watch(p.Key.Node, ws)
	ch.fold = ui.NewSignalFunc(fold{all: ch.set.DiffCollapsed.Peek(), flipped: map[string]bool{}}, nil)
	// The setting changed: every file folds as it says, whatever was flipped by hand.
	ui.Watch(ch.set.DiffCollapsed.Get, func(all, _ bool) { ch.fold.Set(fold{all: all, flipped: map[string]bool{}}) })
	ch.derive()
	ch.fetch()
	ch.jumps()
	ui.OnCleanup(func() { ch.flashStop() })

	panes.Frame(p, layout.Diff, panes.FrameOptions{Tabs: tabs(p, layout.GitChanges), Actions: ch.actions, Toolbar: ch.toolbar}, func() {
		body := ui.Row().Style(fill)
		ui.Watch(body.Size().Get, func(sz, _ ui.Size) { ch.width.Set(sz) })
		body.Children(func() {
			ui.Column().Style(diffColumn).Children(func() {
				ch.singleBar()
				ch.body()
			})
			ui.Show(func() bool { return ch.showTree() && len(ch.tfiles.Get().paths) > 0 }, ch.fileTree)
		})
		back(p)
		ch.restoreDialog()
	})
}

// derive makes what the view shows of the status, the scope and the diff.
func (ch *changes) derive() {
	status := ch.tree.Status.Get
	ch.outside = ui.NewMemo(func() bool {
		st := status()
		return st != nil && !st.GetRepository() || ch.tree.Error.Get() != "" && st == nil
	})
	ch.diffScope = ui.NewMemo(func() layout.DiffScope {
		chosen := ch.ps.DiffScope(ch.wsKey)
		switch {
		case ch.outside.Get():
			return "session"
		case chosen == "session" && ch.key.Worktree != "":
			return "all"
		}
		return chosen
	})
	ch.baseRef = ui.NewMemo(func() string {
		return cmp.Or(ch.ps.DiffBase(ch.gitKey()), ch.wts.List.Get().GetDefaultBaseRef())
	})
	sides := func(staged bool) func() []*nodev1.GitFile {
		return func() []*nodev1.GitFile {
			var out []*nodev1.GitFile
			for _, f := range status().GetFiles() {
				if staged && f.GetStaged() != 0 || !staged && f.GetUnstaged() != 0 {
					out = append(out, f)
				}
			}
			return out
		}
	}
	ch.staged = ui.NewMemoFunc(sides(true), slices.Equal)
	ch.unstaged = ui.NewMemoFunc(sides(false), slices.Equal)
	ch.writable = ui.NewMemo(func() bool {
		sc := ch.diffScope.Get()
		return !ch.outside.Get() && status().GetRepository() && (sc == "all" || sc == "staged" || sc == "unstaged")
	})
	local := ui.NewMemoFunc(func() *summary {
		sc, st := ch.diffScope.Get(), status()
		if !st.GetRepository() || sc != "all" && sc != "staged" && sc != "unstaged" {
			return nil
		}
		list := st.GetFiles()
		switch sc {
		case "staged":
			list = ch.staged.Get()
		case "unstaged":
			list = ch.unstaged.Get()
		}
		sm := &summary{files: map[string]treeFile{}}
		for _, f := range list {
			sm.add(f.GetPath(), treeFile{statusChange(f, sc), int(f.GetInsertions()), int(f.GetDeletions())})
			sm.adds += int(f.GetInsertions())
			sm.dels += int(f.GetDeletions())
		}
		if sc == "all" {
			sm.adds, sm.dels = int(st.GetInsertions()), int(st.GetDeletions())
		}
		return sm
	}, nil)
	ch.gitSum = ui.NewMemoFunc(func() *summary {
		if sc := ch.diffScope.Get(); sc == "branch" || commitOf(sc) != "" {
			return ch.remote.Get()
		}
		return local.Get()
	}, nil)
	ch.single = ui.NewMemo(func() bool {
		sm := ch.gitSum.Get()
		return sm != nil && IsLargeDiff(len(sm.paths), sm.adds+sm.dels)
	})
	ch.ordered = ui.NewMemoFunc(func() []string {
		sm := ch.gitSum.Get()
		if !ch.single.Get() {
			return nil
		}
		entriesOf := func(paths []string) []TreeEntry {
			var out []TreeEntry
			for _, id := range paths {
				if _, ok := sm.files[id]; ok {
					out = append(out, TreeEntry{ID: id, Path: ch.locate(id).shown})
				}
			}
			return out
		}
		if ch.writable.Get() && ch.diffScope.Get() == "all" {
			return OrderedFileIDs([][]TreeEntry{entriesOf(pathsOf(ch.staged.Get())), entriesOf(pathsOf(ch.unstaged.Get()))})
		}
		return OrderedFileIDs([][]TreeEntry{entriesOf(sm.paths)})
	}, slices.Equal)
	ch.active = ui.NewMemo(func() string {
		order := ch.ordered.Get()
		if !ch.single.Get() || len(order) == 0 {
			return ""
		}
		if p := ch.picked.Get(); slices.Contains(order, p) {
			return p
		}
		return order[0]
	})
	ch.shown = ui.NewMemoFunc(func() *result {
		if ch.diffScope.Get() == "session" {
			rv := ch.review.Review.Get()
			switch {
			case rv == nil:
				return nil
			case rv.GetAvailability() == nodev1.ReviewAvailability_REVIEW_AVAILABILITY_TOO_LARGE:
				return &result{err: "此目录无法审阅"}
			case len(rv.GetFiles()) == 0:
				return none
			}
			return ch.reviewRes.Get()
		}
		if sm := ch.gitSum.Get(); sm != nil && len(sm.paths) == 0 {
			return none
		}
		return ch.diffRes.Get()
	}, func(a, b *result) bool { return a == b || a != nil && b != nil && a.err != "" && a.err == b.err })
	ch.tfiles = ui.NewMemoFunc(ch.treeFiles, nil)
}

func pathsOf(files []*nodev1.GitFile) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.GetPath()
	}
	return out
}

// gitKey is the key of the work tree's base ref in layout.Panes, as the
// web's gitKey.
func (ch *changes) gitKey() string { return ch.wsKey + "|" + ch.key.Worktree }

// locate is a path of the diff as absolute, as the files pane takes it, and
// as the pane shows it.
func (ch *changes) locate(path string) located {
	if ch.diffScope.Peek() == "session" {
		abs := path
		if !isExternal(path) {
			abs = ch.p.Workspace.Peek().GetPath() + "/" + path
		}
		rel := git.RelativeTo(ch.p.Workspace.Peek().GetPath(), abs)
		return located{abs, rel, rel}
	}
	abs, rel := git.GitPath(ch.tree.Status.Peek(), path)
	shown := rel
	if rel == abs {
		shown = path
	}
	return located{abs, rel, shown}
}

// gen counts the fetches of the status and the refreshes, which fetch the
// diff again.
func (ch *changes) gen() int { return ch.tree.Fetched.Get() + ch.tick.Get() }

// fetch keeps the summary of a branch or a commit, the diff, and the files
// awaiting review fetched for what the view shows.
func (ch *changes) fetch() {
	node := ch.act().Node(ch.key.Node)
	ignore := ch.set.DiffIgnoreWhitespace.Get
	type sumReq struct {
		scope  layout.DiffScope
		base   string
		ignore bool
		ready  bool
		gen    int
	}
	cancelSum := func() {}
	var lastSum *nodev1.GetGitDiffSummaryResponse
	ui.Watch(func() sumReq {
		sc := ch.diffScope.Get()
		ready := ch.tree.Status.Get().GetRepository() && (commitOf(sc) != "" || sc == "branch" && ch.baseRef.Get() != "")
		return sumReq{sc, ch.baseRef.Get(), ignore(), ready, ch.gen()}
	}, func(r, prev sumReq) {
		cancelSum()
		if r.scope != prev.scope || r.base != prev.base || r.ignore != prev.ignore || !r.ready {
			// A new request shows nothing of the one before.
			lastSum = nil
			ch.remote.Set(nil)
			ch.remoteErr.Set("")
		}
		if !r.ready {
			return
		}
		var res *nodev1.GetGitDiffSummaryResponse
		cancelSum = ch.scope.Do(func(ctx context.Context) error {
			var err error
			res, err = node.Git.GetGitDiffSummary(ctx, &nodev1.GetGitDiffSummaryRequest{
				Workspace: ch.key.Workspace, Worktree: ch.key.Worktree, Scope: toGitScope(r.scope), Commit: commitOf(r.scope), BaseRef: branchBase(r.scope, r.base), IgnoreWhitespace: r.ignore,
			})
			return err
		}, func(err error) {
			if err != nil {
				lastSum = nil
				ch.remote.Set(nil)
				ch.remoteErr.Set(toast.Message(err))
				return
			}
			if lastSum != nil && proto.Equal(lastSum, res) {
				return
			}
			lastSum = res
			sm := &summary{files: map[string]treeFile{}, adds: int(res.GetInsertions()), dels: int(res.GetDeletions())}
			for _, f := range res.GetFiles() {
				sm.add(f.GetPath(), treeFile{changeKind(f.GetChange()), int(f.GetInsertions()), int(f.GetDeletions())})
			}
			ch.remoteErr.Set("")
			ch.remote.Set(sm)
		})
	})

	type diffReq struct {
		scope      layout.DiffScope
		base, path string
		ignore     bool
		ready      bool
		gen        int
	}
	cancelDiff := func() {}
	// The files of the last patch by their section: a fetch again parses
	// only the files that changed and keeps the others as they were, so
	// their rows keep what they drew.
	parsed := map[string]*git.DiffFile{}
	var lastPatch string
	var lastTrunc bool
	ui.Watch(func() diffReq {
		sc := ch.diffScope.Get()
		sm := ch.gitSum.Get()
		ready := sc != "session" && sm != nil && len(sm.paths) > 0 && (!ch.single.Get() || ch.active.Get() != "")
		return diffReq{sc, ch.baseRef.Get(), ch.active.Get(), ignore(), ready, ch.gen()}
	}, func(r, prev diffReq) {
		cancelDiff()
		if r.scope != prev.scope || r.base != prev.base || r.path != prev.path || r.ignore != prev.ignore || !r.ready {
			lastPatch, lastTrunc = "", false
			ch.diffRes.Set(nil)
		}
		if !r.ready {
			return
		}
		var res *nodev1.GetGitDiffResponse
		cancelDiff = ch.scope.Do(func(ctx context.Context) error {
			var err error
			res, err = node.Git.GetGitDiff(ctx, &nodev1.GetGitDiffRequest{
				Workspace: ch.key.Workspace, Worktree: ch.key.Worktree, Path: r.path, Scope: toGitScope(r.scope), Commit: commitOf(r.scope),
				BaseRef: branchBase(r.scope, r.base), IgnoreWhitespace: r.ignore,
			})
			return err
		}, func(err error) {
			if err != nil {
				lastPatch = ""
				ch.diffRes.Set(&result{err: toast.Message(err)})
				return
			}
			if ch.diffRes.Peek() != nil && res.GetUnifiedDiff() == lastPatch && res.GetTruncated() == lastTrunc {
				return
			}
			lastPatch, lastTrunc = res.GetUnifiedDiff(), res.GetTruncated()
			next := map[string]*git.DiffFile{}
			var files []*git.DiffFile
			for _, section := range git.PatchSections(res.GetUnifiedDiff()) {
				f, ok := parsed[section]
				if !ok {
					f = git.ParsePatch(section)[0]
				}
				next[section] = f
				files = append(files, f)
			}
			parsed = next
			ch.diffRes.Set(&result{files: files, patch: res.GetUnifiedDiff(), truncated: res.GetTruncated()})
		})
	})

	// The files awaiting review, each with its baseline and its text.
	type reviewReq struct {
		review *nodev1.Review
		on     bool
		tick   int
	}
	cancelReview := func() {}
	ui.Watch(func() reviewReq {
		return reviewReq{ch.review.Review.Get(), ch.diffScope.Get() == "session", ch.tick.Get()}
	}, func(r, _ reviewReq) {
		cancelReview()
		if !r.on || r.review == nil || r.review.GetAvailability() == nodev1.ReviewAvailability_REVIEW_AVAILABILITY_TOO_LARGE || len(r.review.GetFiles()) == 0 {
			return
		}
		var files []*git.DiffFile
		cancelReview = ch.scope.Do(func(ctx context.Context) error {
			for _, f := range r.review.GetFiles() {
				if f.GetBinary() {
					files = append(files, git.ReviewDiffFile(f, &nodev1.GetReviewFileResponse{
						Binary: true, BaseExists: f.GetKind() != nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD, Exists: f.GetKind() != nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE,
					}))
					continue
				}
				content, err := node.Review.GetReviewFile(ctx, &nodev1.GetReviewFileRequest{Workspace: ch.key.Workspace, Path: f.GetPath()})
				if err != nil {
					return err
				}
				files = append(files, git.ReviewDiffFile(f, content))
			}
			return nil
		}, func(err error) {
			if err != nil {
				ch.reviewRes.Set(&result{err: toast.Message(err)})
				return
			}
			ch.reviewRes.Set(&result{files: files})
		})
	})
}

func (ch *changes) act() state.Actions { return ch.p.Act }

// branchBase is the base ref a request takes: the branch scope's alone.
func branchBase(scope layout.DiffScope, base string) string {
	if scope == "branch" {
		return base
	}
	return ""
}

// totals are the files of the diff and their lines, as the toolbar counts
// them.
func (ch *changes) totals() (files, adds, dels int) {
	if ch.diffScope.Get() == "session" {
		if r := ch.shown.Get(); r != nil {
			for _, f := range r.files {
				files, adds, dels = files+1, adds+f.Adds, dels+f.Dels
			}
		}
		return files, adds, dels
	}
	if sm := ch.gitSum.Get(); sm != nil {
		return len(sm.paths), sm.adds, sm.dels
	}
	return 0, 0, 0
}

// treeFiles are the files the tree names: those of the diff, or of its
// summary in single-file mode and the scopes summed first.
func (ch *changes) treeFiles() *summary {
	sc, r := ch.diffScope.Get(), ch.shown.Get()
	fromDiff := func() *summary {
		sm := &summary{files: map[string]treeFile{}}
		if r != nil {
			for _, f := range r.files {
				sm.add(f.Path, treeFile{string(f.Change), f.Adds, f.Dels})
			}
		}
		return sm
	}
	sm := ch.gitSum.Get()
	switch {
	case sc == "session":
		return fromDiff()
	case ch.single.Get() || sc == "branch" || commitOf(sc) != "" || r == nil || r.err != "":
		if sm == nil {
			return &summary{files: map[string]treeFile{}}
		}
		return sm
	}
	return fromDiff()
}

// showTree reports whether the file tree shows: as asked, else where the
// pane is wide.
func (ch *changes) showTree() bool {
	if p := ch.treePref.Get(); p != nil {
		return *p
	}
	return ch.width.Get().Width >= treeMin
}

// split reports whether the diffs show side by side.
func (ch *changes) split() bool {
	return ch.set.DiffLayout.Get() == settings.DiffSplit && ch.width.Get().Width >= splitMin
}

// collapsed reports whether a file is folded.
func (ch *changes) collapsed(path string) bool {
	f := ch.fold.Get()
	if ch.single.Get() {
		return f.flipped[path]
	}
	return f.all != f.flipped[path]
}

func (ch *changes) toggle(path string) {
	f := ch.fold.Peek()
	flipped := map[string]bool{}
	for k, v := range f.flipped {
		flipped[k] = v
	}
	if flipped[path] {
		delete(flipped, path)
	} else {
		flipped[path] = true
	}
	ch.fold.Set(fold{f.all, flipped})
}

var (
	fill       = s.Of(s.Grow(1), s.MinHeight(0), s.Direction(s.Horizontal), s.Align(s.Stretch))
	diffColumn = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	// The toolbar: a row min-h-9, wrapping, gap-x-2 gap-y-1.5, px-3 py-1,
	// text-[13px] text-subtle; under it the commit row, border-t bg-card/45
	// px-2.5 py-1.5 gap-1.5; both over a line.
	toolbarBox = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.NoShrink(true))
	toolbarRow = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.MinHeight(36), s.GapX(8), s.GapY(6), s.Padding(4, 12),
		s.FontSize(13), s.TextColor(theme.Subtle))
	commitRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(6, 10), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider),
		s.Background(theme.Card.Alpha(0.45)))
	// A small field: h-7 rounded-md border-input bg-background px-2 text-xs.
	smallField = s.Of(s.Height(28), s.MinHeight(0), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Input),
		s.Background(s.Palette.Background), theme.TextXS, s.PlaceholderColor(theme.Placeholder), s.Focused(s.BorderColor(s.Palette.Focus)))
	endGroup = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true))
	// On a phone (under sm) an xs button and select are h-7 text-sm.
	phoneXS   = s.Of(s.Height(28), theme.TextSM)
	ghostXS   = s.Of(theme.Ghost, theme.ButtonXS)
	outlineXS = s.Of(theme.Outline, theme.ButtonXS)
	primaryXS = s.Of(theme.Primary, theme.ButtonXS)
	pressed   = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	branchRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0))
	oneLine   = s.Of(s.SingleLine(true), s.MinWidth(0))
	tnum      = s.FontFeatures("tnum")
	noShrink  = s.NoShrink(true)
)

// phone reports, bound, whether the window is narrower than sm.
func (ch *changes) phone() bool { return ch.c.Size().Get().Width < sm }

// phone reports, bound, whether the window of the view being made is
// narrower than sm.
func phone() func() bool {
	c := ui.Current()
	return func() bool { return c.Size().Get().Width < sm }
}

// actions are the pane's buttons in its column's header.
func (ch *changes) actions() {
	label := func() string {
		if ch.showTree() {
			return "隐藏文件列表"
		}
		return "显示文件列表"
	}
	panes.Button(icon.ListTree, "").Label(label).Tooltip(label).Checked(ch.showTree).Style(s.When(ch.showTree, pressed)).OnClick(func() {
		on := !ch.showTree()
		ch.treePref.Set(&on)
	})
	panes.Button(icon.RefreshCw, "刷新").OnClick(func() {
		ch.tree.Refresh()
		if ch.diffScope.Peek() == "branch" {
			ch.refreshWTs()
		}
		ch.tick.Set(ch.tick.Peek() + 1)
	})
	ch.menu()
}

// menu is the diff's options (DiffMenu).
func (ch *changes) menu() {
	panes.Button(icon.Ellipsis, "更多差异选项").PopoverMenuButton(func(m *ui.Menu) {
		m.Item("全部展开").OnClick(func() { ch.fold.Set(fold{false, map[string]bool{}}) })
		m.Item("全部折叠").OnClick(func() { ch.fold.Set(fold{true, map[string]bool{}}) })
		m.Separator()
		layoutOf := ch.set.DiffLayout.Peek()
		m.Item("统一").Radio(layoutOf == settings.DiffUnified).OnClick(func() { ch.set.DiffLayout.Set(settings.DiffUnified) })
		m.Item("并排").Radio(layoutOf == settings.DiffSplit).OnClick(func() { ch.set.DiffLayout.Set(settings.DiffSplit) })
		m.Separator()
		m.Item("词级差异").Checked(ch.set.DiffWordDiff.Peek()).OnClick(func() { ch.set.DiffWordDiff.Set(!ch.set.DiffWordDiff.Peek()) })
		m.Item("忽略空白").Checked(ch.set.DiffIgnoreWhitespace.Peek()).OnClick(func() { ch.set.DiffIgnoreWhitespace.Set(!ch.set.DiffIgnoreWhitespace.Peek()) })
		m.Separator()
		patch := ""
		if r := ch.shown.Peek(); r != nil {
			patch = r.patch
		}
		m.Item("复制 git apply 命令").Disabled(patch == "").OnClick(func() {
			ch.c.WriteClipboard(gitApplyCommand(patch))
			toast.Show(ch.c, toast.Toast{Title: "已复制 git apply 命令", Tone: toast.Success, Duration: 2 * time.Second})
		})
		m.Separator()
		ch.restoreItem(m)
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
}

// toolbar is the scope, the lines, the branch and the writes over the diff,
// and the commit's message.
func (ch *changes) toolbar() {
	st := ch.tree.Status.Get
	ui.Column().Style(toolbarBox).Children(func() {
		ui.Row().Style(toolbarRow).Children(func() {
			ch.scopeSelect()
			ui.Show(func() bool { f, _, _ := ch.totals(); return f > 0 }, func() {
				stat(func() int { _, a, _ := ch.totals(); return a }, func() int { _, _, d := ch.totals(); return d }, s.Of(noShrink, s.FontSize(13)))
			})
			ui.Show(func() bool { return ch.diffScope.Get() == "branch" && st().GetRepository() }, ch.branchCompare, func() {
				ui.Show(func() bool { return st() != nil }, func() {
					ui.Show(func() bool { return st().GetRepository() }, func() {
						ui.Row().Style(branchRow).Children(func() {
							icon.Of(icon.GitBranch, 14).Style(noShrink)
							ui.Text(func() string { return cmp.Or(st().GetBranch(), st().GetHead()) }).Style(oneLine)
							ui.Text(func() string { return fmt.Sprintf("↑%d ↓%d", st().GetAhead(), st().GetBehind()) }).Style(noShrink, tnum).
								Hidden(func() bool { return st().GetUpstream() == "" })
						})
					}, func() { ui.Text("不在 git 仓库") })
				})
			})
			ui.Show(ch.writable.Get, ch.writeButtons, func() {
				ui.Text(func() string { f, _, _ := ch.totals(); return fmt.Sprintf("%d 个文件", f) }).Style(endGroup, tnum).
					Hidden(func() bool { f, _, _ := ch.totals(); return f == 0 })
			})
		})
		ui.Show(func() bool { return ch.writable.Get() && len(ch.staged.Get())+len(ch.unstaged.Get()) > 0 }, ch.commitBox)
	})
}

// writeButtons are the buttons of the git writes: stage all, unstage all,
// push.
func (ch *changes) writeButtons() {
	st, busy := ch.tree.Status.Get, func() bool { return ch.w.busy.Get() > 0 }
	ui.Row().Style(endGroup).Children(func() {
		ui.Show(func() bool { return len(ch.unstaged.Get()) > 0 }, func() {
			ui.Button("").Style(ghostXS, s.When(ch.phone, phoneXS)).Disabled(busy).OnClick(func() { ch.stage(nil, true) }).Children(func() {
				icon.Of(icon.Plus, 12)
				ui.Text("全部暂存")
			})
		})
		ui.Show(func() bool { return len(ch.staged.Get()) > 0 }, func() {
			ui.Button("").Style(ghostXS, s.When(ch.phone, phoneXS)).Disabled(busy).OnClick(func() { ch.unstage(nil, true) }).Children(func() {
				icon.Of(icon.Minus, 12)
				ui.Text("全部取消")
			})
		})
		pushLabel := func() string {
			switch {
			case st().GetUpstream() == "":
				return "发布分支"
			case st().GetAhead() > 0:
				return fmt.Sprintf("推送 ↑%d", st().GetAhead())
			}
			return "推送"
		}
		ui.Button("").Label(pushLabel).Style(outlineXS, s.When(ch.phone, phoneXS)).Disabled(func() bool { return busy() || !ch.sync.CanPush() }).OnClick(ch.push).Children(func() {
			ui.Show(func() bool { return ch.tree.Remote.Get() == git.Pushing }, func() { icon.Spinner(12, "推送中") }, func() { icon.Of(icon.ArrowUp, 12) })
			ui.Text(pushLabel)
		})
		ch.syncMenu()
	})
}

// syncMenu is the button of fetch and pull beside push: three dots, turning
// while either runs.
func (ch *changes) syncMenu() {
	busy := func() bool { return ch.w.busy.Get() > 0 }
	running := func() bool { op := ch.tree.Remote.Get(); return op == git.Fetching || op == git.Pulling }
	ui.Button("").Label("获取与拉取").Tooltip("获取与拉取").Style(ghostXS, s.When(ch.phone, phoneXS)).Children(func() {
		ui.Show(running, func() { icon.Spinner(12, "进行中") }, func() { icon.Of(icon.Ellipsis, 12) })
	}).PopoverMenuButton(func(m *ui.Menu) {
		m.Item("获取").Disabled(ui.Untrack(func() bool { return busy() || !ch.sync.CanFetch() })).OnClick(func() { ch.w.run(ch.sync.Fetch) })
		m.Item("拉取（只快进）").Disabled(ui.Untrack(func() bool { return busy() || !ch.sync.CanPull() })).OnClick(func() { ch.w.run(func(sc state.Scope) { ch.sync.Pull(sc, nil) }) })
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
}

// commitBox is the commit's message and its button.
func (ch *changes) commitBox() {
	busy := func() bool { return ch.w.busy.Get() > 0 }
	ui.Row().Style(commitRow).Children(func() {
		ui.TextInput(ch.msg).Placeholder(func() string {
			if n := len(ch.staged.Get()); n > 0 {
				return fmt.Sprintf("提交已暂存的 %d 个文件（⌘/Ctrl+Enter）…", n)
			}
			return fmt.Sprintf("输入提交信息（将自动暂存 %d 个改动）…", len(ch.unstaged.Get()))
		}).OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods&(ui.Super|ui.Ctrl) == 0 || strings.TrimSpace(ch.msg.Peek()) == "" || ch.w.busy.Peek() > 0 {
				return false
			}
			ch.commit()
			return true
		}).Label("提交信息").Style(smallField, s.Grow(1), s.MinWidth(0))
		ui.Button("").Style(primaryXS, s.When(ch.phone, phoneXS)).Disabled(func() bool { return busy() || strings.TrimSpace(ch.msg.Get()) == "" }).OnClick(ch.commit).Children(func() {
			icon.Of(icon.Check, 12)
			ui.Text("提交")
		})
	})
}

func (ch *changes) stage(paths []string, all bool) {
	ch.w.run(func(sc state.Scope) { ch.g.StageFiles(sc, ch.key, git.Selection{Paths: paths, All: all}, nil) })
}

// unstage takes files out of the index; a rename with the path it came
// from, or the index keeps that one deleted.
func (ch *changes) unstage(paths []string, all bool) {
	var with []string
	for _, p := range paths {
		for _, f := range ch.tree.Status.Peek().GetFiles() {
			if f.GetPath() == p && f.GetFromPath() != "" {
				with = append(with, f.GetFromPath())
			}
		}
		with = append(with, p)
	}
	ch.w.run(func(sc state.Scope) { ch.g.UnstageFiles(sc, ch.key, git.Selection{Paths: with, All: all}, nil) })
}

func (ch *changes) discard(path string, untracked bool) {
	env := ch.discardEnv()
	description := env.Words("该文件未暂存的修改将被还原为索引内容", "该文件未暂存的修改将被还原为索引内容")
	if untracked {
		description = env.Words("该未跟踪文件将被删除", "该未跟踪文件将被永久删除")
	}
	toast.Confirm(ch.c, toast.Request{Title: fmt.Sprintf("放弃「%s」的未暂存改动？", path), Description: description, Action: "放弃改动", Destructive: true}, func(ok bool) {
		if ok {
			env.Discard([]string{path}, nil)
		}
	})
}

// commit commits what is staged, staging all first when nothing is.
func (ch *changes) commit() {
	msg := strings.TrimSpace(ch.msg.Peek())
	if msg == "" {
		return
	}
	stageFirst := len(ch.staged.Peek()) == 0 && len(ch.unstaged.Peek()) > 0
	ch.w.run(func(sc state.Scope) {
		commit := func() {
			ch.g.CommitChanges(sc, ch.key, msg, false, func(r git.Result) {
				ch.msg.Set("")
				desc := msg
				if r.SHA != "" {
					desc = r.SHA + " · " + msg
				}
				toast.Show(ch.c, toast.Toast{Title: "已创建提交", Description: desc, Tone: toast.Success, Duration: 2500 * time.Millisecond})
			})
		}
		if stageFirst {
			ch.g.StageFiles(sc, ch.key, git.Selection{All: true}, func(git.Result) { commit() })
			return
		}
		commit()
	})
}

func (ch *changes) push() {
	ch.w.run(func(sc state.Scope) { ch.sync.Push(sc, nil) })
}

// writes runs the pane's git writes one after another, as the web's
// queue: two at once would meet at .git/index.lock. busy counts those
// waiting or running. It is the Scope the writes run in, which tells it as
// the last call of the running write answers.
type writes struct {
	scope state.Scope
	busy  *ui.Signal[int]
	queue []func(state.Scope)
	// out counts the calls of the running write not answered, and one while
	// the write is being started.
	out int
}

func (w *writes) run(write func(state.Scope)) {
	w.busy.Set(w.busy.Peek() + 1)
	w.queue = append(w.queue, write)
	if len(w.queue) == 1 {
		w.start()
	}
}

func (w *writes) start() {
	w.out++
	w.queue[0](w)
	w.release()
}

func (w *writes) release() {
	if w.out--; w.out > 0 {
		return
	}
	w.queue = w.queue[1:]
	w.busy.Set(w.busy.Peek() - 1)
	if len(w.queue) > 0 {
		w.start()
	}
}

func (w *writes) Do(fn func(ctx context.Context) error, done func(err error)) func() {
	w.out++
	return w.scope.Do(fn, func(err error) {
		done(err)
		w.release()
	})
}

func (w *writes) Post(fn func()) { w.scope.Post(fn) }
