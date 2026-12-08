//go:build parity && js

package editor

import (
	"syscall/js"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/state"
)

// parityStage shows the editor alone at the window's top left, for the
// parity bench (native/web/parity), as no page holds it yet: the page gets
// trizanoEditor({node, workspace, path, reviewing, width, height}), which
// shows that file, reviewed or not, in a box of that size. Only builds with
// the tag parity have it.
func parityStage(m *state.App, act state.Actions) {
	type shown struct {
		node, workspace, path string
		reviewing             bool
		width, height         float32
	}
	at := ui.NewSignal[*shown](nil)
	c := ui.Current()
	js.Global().Set("trizanoEditor", js.FuncOf(func(_ js.Value, args []js.Value) any {
		o := args[0]
		sh := &shown{o.Get("node").String(), o.Get("workspace").String(), o.Get("path").String(), o.Get("reviewing").Bool(),
			float32(o.Get("width").Float()), float32(o.Get("height").Float())}
		c.Post(func() { at.Set(sh) })
		return nil
	}))
	ui.DynamicOn(at.Get, func(sh *shown) {
		if sh == nil {
			return
		}
		ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(sh.width), s.Height(sh.height), s.Background(s.Palette.Background)).
			Label("编辑器").Children(func() {
			View(m, act, Tab{
				Node: sh.node, Workspace: sh.workspace, WsKey: layout.WsKey(sh.node, sh.workspace), Path: sh.path,
				Line: func() Reveal { return Reveal{} }, RevealHunk: func() int { return 0 },
				Reviewing: func() bool { return sh.reviewing }, ReviewRev: func() uint64 { return 0 },
				HasNextReviewFile: func() bool { return sh.reviewing }, Fallback: func(bool) {},
				OnQuote: func(Quote) {}, OnNextReviewFile: func() {}, OnRejectWithReason: func(RejectedHunk) {},
			})
		})
	})
}
