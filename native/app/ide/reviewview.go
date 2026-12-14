package ide

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// A file awaiting review: gap-2 rounded-md px-1.5 py-1, text-[13px].
	reviewRow = s.Of(bare, s.Width(s.Fill), s.Gap(8), s.Padding(4, 6), s.Radius(theme.RadiusMD), s.FontSize(13), s.FixedLineHeight(20), s.TextAlign(s.Start), hoverable)
	// The count line: gap-2 px-4 pb-1 text-[12px].
	reviewTotals = s.Of(row, s.NoShrink(true), s.Gap(8), s.Padding(0, 16, 4, 16), s.FontSize(12), s.FixedLineHeight(16), muted, s.FontFeatures("tnum"))
	stat         = s.Of(theme.Mono, s.FontSize(11), s.FixedLineHeight(16), s.NoShrink(true))
	// HEAD moved since the baseline: mx-2 mb-2 rounded-md px-3 py-2 in the
	// warning's colors, text-xs.
	driftCard = s.Of(s.NoShrink(true), s.Gap(6), s.Margin(0, 8, 8, 8), s.Padding(8, 12), s.Radius(theme.RadiusMD),
		s.Background(theme.WarningSurface), s.TextColor(theme.WarningForeground), theme.TextXS)
)

// Only the directory review changes the baseline. The other tabs show
// tool reports and the difference between two historical snapshots.
func (b *bench) reviewView() {
	tab := ui.NewSignal("目录")
	ui.Row().Style(row, s.Padding(4, 8), s.Gap(2), s.NoShrink(true)).Children(func() {
		for _, name := range []string{"目录", "本轮工具", "轮次历史"} {
			active := func() bool { return tab.Get() == name }
			ui.Button(name).Role(ui.RoleTab).Checked(active).Style(theme.Ghost, theme.ButtonXS,
				s.When(active, s.Background(s.Palette.SurfaceHover))).OnClick(func() { tab.Set(name) })
		}
	})
	ui.DynamicOn(tab.Get, func(name string) {
		switch name {
		case "目录":
			b.directoryReview()
		case "本轮工具":
			b.turnFiles()
		case "轮次历史":
			b.turnHistory()
		}
	})
}

func reviewItems(tl *state.Timeline) []*nodev1.Item {
	items := tl.Items.Get()
	values := make([]*nodev1.Item, len(items))
	for i, item := range items {
		values[i] = item.Value.Get()
	}
	return values
}

func (b *bench) directoryReview() {
	busy := b.queue.busy
	rs := review.For(b.m, b.act)
	rv := b.rv.Review
	files := func() []*nodev1.ReviewFile { return rv.Get().GetFiles() }
	idle := func(bool) { busy.Set(false) }
	rebuild := func() {
		rev := rv.Peek().GetRev()
		toast.Confirm(b.c, toast.Request{Title: "以磁盘现状重建审阅基线？",
			Description: fmt.Sprintf("以当前磁盘内容为准，清空 %d 个文件的待审阅记录。重建后将无法通过拒绝改动恢复旧基线。", len(rv.Peek().GetFiles())),
			Action:      "重建基线", Destructive: true}, func(yes bool) {
			if yes {
				busy.Set(true)
				rs.Reset(b.rpc, b.node, b.wsName, rev, idle)
			}
		})
	}
	viewHeader("目录待审阅", func() {
		ui.DynamicOn(func() int { return len(files()) }, func(n int) {
			if n == 0 {
				return
			}
			mb := ui.MenuBase(ui.NewSignal(false))
			mb.Trigger.Label("目录审阅操作").Tooltip("目录审阅操作").Style(viewBtn).Disabled(busy).Children(func() { icon.Of(icon.Ellipsis, 16) })
			mb.Popup(func(panel ui.Element) {
				menu.Panel(panel, 210)
				menu.Item(mb, icon.Check, fmt.Sprintf("保留全部 %d 个文件", n)).OnClick(func() { b.queue.all(false) })
				menu.Item(mb, icon.X, fmt.Sprintf("还原全部 %d 个文件", n)).OnClick(func() { b.queue.all(true) })
			}, ui.Placement{Align: s.End})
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
			ui.Show(func() bool { return rv.Get().GetHeadDrifted() }, func() {
				ui.Column().Style(driftCard).Role(ui.RoleStatus).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						icon.Of(icon.TriangleAlert, 14).Style(s.NoShrink(true))
						ui.Text("HEAD 已变化").Style(s.FontWeight(s.Medium))
					})
					ui.Text("审阅基线取自之前的提交：切换分支、拉取或变基后，没人改过的文件也可能列为待审阅。")
					ui.Button("重建基线").Style(theme.Outline, theme.ButtonXS, s.AlignSelf(s.Start)).Disabled(busy).OnClick(rebuild)
				})
			})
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
					ui.Row().Style(row).Children(func() {
						ui.ButtonBase().Label(path).Tooltip(path).Style(reviewRow, grow, s.Width(0)).OnClick(func() { b.ps.ShowReviewFile(b.wsKey, path) }).Children(func() {
							icon.Seti(path, 14, 13)
							ui.Text(path[cut:]).Style(s.MaxWidth(160), oneLine)
							ui.Text(strings.TrimRight(path[:cut], "/\\")).Style(grow, oneLine, muted).TruncateStart()
							if f.GetManualConflict() {
								icon.Of(icon.TriangleAlert, 14).Tooltip("手改与待审阅改动重叠")
							}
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
						mb := ui.MenuBase(ui.NewSignal(false))
						mb.Trigger.Label("审阅操作 " + path).Tooltip("文件审阅操作").Style(viewBtn).Disabled(busy).Children(func() { icon.Of(icon.Ellipsis, 14) })
						mb.Popup(func(panel ui.Element) {
							menu.Panel(panel, 188)
							keep, restore := reviewLabels(f)
							menu.Item(mb, icon.Check, keep).OnClick(func() { b.queue.file(path, false) })
							menu.Item(mb, icon.X, restore).OnClick(func() { b.queue.file(path, true) })
						}, ui.Placement{Align: s.End})
					})
				}).Label("待审阅文件").EstimatedRowHeight(28).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8))
			})
		}
	})
}
