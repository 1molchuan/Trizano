package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runCmd := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runCmd("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd("add", "README.md")
	runCmd("commit", "-m", "initial")
	return dir
}

func TestCreateWorktree(t *testing.T) {
	ctx := context.Background()
	repo := initTestRepo(t)
	// Dirty working tree file must NOT be copied into the worktree.
	if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("uncommitted"), 0o644); err != nil {
		t.Fatal(err)
	}

	wt, err := CreateWorktree(ctx, repo, "review/auth-check", "")
	if err != nil {
		t.Fatalf("CreateWorktree: %v", err)
	}
	wantPath := filepath.Join(filepath.Dir(repo), "app.worktrees", "review-auth-check")
	if wt.Path != wantPath {
		t.Fatalf("path = %q, want %q", wt.Path, wantPath)
	}
	if wt.Branch != "review/auth-check" {
		t.Fatalf("branch = %q", wt.Branch)
	}
	if len(wt.BaseCommit) != 40 {
		t.Fatalf("base commit = %q", wt.BaseCommit)
	}
	if _, err := os.Stat(filepath.Join(wt.Path, "README.md")); err != nil {
		t.Fatalf("expected README.md in worktree: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wt.Path, "dirty.txt")); !os.IsNotExist(err) {
		t.Fatalf("uncommitted file leaked into worktree")
	}

	// Creating from inside the linked worktree must still anchor under main repo's .worktrees.
	wt2, err := CreateWorktree(ctx, wt.Path, "fix/second", "HEAD")
	if err != nil {
		t.Fatalf("CreateWorktree from linked worktree: %v", err)
	}
	wantPath2 := filepath.Join(filepath.Dir(repo), "app.worktrees", "fix-second")
	if wt2.Path != wantPath2 {
		t.Fatalf("wt2.Path = %q, want %q", wt2.Path, wantPath2)
	}

	// Duplicate branch is rejected with AlreadyExists.
	_, err = CreateWorktree(ctx, repo, "review/auth-check", "")
	if connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Fatalf("duplicate branch err = %v, want AlreadyExists", err)
	}

	// Invalid branch name is rejected.
	_, err = CreateWorktree(ctx, repo, "-bad", "")
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("invalid branch err = %v, want InvalidArgument", err)
	}
}

func TestCreateWorktreeRejectsMergeInProgress(t *testing.T) {
	ctx := context.Background()
	repo := initTestRepo(t)
	if err := os.WriteFile(filepath.Join(repo, ".git", "MERGE_HEAD"), []byte("deadbeef\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := CreateWorktree(ctx, repo, "feature/x", "")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "MERGE_HEAD") {
		t.Fatalf("merge in progress err = %v", err)
	}
}

func TestRemoveWorktree(t *testing.T) {
	ctx := context.Background()
	repo := initTestRepo(t)
	wt, err := CreateWorktree(ctx, repo, "cleanup/test", "")
	if err != nil {
		t.Fatal(err)
	}
	// Dirty worktree must NOT be deleted.
	dirty := filepath.Join(wt.Path, "untracked.txt")
	if err := os.WriteFile(dirty, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveWorktree(ctx, repo, wt.Path); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("dirty remove err = %v, want FailedPrecondition", err)
	}
	if _, err := os.Stat(dirty); err != nil {
		t.Fatalf("dirty file was removed: %v", err)
	}
	// Once clean, RemoveWorktree succeeds cleanly.
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	if err := RemoveWorktree(ctx, repo, wt.Path); err != nil {
		t.Fatalf("clean RemoveWorktree: %v", err)
	}
	if _, err := os.Stat(wt.Path); !os.IsNotExist(err) {
		t.Fatalf("worktree directory still exists after removal")
	}
}
