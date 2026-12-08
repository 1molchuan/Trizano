package timeline

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	toolCard = s.Of(s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	toolName = s.Of(muted, s.NoShrink(true))
	oneLine  = s.Of(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
	mono     = s.Of(s.Font("monospace"), s.BreakAll(true), s.Padding(6, 8), s.Radius(6), s.Background(s.Palette.Surface))
)

// tool is a line of the call, which opens to what it did.
func (r *rows) tool(it *state.Item) {
	tool := func() *nodev1.ToolCall { return it.Value.Get().GetTool() }
	ui.Column().Style(toolCard).Children(func() {
		r.fold(ui.NewSignal(false), func() {
			ui.Text(func() string { return tool().GetName() }).Style(toolName)
			ui.Text(func() string { return tool().GetTitle() }).Style(oneLine)
			ui.DynamicOn(func() nodev1.ToolStatus { return tool().GetStatus() }, func(st nodev1.ToolStatus) {
				switch st {
				case nodev1.ToolStatus_TOOL_STATUS_RUNNING:
					ui.Spinner().Label("运行中")
				case nodev1.ToolStatus_TOOL_STATUS_FAILED:
					ui.Text("失败").Style(danger)
				case nodev1.ToolStatus_TOOL_STATUS_CANCELED:
					ui.Text("已取消").Style(muted)
				}
			})
		}, func() {
			// The kind of detail a call has never changes.
			switch it.Value.Peek().GetTool().GetDetail().(type) {
			case *nodev1.ToolCall_Shell:
				pans(ui.Text(func() string { return "$ " + tool().GetShell().GetCommand() }).Selectable().Style(mono))
				ui.Show(func() bool { return tool().GetShell().ExitCode != nil }, func() {
					ui.Text(func() string { return fmt.Sprintf("退出码 %d", tool().GetShell().GetExitCode()) }).Style(muted)
				})
				output(it, tool)
			case *nodev1.ToolCall_FileChanges:
				r.files(tool)
			default:
				pans(ui.Text(func() string { return tool().GetTitle() }).Selectable())
				output(it, tool)
			}
		})
	})
}

// output is what a call printed: whole, still coming, or, of a brief item,
// its start and its end around how much was left out.
func output(it *state.Item, tool func() *nodev1.ToolCall) {
	pans(ui.Text(func() string { return strings.TrimRight(it.Text.Get(), "\n") }).Selectable().Style(mono).
		Hidden(func() bool { return it.Text.Get() == "" }))
	ui.Show(func() bool { return tool().GetOutputTotalBytes() > 0 }, func() {
		ui.Text(func() string {
			tc := tool()
			left := tc.GetOutputTotalBytes() - int64(len(tc.GetOutput())+len(tc.GetOutputTail()))
			return fmt.Sprintf("… 省略 %d KB …", (left+1023)/1024)
		}).Style(muted)
		pans(ui.Text(func() string { return strings.TrimRight(tool().GetOutputTail(), "\n") }).Selectable().Style(mono))
	})
}

// files is a line of each file changed, which opens to its diff.
func (r *rows) files(tool func() *nodev1.ToolCall) {
	ui.For(func() []*nodev1.FileChange { return tool().GetFileChanges().GetChanges() }, (*nodev1.FileChange).GetPath, func(fc *nodev1.FileChange) {
		r.fold(ui.NewSignal(false), func() {
			ui.Text(fc.GetPath()).Style(oneLine)
			ui.Text(fmt.Sprintf("+%d", fc.GetAdditions())).Style(success)
			ui.Text(fmt.Sprintf("−%d", fc.GetDeletions())).Style(danger)
		}, func() { diff(fc) })
	})
}

// diff shows the change of a file, unified, in the diff viewer.
func diff(fc *nodev1.FileChange) {
	if fc.GetUnifiedDiff() == "" {
		if fc.GetDiffBytes() > 0 {
			ui.Text("改动过大，未载入").Style(muted)
		}
		return
	}
	patch, err := editor.ParsePatch(fc.GetUnifiedDiff())
	if err != nil {
		ui.Text("无法解析改动：" + err.Error()).Style(danger)
		return
	}
	d := &editor.DiffState{Layout: editor.DiffUnified, FitContent: true}
	d.SetPatch(patch[0])
	lang := editor.LanguageFor(fc.GetPath())
	d.Old.SetLanguage(lang)
	d.New.SetLanguage(lang)
	pans(editor.DiffView(d).Style(s.Width(s.Fill)))
}
