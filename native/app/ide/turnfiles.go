package ide

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// turnFiles fills the review pane below its header. Both actions take a
// resolved target and a one-based line, or zero for a file reference.
func (b *bench) turnFiles(open, quote func(filespane.Target, int)) {
	ui.DynamicOn(func() *state.Session {
		se := b.session.Get()
		if se == nil || se.Info.Get().GetWorkspace() != b.wsName {
			return nil
		}
		return se
	}, func(se *state.Session) {
		if se == nil {
			notice("请选择当前工作区的对话。")
			return
		}
		tl := b.m.Timeline(se.Key)
		type file struct {
			target filespane.Target
			change *nodev1.FileChange
		}
		files := ui.NewMemoFunc(func() []file {
			ws, tree := b.ws.Get(), se.Info.Get().GetWorktreePath()
			items := tl.Items.Get()
			values := make([]*nodev1.Item, len(items))
			for i, it := range items {
				values[i] = it.Value.Get()
			}
			var out []file
			seen := make(map[filespane.Target]bool)
			for _, c := range worklog.TurnChanges(values) {
				target := filespane.TargetOf(ws, tree, c.GetPath())
				if !seen[target] {
					seen[target] = true
					out = append(out, file{target, c})
				}
			}
			return out
		}, slices.Equal)
		ui.Show(tl.Loaded, func() {
			ui.Show(func() bool { return tl.Earlier.Get() > 0 }, func() {
				notice("仅显示已加载的工具报告。")
			})
			ui.Show(func() bool { return len(files.Get()) == 0 }, func() {
				notice("本轮暂无工具报告的文件。")
			}, func() {
				ui.List(files, func(f file) file { return f }, func(f file, _ ui.ListRow) {
					path := f.target.Path
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						ui.ButtonBase().Label(path).Tooltip(path).Style(reviewRow, grow).OnClick(func() {
							open(f.target, reportedLine(f.change))
						}).Children(func() {
							icon.Seti(path, 14, 13)
							ui.Text(path).Style(grow, oneLine).TruncateStart()
							if f.change.GetKind() == nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE {
								ui.Text("已删除").Style(muted, s.NoShrink(true))
							}
						})
						viewButton(icon.MessageSquareQuote, "引用追问 "+path, func() {
							quote(f.target, reportedLine(f.change))
						})
					})
				}).Label("本轮工具报告").RowHeight(28).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8))
			})
		}, func() { notice("正在加载本轮工具报告…") })
	})
}

// Only a numbered hunk identifies a changed line in the new file.
func reportedLine(c *nodev1.FileChange) int {
	patch := c.GetUnifiedDiff()
	if strings.HasPrefix(patch, "@@ ") {
		patch = git.PatchOf(c)
	}
	for _, file := range git.ParsePatch(patch) {
		for _, hunk := range file.Hunks {
			for _, line := range hunk.Lines {
				if line.Kind == git.KindAdd {
					return line.New
				}
			}
		}
	}
	return 0
}
