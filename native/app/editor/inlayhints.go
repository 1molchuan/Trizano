package editor

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The language server's inlay hints of the plain editor's file: the names
// of parameters and the types it infers, in the muted color of the editor's
// inlays, the caret passing over them. With the device's setting on, the
// hints asked for are those of the lines in view and a screen above and
// below them; once the text, the caret or the view rests for hintsDelay
// after a change, they are asked for again, unless the text is the one
// asked about and the lines in view are among those asked for. The hints
// shown stay, moving with the text, until the next come. A node too old
// for them answers Unimplemented, after which they are not asked for again
// until the next lease.

// hintsDelay is how long the editor rests before its hints are asked for
// again: past a burst of typing or scrolling, soon enough to keep up.
const hintsDelay = 300 * time.Millisecond

// inlaying is the inlay hints of a session's editor.
type inlaying struct {
	ls *session
	// on says they are to show: the setting is on and the file's server
	// gives them.
	on func() bool
	// later is the wait before asking, stop drops the call under way;
	// asked is what the hints shown are of: the buffer's version and the
	// lines.
	later, stop func()
	asked       struct {
		ok          bool
		version     uint64
		first, last int
	}
}

func (ls *session) inlayHints() {
	h := &inlaying{ls: ls, later: func() {}, stop: func() {}}
	ls.inlays = h
	h.on = func() bool {
		ls.v.opts.Get()
		return ls.v.set.EditorInlayHints.For(canonical(ls.e.languageOf())) && ls.status().GetInlayHints() && !ls.sp.Lacks("InlayHints")
	}
	ui.Watch(h.on, func(on, _ bool) {
		h.later()
		h.stop()
		h.asked.ok = false
		if on {
			// The editor has the lines in view once it is laid out.
			h.rest()
		} else {
			ls.v.ends.setHints(editor.Snapshot{}, nil)
		}
	})
	ui.Watch(ls.st.Version, func(uint64, uint64) { h.rest() })
	ui.Watch(ls.st.CursorPos, func(editor.Pos, editor.Pos) { h.rest() })
	ui.OnCleanup(func() {
		h.later()
		h.stop()
	})
}

// observe sees the editor's input events: the wheel, a key and the pointer
// may move the view, which says nothing of it.
func (h *inlaying) observe(ev editor.InputEvent) {
	switch ev.Kind {
	case editor.InputScroll, editor.InputKeyDown, editor.InputPointerUp:
		h.rest()
	}
}

// rest asks for the hints again once the editor rests.
func (h *inlaying) rest() {
	if !ui.Untrack(h.on) {
		return
	}
	h.later()
	h.later = h.ls.v.c.After(hintsDelay, h.check)
}

// check asks for the hints of the lines in view and a screen about them,
// unless those shown are of the text now and hold the lines in view.
func (h *inlaying) check() {
	ls := h.ls
	buf := ls.e.Buffer
	first, last := ls.st.VisibleLines()
	version := buf.Version()
	if a := h.asked; a.ok && a.version == version && first >= a.first && last <= a.last {
		return
	}
	n := last - first + 1
	from, to := max(0, first-n), min(buf.LineCount()-1, last+n)
	var res *nodev1.InlayHintsResponse
	var at editor.Snapshot
	h.stop()
	h.stop = ls.ask(version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		at = snap
		r := &nodev1.Range{Start: &nodev1.Position{Line: int32(from)}, End: positionAt(snap, snap.LineEnd(to))}
		res, err = ls.sp.Client().InlayHints(ctx, &nodev1.InlayHintsRequest{Doc: doc, Version: node, Range: r})
		return err
	}, func(err error) {
		switch {
		case err == errStale:
		case err != nil:
			ls.sp.Quietly("InlayHints", err)
		default:
			hints := make([]editor.Inlay, len(res.GetHints()))
			for i, hint := range res.GetHints() {
				text := hint.GetLabel()
				if hint.GetPaddingLeft() {
					text = " " + text
				}
				if hint.GetPaddingRight() {
					text += " "
				}
				hints[i] = editor.Inlay{Offset: offsetOf(at, hint.GetPosition()), Text: text}
			}
			h.asked.ok, h.asked.version, h.asked.first, h.asked.last = true, at.Version(), from, to
			ls.v.ends.setHints(at, hints)
		}
	})
}
