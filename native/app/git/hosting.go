package git

import (
	"context"
	"fmt"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/app/hosting"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What links to the platform that hosts a work tree's remotes are built from
// (package hosting): the node lists its remotes, asked for again when the
// work tree's branch, upstream or HEAD change. A node that has not the call
// leaves Tree.Hosting nil, and no link is offered.

// loadHosting asks the node for the remotes of a work tree whose status was
// just fetched, if it stands where it did not when they were last asked for.
func (g *Git) loadHosting(t *Tree, st *nodev1.GitStatus) {
	if t.noHosting || t.dead || len(t.users) == 0 {
		return
	}
	standing := ""
	if st.GetRepository() {
		standing = st.GetBranch() + "\x00" + st.GetUpstream() + "\x00" + st.GetHead()
	}
	if standing == t.hostedFor {
		return
	}
	t.hostedFor = standing
	if standing == "" {
		t.Hosting.Set(nil)
		return
	}
	var res *nodev1.GetGitHostingResponse
	t.users[0].scope.Do(func(ctx context.Context) (err error) {
		res, err = g.act.Node(t.key.Node).Git.GetGitHosting(ctx, &nodev1.GetGitHostingRequest{Workspace: t.key.Workspace, Worktree: t.key.Worktree})
		return err
	}, func(err error) {
		switch {
		case connect.CodeOf(err) == connect.CodeUnimplemented:
			t.noHosting = true
		case err != nil:
			g.m.Report(fmt.Errorf("读取远程仓库信息失败：%w", err))
		default:
			t.Hosting.Set(res)
		}
	})
}

// repo is what links are built from for the work tree as it stands, nil
// while the node has not said where its remotes are.
func (t *Tree) repo() *hosting.Repo {
	res, st := t.Hosting.Peek(), t.Status.Peek()
	if res == nil || st == nil {
		return nil
	}
	return hosting.NewRepo(st, res)
}

// Remotes reads what the links below depend on: a binding that shows
// something only while there is a link calls it first, to follow the work
// tree.
func (t *Tree) Remotes() { t.Hosting.Get(); t.Status.Get() }

// FileLink is the link to a file of the work tree on the platform of its
// remote, path as the workspace has it, the lines first to last from 1 (0
// for none); false when there is none: no remote or a host that is no
// platform, a file the remote cannot have yet, a node that cannot tell.
func (t *Tree) FileLink(path string, first, last int) (hosting.Link, bool) {
	r := t.repo()
	if r == nil {
		return hosting.Link{}, false
	}
	return r.File(t.Status.Peek().GetPrefix()+path, first, last)
}

// CommitLink is the link to a commit, by its full hash.
func (t *Tree) CommitLink(sha string) (hosting.Link, bool) {
	r := t.repo()
	if r == nil {
		return hosting.Link{}, false
	}
	return r.Commit(sha)
}

// PullRequestLink is the link that opens a pull request of the work tree's
// branch, false unless the branch has an upstream and is not the remote's
// default.
func (t *Tree) PullRequestLink() (hosting.Link, bool) {
	r := t.repo()
	if r == nil {
		return hosting.Link{}, false
	}
	return r.PullRequest()
}
