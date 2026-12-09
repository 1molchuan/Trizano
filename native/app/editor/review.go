package editor

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// hunkRoom is the room under a change that its actions take: their 20 DIP
// buttons, a pixel of padding and a border above and below.
const hunkRoom = 24

// reviewPad is the room under a review's last line, as Monaco's bottom
// padding there, so that the bar covers no line.
const reviewPad = 56

// review is a diff's view of the file's changes and their actions.
type review struct {
	v    *view
	e    *Entry
	d    *editor.DiffState
	mode Mode
	// hunks follow the changes; active is the one the review's bar counts
	// from, which moves as the caret enters one and as the bar steps.
	hunks  *ui.Memo[[]editor.DiffHunk]
	active *ui.Signal[int]
	// picked is whether lines of the new text are picked by their numbers,
	// which "添加到对话" quotes.
	picked *ui.Signal[bool]
	// pendingLine is a line to center once the view is laid out, -1 for
	// none.
	pendingLine int
}

// pick sees whether lines of the new text are picked.
func (r *review) pick() {
	lines, ok := r.d.SelectedLines()
	if on := ok && lines.Side == editor.DiffNew; on != r.picked.Peek() {
		r.picked.Set(on)
	}
}

// quote quotes the lines picked by their numbers, as the web quotes a selection
// of whole lines: the lines with the line break that ends the last, if any does.
// The web quotes the selection of the new text's editor, which MyGo's diff gives
// no access to: only lines picked by their numbers can be quoted.
func (r *review) quote() {
	lines, ok := r.d.SelectedLines()
	if !ok || lines.Side != editor.DiffNew {
		return
	}
	b := r.e.Buffer
	end := b.Len()
	if lines.End+1 < b.LineCount() {
		end = b.Offset(editor.Pos{Line: lines.End + 1})
	}
	r.v.tab.OnQuote(Quote{Path: r.v.tab.Path, StartLine: lines.Start + 1, EndLine: lines.End + 1, Text: b.Slice(b.Offset(editor.Pos{Line: lines.Start}), end)})
}

// mount puts the actions under each change and the review's bar at the
// foot, folds the unchanged lines between up to 50 changes, and shows the
// first change of a file shown for the first time, or as asked.
func (r *review) mount() {
	v, d := r.v, r.d
	revealed := false
	ui.Watch(v.tab.RevealHunk, func(n, _ int) {
		if n > v.reveals {
			v.reveals, v.pendingHunk = n, true
			r.showFirst()
		}
	})
	ui.WatchFunc(r.hunks.Get, func(hs, _ []editor.DiffHunk) {
		var anns []editor.DiffAnnotation
		for _, h := range hs {
			a := editor.DiffAnnotation{Side: editor.DiffNew, Line: h.NewEnd - 1, Height: hunkRoom, Key: h}
			if h.NewEnd == h.NewStart {
				// A deletion's actions go under the lines it deleted.
				a.Side, a.Line = editor.DiffOld, h.OldEnd-1
			}
			anns = append(anns, a)
		}
		// The room under the last line that the review's bar covers, as
		// Monaco's bottom padding of 56 in a review.
		d.Annotations = append(anns, editor.DiffAnnotation{Side: editor.DiffNew, Line: r.e.Buffer.LineCount() - 1, Height: reviewPad})
		if r.mode == Review {
			d.ExpandUnchanged = len(hs) > foldLimit
		}
		d.Refresh()
		if a := r.active.Peek(); len(hs) > 0 && a >= len(hs) {
			r.active.Set(len(hs) - 1)
		}
		if r.mode == Review && !revealed && !r.e.view.set && len(hs) > 0 {
			revealed = true
			v.pendingHunk = true
		}
		r.showFirst()
	}, slices.Equal)
	d.RenderAnnotation = func(a editor.DiffAnnotation) {
		if h, ok := a.Key.(editor.DiffHunk); ok {
			r.hunkBar(h)
		}
	}
	ui.Show(func() bool { return len(r.hunks.Get()) > 0 }, r.bar)
}

// showFirst brings the first change to the middle of the view, if asked
// for and no line was.
func (r *review) showFirst() {
	if r.mode == Review && r.v.pendingHunk && r.v.tab.Line().Line == 0 && len(r.hunks.Peek()) > 0 {
		r.v.pendingHunk = false
		r.d.GoToHunk(0)
	}
}

// moved follows the caret, which the diff tells no binding of: as input
// came to the view, and as it first shows.
func (r *review) moved() {
	r.v.moved(r.e, r.d.CursorPos())
	if i, inside := r.d.CurrentHunk(); inside && r.mode != DiskDiff {
		r.active.Set(i)
	}
}

// center scrolls a line, from 0, of the file to the middle of the view, at
// once if the view was laid out, else as it first is (centerPending).
func (r *review) center(line int) {
	r.pendingLine = line
	if r.d.ViewportHeight() > 0 {
		r.centerPending()
	}
}

func (r *review) centerPending() {
	if r.pendingLine >= 0 {
		r.d.SetScrollY(r.d.LineTop(editor.DiffNew, r.pendingLine) - r.d.ViewportHeight()/2)
		r.pendingLine = -1
	}
}

// current is the change of the caret, else the one the bar counts from.
func (r *review) current() (editor.DiffHunk, bool) {
	hs := r.hunks.Peek()
	if len(hs) == 0 {
		return editor.DiffHunk{}, false
	}
	if i, inside := r.d.CurrentHunk(); inside {
		return hs[i], true
	}
	return hs[min(r.active.Peek(), len(hs)-1)], true
}

func (r *review) acceptCurrent() {
	switch h, ok := r.current(); {
	case r.mode == ReviewNew:
		r.acceptAll()
	case ok:
		r.accept(h)
	}
}

func (r *review) rejectCurrent() {
	switch h, ok := r.current(); {
	case r.mode == ReviewNew:
		r.rejectAll()
	case ok:
		r.reject(h, false)
	}
}

// jump moves to a change, round the ends.
func (r *review) jump(i int) {
	n := len(r.hunks.Peek())
	i = (i%n + n) % n
	r.active.Set(i)
	r.d.GoToHunk(i)
	r.d.Focus()
}

// do runs one of the review's actions, one at a time: busy holds the others
// until done is called.
func (r *review) do(act func(done func())) {
	if r.v.busy.Peek() {
		return
	}
	r.v.busy.Set(true)
	act(func() { r.v.busy.Set(false) })
}

// saved saves the file first if it has unsaved edits, which must never go
// into the baseline before they are on disk, then goes on unless the save
// failed (told under title) or met a conflict.
func (r *review) saved(title string, done func(), next func()) {
	if !r.e.dirty {
		next()
		return
	}
	r.v.p.Save(r.e.WsKey, r.e.Path, func(err error) {
		switch {
		case err != nil:
			toastError(r.v.c, title, err)
			done()
		case r.e.dirty || r.e.Conflict == SaveConflict:
			done()
		default:
			next()
		}
	})
}

// accept makes a change part of the baseline: the baseline with the change
// accepted goes to the node, as the expected baseline's successor.
func (r *review) accept(h editor.DiffHunk) {
	v, e := r.v, r.e
	r.do(func(done func()) {
		r.saved("接受改动失败", done, func() {
			next := acceptHunk(textOf(e.Base), textOf(e.Buffer), h)
			var res *nodev1.SetReviewBaseResponse
			v.scope.Do(func(ctx context.Context) (err error) {
				res, err = v.act.Node(e.Node).Review.SetReviewBase(ctx, &nodev1.SetReviewBaseRequest{
					Workspace: e.Workspace, Path: e.Path, BaseText: next, ExpectedBaseSha256: e.BaseSha,
				})
				return err
			}, func(err error) {
				if err != nil {
					toastError(v.c, "接受改动失败", err)
				} else {
					e.BaseSha, e.BaseExists = res.GetBaseSha256(), true
					e.Base.Reset(next)
					// No editor shows the baseline in a unified diff to tell
					// the diff's bindings of its edit.
					r.d.Refresh()
				}
				done()
			})
		})
	})
}

// reject puts the baseline's lines of a change back, as an edit the user
// can undo, and saves the file if it had nothing unsaved; with reason, the
// caller gets the change to quote. A file the review adds is deleted.
func (r *review) reject(h editor.DiffHunk, reason bool) {
	v, e := r.v, r.e
	if !e.BaseExists {
		r.do(func(done func()) {
			lines, text := e.Buffer.LineCount(), textOf(e.Buffer)
			v.scope.Do(func(ctx context.Context) error {
				_, err := v.act.Node(e.Node).Review.RejectFiles(ctx, &nodev1.RejectFilesRequest{Workspace: e.Workspace, Paths: []string{e.Path}})
				return err
			}, func(err error) {
				if err != nil {
					toastError(v.c, "拒绝文件失败", err)
				} else {
					v.p.sync(e, "", "")
					if reason {
						v.tab.OnRejectWithReason(RejectedHunk{Path: e.Path, StartLine: 1, EndLine: lines, Modified: text})
					}
				}
				done()
			})
		})
		return
	}
	i := slices.Index(r.hunks.Peek(), h)
	r.do(func(done func()) {
		wasDirty := e.dirty
		original, modified := linesOf(e.Base, h.OldStart, h.OldEnd), linesOf(e.Buffer, h.NewStart, h.NewEnd)
		r.d.Revert(i)
		e.quiet = e.Buffer.Version()
		v.p.refresh(e)
		told := func() {
			if reason {
				start, end := h.NewStart+1, h.NewStart+h.OldEnd-h.OldStart
				if h.OldEnd == h.OldStart {
					// Nothing came back: the line where the lines were.
					start = max(1, min(h.NewStart+1, e.Buffer.LineCount()))
					end = start
				}
				v.tab.OnRejectWithReason(RejectedHunk{Path: e.Path, StartLine: start, EndLine: end, Original: original, Modified: modified})
			}
			done()
		}
		if wasDirty {
			told()
			return
		}
		v.p.Save(e.WsKey, e.Path, func(err error) {
			if err != nil {
				toastError(v.c, "拒绝改动失败", err)
				done()
				return
			}
			told()
		})
	})
}

// linesOf is lines from to till of a buffer, joined by newlines.
func linesOf(b *editor.Buffer, from, till int) string {
	lines := make([]string, 0, till-from)
	for i := from; i < till; i++ {
		lines = append(lines, b.Line(i))
	}
	return strings.Join(lines, "\n")
}

// acceptAll accepts the file's changes, saving it first.
func (r *review) acceptAll() {
	v, e := r.v, r.e
	r.do(func(done func()) {
		r.saved("接受文件失败", done, func() {
			v.scope.Do(func(ctx context.Context) error {
				_, err := v.act.Node(e.Node).Review.AcceptFiles(ctx, &nodev1.AcceptFilesRequest{Workspace: e.Workspace, Paths: []string{e.Path}})
				return err
			}, func(err error) {
				if err != nil {
					toastError(v.c, "接受文件失败", err)
				} else if e.Base != nil {
					e.Base.Reset(textOf(e.Buffer))
					e.BaseSha, e.BaseExists = e.Sha, true
					r.d.Refresh()
					v.p.emit()
				}
				done()
			})
		})
	})
}

// rejectAll puts the baseline back on disk, or deletes a file the review
// adds, and the buffer takes it.
func (r *review) rejectAll() {
	v, e := r.v, r.e
	r.do(func(done func()) {
		v.scope.Do(func(ctx context.Context) error {
			_, err := v.act.Node(e.Node).Review.RejectFiles(ctx, &nodev1.RejectFilesRequest{Workspace: e.Workspace, Paths: []string{e.Path}})
			return err
		}, func(err error) {
			if err != nil {
				toastError(v.c, "拒绝文件失败", err)
			} else if e.BaseExists {
				v.p.sync(e, textOf(e.Base), e.BaseSha)
			} else {
				v.p.sync(e, "", "")
			}
			done()
		})
	})
}
