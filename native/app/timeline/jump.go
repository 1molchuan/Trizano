package timeline

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
)

const (
	// flashFor is how long a row jumped to flashes (animate-quote-flash's
	// 1.4 s, and the 1.5 s jumpToItem keeps it).
	flashFor, flashFade = 1500 * time.Millisecond, 1400 * time.Millisecond
	// fade is the opacity of the rows an edit would drop (opacity-40).
	fade = 0.4
)

var (
	// flashing is the quote-flash: a ring of the focus color and the info
	// surface, fading out, rounded-xl.
	flashBox = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(theme.RadiusXL),
		s.Background(theme.InfoSurface.Alpha(0.7)), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus}))
	faded = theme.Veil(fade)
	// lit is the row of a quote the pointer is on in the dock
	// (bg-info-surface/55 ring-1 ring-ring/50), rounded-lg.
	lit = s.Of(s.Radius(theme.RadiusLG), s.Background(theme.InfoSurface.Alpha(0.55)), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Focus.Alpha(0.5)}))
)

func flashing() {
	ui.Box().Style(flashBox, ui.LiveOpacity(ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: flashFade, Value: 0, Ease: ui.EaseOut}}, ui.KeyframeOptions{}))).PassThrough(true)
}

// made keeps a row's element while it lasts, and scrolls it in place if a
// jump waits for it.
func (v *view) made(sl *slot, el ui.Element) {
	v.els[sl] = el
	ui.OnCleanup(func() {
		if v.els[sl] == el {
			delete(v.els, sl)
		}
	})
	if v.aim == sl {
		v.aim = nil
		v.into(el)
	}
}

// into scrolls a row in place: at the top, or in the middle.
func (v *view) into(el ui.Element) {
	align := s.Center
	if v.start {
		align = s.Start
	}
	el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: align})
}

// jump scrolls to an item, opening what folds it, and flashes its row: at
// the top when start, else in the middle (jumpToItem with forceOpen).
func (v *view) jump(id string, start bool) {
	at, ok := v.ctx.Peek().top[id]
	if !ok {
		if ui.Untrack(v.hideInherited) && v.byID(id) != nil {
			v.historyOpen.Set(true)
			v.c.Post(func() { v.jump(id, start) })
		}
		return
	}
	rows := v.rows.Peek()
	path := v.pathTo(rows[at], id)
	target := path[len(path)-1]
	for _, sl := range path {
		r := sl.row.Peek()
		switch {
		case r.Kind == worklog.KindTurnFold || r.Kind == worklog.KindSubagentsFinished:
			v.fold(sl.key, false).Set(true)
		case r.Kind == worklog.KindWork && (r.Bucket == worklog.BucketReasoning || len(r.Entries) > 1):
			v.fold(sl.key, false).Set(true)
		}
		if r.Kind == worklog.KindWork && r.Bucket != worklog.BucketReasoning {
			v.fold("entry:"+id, false).Set(true)
		}
	}
	v.hold = nil
	v.start = start
	v.flash.Set(target)
	v.c.After(flashFor, func() {
		if v.flash.Peek() == target {
			v.flash.Set(nil)
		}
	})
	if el, ok := v.els[target]; ok {
		v.aim = nil
		v.into(el)
		return
	}
	v.aim = target
	v.list.ScrollTo(at, s.Start)
}

// pathTo is the slots from a row of the list down to the one holding the
// item, through the folds.
func (v *view) pathTo(sl *slot, id string) []*slot {
	for _, sub := range sl.sub.Peek() {
		if worklog.Contains(sub.row.Peek(), id, v.ctx.Peek().kids) {
			return append([]*slot{sl}, v.pathTo(sub, id)...)
		}
	}
	return []*slot{sl}
}

// editRow is the place in the list of the message being edited, -1 for
// none.
func (v *view) editRow() int {
	if v.h.Editing == nil {
		return -1
	}
	id := v.h.Editing(v.key)
	if id == "" {
		return -1
	}
	return slices.IndexFunc(v.rows.Get(), func(sl *slot) bool { return sl != v.head && sl.key == id })
}

// paneJumps scrolls to what a pane or the dock asks the conversation to
// show, closing the overlay over it.
func (v *view) paneJumps() {
	ps, scope := panes.Use(), scopeOf(v.key)
	ui.Watch(func() int { j, _ := ps.TimelineJump(scope); return j.Nonce }, func(int, int) {
		j, ok := ps.TimelineJump(scope)
		if !ok {
			return
		}
		ps.ConsumeTimelineJump(scope)
		v.o.sub.Set(nil)
		v.jump(j.ItemID, false)
	})
}
