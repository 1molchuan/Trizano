package git

import (
	"context"
	"errors"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// RemoteOp is what a work tree does with its remote: fetch, pull or push.
type RemoteOp string

const (
	Fetching RemoteOp = "fetch"
	Pulling  RemoteOp = "pull"
	Pushing  RemoteOp = "push"
)

// Failure is what a failed remote operation says to the person.
type Failure struct {
	Message string
	// Command, when not empty, repeats the operation where git can ask for a
	// login or a host key, which the node cannot: the line to type in a
	// terminal of the machine.
	Command string
}

// outdated is what a node too old to have a call answers the person who asked
// for it.
const outdated = "这台机器的节点版本过旧，升级节点后可用"

// FailureOf is what to tell of a remote operation that failed with err. A node
// that does not have the call is too old, and the person asked for it.
func FailureOf(err error) Failure {
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		return Failure{Message: outdated}
	}
	f := Failure{Message: message(err)}
	if ce := new(connect.Error); errors.As(err, &ce) {
		for _, d := range ce.Details() {
			// A detail of another kind is none of ours.
			var rf nodev1.GitRemoteFailure
			if connectproto.ErrorDetailToAny(d).UnmarshalTo(&rf) == nil {
				f.Command = rf.GetTerminalCommand()
			}
		}
	}
	return f
}

// remote runs a remote operation of a work tree, which the tree's Remote
// shows while it lasts, and takes the status it answers with as the tree's.
// done is told how it ended, in either case.
func (g *Git) remote(scope state.Scope, key Key, op RemoteOp, call func(context.Context, nodev1connect.GitServiceClient) (Result, error), done func(Result, error)) {
	t := g.tree(key)
	t.Remote.Set(op)
	var res Result
	scope.Do(func(ctx context.Context) error {
		var err error
		res, err = call(ctx, g.act.Node(key.Node).Git)
		return err
	}, func(err error) {
		t.Remote.Set("")
		if err == nil {
			t.put(res.Status, true, "")
		}
		done(res, err)
	})
}

// FetchRemote fetches the branch's upstream remote.
func (g *Git) FetchRemote(scope state.Scope, key Key, done func(Result, error)) {
	g.remote(scope, key, Fetching, func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.FetchRemote(ctx, &nodev1.FetchRemoteRequest{Workspace: key.Workspace, Worktree: key.Worktree})
		return Result{Status: res.GetStatus()}, err
	}, done)
}

// PullBranch moves the branch to its upstream, which it only fast-forwards.
func (g *Git) PullBranch(scope state.Scope, key Key, done func(Result, error)) {
	g.remote(scope, key, Pulling, func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.PullBranch(ctx, &nodev1.PullBranchRequest{Workspace: key.Workspace, Worktree: key.Worktree})
		return Result{Status: res.GetStatus(), Output: res.GetOutput()}, err
	}, done)
}

// PushBranch pushes the branch, to a new upstream on origin with setUpstream.
func (g *Git) PushBranch(scope state.Scope, key Key, setUpstream bool, done func(Result, error)) {
	g.remote(scope, key, Pushing, func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.PushBranch(ctx, &nodev1.PushBranchRequest{Workspace: key.Workspace, Worktree: key.Worktree, SetUpstream: setUpstream})
		return Result{Status: res.GetStatus(), Output: res.GetOutput()}, err
	}, done)
}
