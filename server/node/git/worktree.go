package git

import (
	"bytes"
	"cmp"
	"context"
	"os"
	"path/filepath"
	"strings"

	"connectrpc.com/connect/v2"
)

// Worktree describes an isolated git worktree created for a delegated session.
type Worktree struct {
	Path       string
	Branch     string
	BaseCommit string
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

// RemoveWorktree safely removes a previously created linked git worktree.
// If the worktree directory is already absent it prunes stale metadata; if it
// has uncommitted or untracked changes it refuses without destroying data.
func RemoveWorktree(ctx context.Context, repoDir, worktreePath string) error {
	worktreePath = strings.TrimSpace(worktreePath)
	if worktreePath == "" {
		return nil
	}
	if _, err := os.Lstat(worktreePath); os.IsNotExist(err) {
		_, _ = run(ctx, repoDir, "-c", "core.fsmonitor=false", "worktree", "prune")
		return nil
	}
	if _, err := run(ctx, repoDir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null",
		"worktree", "remove", worktreePath); err != nil {
		return connect.Errorf(connect.CodeFailedPrecondition, "Worktree 存在未提交改动或无法清理，已保留目录 %s：%v", worktreePath, err)
	}
	return nil
}

// mainWorktreeRoot returns the main repository root even when dir is a
// subdirectory or a linked worktree.
func mainWorktreeRoot(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "-c", "core.fsmonitor=false", "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", connect.Errorf(connect.CodeFailedPrecondition, "%s 不是有效的 git 仓库：%v", dir, err)
	}
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if path, ok := bytes.CutPrefix(entry, []byte("worktree ")); ok {
			p := string(path)
			if p != "" {
				return p, nil
			}
		}
	}
	return "", connect.Errorf(connect.CodeFailedPrecondition, "无法确定 %s 的主仓库目录", dir)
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
