package fixture

import (
	"cmp"
	"context"
	"crypto/sha1"
	"fmt"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The repository of Mac mini's trizano, for the Git pane: changes staged,
// not staged, of both, deleted, binary and untracked in the workspace's own
// work tree; a linked work tree of a review branch; 130 commits with a
// branch merged, more than a page of the graph; and two files awaiting
// review. The other workspaces are no repositories.

const (
	// repoRoot is the top of trizano's main work tree, and linkedTree that
	// of its linked one.
	repoRoot   = "/Users/me/trizano"
	linkedTree = "/Users/me/trizano-review"
	// commitCount is more than the graph's page of 100.
	commitCount = 130
)

// change is a file changed in a work tree: what the index and the work tree
// change of it, and the patches of each, "" for none.
type change struct {
	path              string
	staged, unstaged  nodev1.GitChange
	binary            bool
	index, tree, both string
}

// repo is the state of trizano's repository.
type repo struct {
	files    []*change
	commits  []*nodev1.Commit
	trees    []*nodev1.Worktree
	ahead    int32
	upstream string
	review   *nodev1.Review
}

const (
	added    = nodev1.GitChange_GIT_CHANGE_ADDED
	modified = nodev1.GitChange_GIT_CHANGE_MODIFIED
	deleted  = nodev1.GitChange_GIT_CHANGE_DELETED
	newFile  = nodev1.GitChange_GIT_CHANGE_UNTRACKED
)

const panePatch = "diff --git a/native/app/gitpane/pane.go b/native/app/gitpane/pane.go\nnew file mode 100644\nindex 0000000..3f2a9c1\n--- /dev/null\n+++ b/native/app/gitpane/pane.go\n@@ -0,0 +1,6 @@\n+// Package gitpane is the Git pane.\n+package gitpane\n+\n+func View() {\n+\tui.Text(\"Git\")\n+}\n"

const appPatch = "diff --git a/native/app/app.go b/native/app/app.go\nindex 1c2d3e4..5f6a7b8 100644\n--- a/native/app/app.go\n+++ b/native/app/app.go\n@@ -12,3 +12,4 @@ import (\n \t\"github.com/1molchuan/trizano/native/app/composer\"\n+\t\"github.com/1molchuan/trizano/native/app/gitpane\"\n \t\"github.com/1molchuan/trizano/native/app/icon\"\n \t\"github.com/1molchuan/trizano/native/app/keys\"\n@@ -260,4 +261,5 @@ func (sh *shell) stageHooks(m *state.App, act state.Actions) stage.Hooks {\n \t\tComposer: func(key state.SessionKey) {\n-\t\t\tcomposer.View(m, act, key, composer.Slots{Model: composer.Describe}, composer.Hooks{\n+\t\t\tslots := composer.Slots{Model: composer.Describe, Above: gitpane.Dock}\n+\t\t\tcomposer.View(m, act, key, slots, composer.Hooks{\n \t\t\t\tPreviewImage: func(ui.ImageSource, string, int64) { migrating(c) },\n \t\t\t})\n"

const stateIndex = "diff --git a/native/state/state.go b/native/state/state.go\nindex 2a3b4c5..6d7e8f9 100644\n--- a/native/state/state.go\n+++ b/native/state/state.go\n@@ -61,3 +61,4 @@ func KeyOf(node, name string) SessionKey {\n // App is the whole model of one window.\n type App struct {\n+\t// Stream is the state of the event stream.\n \tStream *ui.Signal[StreamState]\n"

const stateTree = "diff --git a/native/state/state.go b/native/state/state.go\nindex 6d7e8f9..7e8f9a0 100644\n--- a/native/state/state.go\n+++ b/native/state/state.go\n@@ -360,2 +360,2 @@ func (a *App) Session(key SessionKey) *Session {\n // Report shows an error to the user.\n-func (a *App) Report(err error) { a.Failure.Set(err) }\n+func (a *App) Report(err error) { a.Failure.Set(err) } // to the shell\n"

const stateBoth = "diff --git a/native/state/state.go b/native/state/state.go\nindex 2a3b4c5..7e8f9a0 100644\n--- a/native/state/state.go\n+++ b/native/state/state.go\n@@ -61,3 +61,4 @@ func KeyOf(node, name string) SessionKey {\n // App is the whole model of one window.\n type App struct {\n+\t// Stream is the state of the event stream.\n \tStream *ui.Signal[StreamState]\n@@ -360,2 +361,2 @@ func (a *App) Session(key SessionKey) *Session {\n // Report shows an error to the user.\n-func (a *App) Report(err error) { a.Failure.Set(err) }\n+func (a *App) Report(err error) { a.Failure.Set(err) } // to the shell\n"

const oldPatch = "diff --git a/docs/old.md b/docs/old.md\ndeleted file mode 100644\nindex 4b5c6d7..0000000\n--- a/docs/old.md\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-# 旧文档\n-\n-已经不用了。\n"

const logoPatch = "diff --git a/assets/logo.png b/assets/logo.png\nindex 8c9d0e1..9d0e1f2 100644\nBinary files a/assets/logo.png and b/assets/logo.png differ\n"

const notesPatch = "diff --git a/notes.txt b/notes.txt\nnew file mode 100644\nindex 0000000..1a2b3c4\n--- /dev/null\n+++ b/notes.txt\n@@ -0,0 +1,2 @@\n+待办：对拍 Git 面板\n+待办：写报告\n"

func newRepo(now time.Time) *repo {
	r := &repo{
		files: []*change{
			{path: "native/app/gitpane/pane.go", staged: added, index: panePatch, both: panePatch},
			{path: "native/app/app.go", unstaged: modified, tree: appPatch, both: appPatch},
			{path: "native/state/state.go", staged: modified, unstaged: modified, index: stateIndex, tree: stateTree, both: stateBoth},
			{path: "docs/old.md", unstaged: deleted, tree: oldPatch, both: oldPatch},
			{path: "assets/logo.png", unstaged: modified, binary: true, tree: logoPatch, both: logoPatch},
			{path: "notes.txt", unstaged: newFile, tree: notesPatch, both: notesPatch},
		},
		ahead: 2, upstream: "origin/feat/native",
	}
	// The newest first: two commits on feat/native over a merge of
	// feat/review, whose own commits sit beside the main line's, down to
	// main, then a line of older ones.
	sha := func(name string) string { return fmt.Sprintf("%x", sha1.Sum([]byte(name))) }
	commit := func(i int, name, subject, author string, refs []string, parents ...string) {
		var ps []string
		for _, p := range parents {
			ps = append(ps, sha(p))
		}
		s := sha(name)
		r.commits = append(r.commits, &nodev1.Commit{
			Sha: s, ShortSha: s[:7], Subject: subject, Author: author, Time: timestamppb.New(now.Add(-time.Duration(i+1) * 37 * time.Minute)),
			Refs: refs, Parents: ps,
		})
	}
	commit(0, "c0", "feat(native): the Git pane's changes", "me", []string{"HEAD -> feat/native"}, "c1")
	commit(1, "c1", "feat(native): the commit graph", "me", []string{"origin/feat/native"}, "c2")
	commit(2, "c2", "Merge branch 'feat/review' into feat/native", "me", nil, "c3", "b0")
	commit(3, "b0", "feat(review): accept and reject all", "agent", []string{"feat/review"}, "b1")
	commit(4, "c3", "fix(native): keep the anchor row", "me", nil, "c4")
	commit(5, "b1", "feat(review): the review service", "agent", nil, "c5")
	commit(6, "c4", "docs: the native plan", "me", nil, "c5")
	commit(7, "c5", "chore: release v0.13.0", "me", []string{"tag: v0.13.0", "origin/main", "main"}, "o8")
	for i := 8; i < commitCount; i++ {
		var parents []string
		if i < commitCount-1 {
			parents = []string{fmt.Sprintf("o%d", i+1)}
		}
		commit(i, fmt.Sprintf("o%d", i), fmt.Sprintf("chore: older change %d", commitCount-i), "me", nil, parents...)
	}
	r.trees = []*nodev1.Worktree{
		{
			Path: repoRoot, Branch: "feat/native", Head: r.commits[0].Sha, HeadSubject: r.commits[0].Subject, HeadTime: r.commits[0].Time,
			Main: true, Upstream: "origin/feat/native", Ahead: 2, ChangedFiles: 6, Workspaces: []string{"workspaces/trizano"},
		},
		{
			Path: linkedTree, Branch: "feat/review", Head: r.commits[3].Sha, HeadSubject: r.commits[3].Subject, HeadTime: r.commits[3].Time,
			ChangedFiles: 1,
		},
	}
	r.review = &nodev1.Review{Workspace: "workspaces/trizano", Rev: 1, Availability: nodev1.ReviewAvailability_REVIEW_AVAILABILITY_AVAILABLE, Files: []*nodev1.ReviewFile{
		{Path: "native/app/app.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE, Added: 3, Removed: 1},
		{Path: "native/app/gitpane/pane.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD, Added: 6},
	}}
	return r
}

// lines counts the lines a patch adds and deletes.
func lines(patch string) (adds, dels int32) {
	for _, l := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(l, "+++"), strings.HasPrefix(l, "---"):
		case strings.HasPrefix(l, "+"):
			adds++
		case strings.HasPrefix(l, "-"):
			dels++
		}
	}
	return adds, dels
}

// status is the repository's status of a work tree: the main one's changes,
// or a linked one's change of its own.
func (r *repo) status(worktree string) *nodev1.GitStatus {
	if worktree == linkedTree {
		a, d := lines(notesPatch)
		return &nodev1.GitStatus{
			Repository: true, Root: linkedTree, Branch: "feat/review", Head: r.trees[1].Head[:7], Insertions: a, Deletions: d,
			Files: []*nodev1.GitFile{{Path: "notes.txt", Unstaged: newFile, Insertions: a, Deletions: d}},
		}
	}
	st := &nodev1.GitStatus{Repository: true, Root: repoRoot, Branch: "feat/native", Head: r.commits[0].ShortSha, Upstream: r.upstream, Ahead: r.ahead}
	for _, f := range r.files {
		a, d := lines(f.both)
		if f.binary {
			a, d = 0, 0
		}
		st.Files = append(st.Files, &nodev1.GitFile{Path: f.path, Staged: f.staged, Unstaged: f.unstaged, Insertions: a, Deletions: d, Binary: f.binary})
		st.Insertions += a
		st.Deletions += d
	}
	return st
}

// patch is the patch of a scope, of one file when path is not "".
func (r *repo) patch(req interface {
	GetWorktree() string
	GetScope() nodev1.GitDiffScope
	GetCommit() string
}, path string) string {
	if req.GetCommit() != "" {
		return panePatch
	}
	if req.GetWorktree() == linkedTree {
		return notesPatch
	}
	var b strings.Builder
	for _, f := range r.files {
		if path != "" && f.path != path {
			continue
		}
		switch req.GetScope() {
		case nodev1.GitDiffScope_GIT_DIFF_SCOPE_STAGED:
			b.WriteString(f.index)
		case nodev1.GitDiffScope_GIT_DIFF_SCOPE_UNSTAGED:
			b.WriteString(f.tree)
		default:
			b.WriteString(f.both)
		}
	}
	return b.String()
}

// gitService is the GitService of a node of the fixture's: Mac mini's
// trizano is the repository above, the other workspaces none.
type gitService struct {
	nodev1connect.GitServiceClient
	a *actions
}

// repoOf is the repository of a workspace, nil for one that is none.
func (g gitService) repoOf(workspace string) *repo {
	if workspace != "workspaces/trizano" {
		return nil
	}
	if g.a.repo == nil {
		g.a.repo = newRepo(time.Now())
	}
	return g.a.repo
}

func (g gitService) GetGitStatus(_ context.Context, req *nodev1.GetGitStatusRequest) (*nodev1.GetGitStatusResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	if r == nil {
		return &nodev1.GetGitStatusResponse{Status: &nodev1.GitStatus{}}, nil
	}
	return &nodev1.GetGitStatusResponse{Status: r.status(req.GetWorktree())}, nil
}

func (g gitService) GetGitDiff(_ context.Context, req *nodev1.GetGitDiffRequest) (*nodev1.GetGitDiffResponse, error) {
	return &nodev1.GetGitDiffResponse{UnifiedDiff: g.repoOf(req.GetWorkspace()).patch(req, req.GetPath())}, nil
}

func (g gitService) GetGitDiffSummary(_ context.Context, req *nodev1.GetGitDiffSummaryRequest) (*nodev1.GetGitDiffSummaryResponse, error) {
	res := &nodev1.GetGitDiffSummaryResponse{}
	for _, section := range strings.Split(g.repoOf(req.GetWorkspace()).patch(req, ""), "diff --git ")[1:] {
		path := section[strings.Index(section, " b/")+3 : strings.IndexByte(section, '\n')]
		a, d := lines(section)
		f := &nodev1.GitDiffFile{Path: path, Change: modified, Insertions: a, Deletions: d, Binary: strings.Contains(section, "Binary files")}
		switch {
		case strings.Contains(section, "new file mode"):
			f.Change = added
		case strings.Contains(section, "deleted file mode"):
			f.Change = deleted
		}
		res.Files = append(res.Files, f)
		res.Insertions += a
		res.Deletions += d
	}
	return res, nil
}

func (g gitService) ListCommits(_ context.Context, req *nodev1.ListCommitsRequest) (*nodev1.ListCommitsResponse, error) {
	all := g.repoOf(req.GetWorkspace()).commits
	limit := int(cmp.Or(req.GetLimit(), 50))
	from := min(int(req.GetSkip()), len(all))
	to := min(from+limit, len(all))
	return &nodev1.ListCommitsResponse{Commits: all[from:to], HasMore: to < len(all)}, nil
}

func (g gitService) ListBranches(context.Context, *nodev1.ListBranchesRequest) (*nodev1.ListBranchesResponse, error) {
	return &nodev1.ListBranchesResponse{Branches: []*nodev1.Branch{
		{Name: "feat/native", Current: true, Upstream: "origin/feat/native"},
		{Name: "feat/review"},
		{Name: "main", Upstream: "origin/main"},
		{Name: "origin/feat/native", Remote: true},
		{Name: "origin/main", Remote: true},
	}}, nil
}

// pick reports whether a request names a file: by its path, all of them, or
// in a patch.
func pick(paths []string, all bool, patch string) func(*change) bool {
	return func(f *change) bool {
		return all || slices.Contains(paths, f.path) || patch != "" && strings.Contains(patch, "a/"+f.path+" ")
	}
}

func (g gitService) StageFiles(_ context.Context, req *nodev1.StageFilesRequest) (*nodev1.StageFilesResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	picked := pick(req.GetPaths(), req.GetAll(), req.GetPatch())
	for _, f := range r.files {
		if picked(f) && f.unstaged != 0 {
			f.staged, f.unstaged, f.index, f.tree = cmpChange(f.staged, f.unstaged), 0, f.both, ""
		}
	}
	return &nodev1.StageFilesResponse{Status: r.status("")}, nil
}

// cmpChange is what the index holds of a file once its change in the work
// tree is staged too.
func cmpChange(staged, unstaged nodev1.GitChange) nodev1.GitChange {
	switch {
	case staged != 0:
		return staged
	case unstaged == newFile:
		return added
	}
	return unstaged
}

func (g gitService) UnstageFiles(_ context.Context, req *nodev1.UnstageFilesRequest) (*nodev1.UnstageFilesResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	picked := pick(req.GetPaths(), req.GetAll(), req.GetPatch())
	for _, f := range r.files {
		if picked(f) && f.staged != 0 {
			back := f.staged
			if back == added {
				back = newFile
			}
			f.unstaged, f.staged, f.tree, f.index = back, 0, f.both, ""
		}
	}
	return &nodev1.UnstageFilesResponse{Status: r.status("")}, nil
}

func (g gitService) DiscardFiles(_ context.Context, req *nodev1.DiscardFilesRequest) (*nodev1.DiscardFilesResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	r.files = slices.DeleteFunc(r.files, func(f *change) bool {
		if !slices.Contains(req.GetPaths(), f.path) {
			return false
		}
		f.unstaged, f.tree, f.both = 0, "", f.index
		return f.staged == 0
	})
	return &nodev1.DiscardFilesResponse{Status: r.status("")}, nil
}

// CommitChanges commits what is staged, which the branch then leads its
// upstream by.
func (g gitService) CommitChanges(_ context.Context, req *nodev1.CommitChangesRequest) (*nodev1.CommitChangesResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	if !slices.ContainsFunc(r.files, func(f *change) bool { return f.staged != 0 }) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "没有已暂存的改动")
	}
	s := fmt.Sprintf("%x", sha1.Sum([]byte(req.GetMessage()+r.commits[0].Sha)))
	c := &nodev1.Commit{Sha: s, ShortSha: s[:7], Subject: req.GetMessage(), Author: "me", Time: timestamppb.Now(), Refs: []string{"HEAD -> feat/native"}, Parents: []string{r.commits[0].Sha}}
	was := proto.Clone(r.commits[0]).(*nodev1.Commit)
	was.Refs = nil
	r.commits = append([]*nodev1.Commit{c, was}, r.commits[1:]...)
	r.files = slices.DeleteFunc(r.files, func(f *change) bool {
		f.staged, f.index, f.both = 0, "", f.tree
		return f.unstaged == 0
	})
	r.ahead++
	return &nodev1.CommitChangesResponse{Commit: c, Status: r.status("")}, nil
}

func (g gitService) PushBranch(_ context.Context, req *nodev1.PushBranchRequest) (*nodev1.PushBranchResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	if req.GetSetUpstream() {
		r.upstream = "origin/feat/native"
	}
	r.ahead = 0
	return &nodev1.PushBranchResponse{Output: "To github.com:me/trizano.git\n   " + r.commits[1].ShortSha + ".." + r.commits[0].ShortSha + "  feat/native -> feat/native", Status: r.status("")}, nil
}

func (g gitService) ListWorktrees(_ context.Context, req *nodev1.ListWorktreesRequest) (*nodev1.ListWorktreesResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	if r == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "不在 git 仓库中")
	}
	return &nodev1.ListWorktreesResponse{Worktrees: r.trees, DefaultBaseRef: "origin/main"}, nil
}

// RemoveWorktree refuses a work tree with changes unless forced, as git does.
func (g gitService) RemoveWorktree(_ context.Context, req *nodev1.RemoveWorktreeRequest) (*nodev1.RemoveWorktreeResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	i := slices.IndexFunc(r.trees, func(w *nodev1.Worktree) bool { return w.GetPath() == req.GetWorktree() })
	if r.trees[i].GetChangedFiles() > 0 && !req.GetForce() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Sprintf("'%s' contains modified or untracked files, use --force to delete it", req.GetWorktree()))
	}
	r.trees = slices.Delete(slices.Clone(r.trees), i, i+1)
	return &nodev1.RemoveWorktreeResponse{}, nil
}

// reviewService is the ReviewService of a node of the fixture's: trizano's
// two files await review.
type reviewService struct {
	nodev1connect.ReviewServiceClient
	g gitService
}

func (s reviewService) review(workspace string) *nodev1.Review {
	if r := s.g.repoOf(workspace); r != nil {
		return r.review
	}
	return &nodev1.Review{Workspace: workspace, Availability: nodev1.ReviewAvailability_REVIEW_AVAILABILITY_AVAILABLE}
}

func (s reviewService) GetReview(_ context.Context, req *nodev1.GetReviewRequest) (*nodev1.GetReviewResponse, error) {
	return &nodev1.GetReviewResponse{Review: s.review(req.GetWorkspace())}, nil
}

// GetReviewFile answers with the texts the review's patches went between.
func (s reviewService) GetReviewFile(_ context.Context, req *nodev1.GetReviewFileRequest) (*nodev1.GetReviewFileResponse, error) {
	if req.GetPath() == "native/app/gitpane/pane.go" {
		return &nodev1.GetReviewFileResponse{Text: "// Package gitpane is the Git pane.\npackage gitpane\n\nfunc View() {\n\tui.Text(\"Git\")\n}\n", Exists: true}, nil
	}
	base := "import (\n\t\"composer\"\n\t\"icon\"\n)\n\nfunc stage() {\n\tcomposer.View(m, act, key, composer.Slots{Model: composer.Describe})\n}\n"
	text := "import (\n\t\"composer\"\n\t\"gitpane\"\n\t\"icon\"\n)\n\nfunc stage() {\n\tslots := composer.Slots{Model: composer.Describe, Above: gitpane.Dock}\n\tcomposer.View(m, act, key, slots)\n}\n"
	return &nodev1.GetReviewFileResponse{BaseText: base, BaseExists: true, Text: text, Exists: true}, nil
}

// settle takes the paths out of the review, all of them when none is named.
func (s reviewService) settle(workspace string, paths []string) *nodev1.Review {
	r := proto.Clone(s.review(workspace)).(*nodev1.Review)
	r.Files = slices.DeleteFunc(r.Files, func(f *nodev1.ReviewFile) bool { return len(paths) == 0 || slices.Contains(paths, f.GetPath()) })
	r.Rev++
	s.g.repoOf(workspace).review = r
	return r
}

func (s reviewService) AcceptFiles(_ context.Context, req *nodev1.AcceptFilesRequest) (*nodev1.AcceptFilesResponse, error) {
	return &nodev1.AcceptFilesResponse{Review: s.settle(req.GetWorkspace(), req.GetPaths())}, nil
}

func (s reviewService) RejectFiles(_ context.Context, req *nodev1.RejectFilesRequest) (*nodev1.RejectFilesResponse, error) {
	return &nodev1.RejectFilesResponse{Review: s.settle(req.GetWorkspace(), req.GetPaths())}, nil
}
