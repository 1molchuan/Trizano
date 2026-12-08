package gitpane

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// The bar of single-file mode: border-b bg-card/50 px-3 py-1.5,
	// text-xs muted, gap-2.
	singleBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 12), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.Divider), s.Background(theme.Card.Alpha(0.5)), theme.TextXS, muted)
	centered = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
)

// singleBar is single-file mode's: which file of how many shows, and the
// ways to the one before and after.
func (ch *changes) singleBar() {
	ui.Show(func() bool { return ch.single.Get() && ch.active.Get() != "" }, func() {
		step := func(delta int) func() string {
			return func() string { return AdjacentFile(ch.ordered.Get(), ch.active.Get(), delta) }
		}
		prev, next := step(-1), step(1)
		ui.Row().Style(singleBox).Children(func() {
			icon.Of(icon.Info, 14).Style(noShrink)
			ui.Text("此差异较大，每次仅显示一个文件").Style(oneLine, s.Grow(1))
			ui.Text(func() string {
				return fmt.Sprintf("%d / %d", slices.Index(ch.ordered.Get(), ch.active.Get())+1, len(ch.ordered.Get()))
			}).Style(noShrink, tnum)
			ui.Row().Style(s.Gap(2), noShrink).Children(func() {
				panes.Button(icon.ChevronLeft, "上一个文件").Disabled(func() bool { return prev() == "" }).OnClick(func() { ch.selectSingle(prev()) })
				panes.Button(icon.ChevronRight, "下一个文件").Disabled(func() bool { return next() == "" }).OnClick(func() { ch.selectSingle(next()) })
			})
		})
	})
}

// selectSingle shows a file in single-file mode, from its top: its diff
// loads into a list of its own.
func (ch *changes) selectSingle(path string) { ch.picked.Set(path) }

// bodyState is what the changes show in place of the diff, or the diff.
type bodyState struct {
	kind uint8
	text string
}

const (
	showDiff uint8 = iota
	showEmpty
	showBase
	showLoading
)

// body is the diff, or why it does not show: the status failed, a base to
// compare with is wanted, the summary or the diff failed, it loads, or
// there is no change.
func (ch *changes) body() {
	state := ui.NewMemo(func() bodyState {
		sc, base := ch.diffScope.Get(), ch.baseRef.Get()
		waiting := sc == "branch" && base == "" && ch.wts.List.Get() == nil && ch.wts.Error.Get() == ""
		r := ch.shown.Get()
		switch {
		case sc != "session" && ch.tree.Error.Get() != "" && ch.tree.Status.Get() == nil:
			return bodyState{showEmpty, ch.tree.Error.Get()}
		case sc == "branch" && base == "" && !waiting:
			return bodyState{kind: showBase}
		case ch.remoteErr.Get() != "":
			return bodyState{showEmpty, ch.remoteErr.Get()}
		case waiting || r == nil:
			return bodyState{kind: showLoading}
		case r.err != "":
			return bodyState{showEmpty, r.err}
		case len(r.files) == 0 && ch.single.Get():
			return bodyState{showEmpty, "此文件没有可显示的差异"}
		case len(r.files) == 0:
			return bodyState{showEmpty, emptyText(sc)}
		}
		return bodyState{kind: showDiff}
	})
	ui.DynamicOn(state.Get, func(b bodyState) {
		switch b.kind {
		case showEmpty:
			panes.Empty(icon.Diff, b.text, "", nil)
		case showBase:
			panes.Empty(icon.GitBranch, "请先选择对比的基线分支", "", nil)
		case showLoading:
			ui.Column().Style(centered).Children(func() { icon.Spinner(16, "加载中") })
		default:
			ch.filesView()
		}
	})
}
