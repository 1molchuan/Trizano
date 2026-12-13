// Package review is what awaits review in each workspace, by wsKey: the web
// client's state/review.ts. ReviewChanged events carry the counts of every
// workspace; the files are loaded for the workspaces a view shows (Watch),
// as one starts showing one and whenever its review changes.
//
// An entry keeps its identity for as long as the window lasts: what the web
// drops from its store (a node reloaded or gone, a workspace removed, the
// model reset) is cleared here, so that views holding the entry follow.
package review

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Counts are what a ReviewChanged tells of a workspace, or what its files
// sum to as they are loaded.
type Counts struct {
	Rev                   uint64
	Files, Added, Removed int32
}

// Entry is the review of one workspace. It belongs to the main thread.
type Entry struct {
	// Counts is nil until an event or a load told them.
	Counts *ui.Signal[*Counts]
	// Review is the files, nil until loaded: only a watched workspace's are.
	Review *ui.Signal[*nodev1.Review]

	node, workspace string
	// users are the views watching the workspace, which load its files in
	// their scopes.
	users []*user
}

type user struct{ scope state.Scope }

// Reviews are the reviews of one window's model. Get them with For.
type Reviews struct {
	m     *state.App
	act   state.Actions
	c     *ui.Context
	epoch int
	byWs  map[string]*Entry
}

var (
	allMu sync.Mutex
	all   = map[*state.App]*Reviews{}
)

// For returns the reviews of the window whose view is being made, which
// follow the nodes' events from the first call on. Windows are few and last
// as long as the program, so none is dropped.
func For(m *state.App, act state.Actions) *Reviews {
	allMu.Lock()
	defer allMu.Unlock()
	if r, ok := all[m]; ok {
		return r
	}
	r := &Reviews{m: m, act: act, c: ui.Current(), epoch: m.Epoch.Peek(), byWs: map[string]*Entry{}}
	act.OnNodeEvent(r.onEvent)
	act.OnNodeReloaded(r.onReloaded)
	all[m] = r
	return r
}

// Of returns the entry of a workspace, made empty the first time, without
// loading its files.
func (r *Reviews) Of(node, workspace string) *Entry {
	if epoch := r.m.Epoch.Peek(); epoch != r.epoch {
		// The hub may be another: what was known goes (resetReviews).
		r.epoch = epoch
		for _, e := range r.byWs {
			e.clear()
		}
	}
	key := layout.WsKey(node, workspace)
	e, ok := r.byWs[key]
	if !ok {
		e = &Entry{
			Counts: ui.NewSignalFunc[*Counts](nil, nil),
			Review: ui.NewSignalFunc[*nodev1.Review](nil, nil),
			node:   node, workspace: workspace,
		}
		r.byWs[key] = e
	}
	return e
}

// Watch keeps the workspace's files loaded while the view being made lasts
// (useReview): the first watcher loads them.
func (r *Reviews) Watch(node, workspace string) *Entry {
	e := r.Of(node, workspace)
	u := &user{r.act.Scope()}
	e.users = append(e.users, u)
	ui.OnCleanup(func() { e.users = slices.DeleteFunc(slices.Clone(e.users), func(x *user) bool { return x == u }) })
	// The first watcher loads; a watch's apply runs at once, and may write
	// signals as a view's body may not.
	first := len(e.users) == 1
	ui.Watch(r.m.Epoch.Get, func(int, int) {
		if first {
			first = false
			r.load(e)
		}
	})
	return e
}

// load fetches a watched workspace's files in the scope of its first
// watcher; an answer older than what the entry holds is dropped.
func (r *Reviews) load(e *Entry) {
	var res *nodev1.GetReviewResponse
	e.users[0].scope.Do(func(ctx context.Context) (err error) {
		res, err = r.act.Node(e.node).Review.GetReview(ctx, &nodev1.GetReviewRequest{Workspace: e.workspace})
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(r.c, toast.Toast{Title: "无法加载待审阅的改动", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		r.Put(e.node, e.workspace, res.GetReview())
	})
}

// Put takes a review a call answered with, unless the entry holds a newer
// one (putReview).
func (r *Reviews) Put(node, workspace string, rv *nodev1.Review) {
	e := r.Of(node, workspace)
	if held := e.Review.Peek(); held != nil && held.GetRev() > rv.GetRev() {
		return
	}
	c := &Counts{Rev: rv.GetRev(), Files: int32(len(rv.GetFiles()))}
	for _, f := range rv.GetFiles() {
		c.Added += f.GetAdded()
		c.Removed += f.GetRemoved()
	}
	e.Counts.Set(c)
	e.Review.Set(rv)
}

// Pending asks the node which paths await review in the workspace, which it
// works out anew, so that a file changed on disk outside a turn counts too
// (pendingReviewPaths); done gets them on the main thread.
func (r *Reviews) Pending(scope state.Scope, node, workspace string, done func(paths map[string]bool, err error)) {
	var res *nodev1.GetReviewResponse
	scope.Do(func(ctx context.Context) (err error) {
		res, err = r.act.Node(node).Review.GetReview(ctx, &nodev1.GetReviewRequest{Workspace: workspace})
		return err
	}, func(err error) {
		if err != nil {
			done(nil, err)
			return
		}
		r.Put(node, workspace, res.GetReview())
		paths := map[string]bool{}
		for _, f := range res.GetReview().GetFiles() {
			paths[f.GetPath()] = true
		}
		done(paths, nil)
	})
}

// AcceptUnreviewed accepts the paths an operation touched that did not
// await review before it (acceptUnreviewedPaths).
func (r *Reviews) AcceptUnreviewed(scope state.Scope, node, workspace string, before map[string]bool, touched []string, done func(error)) {
	var paths []string
	for _, p := range touched {
		if p != "" && !before[p] && !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		done(nil)
		return
	}
	var res *nodev1.AcceptFilesResponse
	scope.Do(func(ctx context.Context) (err error) {
		res, err = r.act.Node(node).Review.AcceptFiles(ctx, &nodev1.AcceptFilesRequest{Workspace: workspace, Paths: paths})
		return err
	}, func(err error) {
		if err == nil && res.GetReview() != nil {
			r.Put(node, workspace, res.GetReview())
		}
		done(err)
	})
}

// Settle accepts or rejects every file awaiting review of the workspace
// (the review bar's 全部接受 and 全部拒绝), and tells done whether it did; a
// failure goes to App.Report.
func (r *Reviews) Settle(scope state.Scope, node, workspace string, reject bool, done func(ok bool)) {
	var rv *nodev1.Review
	title := "全部接受失败"
	if reject {
		title = "全部拒绝失败"
	}
	scope.Do(func(ctx context.Context) error {
		c := r.act.Node(node).Review
		if reject {
			res, err := c.RejectFiles(ctx, &nodev1.RejectFilesRequest{Workspace: workspace})
			rv = res.GetReview()
			return err
		}
		res, err := c.AcceptFiles(ctx, &nodev1.AcceptFilesRequest{Workspace: workspace})
		rv = res.GetReview()
		return err
	}, func(err error) { r.answered(title, node, workspace, rv, err, done) })
}

// Reset takes the workspace's baseline anew from the disk as it is, so that
// nothing awaits review (the review view's 重建基线, after HEAD moved), and
// tells done whether it did; a failure goes to App.Report.
func (r *Reviews) Reset(scope state.Scope, node, workspace string, rev uint64, done func(ok bool)) {
	var rv *nodev1.Review
	scope.Do(func(ctx context.Context) error {
		res, err := r.act.Node(node).Review.ResetReview(ctx, &nodev1.ResetReviewRequest{Workspace: workspace, ExpectedRev: &rev})
		rv = res.GetReview()
		return err
	}, func(err error) { r.answered("重建基线失败", node, workspace, rv, err, done) })
}

// answered takes the review a call of the whole workspace answered with, or
// reports its failure under title.
func (r *Reviews) answered(title, node, workspace string, rv *nodev1.Review, err error, done func(ok bool)) {
	if err != nil {
		r.m.Report(fmt.Errorf("%s：%w", title, err))
	} else {
		r.Put(node, workspace, rv)
	}
	done(err == nil)
}

func (r *Reviews) onEvent(node string, ev *nodev1.Event) {
	switch {
	case ev.GetReview() != nil:
		rc := ev.GetReview()
		e := r.Of(node, rc.GetWorkspace())
		e.Counts.Set(&Counts{Rev: rc.GetRev(), Files: rc.GetFiles(), Added: rc.GetAdded(), Removed: rc.GetRemoved()})
		if len(e.users) > 0 {
			r.load(e)
		}
	case ev.GetWorkspaceRemoved() != nil:
		r.Of(node, ev.GetWorkspaceRemoved().GetName()).clear()
	}
}

// onReloaded forgets what was known of a node that could not resume, and
// loads again the files of the workspaces shown that it still has; of a
// node gone, it forgets all (reloadNodeReviews, forgetNodeReviews).
func (r *Reviews) onReloaded(node string, gone bool) {
	var have []*nodev1.Workspace
	for _, n := range r.m.Nodes.Peek() {
		if n.ID == node {
			have = n.Workspaces.Peek()
		}
	}
	for _, e := range r.byWs {
		if e.node != node {
			continue
		}
		e.clear()
		if !gone && len(e.users) > 0 && slices.ContainsFunc(have, func(w *nodev1.Workspace) bool { return w.GetName() == e.workspace }) {
			r.load(e)
		}
	}
}

func (e *Entry) clear() {
	e.Counts.Set(nil)
	e.Review.Set(nil)
}
