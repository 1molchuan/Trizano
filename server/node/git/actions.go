package git

import (
	"bytes"
	"cmp"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// noPrompts keep git from asking a person who is not there: a node runs
// without a terminal, and a credential dialog would wait for a screen nobody
// looks at. A command that needs a login fails and says so instead.
var noPrompts = []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "SSH_ASKPASS_REQUIRE=never"}

// runWrite executes a mutating git command in dir (allowing index locks).
func runWrite(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.quotepath=false", "-c", "color.ui=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), noPrompts...), "GIT_LITERAL_PATHSPECS=1", "LC_ALL=C")
	// Without it a git killed for its context waits for the ssh or helper it
	// started, which holds the output open.
	cmd.WaitDelay = 5 * time.Second
	if len(stdin) > 0 {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.ToValidUTF8(cmp.Or(strings.TrimSpace(stderr.String()), strings.TrimSpace(stdout.String()), err.Error()), "\uFFFD")
		return stdout.Bytes(), connect.NewError(connect.CodeFailedPrecondition, msg).WithCause(err)
	}
	return stdout.Bytes(), nil
}

func validateRelPaths(root string, paths []string) ([]string, error) {
	cleanRoot := filepath.Clean(root)
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if filepath.IsAbs(p) || strings.HasPrefix(p, "-") {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "非法路径 %q", p)
		}
		cleaned := filepath.Clean(p)
		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "路径越界 %q", p)
		}
		joined := filepath.Join(cleanRoot, cleaned)
		rel, err := filepath.Rel(cleanRoot, joined)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "路径越界 %q", p)
		}
		out = append(out, filepath.ToSlash(cleaned))
	}
	return out, nil
}

// Stage stages files, all changes, or a unified diff patch into the git index.
func Stage(ctx context.Context, dir string, paths []string, all bool, patch string) (*nodev1.GitStatus, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "目录不在 git 仓库内")
	}
	switch {
	case patch != "":
		if _, err := runWrite(ctx, wt.root, []byte(patch), "apply", "--cached", "--unidiff-zero", "--whitespace=nowarn", "-"); err != nil {
			return nil, err
		}
	case all:
		if _, err := runWrite(ctx, wt.root, nil, "add", "-A"); err != nil {
			return nil, err
		}
	default:
		clean, err := validateRelPaths(wt.root, paths)
		if err != nil {
			return nil, err
		}
		if len(clean) == 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, "未指定要暂存的文件")
		}
		args := append([]string{"add", "-A", "--"}, clean...)
		if _, err := runWrite(ctx, wt.root, nil, args...); err != nil {
			return nil, err
		}
	}
	return Status(ctx, dir)
}

// Unstage unstages files, all staged changes, or reverse-applies a patch from the index.
func Unstage(ctx context.Context, dir string, paths []string, all bool, patch string) (*nodev1.GitStatus, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "目录不在 git 仓库内")
	}
	switch {
	case patch != "":
		if _, err := runWrite(ctx, wt.root, []byte(patch), "apply", "--cached", "--reverse", "--unidiff-zero", "--whitespace=nowarn", "-"); err != nil {
			return nil, err
		}
	case all:
		if wt.head == "" {
			if _, err := runWrite(ctx, wt.root, nil, "rm", "-r", "--cached", "--ignore-unmatch", "."); err != nil {
				return nil, err
			}
		} else {
			if _, err := runWrite(ctx, wt.root, nil, "reset", "HEAD", "--"); err != nil {
				return nil, err
			}
		}
	default:
		clean, err := validateRelPaths(wt.root, paths)
		if err != nil {
			return nil, err
		}
		if len(clean) == 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, "未指定要取消暂存的文件")
		}
		if wt.head == "" {
			args := append([]string{"rm", "-r", "--cached", "--ignore-unmatch", "--"}, clean...)
			if _, err := runWrite(ctx, wt.root, nil, args...); err != nil {
				return nil, err
			}
		} else {
			args := append([]string{"reset", "HEAD", "--"}, clean...)
			if _, err := runWrite(ctx, wt.root, nil, args...); err != nil {
				return nil, err
			}
		}
	}
	return Status(ctx, dir)
}

// DiscardPlan is what Discard is about to do, so that a caller can keep what
// it destroys.
type DiscardPlan struct {
	// Root is the work tree's top; the paths are relative to it.
	Root string
	// Targets are the files with changes in the work tree under the paths
	// asked for, each once.
	Targets []DiscardTarget

	head      string
	clean     []string
	untracked map[string]bool
	files     []*nodev1.GitFile
}

// DiscardTarget is a file Discard may change.
type DiscardTarget struct {
	Path      string
	Untracked bool
}

// PlanDiscard works out what discarding paths of the work tree of dir does.
func PlanDiscard(ctx context.Context, dir string, paths []string) (*DiscardPlan, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "目录不在 git 仓库内")
	}
	clean, err := validateRelPaths(wt.root, paths)
	if err != nil {
		return nil, err
	}
	if len(clean) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "未指定要放弃改动的文件")
	}
	st, err := Status(ctx, dir)
	if err != nil {
		return nil, err
	}
	plan := &DiscardPlan{Root: wt.root, head: wt.head, clean: clean, untracked: make(map[string]bool)}
	for _, f := range st.Files {
		if f.Unstaged == nodev1.GitChange_GIT_CHANGE_UNTRACKED && f.Staged == nodev1.GitChange_GIT_CHANGE_UNSPECIFIED {
			plan.untracked[f.Path] = true
		}
	}
	seen := make(map[string]bool)
	for _, f := range st.Files {
		if f.Unstaged == nodev1.GitChange_GIT_CHANGE_UNSPECIFIED || seen[f.Path] || !slices.ContainsFunc(clean, func(p string) bool { return under(f.Path, p) }) {
			continue
		}
		seen[f.Path] = true
		plan.Targets = append(plan.Targets, DiscardTarget{Path: f.Path, Untracked: plan.untracked[f.Path]})
		plan.files = append(plan.files, f)
	}
	return plan, nil
}

// under says whether path is p or lies in the directory p.
func under(path, p string) bool {
	return path == p || strings.HasPrefix(path, p+"/")
}

// Run discards: tracked files go back to the index, untracked ones are removed.
func (plan *DiscardPlan) Run(ctx context.Context, dir string) (*nodev1.GitStatus, error) {
	var tracked []string
	for _, p := range plan.clean {
		var ut, tr int
		for _, f := range plan.files {
			if under(f.Path, p) {
				if plan.untracked[f.Path] {
					ut++
				} else {
					tr++
				}
			}
		}
		if ut > 0 && tr == 0 {
			if err := os.RemoveAll(filepath.Join(plan.Root, filepath.FromSlash(p))); err != nil {
				return nil, connect.Errorf(connect.CodeInternal, "删除未跟踪文件 %s 失败：%v", p, err)
			}
			continue
		}
		for _, f := range plan.files {
			if under(f.Path, p) && plan.untracked[f.Path] {
				if err := os.Remove(filepath.Join(plan.Root, filepath.FromSlash(f.Path))); err != nil {
					return nil, connect.Errorf(connect.CodeInternal, "删除未跟踪文件 %s 失败：%v", f.Path, err)
				}
			}
		}
		tracked = append(tracked, p)
	}
	if len(tracked) > 0 {
		args := append([]string{"checkout", "--"}, tracked...)
		if _, err := runWrite(ctx, plan.Root, nil, args...); err != nil {
			// If a file was newly added to the index and deleted/modified, unstage then remove.
			if plan.head == "" {
				return nil, err
			}
			if _, rerr := runWrite(ctx, plan.Root, nil, append([]string{"checkout", "HEAD", "--"}, tracked...)...); rerr != nil {
				return nil, err
			}
		}
	}
	return Status(ctx, dir)
}

// Discard restores tracked files to index/HEAD and removes untracked files.
func Discard(ctx context.Context, dir string, paths []string) (*nodev1.GitStatus, error) {
	plan, err := PlanDiscard(ctx, dir, paths)
	if err != nil {
		return nil, err
	}
	return plan.Run(ctx, dir)
}

// Commit creates a commit from currently staged changes.
func Commit(ctx context.Context, dir, message string, amend bool) (*nodev1.Commit, *nodev1.GitStatus, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, "目录不在 git 仓库内")
	}
	msg := strings.TrimSpace(message)
	if msg == "" && !amend {
		return nil, nil, connect.NewError(connect.CodeInvalidArgument, "提交说明不能为空")
	}
	args := []string{"commit"}
	if amend {
		args = append(args, "--amend")
		if msg == "" {
			args = append(args, "--no-edit")
		} else {
			args = append(args, "-m", msg)
		}
	} else {
		args = append(args, "-m", msg)
	}
	if _, err := runWrite(ctx, wt.root, nil, args...); err != nil {
		return nil, nil, err
	}
	commits, _, err := Commits(ctx, dir, "HEAD", false, 1, 0)
	if err != nil {
		return nil, nil, err
	}
	var head *nodev1.Commit
	if len(commits) > 0 {
		head = commits[0]
	}
	st, err := Status(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	return head, st, nil
}

// Push pushes the current branch to its upstream (or sets upstream on origin).
func Push(ctx context.Context, dir string, setUpstream bool) (string, *nodev1.GitStatus, error) {
	wt, ok, err := find(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", nil, connect.NewError(connect.CodeFailedPrecondition, "目录不在 git 仓库内")
	}
	args := []string{"push"}
	if setUpstream {
		st, serr := Status(ctx, dir)
		if serr == nil && st.Branch != "" {
			args = append(args, "-u", "origin", st.Branch)
		}
	}
	unlock, err := lockRemote(ctx, wt.root)
	if err != nil {
		return "", nil, err
	}
	defer unlock()
	out, err := runWrite(ctx, wt.root, nil, args...)
	if err != nil {
		return "", nil, classify(err, wt.root, args)
	}
	st, err := Status(ctx, dir)
	if err != nil {
		return "", nil, err
	}
	return strings.TrimSpace(string(out)), st, nil
}
