package ide

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// A file awaiting review: gap-2 rounded-md px-1.5 py-1, text-[13px].
	reviewRow = s.Of(bare, s.Width(s.Fill), s.Gap(8), s.Padding(4, 6), s.Radius(theme.RadiusMD), s.FontSize(13), s.FixedLineHeight(20), s.TextAlign(s.Start), hoverable)
	// The count line: gap-2 px-4 pb-1 text-[12px].
	reviewTotals = s.Of(row, s.NoShrink(true), s.Gap(8), s.Padding(0, 16, 4, 16), s.FontSize(12), s.FixedLineHeight(16), muted, s.FontFeatures("tnum"))
	stat         = s.Of(theme.Mono, s.FontSize(11), s.FixedLineHeight(16), s.NoShrink(true))
)

// reviewView is what awaits review in the workspace: the files the agent
// changed, which a click opens, and the way to accept or reject them all
// (ReviewView).
func (b *bench) reviewView() {
	busy := ui.NewSignal(false)
	rv := b.rv.Review
	files := func() []*nodev1.ReviewFile { return rv.Get().GetFiles() }
	settle := func(reject bool) {
		busy.Set(true)
		review.For(b.m, b.act).Settle(b.rpc, b.node, b.wsName, reject, func(bool) { busy.Set(false) })
	}
	viewHeader("待审阅", func() {
		ui.Show(func() bool { return len(files()) > 0 }, func() {
			viewButton(icon.X, "全部拒绝", func() {
				if busy.Peek() {
					return
				}
				n := len(files())
				toast.Confirm(b.c, toast.Request{Title: fmt.Sprintf("拒绝全部 %d 个文件的待审阅改动？", n), Description: "所有待审阅文件将恢复为基线内容，新增的文件将被删除，此操作无法撤销。",
					Action: "全部拒绝", Destructive: true}, func(yes bool) {
					if yes {
						settle(true)
					}
				})
			}).Style(s.Hover(s.TextColor(theme.DiffDel)))
			viewButton(icon.Check, "全部接受", func() {
				if !busy.Peek() {
					settle(false)
				}
			}).Style(s.Hover(s.TextColor(theme.DiffAdd)))
		})
	})
	ui.DynamicOn(func() [2]bool {
		r := rv.Get()
		return [2]bool{r == nil, r.GetAvailability() == nodev1.ReviewAvailability_REVIEW_AVAILABILITY_TOO_LARGE}
	}, func(st [2]bool) {
		switch {
		case st[0]:
			ui.Column().Style(s.Align(s.Center), s.Padding(24, 0)).Children(func() { icon.Spinner(16, "加载中") })
		case st[1]:
			notice("这个目录太大，无法审阅；编辑器照常可用。")
		default:
			ui.Show(func() bool { return len(files()) == 0 }, func() {
				notice("没有待审阅的改动。智能体改了文件后会列在这里。")
			}, func() {
				ui.Row().Style(reviewTotals).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("%d 个文件", len(files())) })
					ui.Text(func() string { return fmt.Sprintf("+%d", b.reviewCounts().Added) }).Style(stat, s.TextColor(theme.DiffAdd))
					ui.Text(func() string { return fmt.Sprintf("−%d", b.reviewCounts().Removed) }).Style(stat, s.TextColor(theme.DiffDel))
				})
				ui.List(ui.NewMemoFunc(files, nil), func(f *nodev1.ReviewFile) string { return f.GetPath() }, func(f *nodev1.ReviewFile, _ ui.ListRow) {
					path := f.GetPath()
					cut := strings.LastIndexAny(path, "/\\") + 1
					ui.ButtonBase().Label(path).Tooltip(path).Style(reviewRow).OnClick(func() { b.ps.ShowFile(b.wsKey, path, 0) }).Children(func() {
						icon.Seti(path, 14, 13)
						ui.Text(path[cut:]).Style(s.NoShrink(true), s.MaxWidth(160), oneLine)
						ui.Text(strings.TrimRight(path[:cut], "/\\")).Style(grow, oneLine, muted).TruncateStart()
						if f.GetBinary() {
							ui.Text("二进制").Style(s.FontSize(11), s.FixedLineHeight(16), muted, s.NoShrink(true))
							return
						}
						ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
							if f.GetAdded() > 0 {
								ui.Text(fmt.Sprintf("+%d", f.GetAdded())).Style(stat, s.TextColor(theme.DiffAdd))
							}
							if f.GetRemoved() > 0 {
								ui.Text(fmt.Sprintf("−%d", f.GetRemoved())).Style(stat, s.TextColor(theme.DiffDel))
							}
						})
					})
				}).Label("待审阅文件").EstimatedRowHeight(28).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8))
			})
		}
	})
}
