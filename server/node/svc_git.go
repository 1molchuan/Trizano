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
	commits, err := git.Commits(ctx, dir, cmp.Or(req.Ref, "HEAD"), n)
	if err != nil {
		return nil, err
	}
	return &nodev1.ListCommitsResponse{Commits: commits}, nil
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
	if err := git.Switch(ctx, dir, req.Branch, req.Create); err != nil {
		return nil, err
	}
	st, err := git.Status(ctx, dir)
	if err != nil {
		return nil, err
	}
	return &nodev1.SwitchBranchResponse{Status: st}, nil
}
