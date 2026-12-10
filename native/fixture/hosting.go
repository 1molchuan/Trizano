package fixture

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hosting is where the remotes of Mac mini's trizano lie, as GetGitHosting
// tells.
type Hosting int

const (
	// HostingGitHub is a remote origin on GitHub, which main is the default
	// branch of, and the upstream of the branch is on.
	HostingGitHub Hosting = iota
	// HostingNone is a repository without a remote.
	HostingNone
	// HostingUnknown is a remote on a host that is no known platform.
	HostingUnknown
	// HostingOldNode is a node of an earlier version, which has no call for it.
	HostingOldNode
)

// SetGitHosting sets what Mac mini's trizano tells of its remotes.
func SetGitHosting(act state.Actions, mode Hosting) {
	gitService{a: act.(*actions)}.repoOf("workspaces/trizano").hosting = mode
}

func (g gitService) GetGitHosting(_ context.Context, req *nodev1.GetGitHostingRequest) (*nodev1.GetGitHostingResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	if r == nil {
		return &nodev1.GetGitHostingResponse{}, nil
	}
	head := r.trees[0].Head
	if req.GetWorktree() == linkedTree {
		head = r.trees[1].Head
	}
	res := &nodev1.GetGitHostingResponse{HeadSha: head}
	upstream := "origin"
	if req.GetWorktree() == linkedTree {
		upstream = ""
	}
	switch r.hosting {
	case HostingOldNode:
		return nil, connect.NewError(connect.CodeUnimplemented, "unknown method GetGitHosting")
	case HostingGitHub:
		res.Remotes = []*nodev1.GitRemote{{Name: "origin", Url: "git@github.com:acme/trizano.git", DefaultBranch: "main"}}
		res.UpstreamRemote = upstream
	case HostingUnknown:
		res.Remotes = []*nodev1.GitRemote{{Name: "origin", Url: "git@git.example.com:acme/trizano.git", DefaultBranch: "main"}}
		res.UpstreamRemote = upstream
	}
	return res, nil
}
