package git

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Worktree describes an isolated git worktree created for a delegated session.
type Worktree struct {
	Path       string
	Branch     string
	BaseCommit string
}

// WorktreeInfo is one entry from `git worktree list --porcelain -z`.
type WorktreeInfo struct {
	Path       string
	Branch     string
	Head       string
	Main       bool
	Locked     bool
	LockReason string
	Prunable   bool
	Bare       bool
}

// Removable reports why the worktree cannot be removed, or nil if it may be.
func (w WorktreeInfo) Removable() error {
	if w.Main {
		return connect.NewError(connect.CodeFailedPrecondition, "不能移除主 worktree")
	}
	if w.Locked {
		if w.LockReason != "" {
			return connect.Errorf(connect.CodeFailedPrecondition, "worktree 已锁定（%s），不能移除", w.LockReason)
		}
		return connect.NewError(connect.CodeFailedPrecondition, "worktree 已锁定，不能移除")
	}
	return nil
}

// CreateWorktree creates a new git worktree on a fresh branch rooted at
// <dirname(main)>/<basename(main)>.worktrees/<sanitized-branch>. It refuses to
// run when the repository has an active merge/rebase or unresolved conflicts,
// disables git hooks during checkout, and never copies uncommitted changes.
func CreateWorktree(ctx context.Context, repoDir, branch, baseRef string) (Worktree, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" || strings.HasPrefix(branch, "-") {
		return Worktree{}, connect.Errorf(connect.CodeInvalidArgument, "无效的 worktree 分支名：%q", branch)
	}
	if _, err := run(ctx, repoDir, "check-ref-format", "--branch", branch); err != nil {
		return Worktree{}, connect.Errorf(connect.CodeInvalidArgument, "无效的 git 分支名 %q：%v", branch, err)
	}

	mainRoot, err := mainWorktreeRoot(ctx, repoDir)
	if err != nil {
		return Worktree{}, err
	}
	if err := checkCleanGitState(ctx, repoDir); err != nil {
		return Worktree{}, err
	}

	baseRef = cmp.Or(strings.TrimSpace(baseRef), "HEAD")
	baseOut, err := run(ctx, repoDir, "rev-parse", "--verify", "--end-of-options", baseRef+"^{commit}")
	if err != nil {
		return Worktree{}, connect.Errorf(connect.CodeInvalidArgument, "找不到基线提交 %q：%v", baseRef, err)
	}
	baseSHA := strings.TrimSpace(string(baseOut))

	// Reject if the local branch already exists.
	if _, err := run(ctx, repoDir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return Worktree{}, connect.Errorf(connect.CodeAlreadyExists, "分支 %q 已存在，请换一个分支名", branch)
	}

	worktreesDir := filepath.Join(filepath.Dir(mainRoot), filepath.Base(mainRoot)+".worktrees")
	target := filepath.Join(worktreesDir, sanitizeBranchDir(branch))
	if _, err := os.Lstat(target); err == nil {
		return Worktree{}, connect.Errorf(connect.CodeAlreadyExists, "worktree 目录已存在：%s", target)
	}
	if err := os.MkdirAll(worktreesDir, 0o755); err != nil {
		return Worktree{}, connect.Errorf(connect.CodeInternal, "无法创建 worktree 父目录：%v", err)
	}

	if _, err := run(ctx, repoDir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null",
		"worktree", "add", "-b", branch, target, baseSHA); err != nil {
		return Worktree{}, err
	}
	return Worktree{
		Path:       target,
		Branch:     branch,
		BaseCommit: baseSHA,
	}, nil
}

// CheckWorktreeClean verifies that an existing linked git worktree has no
// uncommitted or untracked changes before stopping its session and removing it.
func CheckWorktreeClean(ctx context.Context, worktreePath string) error {
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return nil
	}
	if _, err := os.Lstat(worktreePath); os.IsNotExist(err) {
		return nil
	}
	out, err := run(ctx, worktreePath, "-c", "core.fsmonitor=false", "status", "--porcelain")
	if err != nil {
		return connect.Errorf(connect.CodeFailedPrecondition, "无法检查 Worktree 状态，已保留目录 %s：%v", worktreePath, err)
	}
	if len(bytes.TrimSpace(out)) > 0 {
		return connect.Errorf(connect.CodeFailedPrecondition, "Worktree 存在未提交改动，已保留目录 %s", worktreePath)
	}
	return nil
}

// RemoveWorktree removes a linked git worktree: with --force when force,
// pruning its record when its directory is gone, and deleting its branch with
// git branch -d when deleteBranch. One git no longer lists is removed already.
func RemoveWorktree(ctx context.Context, repoDir, worktreePath string, force, deleteBranch bool) error {
	entries, err := parseWorktrees(ctx, repoDir)
	if err != nil {
		return err
	}
	want := filepath.ToSlash(filepath.Clean(worktreePath))
	i := slices.IndexFunc(entries, func(e WorktreeInfo) bool { return e.Path == want })
	if i < 0 {
		return nil
	}
	wt := entries[i]
	if err := wt.Removable(); err != nil {
		return err
	}
	if wt.Prunable {
		_, err = run(ctx, repoDir, "-c", "core.fsmonitor=false", "worktree", "prune")
	} else {
		args := []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "worktree", "remove"}
		if force {
			args = append(args, "--force")
		}
		if _, err = run(ctx, repoDir, append(args, "--", worktreePath)...); err != nil {
			err = connect.Errorf(connect.CodeFailedPrecondition, "Worktree 存在未提交改动或无法清理，已保留目录 %s：%s", worktreePath, err.(*connect.Error).Message())
		}
	}
	if err != nil {
		return err
	}
	if deleteBranch && wt.Branch != "" {
		if _, err := run(ctx, repoDir, "-c", "core.fsmonitor=false", "branch", "-d", "--", wt.Branch); err != nil {
			return connect.Errorf(connect.CodeFailedPrecondition, "Worktree 已移除，但没有删除分支 %s：%s", wt.Branch, err.(*connect.Error).Message())
		}
	}
	return nil
}

// LookupWorktree finds worktree (exact match after Clean+ToSlash) among all
// non-bare entries of the repository at repoDir, including prunable ones.
func LookupWorktree(ctx context.Context, repoDir, worktree string) (WorktreeInfo, error) {
	if worktree == "" {
		return WorktreeInfo{}, connect.NewError(connect.CodeInvalidArgument, "worktree 路径不能为空")
	}
	entries, err := parseWorktrees(ctx, repoDir)
	if exitCode(err) == 128 {
		return WorktreeInfo{}, connect.Errorf(connect.CodeInvalidArgument, "worktree %q 不属于当前工作区仓库", worktree)
	}
	if err != nil {
		return WorktreeInfo{}, err
	}
	want := filepath.ToSlash(filepath.Clean(worktree))
	for _, e := range entries {
		if !e.Bare && e.Path == want {
			return e, nil
		}
	}
	return WorktreeInfo{}, connect.Errorf(connect.CodeInvalidArgument, "worktree %q 不属于当前工作区仓库", worktree)
}

// ResolveWorktree resolves worktree to an existing (non-prunable, non-bare)
// worktree of the repository at repoDir.
func ResolveWorktree(ctx context.Context, repoDir, worktree string) (WorktreeInfo, error) {
	wt, err := LookupWorktree(ctx, repoDir, worktree)
	if err != nil {
		return WorktreeInfo{}, err
	}
	if wt.Prunable {
		return WorktreeInfo{}, connect.Errorf(connect.CodeInvalidArgument, "worktree %q 目录不存在", worktree)
	}
	// Locked entries survive deletion. Check the checkout itself, including
	// the case where another repository has taken its place.
	if wt.Path != repoDir {
		common, err := CommonDir(ctx, repoDir)
		if err != nil {
			return WorktreeInfo{}, err
		}
		out, err := run(ctx, wt.Path, "rev-parse", "--show-toplevel", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return WorktreeInfo{}, err
		}
		if string(out) != wt.Path+"\n"+common+"\n" {
			return WorktreeInfo{}, connect.Errorf(connect.CodeFailedPrecondition, "worktree %q 已失效", wt.Path)
		}
	}
	return wt, nil
}

// WorkspaceName scopes editor resources to a checkout without registering a project.
func (wt WorktreeInfo) WorkspaceName(project, projectDir string) string {
	if wt.Path == projectDir {
		return project
	}
	return project + "." + base64.RawURLEncoding.EncodeToString([]byte(wt.Path))
}

// ListWorktrees lists the repository's worktrees (main first, then linked ones
// sorted by path), populates lightweight status with up to 4 concurrent git
// calls, and detects the default base ref for branch diffs.
func ListWorktrees(ctx context.Context, repoDir string) ([]*nodev1.Worktree, string, error) {
	entries, err := parseWorktrees(ctx, repoDir)
	if err != nil {
		return nil, "", err
	}
	wts := make([]*nodev1.Worktree, 0, len(entries))
	bare := make([]bool, 0, len(entries))
	seenSHA := make(map[string]bool)
	var shas []string
	for _, e := range entries {
		wt := &nodev1.Worktree{
			Path:       e.Path,
			Branch:     e.Branch,
			Head:       e.Head,
			Main:       e.Main,
			Locked:     e.Locked,
			LockReason: e.LockReason,
			Prunable:   e.Prunable,
		}
		wts = append(wts, wt)
		bare = append(bare, e.Bare)
		if e.Head != "" && !seenSHA[e.Head] {
			seenSHA[e.Head] = true
			shas = append(shas, e.Head)
		}
	}
	if len(shas) > 0 {
		info, err := headCommitInfo(ctx, repoDir, shas)
		if err != nil {
			return nil, "", err
		}
		for _, wt := range wts {
			if c, ok := info[wt.Head]; ok {
				wt.HeadSubject = c.subject
				wt.HeadTime = unix(c.timeStr)
			}
		}
	}
	const maxConcurrent = 4
	sem := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for i, wt := range wts {
		if wt.Prunable || bare[i] {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(wt *nodev1.Worktree) {
			defer wg.Done()
			defer func() { <-sem }()
			out, err := run(ctx, wt.Path, "-c", "core.fsmonitor=false", "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=normal")
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			st := &nodev1.GitStatus{}
			parseStatus(out, st)
			wt.Upstream = st.Upstream
			wt.Ahead = st.Ahead
			wt.Behind = st.Behind
			wt.ChangedFiles = int32(len(st.Files))
		}(wt)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, "", firstErr
	}
	slices.SortFunc(wts[1:], func(a, b *nodev1.Worktree) int { return cmp.Compare(a.Path, b.Path) })
	return wts, DefaultBaseRef(ctx, repoDir), nil
}

type headMeta struct {
	subject string
	timeStr string
}

func headCommitInfo(ctx context.Context, dir string, shas []string) (map[string]headMeta, error) {
	args := append([]string{"log", "--no-walk", "--ignore-missing", "--no-show-signature", "--format=%H%x1f%s%x1f%at%x1e"}, shas...)
	out, err := run(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	res := make(map[string]headMeta, len(shas))
	for rec := range strings.SplitSeq(string(out), "\x1e") {
		if rec = strings.TrimPrefix(rec, "\n"); rec == "" {
			continue
		}
		f := strings.Split(rec, "\x1f")
		if len(f) >= 3 {
			res[f[0]] = headMeta{subject: f[1], timeStr: f[2]}
		}
	}
	return res, nil
}

// DefaultBaseRef returns the repository's default base ref for branch diffs.
func DefaultBaseRef(ctx context.Context, dir string) string {
	if out, err := run(ctx, dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if ref := strings.TrimSpace(string(out)); ref != "" {
			return ref
		}
	}
	for _, name := range []string{"main", "master"} {
		if exists(ctx, dir, "refs/heads/"+name) {
			return name
		}
	}
	return ""
}

// CommonDir returns the canonicalized forward-slash path of the repository's
// git common directory for dir, or "" when dir is not inside a git work tree.
func CommonDir(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "rev-parse", "--git-common-dir")
	if exitCode(err) == 128 {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	p := strings.TrimSpace(string(out))
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return filepath.ToSlash(filepath.Clean(p)), nil
}

func parseWorktrees(ctx context.Context, dir string) ([]WorktreeInfo, error) {
	out, err := run(ctx, dir, "-c", "core.fsmonitor=false", "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var entries []WorktreeInfo
	var cur WorktreeInfo
	flush := func() {
		if cur.Path == "" {
			return
		}
		cur.Main = len(entries) == 0
		entries = append(entries, cur)
		cur = WorktreeInfo{}
	}
	for tok := range bytes.SplitSeq(out, []byte{0}) {
		s := string(tok)
		if s == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(s, "worktree "):
			cur.Path = filepath.ToSlash(filepath.Clean(strings.TrimPrefix(s, "worktree ")))
		case strings.HasPrefix(s, "HEAD "):
			if sha := strings.TrimPrefix(s, "HEAD "); strings.Trim(sha, "0") != "" {
				cur.Head = sha
			}
		case strings.HasPrefix(s, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(s, "branch "), "refs/heads/")
		case s == "locked":
			cur.Locked = true
		case strings.HasPrefix(s, "locked "):
			cur.Locked = true
			cur.LockReason = strings.TrimPrefix(s, "locked ")
		case s == "prunable" || strings.HasPrefix(s, "prunable "):
			cur.Prunable = true
		case s == "bare":
			cur.Bare = true
		}
	}
	flush()
	return entries, nil
}

// mainWorktreeRoot returns the main repository root even when dir is a
// subdirectory or a linked worktree.
func mainWorktreeRoot(ctx context.Context, dir string) (string, error) {
	entries, err := parseWorktrees(ctx, dir)
	if err != nil {
		return "", connect.Errorf(connect.CodeFailedPrecondition, "%s 不是有效的 git 仓库：%v", dir, err)
	}
	return filepath.FromSlash(entries[0].Path), nil
}

func checkCleanGitState(ctx context.Context, dir string) error {
	gitDirOut, err := run(ctx, dir, "rev-parse", "--git-dir")
	if err != nil {
		return err
	}
	gitDir := strings.TrimSpace(string(gitDirOut))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	for _, marker := range []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD"} {
		if _, err := os.Stat(filepath.Join(gitDir, marker)); err == nil {
			return connect.Errorf(connect.CodeFailedPrecondition, "仓库正在进行 merge/rebase/cherry-pick（检测到 %s），请先完成再创建 worktree", marker)
		}
	}
	unmerged, err := run(ctx, dir, "ls-files", "--unmerged")
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(unmerged)) > 0 {
		return connect.NewError(connect.CodeFailedPrecondition, "仓库存在未解决的冲突文件，请先解决再创建 worktree")
	}
	return nil
}

// sanitizeBranchDir maps a git branch name to a safe single directory name.
func sanitizeBranchDir(branch string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range branch {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if ok {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	s := strings.Trim(b.String(), ".-")
	if s == "" || s == "." || s == ".." {
		return "worktree"
	}
	return s
}
