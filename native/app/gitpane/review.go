package gitpane

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What awaits review in each workspace (web/src/state/review.ts), the part
// the dock and the changes use: the counts the ReviewChanged events carry,
// the files of the workspaces a view shows, fetched as it starts showing one
// and whenever the review changes, and accepting or rejecting them all. The
// editor's package (native/app/review) is to hold the shared one.

// reviewEntry is a workspace's review: its counts, and its files for a
// workspace shown, nil until fetched.
type reviewEntry struct {
	rev                   uint64
	files, added, removed int
	review                *nodev1.Review
}

// reviews are the reviews of one window's model, by wsKey.
type reviews struct {
	m     *state.App
	act   state.Actions
	epoch int
	byWs  map[string]*ui.Signal[*reviewEntry]
	// shown are the views showing each workspace's files, whose first
	// fetches them.
	shown map[string][]state.Scope
}

var (
	reviewsMu sync.Mutex
	allReview = map[*state.App]*reviews{}
)

// reviewsOf returns the reviews of the window whose view is being made.
// Windows are few and last as long as the program, so none is dropped.
func reviewsOf(m *state.App, act state.Actions) *reviews {
	reviewsMu.Lock()
	defer reviewsMu.Unlock()
	if r, ok := allReview[m]; ok {
		return r
	}
	r := &reviews{m: m, act: act, epoch: m.Epoch.Peek(), byWs: map[string]*ui.Signal[*reviewEntry]{}, shown: map[string][]state.Scope{}}
	allReview[m] = r
	act.OnNodeEvent(r.onEvent)
	act.OnNodeReloaded(r.onReloaded)
	return r
}

func (r *reviews) entry(wsKey string) *ui.Signal[*reviewEntry] {
	e, ok := r.byWs[wsKey]
	if !ok {
		e = ui.NewSignalFunc[*reviewEntry](nil, nil)
		r.byWs[wsKey] = e
	}
	return e
}

// watch keeps the workspace's files loaded while the view being made shows
// them, and returns its review.
func (r *reviews) watch(node, workspace string) *ui.Signal[*reviewEntry] {
	key := layout.WsKey(node, workspace)
	scope := r.act.Scope()
	first := true
	ui.Watch(r.m.Epoch.Get, func(epoch, _ int) {
		if epoch != r.epoch {
			r.epoch = epoch
			for _, e := range r.byWs {
				e.Set(nil)
			}
		}
		if first {
			first = false
			// The first view showing the workspace fetches its files.
			if r.shown[key] = append(r.shown[key], scope); len(r.shown[key]) > 1 {
				return
			}
		}
		r.load(node, workspace)
	})
	ui.OnCleanup(func() {
		r.shown[key] = slices.DeleteFunc(slices.Clone(r.shown[key]), func(s state.Scope) bool { return s == scope })
	})
	return r.entry(key)
}

// load fetches a workspace's files through the first view showing them.
func (r *reviews) load(node, workspace string) {
	scopes := r.shown[layout.WsKey(node, workspace)]
	if len(scopes) == 0 {
		return
	}
	var res *nodev1.GetReviewResponse
	scopes[0].Do(func(ctx context.Context) error {
		var err error
		res, err = r.act.Node(node).Review.GetReview(ctx, &nodev1.GetReviewRequest{Workspace: workspace})
		return err
	}, func(err error) {
		if err != nil {
			r.m.Report(fmt.Errorf("无法加载待审阅的改动：%w", err))
			return
		}
		r.put(node, res.GetReview())
	})
}

// put takes a review a node answered with, unless the one held is newer.
func (r *reviews) put(node string, rv *nodev1.Review) {
	e := r.entry(layout.WsKey(node, rv.GetWorkspace()))
	if held := e.Peek(); held != nil && held.review != nil && held.review.GetRev() > rv.GetRev() {
		return
	}
	next := &reviewEntry{rev: rv.GetRev(), files: len(rv.GetFiles()), review: rv}
	for _, f := range rv.GetFiles() {
		next.added += int(f.GetAdded())
		next.removed += int(f.GetRemoved())
	}
	e.Set(next)
}

func (r *reviews) onEvent(node string, ev *nodev1.Event) {
	ch := ev.GetReview()
	if ch == nil {
		return
	}
	e := r.entry(layout.WsKey(node, ch.GetWorkspace()))
	next := &reviewEntry{rev: ch.GetRev(), files: int(ch.GetFiles()), added: int(ch.GetAdded()), removed: int(ch.GetRemoved())}
	if held := e.Peek(); held != nil {
		next.review = held.review
	}
	e.Set(next)
	r.load(node, ch.GetWorkspace())
}

// onReloaded forgets a node's reviews and loads those shown again.
func (r *reviews) onReloaded(node string, gone bool) {
	for key, e := range r.byWs {
		if n, ws, _ := strings.Cut(key, "/"); n == node {
			e.Set(nil)
			if !gone {
				r.load(node, ws)
			}
		}
	}
}

// settle accepts or rejects every file awaiting review of the workspace,
// and tells done whether it did; a failure goes to App.Report under title.
func (r *reviews) settle(scope state.Scope, node, workspace string, reject bool, done func(ok bool)) {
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
	}, func(err error) {
		if err != nil {
			r.m.Report(fmt.Errorf("%s：%w", title, err))
		} else {
			r.put(node, rv)
		}
		done(err == nil)
	})
}
