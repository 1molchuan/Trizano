package timeline

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	toolName = s.Of(subtle, s.NoShrink(true))
	target   = s.Of(oneLine, muted)
	// omitted is the note of what a brief output leaves out.
	omitted = s.Of(s.Padding(4, 8), s.Radius(theme.RadiusSM), s.Background(theme.Muted.Alpha(0.6)), theme.TextXS, muted)
	// A file changed is a card whose head opens to its diff.
	fileCard = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.Overflow(s.Clip))
	fileHead = s.Of(s.Height(32), s.Gap(12), s.Padding(0, 6, 0, 12), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	filePath = s.Of(theme.TextXS, muted, s.SingleLine(true), s.MinWidth(0), s.Grow(1))
	fileBody = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Padding(4, 0))
	stat     = s.Of(s.Gap(4), theme.TextXS, s.NoShrink(true))
)

// tool is a line of the call, which opens to what it did.
func (r *rows) tool(it *state.Item) {
	tool := func() *nodev1.ToolCall { return it.Value.Get().GetTool() }
	status := func() nodev1.ToolStatus { return tool().GetStatus() }
	r.fold(ui.NewSignal(false), func() {
		ui.DynamicOn(status, func(st nodev1.ToolStatus) {
			name := ui.Text(func() string { return tool().GetName() }).Style(toolName)
			title := ui.Text(func() string { return tool().GetTitle() }).Style(target)
			switch st {
			case nodev1.ToolStatus_TOOL_STATUS_RUNNING:
				name.Style(muted, shimmer())
				title.Style(shimmer())
			case nodev1.ToolStatus_TOOL_STATUS_FAILED:
				name.Style(danger)
			}
		})
	}, func() {
		ui.Show(func() bool { return status() == nodev1.ToolStatus_TOOL_STATUS_FAILED }, func() {
			icon.Of(icon.X, 12).Style(danger).Label("失败")
		})
	}, func() {
		// The kind of detail a call has never changes.
		switch it.Value.Peek().GetTool().GetDetail().(type) {
		case *nodev1.ToolCall_Shell:
			ui.Column().Style(theme.CodeBox).Children(func() {
				pans(ui.Text(func() string { return "$ " + tool().GetShell().GetCommand() }).Selectable())
				output(it, tool, muted)
				ui.Show(func() bool { return tool().GetShell().ExitCode != nil && tool().GetShell().GetExitCode() != 0 }, func() {
					ui.Text(func() string { return fmt.Sprintf("exit %d", tool().GetShell().GetExitCode()) }).Style(danger)
				})
			})
		case *nodev1.ToolCall_FileChanges:
			r.files(tool)
		default:
			pans(ui.Text(func() string { return tool().GetTitle() }).Selectable().Style(theme.TextXS, subtle))
			ui.Column().Style(theme.CodeBox, s.Padding(8, 12), s.TextColor(theme.Subtle)).Hidden(func() bool { return it.Text.Get() == "" && tool().GetOutputTotalBytes() == 0 }).
				Children(func() { output(it, tool, s.Attr{}) })
		}
	})
}

// output is what a call printed: whole, still coming, or, of a brief item,
// its start and its end around how much was left out.
func output(it *state.Item, tool func() *nodev1.ToolCall, look s.Attr) {
	pans(ui.Text(func() string { return strings.TrimRight(it.Text.Get(), "\n") }).Selectable().Style(look).
		Hidden(func() bool { return it.Text.Get() == "" }))
	ui.Show(func() bool { return tool().GetOutputTotalBytes() > 0 }, func() {
		ui.Text(func() string {
			tc := tool()
			left := tc.GetOutputTotalBytes() - int64(len(tc.GetOutput())+len(tc.GetOutputTail()))
			return fmt.Sprintf("… 省略 %d KB …", (left+1023)/1024)
		}).Style(omitted)
		pans(ui.Text(func() string { return strings.TrimRight(tool().GetOutputTail(), "\n") }).Selectable().Style(look))
	})
}

// files is a card of each file changed, whose head opens to its diff.
func (r *rows) files(tool func() *nodev1.ToolCall) {
	ui.For(func() []*nodev1.FileChange { return tool().GetFileChanges().GetChanges() }, (*nodev1.FileChange).GetPath, func(fc *nodev1.FileChange) {
		co := ui.CollapsibleBase(ui.NewSignal(false))
		ui.Column().Style(fileCard).Children(func() {
			co.Trigger.Style(fileHead).OnChange(r.toggled).Children(func() {
				ui.Text(fc.GetPath()).Style(filePath)
				diffStat(fc.GetAdditions(), fc.GetDeletions())
			})
			co.Panel(func(p ui.Element) {
				p.Style(fileBody)
				diff(fc)
			})
		})
	})
}

// diffStat is the lines added and deleted, in their colors.
func diffStat(adds, dels int32) {
	ui.Row().Style(stat).Children(func() {
		ui.Text(fmt.Sprintf("+%d", adds)).Style(s.TextColor(theme.DiffAdd))
		ui.Text(fmt.Sprintf("−%d", dels)).Style(s.TextColor(theme.DiffDel))
	})
}

// diff shows the change of a file, unified, in the diff viewer.
func diff(fc *nodev1.FileChange) {
	if fc.GetUnifiedDiff() == "" {
		if fc.GetDiffBytes() > 0 {
			ui.Text("改动过大，未载入").Style(theme.TextXS, muted, s.Padding(8, 12))
		}
		return
	}
	patch, err := editor.ParsePatch(fc.GetUnifiedDiff())
	if err != nil {
		ui.Text("无法解析改动："+err.Error()).Style(theme.TextXS, danger, s.Padding(8, 12))
		return
	}
	// The diff's text is .code-surface's: the code font at 13 on 1.5 lines.
	d := &editor.DiffState{Layout: editor.DiffUnified, FitContent: true, Theme: theme.Editor, Font: editor.Font{Family: theme.Font, Size: 13}, LineHeight: 1.5}
	d.SetPatch(patch[0])
	lang := editor.LanguageFor(fc.GetPath())
	d.Old.SetLanguage(lang)
	d.New.SetLanguage(lang)
	pans(editor.DiffView(d).Style(s.Width(s.Fill)))
}
