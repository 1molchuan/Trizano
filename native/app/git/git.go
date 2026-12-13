package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The git status of work trees, one shared copy per workspace and work tree
// (lib/git.ts). The node pushes no git changes, so the status is fetched when
// it likely changed: when someone starts watching, when the window comes back,
// when a session of the workspace ends a turn or edits during one, after a
// branch switch, and every 10 s while a view that polls is showing.

// pollEvery is how often a view that polls fetches the status of its work tree.
const pollEvery = 10 * time.Second

// settleDelay is how long a running turn's edits settle before the status is
// fetched, so that a burst of edits is one fetch.
const settleDelay = 1500 * time.Millisecond

// Key names a work tree: Worktree "" is the workspace's own, else a
// Worktree.path.
type Key struct{ Node, Workspace, Worktree string }

// Tree is the status of a work tree as last fetched, which views bind to. It
// belongs to the window's main thread.
type Tree struct {
	// Status is nil until a fetch answered. An unchanged status keeps its
	// identity, so whoever shows only the status draws nothing again.
	Status *ui.Signal[*nodev1.GitStatus]
	// Error says why the last fetch failed, "" when it did not; the Status stays
	// as it was.
	Error *ui.Signal[string]
	// Fetched counts the fetches that answered, changed or not. A file
	// rewritten with as many lines leaves the status as it was, so whoever
	// shows the content (the diff pane) reads it again on every fetch instead.
	Fetched *ui.Signal[int]
	// Remote is the remote operation of the work tree under way, "" when none:
	// the node runs one per repository, so views offer no second.
	Remote *ui.Signal[RemoteOp]
	// Hosting is what the node says of the remotes (hosting.go), nil until it
	// answered, and for a node that cannot say.
	Hosting *ui.Signal[*nodev1.GetGitHostingResponse]

	g   *Git
	key Key
	// users are the views watching the tree; only a watched tree is fetched.
	users   []*user
	loading bool
	// again asks for one more fetch as the one under way ends.
	again bool
	// by is the user whose scope the fetch under way runs in.
	by *user
	// stopSettle cancels the timer of a settling fetch; nil without one.
	stopSettle func()
	// dead trees were dropped by a reset of the model; nothing is fetched for them.
	dead bool
	// hostedFor is where the work tree stood when Hosting was asked for, and
	// noHosting says the node has no call for it (hosting.go).
	hostedFor string
	noHosting bool
}

// user is a view watching a tree.
type user struct{ scope state.Scope }

// WorktreeList is the work trees of a workspace's repository as last fetched.
type WorktreeList struct {
	// List is nil until a fetch answered.
	List *ui.Signal[*nodev1.ListWorktreesResponse]
	// Error says why the last fetch failed, "" when it did not; the List stays as it was.
	Error *ui.Signal[string]
}

type listKey struct{ node, workspace string }

type sessionID struct{ node, name string }

// Git is the git state of one window's model. Get it with For.
type Git struct {
	m   *state.App
	act state.Actions
	c   *ui.Context
	// epoch is the model's Epoch the trees and lists are of.
	epoch int
	trees map[Key]*Tree
	lists map[listKey]*WorktreeList
	// users counts the views watching trees, as long as any is, the hooks of
	// the node's events are on.
	users        int
	stopEvents   func()
	stopReloaded func()
	// last is each session as its node last told, to see what an event changed.
	last map[sessionID]*nodev1.Session
}

var (
	gitsMu sync.Mutex
	gits   = map[*state.App]*Git{}
)

// For returns the git state of the window whose view is being made. Windows
// are few and last as long as the program, so none is dropped.
func For(m *state.App, act state.Actions) *Git {
	gitsMu.Lock()
	defer gitsMu.Unlock()
	if g, ok := gits[m]; ok {
		return g
	}
	g := &Git{
		m: m, act: act, c: ui.Current(), epoch: m.Epoch.Peek(),
		trees: map[Key]*Tree{}, lists: map[listKey]*WorktreeList{}, last: map[sessionID]*nodev1.Session{},
	}
	gits[m] = g
	return g
}

func newTree(g *Git, key Key) *Tree {
	return &Tree{
		g: g, key: key,
		Status:  ui.NewSignalFunc[*nodev1.GitStatus](nil, func(a, b *nodev1.GitStatus) bool { return a == b }),
		Error:   ui.NewSignal(""),
		Fetched: ui.NewSignal(0),
		Remote:  ui.NewSignal(RemoteOp("")),
		Hosting: ui.NewSignalFunc[*nodev1.GetGitHostingResponse](nil, func(a, b *nodev1.GetGitHostingResponse) bool { return a == b }),
	}
}

// sync drops what was fetched before the model was last reset, if no watching
// view was there to see it.
func (g *Git) sync() {
	if epoch := g.m.Epoch.Peek(); epoch != g.epoch {
		g.reset(epoch)
	}
}

// tree returns the entry of a work tree, making an empty one the first time.
func (g *Git) tree(key Key) *Tree {
	g.sync()
	t, ok := g.trees[key]
	if !ok {
		t = newTree(g, key)
		g.trees[key] = t
	}
	return t
}

// Cached returns the status last fetched for whoever watches the work tree,
// fetching none of its own.
func (g *Git) Cached(key Key) *Tree { return g.tree(key) }

// Watch keeps a work tree's status fresh until the view being made goes; the
// first watcher fetches it. With poll, the view also fetches it every 10 s
// while the window shows. The key is fixed: a view that follows another work
// tree is made again for it.
func (g *Git) Watch(key Key, poll bool) *Tree {
	t := g.tree(key)
	u := &user{scope: g.act.Scope()}
	t.users = append(t.users, u)
	if g.users++; g.users == 1 {
		g.attach()
	}
	ui.OnCleanup(func() { g.leave(t, u) })

	// The first watcher fetches; a watch's apply runs at once, and may write
	// signals as a view's body may not.
	first := len(t.users) == 1
	ui.Watch(g.m.Epoch.Get, func(epoch, _ int) {
		if epoch != g.epoch {
			g.reset(epoch)
		}
		if first {
			first = false
			g.load(t)
		}
	})

	// The window came back: being active again and being shown again both say
	// so, and one fetch answers both.
	active, hidden := g.c.WindowActive(), screen.Hidden(g.c)
	back := func(on bool) {
		if on {
			g.loadAll()
		}
	}
	activeFirst, hiddenFirst := true, true
	ui.Watch(active.Get, func(on, _ bool) {
		if !activeFirst {
			back(on)
		}
		activeFirst = false
	})
	ui.Watch(func() bool { return !hidden.Get() }, func(shown, _ bool) {
		if !hiddenFirst {
			back(shown)
		}
		hiddenFirst = false
		if !shown || !poll {
			return
		}
		var stop func()
		var tick func()
		tick = func() {
			stop = g.c.After(pollEvery, func() {
				t.Refresh()
				tick()
			})
		}
		tick()
		ui.OnCleanup(func() { stop() })
	})
	return t
}

// Refresh fetches the status again, if the work tree is watched.
func (t *Tree) Refresh() {
	if len(t.users) > 0 {
		t.g.load(t)
	}
}

// leave ends a view's watching of a tree.
func (g *Git) leave(t *Tree, u *user) {
	t.users = slices.DeleteFunc(slices.Clone(t.users), func(x *user) bool { return x == u })
	if g.users--; g.users == 0 {
		g.detach()
	}
	// The fetch of a view that went never answers.
	redo := t.by == u
	if redo {
		t.loading, t.by = false, nil
	}
	if len(t.users) == 0 {
		t.again = false
		t.cancelSettle()
	} else if redo {
		g.load(t)
	}
}

func (t *Tree) cancelSettle() {
	if t.stopSettle != nil {
		t.stopSettle()
		t.stopSettle = nil
	}
}

// message is what a failed call says, without its code.
func message(err error) string {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// load fetches a tree's status; asked during a fetch, it fetches once more
// as that ends.
func (g *Git) load(t *Tree) {
	if t.dead || len(t.users) == 0 {
		return
	}
	if t.loading {
		t.again = true
		return
	}
	t.loading = true
	u := t.users[0]
	t.by = u
	var res *nodev1.GetGitStatusResponse
	u.scope.Do(func(ctx context.Context) error {
		var err error
		res, err = g.act.Node(t.key.Node).Git.GetGitStatus(ctx, &nodev1.GetGitStatusRequest{Workspace: t.key.Workspace, Worktree: t.key.Worktree})
		return err
	}, func(err error) {
		if err != nil {
			t.put(t.Status.Peek(), false, message(err))
		} else {
			t.put(res.GetStatus(), true, "")
		}
		t.loading, t.by = false, nil
		if t.again {
			t.again = false
			g.load(t)
		}
	})
}

// put takes a status the node answered with.
func (t *Tree) put(next *nodev1.GitStatus, fetched bool, errText string) {
	if held := t.Status.Peek(); held != nil && next != nil && proto.Equal(held, next) {
		next = held
	}
	t.Status.Set(next)
	t.Error.Set(errText)
	if fetched {
		t.Fetched.Set(t.Fetched.Peek() + 1)
		t.g.loadHosting(t, next)
	}
}

// loadAll fetches the status of every watched tree that is not being fetched.
func (g *Git) loadAll() {
	for _, t := range g.trees {
		if !t.loading {
			g.load(t)
		}
	}
}

// reset drops what was fetched before the model was reset: the hub may be
// another, and what was asked of the old one goes nowhere.
func (g *Git) reset(epoch int) {
	g.epoch = epoch
	for _, t := range g.trees {
		t.dead = true
		t.cancelSettle()
		t.Status.Set(nil)
		t.Error.Set("")
		t.Fetched.Set(0)
	}
	for _, l := range g.lists {
		l.List.Set(nil)
		l.Error.Set("")
	}
	g.trees = map[Key]*Tree{}
	g.lists = map[listKey]*WorktreeList{}
	g.last = map[sessionID]*nodev1.Session{}
}

// attach follows the sessions of the nodes, as the first view starts watching.
func (g *Git) attach() {
	for _, n := range g.m.Nodes.Peek() {
		for _, s := range n.Sessions.Peek() {
			g.last[sessionID{n.ID, s.Info.Peek().GetName()}] = s.Info.Peek()
		}
	}
	g.stopEvents = g.act.OnNodeEvent(g.onEvent)
	g.stopReloaded = g.act.OnNodeReloaded(g.onReloaded)
}

func (g *Git) detach() {
	g.stopEvents()
	g.stopReloaded()
	g.last = map[sessionID]*nodev1.Session{}
}

func (g *Git) onEvent(node string, ev *nodev1.Event) {
	switch k := ev.GetKind().(type) {
	case *nodev1.Event_Session:
		g.sessionChanged(node, k.Session.GetSession())
	case *nodev1.Event_SessionRemoved:
		delete(g.last, sessionID{node, k.SessionRemoved.GetName()})
	}
}

// onReloaded sees what a node's sessions did meanwhile, as its whole state
// was taken again with no events to tell it; the sessions of a node that went
// are forgotten.
func (g *Git) onReloaded(node string, gone bool) {
	known := map[sessionID]bool{}
	if !gone {
		for _, n := range g.m.Nodes.Peek() {
			if n.ID != node {
				continue
			}
			for _, s := range n.Sessions.Peek() {
				info := s.Info.Peek()
				known[sessionID{node, info.GetName()}] = true
				g.sessionChanged(node, info)
			}
		}
	}
	for id := range g.last {
		if id.node == node && !known[id] {
			delete(g.last, id)
		}
	}
}

// sessionChanged fetches the status of the session's work tree when the
// session ended its turn, and once its edits settle when it changed
// something during one.
func (g *Git) sessionChanged(node string, s *nodev1.Session) {
	id := sessionID{node, s.GetName()}
	old := g.last[id]
	g.last[id] = s
	const running = nodev1.SessionState_SESSION_STATE_RUNNING
	for _, t := range g.trees {
		if len(t.users) == 0 || t.key.Node != node || t.key.Workspace != s.GetWorkspace() || t.key.Worktree != s.GetWorktreePath() {
			continue
		}
		switch {
		case old.GetState() == running && s.GetState() != running:
			t.cancelSettle()
			g.load(t)
		case s.GetState() == running && (old == nil || old.GetRev() != s.GetRev()):
			t.cancelSettle()
			t.stopSettle = g.c.After(settleDelay, func() {
				t.stopSettle = nil
				g.load(t)
			})
		}
	}
}

// Worktrees returns the work trees of the workspace's repository, fetched as
// the view being made shows them; refresh fetches them again.
func (g *Git) Worktrees(node, workspace string) (list *WorktreeList, refresh func()) {
	l := g.list(node, workspace)
	scope := g.act.Scope()
	refresh = func() { g.LoadWorktrees(scope, node, workspace, nil) }
	first := true
	ui.Watch(g.m.Epoch.Get, func(epoch, _ int) {
		if epoch != g.epoch {
			g.reset(epoch)
		}
		if first {
			first = false
			refresh()
		}
	})
	return l, refresh
}

// list returns the entry of a repository's work trees, making an empty one the
// first time.
func (g *Git) list(node, workspace string) *WorktreeList {
	g.sync()
	key := listKey{node, workspace}
	l, ok := g.lists[key]
	if !ok {
		l = &WorktreeList{
			List:  ui.NewSignalFunc[*nodev1.ListWorktreesResponse](nil, nil),
			Error: ui.NewSignal(""),
		}
		g.lists[key] = l
	}
	return l
}

// LoadWorktrees fetches the work trees of the workspace's repository again for
// everyone who shows them, and calls then, if given, once they or the error
// are in.
func (g *Git) LoadWorktrees(scope state.Scope, node, workspace string, then func()) {
	l := g.list(node, workspace)
	var res *nodev1.ListWorktreesResponse
	scope.Do(func(ctx context.Context) error {
		var err error
		res, err = g.act.Node(node).Git.ListWorktrees(ctx, &nodev1.ListWorktreesRequest{Workspace: workspace})
		return err
	}, func(err error) {
		if err != nil {
			l.Error.Set(message(err))
		} else {
			l.List.Set(res)
			l.Error.Set("")
		}
		if then != nil {
			then()
		}
	})
}

// WorktreeOf is the work tree a session works in: its own linked one, else the
// one holding its workspace.
func WorktreeOf(worktrees []*nodev1.Worktree, s *nodev1.Session) *nodev1.Worktree {
	for _, w := range worktrees {
		if s.GetWorktreePath() != "" {
			if w.GetPath() == s.GetWorktreePath() {
				return w
			}
		} else if slices.Contains(w.GetWorkspaces(), s.GetWorkspace()) {
			return w
		}
	}
	return nil
}

// RemoveWorktree removes a linked work tree and loads the repository's work
// tree list again; done is told whether it was removed, once the list is in.
// A failure goes to App.Report.
func (g *Git) RemoveWorktree(scope state.Scope, node, workspace, worktree string, force, deleteBranch bool, done func(removed bool)) {
	scope.Do(func(ctx context.Context) error {
		_, err := g.act.Node(node).Git.RemoveWorktree(ctx, &nodev1.RemoveWorktreeRequest{Workspace: workspace, Worktree: worktree, Force: force, DeleteBranch: deleteBranch})
		return err
	}, func(err error) {
		if err != nil {
			g.m.Report(fmt.Errorf("移除 worktree 时出错：%w", err))
		}
		// A branch git refused to delete still leaves the work tree removed.
		g.LoadWorktrees(scope, node, workspace, func() {
			if done != nil {
				done(err == nil)
			}
		})
	})
}

// Result is what a call that changes a work tree answered with.
type Result struct {
	Status *nodev1.GitStatus
	// SHA is the short sha of the commit CommitChanges made.
	SHA string
	// Output is what PushBranch's git printed.
	Output string
	// Backup is what DiscardFiles saved before discarding; nil from a node
	// that keeps no backups or is too old to.
	Backup *nodev1.DiscardBackup
}

// change runs a call that changes a work tree and takes the status it answers
// with as the tree's. A failure goes to App.Report under title, and done is not
// called.
func (g *Git) change(scope state.Scope, key Key, title string, call func(context.Context, nodev1connect.GitServiceClient) (Result, error), done func(Result)) {
	var res Result
	scope.Do(func(ctx context.Context) error {
		var err error
		res, err = call(ctx, g.act.Node(key.Node).Git)
		return err
	}, func(err error) {
		if err != nil {
			g.m.Report(fmt.Errorf("%s：%w", title, err))
			return
		}
		g.tree(key).put(res.Status, true, "")
		if done != nil {
			done(res)
		}
	})
}

// SwitchBranch checks out branch, or creates it from HEAD; the node answers
// with the new status.
func (g *Git) SwitchBranch(scope state.Scope, key Key, branch string, create bool, done func(Result)) {
	title := "无法切换分支"
	if create {
		title = "无法创建分支"
	}
	g.change(scope, key, title, func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.SwitchBranch(ctx, &nodev1.SwitchBranchRequest{Workspace: key.Workspace, Worktree: key.Worktree, Branch: branch, Create: create})
		return Result{Status: res.GetStatus()}, err
	}, done)
}

// Selection says which changes a stage or an unstage takes: Paths, All of
// them, or the changes of a Patch (a hunk).
type Selection struct {
	Paths []string
	All   bool
	Patch string
}

func (g *Git) StageFiles(scope state.Scope, key Key, sel Selection, done func(Result)) {
	g.change(scope, key, "暂存失败", func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.StageFiles(ctx, &nodev1.StageFilesRequest{Workspace: key.Workspace, Worktree: key.Worktree, Paths: sel.Paths, All: sel.All, Patch: sel.Patch})
		return Result{Status: res.GetStatus()}, err
	}, done)
}

func (g *Git) UnstageFiles(scope state.Scope, key Key, sel Selection, done func(Result)) {
	g.change(scope, key, "取消暂存失败", func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.UnstageFiles(ctx, &nodev1.UnstageFilesRequest{Workspace: key.Workspace, Worktree: key.Worktree, Paths: sel.Paths, All: sel.All, Patch: sel.Patch})
		return Result{Status: res.GetStatus()}, err
	}, done)
}

func (g *Git) DiscardFiles(scope state.Scope, key Key, paths []string, done func(Result)) {
	g.change(scope, key, "放弃改动失败", func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.DiscardFiles(ctx, &nodev1.DiscardFilesRequest{Workspace: key.Workspace, Worktree: key.Worktree, Paths: paths})
		return Result{Status: res.GetStatus(), Backup: res.GetBackup()}, err
	}, done)
}

func (g *Git) CommitChanges(scope state.Scope, key Key, msg string, amend bool, done func(Result)) {
	g.change(scope, key, "提交失败", func(ctx context.Context, c nodev1connect.GitServiceClient) (Result, error) {
		res, err := c.CommitChanges(ctx, &nodev1.CommitChangesRequest{Workspace: key.Workspace, Worktree: key.Worktree, Message: msg, Amend: amend})
		return Result{Status: res.GetStatus(), SHA: res.GetCommit().GetShortSha()}, err
	}, done)
}

// RelativeTo is a path as the files pane takes it: relative to dir when inside
// it, else as given.
func RelativeTo(dir, path string) string {
	if rest, ok := strings.CutPrefix(path, dir+"/"); ok {
		return rest
	}
	return path
}

// GitPath is a GitService path (relative to the work tree's top) as absolute
// and as the files pane takes it, which is relative to the workspace when
// inside it.
func GitPath(status *nodev1.GitStatus, path string) (absolute, relative string) {
	absolute = status.GetRoot() + "/" + path
	if rest, ok := strings.CutPrefix(path, status.GetPrefix()); ok {
		return absolute, rest
	}
	return absolute, absolute
}
