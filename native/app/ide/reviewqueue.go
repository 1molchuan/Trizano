package ide

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	models "github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// One review belongs to the workbench. Keep the original order even as the
// server removes paths, so settling B in A,B,C continues at C.
type reviewQueue struct {
	*bench
	scope         state.Scope
	order         []string
	positions     map[string]reviewAnchor
	byPath        *ui.Memo[map[string]*nodev1.ReviewFile]
	page          *ui.Signal[*reviewPage]
	busy          *ui.Signal[bool]
	failure       *ui.Signal[string]
	undo          *ui.Signal[*reviewUndo]
	compact       *ui.Signal[bool]
	refresh       *ui.Signal[uint64]
	cancel        func()
	lastDecision  time.Time
	lastPath      string
	source        string
	keepChatFocus bool
}

type reviewPage struct {
	path  string
	rev   uint64
	pair  *nodev1.GetReviewFileResponse
	diff  *editor.DiffState
	hunks *ui.Signal[[]editor.DiffHunk]
	index *ui.Signal[int]
	armed bool
}

type reviewUndo struct {
	token   string
	paths   []string
	path    string
	anchor  reviewAnchor
	deleted []string
}

type reviewLocation struct {
	path  string
	nonce int
}

func (b *bench) newReviewQueue() *reviewQueue {
	q := &reviewQueue{
		bench: b, scope: b.act.Scope(), positions: map[string]reviewAnchor{},
		page: ui.NewSignal[*reviewPage](nil), busy: ui.NewSignal(false),
		failure: ui.NewSignal(""), undo: ui.NewSignal[*reviewUndo](nil), compact: ui.NewSignal(false), refresh: ui.NewSignal(uint64(0)),
	}
	q.byPath = ui.NewMemoFunc(func() map[string]*nodev1.ReviewFile {
		paths := map[string]*nodev1.ReviewFile{}
		for _, f := range b.rv.Review.Get().GetFiles() {
			paths[f.GetPath()] = f
		}
		return paths
	}, nil)
	ui.Watch(func() string {
		f := b.ps.Files(b.wsKey)
		if f.Reviewing {
			return ""
		}
		return f.Active
	}, func(path, _ string) {
		if path != "" {
			q.source = path
		}
	})
	// An event can arrive before the reply. Let the reply decide whether
	// to advance, and only if the user is still looking at that target.
	type target struct {
		reviewLocation
		rev     uint64
		refresh uint64
		waiting bool
	}
	ui.Watch(func() target {
		rv := b.rv.Review.Get()
		return target{q.location(), rv.GetRev(), q.refresh.Get(), q.busy.Get() || rv == nil}
	}, func(t, prev target) {
		if t.reviewLocation != prev.reviewLocation {
			q.failure.Set("")
			q.page.Set(nil)
			q.closeDeletedTabs()
		}
		if t.waiting {
			return
		}
		if q.cancel != nil {
			q.cancel()
			q.cancel = nil
		}
		if len(q.rv.Review.Peek().GetFiles()) == 0 {
			q.order = nil
			clear(q.positions)
			q.page.Set(nil)
			return
		}
		if t.path == "" {
			q.keepChatFocus = false
			return
		}
		q.includePending()
		if q.pending(t.path) == nil {
			q.page.Set(nil)
			if q.failure.Peek() == "" {
				q.step(1)
			}
			return
		}
		q.load(t.path, t.rev)
	})
	return q
}

// A review may still need the current tab for its completion and undo
// controls. Drop tabs of other removed paths only when they have no draft.
func (q *reviewQueue) closeDeletedTabs() {
	if last := q.undo.Peek(); last != nil && len(last.deleted) > 0 {
		f := q.ps.Files(q.wsKey)
		for _, path := range last.deleted {
			if path != f.Active && slices.Contains(f.Tabs, path) && q.pending(path) == nil && !models.For(q.m).Dirty(q.wsKey, path) {
				q.part.CloseTabs([]string{path})
			}
		}
	}
}

func (q *reviewQueue) location() reviewLocation {
	f := q.ps.Files(q.wsKey)
	if f.Reviewing {
		return reviewLocation{f.Active, f.HunkNonce}
	}
	return reviewLocation{}
}

func (q *reviewQueue) pending(path string) *nodev1.ReviewFile {
	return q.byPath.Get()[path]
}

func (q *reviewQueue) includePending() {
	seen := make(map[string]bool, len(q.order))
	for _, path := range q.order {
		seen[path] = true
	}
	for _, f := range q.rv.Review.Peek().GetFiles() {
		if !seen[f.GetPath()] {
			q.order = append(q.order, f.GetPath())
		}
	}
}

func (q *reviewQueue) step(direction int) {
	path := q.location().path
	start := slices.Index(q.order, path)
	for offset := 1; offset <= len(q.order); offset++ {
		i := (start + direction*offset + len(q.order)) % len(q.order)
		next := q.order[i]
		if next != path && q.pending(next) != nil {
			q.ps.ShowReviewFile(q.wsKey, next)
			return
		}
	}
}

func (q *reviewQueue) load(path string, rev uint64) {
	q.page.Set(nil)
	var pair *nodev1.GetReviewFileResponse
	q.cancel = q.scope.Do(func(ctx context.Context) (err error) {
		pair, err = q.act.Node(q.node).Review.GetReviewFile(ctx, &nodev1.GetReviewFileRequest{Workspace: q.wsName, Path: path})
		return err
	}, func(err error) {
		if q.location().path != path || q.rv.Review.Peek().GetRev() != rev || q.busy.Peek() {
			return
		}
		if err != nil {
			q.failure.Set("无法读取审阅版本：" + toast.Message(err))
			return
		}
		p := &reviewPage{
			path: path, rev: rev, pair: pair, index: ui.NewSignal(0),
			hunks: ui.NewSignalFunc[[]editor.DiffHunk](nil, slices.Equal),
		}
		if !pair.GetBinary() && !pair.GetTruncated() {
			p.diff = &editor.DiffState{
				Old: editor.NewBuffer(pair.GetBaseText()), New: editor.NewBuffer(pair.GetText()),
				Layout: editor.DiffUnified, ExpandUnchanged: !q.compact.Peek(), LineSelection: true,
			}
		}
		q.page.Set(p)
	})
}

func (q *reviewQueue) dirty(paths []string) string {
	for _, path := range paths {
		if models.For(q.m).Dirty(q.wsKey, path) {
			return path
		}
	}
	return ""
}

func (q *reviewQueue) save(path string) {
	q.busy.Set(true)
	models.For(q.m).Save(q.wsKey, path, func(err error) {
		if err != nil {
			q.failure.Set(toast.Message(err))
		} else if models.For(q.m).Dirty(q.wsKey, path) {
			q.failure.Set("草稿仍未保存，请在源码中处理冲突。")
		} else {
			q.failure.Set("")
		}
		q.reload()
	})
}

// A failed request may already have reached the node. Refresh before
// offering another decision instead of replaying the write.
func (q *reviewQueue) reload() {
	q.busy.Set(true)
	review.For(q.m, q.act).Pending(q.scope, q.node, q.wsName, func(_ map[string]bool, err error) {
		if err != nil {
			q.failure.Set("无法刷新目录待审阅：" + toast.Message(err))
			q.page.Set(nil)
		} else {
			// A previous pair read may have failed without a revision change.
			q.refresh.Set(q.refresh.Peek() + 1)
		}
		q.busy.Set(false)
	})
}

func (q *reviewQueue) file(path string, reject bool) {
	if !q.busy.Peek() && q.pending(path) != nil {
		q.decide([]string{path}, reject, nil, false, false)
	}
}

func (q *reviewQueue) all(reject bool) {
	var paths []string
	for _, f := range q.rv.Review.Peek().GetFiles() {
		paths = append(paths, f.GetPath())
	}
	q.decide(paths, reject, nil, true, false)
}

func (q *reviewQueue) decide(paths []string, reject bool, result *string, batch, reason bool) {
	if len(paths) == 0 || q.busy.Peek() {
		return
	}
	rv := q.rv.Review.Peek()
	path := paths[0]
	if batch && slices.Contains(paths, q.location().path) {
		path = q.location().path
	}
	if path != q.lastPath && q.c.Now().Sub(q.lastDecision) < 300*time.Millisecond {
		return
	}
	// The menu can decide a file without ever mounting its diff.
	q.includePending()
	if q.location().path != path {
		q.ps.ShowReviewFile(q.wsKey, path)
	}
	at := q.location()
	req := &nodev1.DecideReviewRequest{Workspace: q.wsName, Paths: paths, ExpectedRev: rv.GetRev(), Reject: reject, ResultText: result}
	p := q.page.Peek()
	undo := &reviewUndo{paths: paths, path: path, anchor: q.positions[path]}
	if p != nil && p.path == path && !batch {
		req.ExpectedRev = p.rev
		if !p.pair.GetBinary() && !p.pair.GetTruncated() {
			req.ExpectedBaseSha256, req.ExpectedSha256 = &p.pair.BaseSha256, &p.pair.Sha256
		}
	}
	var conflict bool
	var added, removed int
	for _, name := range paths {
		f := q.pending(name)
		if f == nil {
			return
		}
		conflict = conflict || f.GetManualConflict()
		switch f.GetKind() {
		case nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD:
			added++
			if reject {
				undo.deleted = append(undo.deleted, name)
			}
		case nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE:
			removed++
			if !reject {
				undo.deleted = append(undo.deleted, name)
			}
		}
	}
	run := func(ok bool) {
		if !ok || q.busy.Peek() || q.location() != at {
			return
		}
		if dirty := q.dirty(paths); dirty != "" {
			if dirty != path {
				q.ps.ShowReviewFile(q.wsKey, dirty)
			}
			return
		}
		req.AllowManualConflict = reject && conflict
		q.submit(req, at, undo, p, reason)
	}
	if reject && (batch || conflict || added > 0) {
		title := "还原 " + path + "？"
		detail := "将按审阅基线还原磁盘内容。"
		if batch {
			title = fmt.Sprintf("还原全部 %d 个文件？", len(paths))
			detail = fmt.Sprintf("将删除 %d 个新增文件，恢复 %d 个已删除文件。\n%s", added, removed, strings.Join(paths, "、"))
		} else if added > 0 {
			title = "删除新文件 " + path + "？"
			detail = "将从磁盘删除这个文件。"
		}
		if conflict {
			detail = "包含与待审阅改动重叠的手动修改，还原可能覆盖这些修改。\n" + detail
		}
		toast.Confirm(q.c, toast.Request{Title: title, Description: detail, Action: "确认还原", Destructive: true}, run)
		return
	}
	run(true)
}

func (q *reviewQueue) submit(req *nodev1.DecideReviewRequest, at reviewLocation, undo *reviewUndo, p *reviewPage, reason bool) {
	q.busy.Set(true)
	q.failure.Set("")
	var response *nodev1.DecideReviewResponse
	q.scope.Do(func(ctx context.Context) (err error) {
		response, err = q.act.Node(q.node).Review.DecideReview(ctx, req)
		return err
	}, func(err error) {
		if err != nil {
			q.failed(at, err)
			return
		}
		undo.token = response.GetUndoToken()
		q.undo.Set(undo)
		q.lastPath, q.lastDecision = at.path, q.c.Now()
		if q.location() == at {
			if reason {
				q.keepChatFocus = true
				q.explain(p, undo.anchor.index)
			}
			if req.ResultText != nil {
				// The following change moves up into the vacated slot. Its
				// contents identify it if a concurrent edit moves it again.
				next := p.anchor((undo.anchor.index + 1) % len(p.hunks.Peek()))
				next.index = undo.anchor.index
				q.positions[at.path] = next
			}
		}
		q.finish(response.GetReview(), req.Paths)
		q.closeDeletedTabs()
	})
}

func (q *reviewQueue) restore() {
	last := q.undo.Peek()
	if last == nil || last.token == "" || q.busy.Peek() {
		return
	}
	if path := q.dirty(last.paths); path != "" {
		q.failure.Set("请先处理未保存草稿：" + path)
		return
	}
	at := q.location()
	q.busy.Set(true)
	q.failure.Set("")
	var response *nodev1.UndoReviewResponse
	q.scope.Do(func(ctx context.Context) (err error) {
		response, err = q.act.Node(q.node).Review.UndoReview(ctx, &nodev1.UndoReviewRequest{Workspace: q.wsName, UndoToken: last.token})
		return err
	}, func(err error) {
		if err != nil {
			q.failed(at, err)
			return
		}
		q.undo.Set(nil)
		if q.location() == at {
			q.positions[last.path] = last.anchor
			q.ps.ShowReviewFile(q.wsKey, last.path)
		}
		q.finish(response.GetReview(), last.paths)
	})
}

func (q *reviewQueue) failed(at reviewLocation, err error) {
	message := toast.Message(err)
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		message = "请升级节点以使用带版本校验的审阅。"
	}
	if q.location() == at {
		q.failure.Set(message)
	} else {
		toast.Show(q.c, toast.Toast{Title: "审阅操作失败", Description: message, Tone: toast.Error})
	}
	q.reload()
}

func (q *reviewQueue) finish(rv *nodev1.Review, paths []string) {
	review.For(q.m, q.act).Put(q.node, q.wsName, rv)
	models.For(q.m).Changed(q.wsKey, paths)
	q.files.Refresh(q.wsKey)
	q.busy.Set(false)
}
