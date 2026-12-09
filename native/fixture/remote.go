package fixture

import (
	"context"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// RemoteMode is how the remote of Mac mini's trizano answers a fetch, a pull
// and a push.
type RemoteMode int

const (
	// RemoteWorks has new commits to fetch and pulls them.
	RemoteWorks RemoteMode = iota
	// RemoteDiverged has a branch that cannot be fast-forwarded.
	RemoteDiverged
	// RemoteNeedsLogin wants a login the node has not.
	RemoteNeedsLogin
	// RemoteOldNode is a node of an earlier version, which has neither fetch
	// nor pull.
	RemoteOldNode
)

// fetchedCommits is how many commits a fetch finds on the remote.
const fetchedCommits = 3

// SetGitRemote sets how the remote of Mac mini's trizano answers, and how many
// commits the upstream is ahead of the branch before any fetch.
func SetGitRemote(act state.Actions, mode RemoteMode, behind int32) {
	a := act.(*actions)
	r := gitService{a: a}.repoOf("workspaces/trizano")
	r.remote, r.behind = mode, behind
}

// needsLogin is what a node answers for a remote that wants a login: the
// command to run in a terminal of the machine is in the error's detail.
func needsLogin(command string) error {
	detail, err := connectproto.NewErrorDetail(&nodev1.GitRemoteFailure{Kind: nodev1.GitRemoteFailure_KIND_AUTH, TerminalCommand: command})
	if err != nil {
		panic(err)
	}
	return connect.NewError(connect.CodeUnauthenticated, "远程仓库需要认证，这台机器上的 git 没有可用的凭据（节点不会弹出输入框）。请在这台机器的终端里执行 "+command+"，按提示登录或配置凭据后再试（git：fatal: could not read Username）").WithDetail(detail)
}

func (g gitService) FetchRemote(_ context.Context, req *nodev1.FetchRemoteRequest) (*nodev1.FetchRemoteResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	switch r.remote {
	case RemoteOldNode:
		return nil, connect.NewError(connect.CodeUnimplemented, "unknown method FetchRemote")
	case RemoteNeedsLogin:
		return nil, needsLogin("git -C " + repoRoot + " fetch --prune")
	}
	if r.behind == 0 {
		r.behind = fetchedCommits
	}
	return &nodev1.FetchRemoteResponse{Status: r.status(req.GetWorktree())}, nil
}

func (g gitService) PullBranch(_ context.Context, req *nodev1.PullBranchRequest) (*nodev1.PullBranchResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	switch r.remote {
	case RemoteOldNode:
		return nil, connect.NewError(connect.CodeUnimplemented, "unknown method PullBranch")
	case RemoteNeedsLogin:
		return nil, needsLogin("git -C " + repoRoot + " pull --ff-only --no-rebase")
	case RemoteDiverged:
		return nil, connect.NewError(connect.CodeAborted, "本地分支和 "+r.upstream+" 已经分叉，只能快进拉取。请在终端里用 git rebase "+r.upstream+" 或 git merge "+r.upstream+" 合并后再试")
	}
	r.behind = 0
	return &nodev1.PullBranchResponse{Output: "Fast-forward", Status: r.status(req.GetWorktree())}, nil
}
