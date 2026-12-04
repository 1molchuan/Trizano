package node

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/git"
)

// The Connect handlers of GitService. They only translate requests; the
// behavior lives in git.

type gitService struct{ n *Node }

func (s gitService) GetGitStatus(ctx context.Context, req *nodev1.GetGitStatusRequest) (*nodev1.GetGitStatusResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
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
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	return git.Diff(ctx, dir, req)
}

func (s gitService) ListCommits(ctx context.Context, req *nodev1.ListCommitsRequest) (*nodev1.ListCommitsResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	n, err := limit(req.Limit, 50)
	if err != nil {
		return nil, err
	}
	commits, hasMore, err := git.Commits(ctx, dir, cmp.Or(req.Ref, "HEAD"), req.AllRefs, n, int(req.Skip))
	if err != nil {
		return nil, err
	}
	return &nodev1.ListCommitsResponse{Commits: commits, HasMore: hasMore}, nil
}

func (s gitService) ListBranches(ctx context.Context, req *nodev1.ListBranchesRequest) (*nodev1.ListBranchesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	branches, err := git.Branches(ctx, dir)
	if err != nil {
		return nil, err
	}
	return &nodev1.ListBranchesResponse{Branches: branches}, nil
}

// SwitchBranch refuses while an agent works anywhere in the work tree: its
// changes would land on the other branch.
func (s gitService) SwitchBranch(ctx context.Context, req *nodev1.SwitchBranchRequest) (*nodev1.SwitchBranchResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	root, err := git.Root(ctx, dir)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(s.n.sessions.List(), func(sess *nodev1.Session) bool {
		if sess.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			return false
		}
		path := sess.WorktreePath
		if path == "" {
			path, _ = s.n.workspaces.Path(sess.Workspace)
		}
		rel, err := filepath.Rel(root, path)
		return err == nil && filepath.IsLocal(rel)
	}) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "有会话正在工作，等它结束再切换分支")
	}
	if err := s.n.review.RunGitOp(ctx, req.Workspace, dir, func() error {
		return git.Switch(ctx, dir, req.Branch, req.Create)
	}); err != nil {
		return nil, err
	}
	st, err := git.Status(ctx, dir)
	if err != nil {
		return nil, err
	}
	return &nodev1.SwitchBranchResponse{Status: st}, nil
}

func (s gitService) StageFiles(ctx context.Context, req *nodev1.StageFilesRequest) (*nodev1.StageFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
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
	dir, err := s.n.workspaces.Path(req.Workspace)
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
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	var st *nodev1.GitStatus
	if err := s.n.review.RunGitOp(ctx, req.Workspace, dir, func() error {
		var err error
		st, err = git.Discard(ctx, dir, req.Paths)
		return err
	}); err != nil {
		return nil, err
	}
	return &nodev1.DiscardFilesResponse{Status: st}, nil
}

func (s gitService) CommitChanges(ctx context.Context, req *nodev1.CommitChangesRequest) (*nodev1.CommitChangesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	var c *nodev1.Commit
	var st *nodev1.GitStatus
	if err := s.n.review.RunGitOp(ctx, req.Workspace, dir, func() error {
		var err error
		c, st, err = git.Commit(ctx, dir, req.Message, req.Amend)
		return err
	}); err != nil {
		return nil, err
	}
	return &nodev1.CommitChangesResponse{Commit: c, Status: st}, nil
}

func (s gitService) PushBranch(ctx context.Context, req *nodev1.PushBranchRequest) (*nodev1.PushBranchResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	out, st, err := git.Push(ctx, dir, req.SetUpstream)
	if err != nil {
		return nil, err
	}
	return &nodev1.PushBranchResponse{Output: out, Status: st}, nil
}

// Placeholders until the worktree view lands (docs/plans/issue6-git-worktree.md).

func (s gitService) ListWorktrees(context.Context, *nodev1.ListWorktreesRequest) (*nodev1.ListWorktreesResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "尚未实现")
}

func (s gitService) RemoveWorktree(context.Context, *nodev1.RemoveWorktreeRequest) (*nodev1.RemoveWorktreeResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "尚未实现")
}

func (s gitService) GetGitDiffSummary(context.Context, *nodev1.GetGitDiffSummaryRequest) (*nodev1.GetGitDiffSummaryResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "尚未实现")
}
