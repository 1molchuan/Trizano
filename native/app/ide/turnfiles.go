package ide

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// turnFiles lists each reported path once, using its latest tool result.
func (b *bench) turnFiles() {
	ui.DynamicOn(b.session.Get, func(se *state.Session) {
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
			ws := b.ws.Get()
			var out []file
			seen := make(map[filespane.Target]bool)
			for _, c := range worklog.TurnChanges(reviewItems(tl)) {
				target := filespane.TargetOf(ws, "", c.GetPath())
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
							b.files.Open(se.Key, path, reportedLine(f.change))
						}).Children(func() {
							icon.Seti(path, 14, 13)
							ui.Text(path).Style(grow, oneLine).TruncateStart()
							if f.change.GetKind() == nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE {
								ui.Text("已删除").Style(muted, s.NoShrink(true))
							}
						})
						viewButton(icon.MessageSquareQuote, "引用追问 "+path, func() {
							b.quoteReport(path, reportedLine(f.change))
						})
					})
				}).Label("本轮工具报告").RowHeight(28).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 8))
			})
		}, func() { notice("正在加载本轮工具报告…") })
	})
}

func (b *bench) quoteReport(path string, line int) {
	scope := b.at.Peek()
	loc := &annotations.Location{
		Node: b.node, Workspace: b.wsName, Root: b.ws.Peek().GetPath(),
		Path: path, StartLine: line, EndLine: line,
	}
	annotations.Add(scope, "report:"+path, "", "请核对本轮工具报告的改动。", loc)
	b.lay.Aux.Set(true)
	b.c.Post(func() { composer.FocusInput(scope) })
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
