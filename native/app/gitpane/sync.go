package gitpane

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// toastFor is how long the result of a remote operation shows; the failure of
// one with a login to make shows longer, to be read and acted on.
const (
	toastFor     = 2500 * time.Millisecond
	toastForTerm = 10 * time.Second
)

// Sync is what a view offers of a work tree's remote: fetch, pull and push,
// and the toast that tells how each went. The Git pane, the IDE's source
// control and its status bar each have one over the same tree.
type Sync struct {
	c    *ui.Context
	g    *git.Git
	key  git.Key
	tree *git.Tree
	// terminal types a command in a terminal of the workspace, which the
	// person runs.
	terminal func(command string)
}

// NewSync makes the remote operations of a work tree. A failure that only a
// login at a terminal mends gets a button that has terminal type the command.
func NewSync(c *ui.Context, g *git.Git, key git.Key, tree *git.Tree, terminal func(command string)) *Sync {
	return &Sync{c: c, g: g, key: key, tree: tree, terminal: terminal}
}

// Busy says an operation is under way, which another is not started beside.
func (y *Sync) Busy() bool { return y.tree.Remote.Get() != "" }

// CanFetch says there is a repository to fetch: git knows which remote.
func (y *Sync) CanFetch() bool { return y.tree.Status.Get().GetRepository() && !y.Busy() }

// CanPull says the branch has an upstream to take from.
func (y *Sync) CanPull() bool { return y.tree.Status.Get().GetUpstream() != "" && !y.Busy() }

// CanPush says there is a branch to push.
func (y *Sync) CanPush() bool { return y.tree.Status.Get().GetBranch() != "" && !y.Busy() }

// Fetch fetches the upstream remote, and tells what it found.
func (y *Sync) Fetch(sc state.Scope) {
	y.g.FetchRemote(sc, y.key, func(res git.Result, err error) {
		if err != nil {
			y.failed("获取失败", err)
			return
		}
		note := "已是最新"
		if n := res.Status.GetBehind(); res.Status.GetUpstream() != "" && n > 0 {
			note = fmt.Sprintf("上游有 %d 个新提交，可以拉取", n)
		}
		toast.Show(y.c, toast.Toast{Title: "已获取", Description: note, Tone: toast.Success, Duration: toastFor})
	})
}

// Pull fast-forwards the branch to its upstream, and tells by how much; done
// is told of a pull that went through, which changed files.
func (y *Sync) Pull(sc state.Scope, done func(git.Result)) {
	behind := y.tree.Status.Peek().GetBehind()
	y.g.PullBranch(sc, y.key, func(res git.Result, err error) {
		if err != nil {
			y.failed("拉取失败", err)
			return
		}
		note := "已是最新"
		if behind > 0 {
			note = fmt.Sprintf("已快进 %d 个提交", behind)
		}
		toast.Show(y.c, toast.Toast{Title: "已拉取", Description: note, Tone: toast.Success, Duration: toastFor})
		if done != nil {
			done(res)
		}
	})
}

// Push pushes the branch, publishing it when it has no upstream; done is told
// of a push that went through.
func (y *Sync) Push(sc state.Scope, done func(git.Result)) {
	st := y.tree.Status.Peek()
	y.g.PushBranch(sc, y.key, st.GetUpstream() == "", func(res git.Result, err error) {
		if err != nil {
			y.failed("推送失败", err)
			return
		}
		note := res.Output
		if note == "" {
			note = st.GetBranch()
		}
		if note == "" {
			note = "已推送到远端"
		}
		toast.Show(y.c, toast.Toast{Title: "推送成功", Description: note, Tone: toast.Success, Duration: toastFor})
		if done != nil {
			done(res)
		}
	})
}

// failed tells why an operation failed, with the way to a terminal for what
// the node cannot ask the person: a login.
func (y *Sync) failed(title string, err error) {
	f := git.FailureOf(err)
	t := toast.Toast{Title: title, Description: f.Message, Tone: toast.Error}
	if f.Command != "" {
		t.Action, t.OnAction, t.Duration = "在终端执行", func() { y.terminal(f.Command) }, toastForTerm
	}
	toast.Show(y.c, t)
}
