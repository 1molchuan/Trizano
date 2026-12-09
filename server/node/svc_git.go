package node

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/git"
)

// The Connect handlers of GitService. They only translate requests; the
// behavior lives in git.

type gitService struct{ n *Node }

// resolveGitDir validates workspace and, when worktree is non-empty, requires
// it to exactly match a non-prunable worktree of that workspace's repository.
func (s gitService) resolveGitDir(ctx context.Context, workspace, worktree string) (string, error) {
	dir, err := s.n.workspaces.Path(workspace)
	if err != nil {
		return "", err
	}
	if worktree == "" {
		return dir, nil
	}
	wt, err := git.ResolveWorktree(ctx, dir, worktree)
	if err != nil {
		return "", err
	}
	return wt.Path, nil
}

// runGitOp routes mutations on the workspace itself through the review manager
// so pending reviews stay aligned; linked worktrees bypass review tracking.
func (s gitService) runGitOp(ctx context.Context, workspace, dir, worktree string, fn func() error) error {
	if worktree == "" {
		return s.n.review.RunGitOp(ctx, workspace, dir, fn)
	}
	return fn()
}

func (s gitService) GetGitStatus(ctx context.Context, req *nodev1.GetGitStatusRequest) (*nodev1.GetGitStatusResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	st, err := git.Status(ctx, dir)
	if err != nil {
		return nil, err
	}
	return &nodev1.GetGitStatusResponse{Status: st}, nil
}

func (s gitService) GetGitDiff(ctx context.Context, req *nodev1.GetGitDiffRequest) (*nodev1.GetGitDiffResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	return git.Diff(ctx, dir, req)
}

func (s gitService) GetGitDiffSummary(ctx context.Context, req *nodev1.GetGitDiffSummaryRequest) (*nodev1.GetGitDiffSummaryResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	return git.DiffSummary(ctx, dir, req)
}

func (s gitService) ListCommits(ctx context.Context, req *nodev1.ListCommitsRequest) (*nodev1.ListCommitsResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	n, err := limit(req.Limit, 50)
	if err != nil {
		return nil, err
	}
	if req.Skip < 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "skip 不能是负数：%d", req.Skip)
	}
	commits, hasMore, err := git.Commits(ctx, dir, cmp.Or(req.Ref, "HEAD"), req.AllRefs, n, int(req.Skip))
	if err != nil {
		return nil, err
	}
	return &nodev1.ListCommitsResponse{Commits: commits, HasMore: hasMore}, nil
}

func (s gitService) ListBranches(ctx context.Context, req *nodev1.ListBranchesRequest) (*nodev1.ListBranchesResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	branches, err := git.Branches(ctx, dir)
	if err != nil {
		return nil, err
	}
	return &nodev1.ListBranchesResponse{Branches: branches}, nil
}

// refuseWhileRunning fails while a session runs a turn in the work tree of
// dir, whose files the change named by what would pull from under it.
func (s gitService) refuseWhileRunning(ctx context.Context, dir, what string) error {
	root, err := git.Root(ctx, dir)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(s.n.sessions.List(), func(sess *nodev1.Session) bool {
		if sess.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			return false
		}
		if sess.WorktreePath != "" {
			return sess.WorktreePath == root
		}
		wsPath, _ := s.n.workspaces.Path(sess.Workspace)
		return hasPathPrefix(wsPath, root)
	}) {
		return connect.NewError(connect.CodeFailedPrecondition, "有会话正在工作，等它结束再"+what)
	}
	return nil
}

// SwitchBranch refuses while an agent works in the target work tree: its
// changes would land on the other branch.
func (s gitService) SwitchBranch(ctx context.Context, req *nodev1.SwitchBranchRequest) (*nodev1.SwitchBranchResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	if err := s.refuseWhileRunning(ctx, dir, "切换分支"); err != nil {
		return nil, err
	}
	before := head(ctx, dir)
	if err := s.runGitOp(ctx, req.Workspace, dir, req.Worktree, func() error {
		return git.Switch(ctx, dir, req.Branch, req.Create)
	}); err != nil {
		return nil, err
	}
	if req.Worktree == "" {
		s.n.tellSwitched(ctx, dir, before)
	}
	st, err := git.Status(ctx, dir)
	if err != nil {
		return nil, err
	}
	return &nodev1.SwitchBranchResponse{Status: st}, nil
}

func (s gitService) StageFiles(ctx context.Context, req *nodev1.StageFilesRequest) (*nodev1.StageFilesResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	st, err := git.Stage(ctx, dir, req.Paths, req.All, req.Patch)
	if err != nil {
		return nil, err
	}
	return &nodev1.StageFilesResponse{Status: st}, nil
}

func (s gitService) UnstageFiles(ctx context.Context, req *nodev1.UnstageFilesRequest) (*nodev1.UnstageFilesResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	st, err := git.Unstage(ctx, dir, req.Paths, req.All, req.Patch)
	if err != nil {
		return nil, err
	}
	return &nodev1.UnstageFilesResponse{Status: st}, nil
}

func (s gitService) DiscardFiles(ctx context.Context, req *nodev1.DiscardFilesRequest) (*nodev1.DiscardFilesResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	var st *nodev1.GitStatus
	if err := s.runGitOp(ctx, req.Workspace, dir, req.Worktree, func() error {
		var err error
		st, err = git.Discard(ctx, dir, req.Paths)
		return err
	}); err != nil {
		return nil, err
	}
	if req.Worktree == "" {
		s.n.tellDiscarded(ctx, dir, req.Paths)
	}
	return &nodev1.DiscardFilesResponse{Status: st}, nil
}

func (s gitService) CommitChanges(ctx context.Context, req *nodev1.CommitChangesRequest) (*nodev1.CommitChangesResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	var c *nodev1.Commit
	var st *nodev1.GitStatus
	if err := s.runGitOp(ctx, req.Workspace, dir, req.Worktree, func() error {
		var err error
		c, st, err = git.Commit(ctx, dir, req.Message, req.Amend)
		return err
	}); err != nil {
		return nil, err
	}
	return &nodev1.CommitChangesResponse{Commit: c, Status: st}, nil
}

func (s gitService) PushBranch(ctx context.Context, req *nodev1.PushBranchRequest) (*nodev1.PushBranchResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	out, st, err := git.Push(ctx, dir, req.SetUpstream)
	if err != nil {
		return nil, err
	}
	return &nodev1.PushBranchResponse{Output: out, Status: st}, nil
}

func (s gitService) FetchRemote(ctx context.Context, req *nodev1.FetchRemoteRequest) (*nodev1.FetchRemoteResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	st, err := git.Fetch(ctx, dir, req.Remote)
	if err != nil {
		return nil, err
	}
	return &nodev1.FetchRemoteResponse{Status: st}, nil
}

// PullBranch refuses while an agent works in the work tree, as SwitchBranch
// does: the files it edits would change under it.
func (s gitService) PullBranch(ctx context.Context, req *nodev1.PullBranchRequest) (*nodev1.PullBranchResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	if err := s.refuseWhileRunning(ctx, dir, "拉取"); err != nil {
		return nil, err
	}
	out, st, err := git.Pull(ctx, dir, func(fn func() error) error {
		return s.runGitOp(ctx, req.Workspace, dir, req.Worktree, fn)
	})
	if err != nil {
		return nil, err
	}
	return &nodev1.PullBranchResponse{Output: out, Status: st}, nil
}

func (s gitService) BlameFile(ctx context.Context, req *nodev1.BlameFileRequest) (*nodev1.BlameFileResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	return git.Blame(ctx, dir, req.Path, req.Rev)
}

func (s gitService) ReadGitFile(ctx context.Context, req *nodev1.ReadGitFileRequest) (*nodev1.ReadGitFileResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	return git.ReadFile(ctx, dir, req.Path, req.Rev)
}

func (s gitService) ListWorktrees(ctx context.Context, req *nodev1.ListWorktreesRequest) (*nodev1.ListWorktreesResponse, error) {
	dir, err := s.resolveGitDir(ctx, req.Workspace, "")
	if err != nil {
		return nil, err
	}
	wts, base, err := git.ListWorktrees(ctx, dir)
	if err != nil {
		return nil, err
	}
	for _, ws := range s.n.workspaces.list() {
		var best *nodev1.Worktree
		for _, wt := range wts {
			if hasPathPrefix(ws.Path, wt.Path) && (best == nil || len(wt.Path) > len(best.Path)) {
				best = wt
			}
		}
		if best != nil {
			best.Workspaces = append(best.Workspaces, ws.Name)
		}
	}
	return &nodev1.ListWorktreesResponse{Worktrees: wts, DefaultBaseRef: base}, nil
}

func (s gitService) RemoveWorktree(ctx context.Context, req *nodev1.RemoveWorktreeRequest) (*nodev1.RemoveWorktreeResponse, error) {
	wsDir, err := s.resolveGitDir(ctx, req.Workspace, "")
	if err != nil {
		return nil, err
	}
	wt, err := git.LookupWorktree(ctx, wsDir, req.Worktree)
	if err != nil {
		return nil, err
	}
	var unarchived bool
	for _, sess := range s.n.sessions.List() {
		if sess.WorktreePath != wt.Path {
			continue
		}
		if sess.State == nodev1.SessionState_SESSION_STATE_RUNNING {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "该 worktree 上有正在运行的会话，请先停止后再移除")
		}
		if sess.ArchiveTime == nil {
			unarchived = true
		}
	}
	if unarchived {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "该 worktree 上有未归档的会话，请先归档后再移除")
	}
	if err := git.RemoveWorktree(ctx, wsDir, wt.Path, req.Force, req.DeleteBranch); err != nil {
		return nil, err
	}
	return &nodev1.RemoveWorktreeResponse{}, nil
}

// hasPathPrefix says whether path is prefix or lies inside it; both have forward slashes.
func hasPathPrefix(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}
