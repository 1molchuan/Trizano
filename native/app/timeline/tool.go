package timeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/details"
	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// copiedFor is how long a copy button shows a check, as the web's
// useCopyToClipboard's timeout.
const copiedFor = 2 * time.Second

var (
	codeFont = s.Font(func() string { return theme.Current().CodeFont.Get() })
	// A shell call is a block of code with its menu at the top right; its
	// text scrolls past 320 (max-h-80), clear of the menu (pe-9).
	shellBox    = s.Of(theme.CodeBox, s.Padding(0), s.Gap(0))
	shellScroll = s.Of(s.MaxHeight(320), s.Padding(10, 36, 10, 12))
	shellMenu   = s.Of(theme.IconButton, s.Position(s.Absolute), s.Top(6), s.Right(6))
	// block is the output of other tools: bg-code, px-3 py-2, no border.
	block    = s.Of(theme.CodeBox, s.BorderWidth(0), s.Padding(8, 12))
	caption  = s.Of(theme.TextXS, muted)
	fileRow  = s.Of(s.Gap(8), theme.TextXS, s.Align(s.Baseline), s.MinWidth(0))
	fileLink = s.Of(codeFont, subtle, oneLine, pointer, s.Hover(s.Underline(true)))
	// The notes inside a brief output: what it left out, loading or failed.
	omittedBox = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Margin(6, 0), s.Padding(4, 8), s.Radius(theme.RadiusSM),
		s.Background(theme.Muted.Alpha(0.6)), theme.TextXS, s.Font(theme.Font), s.BreakAll(false), muted)
	failedBox = s.Of(omittedBox, s.Background(s.Palette.Danger.Alpha(0.1)), danger)
	// A file changed is a card of its path and lines over its diff, which
	// scrolls past 384.
	diffCard = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.Overflow(s.Clip))
	diffHead = s.Of(s.Height(32), s.Gap(12), s.Padding(0, 6, 0, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))
	pathLink = s.Of(s.Grow(1), s.MinWidth(0), s.Justify(s.Start), pointer, theme.TextXS, codeFont, muted, s.Underline(true), s.DottedUnderline(true), s.UnderlineOffset(4),
		s.Hover(s.TextColor(s.Palette.Text)))
	diffBody = s.Of(s.MaxHeight(384), s.Padding(4, 0))
	diffNote = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Padding(8, 12), theme.TextXS, muted)
	stat     = s.Of(s.Gap(4), theme.TextXS, codeFont, s.NoShrink(true))
	// aligned columns of a stat: 4ch each, right-aligned, gap-2.
	statCol = s.Of(s.Width(30), s.TextAlign(s.End))
)

// toolDetail is one tool call open (ToolDetail): the command and its output,
// the diffs, or input and output. A brief call loads its whole as it
// opens, and again should the node tell of it meanwhile.
func (v *view) toolDetail(it *state.Item) {
	h := v.det.Open(v.key, it)
	brief := func() bool { return details.Brief(it.Value.Get().GetTool()) }
	ui.Watch(func() bool {
		d := h.Detail.Get()
		return brief() && d.Item == nil && !d.Loading && d.Error == ""
	}, func(due, _ bool) {
		if due {
			h.Fetch(nil)
		}
	})
	call := func() *nodev1.ToolCall {
		if d := h.Detail.Get().Item; d != nil {
			return d.GetTool()
		}
		return it.Value.Get().GetTool()
	}
	// The output is the call's whole once loaded, else what streamed.
	output := func() string {
		if d := h.Detail.Get().Item; d != nil {
			return d.GetTool().GetOutput()
		}
		return it.Text.Get()
	}
	const (
		diffs = iota
		shell
		other
	)
	ui.DynamicOn(func() int {
		switch c := call(); {
		case c.GetKind() == nodev1.ToolKind_TOOL_KIND_EDIT && len(worklog.ChangesOf(c)) > 0:
			return diffs
		case c.GetShell() != nil:
			return shell
		}
		return other
	}, func(shape int) {
		switch shape {
		case diffs:
			ui.ScrollView().Style(detailBox, s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					for i, c := range worklog.ChangesOf(call()) {
						v.diffCard(h, c, i)
					}
				})
			})
		case shell:
			v.shell(h, call, output)
		default:
			v.otherTool(h, call, output)
		}
	})
}

// shell is a command and its output (ShellDetailBlock), with a menu to copy
// either or run the command in a terminal.
func (v *view) shell(h *details.Handle, call func() *nodev1.ToolCall, output func() string) {
	command := func() string { return call().GetShell().GetCommand() }
	hasOutput := func() bool { return output() != "" || call().GetOutputTotalBytes() > 0 }
	copying := ui.NewSignal(false)
	ui.Column().Style(s.Padding(4, 0)).Children(func() {
		ui.Box().Style(shellBox).Children(func() {
			ui.ScrollView().Style(shellScroll).Children(func() {
				pans(ui.Text(func() string { return "$ " + command() }).Selectable())
				ui.Column().Style(s.Margin(6, 0, 0, 0), muted).Hidden(func() bool { return !hasOutput() }).Children(func() {
					v.toolOutput(h, call, output)
				})
				ui.Text(func() string { return fmt.Sprintf("exit %d", call().GetShell().GetExitCode()) }).Style(s.Margin(6, 0, 0, 0), danger).
					Hidden(func() bool { return call().GetShell().GetExitCode() == 0 })
			})
			ui.ButtonBase().Style(shellMenu).Label(func() string {
				if copying.Get() {
					return "正在加载输出"
				}
				return "命令操作"
			}).PopoverMenuButton(func(m *ui.Menu) {
				m.Item("复制命令").OnClick(func() { v.c.WriteClipboard(command()) })
				if hasOutput() {
					m.Item("复制输出").Disabled(copying.Peek()).OnClick(func() {
						if call().GetOutputTotalBytes() == 0 {
							v.c.WriteClipboard(output())
							return
						}
						copying.Set(true)
						h.Fetch(func(whole *nodev1.Item, err error) {
							copying.Set(false)
							if err != nil {
								toast.Show(v.c, toast.Toast{Title: "复制输出失败", Description: toast.Message(err), Tone: toast.Error})
								return
							}
							v.c.WriteClipboard(whole.GetTool().GetOutput())
						})
					})
				}
				m.Item("在终端运行").OnClick(func() { v.h.RunCommand(command(), false) })
			}).Children(func() {
				ui.Show(copying, func() { icon.Spinner(14, "加载中") }, func() { icon.Of(icon.Ellipsis, 14) })
			})
		})
	})
}

// otherTool is the file a call read, its input and its output.
func (v *view) otherTool(h *details.Handle, call func() *nodev1.ToolCall, output func() string) {
	ui.ScrollView().Style(detailBox, s.Gap(6)).Children(func() {
		ui.Dynamic(func() {
			c := call()
			if path, line, ok := toolFile(c); ok {
				ui.Row().Style(fileRow).Children(func() {
					ui.Text("文件").Style(muted, s.NoShrink(true))
					ui.Text(path).Style(fileLink).OnClick(func() { v.h.OpenFile(path, line) })
				})
			}
			if len(c.GetInput().GetFields()) > 0 {
				var b bytes.Buffer
				enc := json.NewEncoder(&b)
				enc.SetEscapeHTML(false)
				enc.SetIndent("", "  ")
				enc.Encode(c.GetInput().AsMap())
				ui.Text("输入").Style(caption)
				ui.Column().Style(block).Children(func() { pans(ui.Text(strings.TrimSuffix(b.String(), "\n")).Selectable()) })
			}
		})
		ui.Text("输出").Style(caption)
		ui.Show(func() bool { return output() != "" || call().GetOutputTotalBytes() > 0 }, func() {
			ui.ScrollView().Style(block, s.MaxHeight(320), subtle).Children(func() { v.toolOutput(h, call, output) })
		}, func() {
			ui.Text("无输出").Style(caption)
		})
	})
}

// toolFile is the file a read or an edit works on, and the line a read
// starts at.
func toolFile(c *nodev1.ToolCall) (path string, line int, ok bool) {
	if c.GetKind() != nodev1.ToolKind_TOOL_KIND_READ && c.GetKind() != nodev1.ToolKind_TOOL_KIND_EDIT {
		return "", 0, false
	}
	if ch := worklog.ChangesOf(c); len(ch) > 0 && ch[0].GetPath() != "" {
		return ch[0].GetPath(), 0, true
	}
	in := c.GetInput().GetFields()
	for _, k := range []string{"file_path", "notebook_path", "path"} {
		if p := in[k].GetStringValue(); p != "" {
			return p, int(in["offset"].GetNumberValue()), true
		}
	}
	return "", 0, false
}

// toolOutput is what a call printed: whole, still coming, or, of a brief
// call, its start and its end around what was left out, while the whole
// loads or why it did not.
func (v *view) toolOutput(h *details.Handle, call func() *nodev1.ToolCall, output func() string) {
	pans(ui.Text(func() string { return strings.TrimSuffix(output(), "\n") }).Selectable().Hidden(func() bool { return output() == "" }))
	ui.Show(func() bool { return call().GetOutputTotalBytes() > 0 }, func() {
		ui.Show(func() bool { return h.Detail.Get().Error != "" }, func() {
			ui.Row().Style(failedBox).Children(func() {
				ui.Text(func() string { return h.Detail.Get().Error }).Style(s.Grow(1), s.MinWidth(0))
				retry(h)
			})
		}, func() {
			ui.Row().Style(omittedBox).Children(func() {
				icon.Spinner(12, "加载中")
				ui.Text(func() string {
					c := call()
					return fmt.Sprintf("… 省略 %s，正在加载 …", format.Bytes(max(0, c.GetOutputTotalBytes()-int64(len(c.GetOutput())+len(c.GetOutputTail())))))
				}).Style(s.MinWidth(0))
			})
		})
		pans(ui.Text(func() string { return strings.TrimSuffix(call().GetOutputTail(), "\n") }).Selectable().Hidden(func() bool { return call().GetOutputTail() == "" }))
	})
}

// retry loads a whole again that failed to load.
func retry(h *details.Handle) {
	ui.Button("").Style(theme.Ghost, theme.ButtonXS, s.NoShrink(true)).Label("重试").OnClick(func() { h.Fetch(nil) }).Children(func() {
		icon.Of(icon.RotateCw, 12)
		ui.Text("重试")
	})
}

// diffCard is a file changed (DiffView): its path, which opens the file, its
// lines, a button that copies its patch, and its diff, loading while the
// call is brief.
func (v *view) diffCard(h *details.Handle, c *nodev1.FileChange, i int) {
	ui.Column().Style(diffCard).Children(func() {
		ui.Row().Style(diffHead).Children(func() {
			ui.ButtonBase().Style(pathLink).Label("在文件窗格中打开 " + c.GetPath()).Tooltip("在文件窗格中打开 " + c.GetPath()).OnClick(func() { v.h.OpenFile(c.GetPath(), 0) }).Children(func() {
				ui.Text(c.GetPath()).Style(oneLine)
			})
			diffStat(func() worklog.Stat { return worklog.ChangeStat(c) }, true)
			v.copier("复制补丁", "复制补丁失败", theme.IconButton, func(done func(string, error)) {
				if c.GetDiffBytes() == 0 {
					done(c.GetUnifiedDiff(), nil)
					return
				}
				h.Fetch(func(whole *nodev1.Item, err error) {
					if err != nil {
						done("", err)
						return
					}
					list := worklog.ChangesOf(whole.GetTool())
					for j, w := range list {
						if j == i || w.GetPath() == c.GetPath() {
							done(w.GetUnifiedDiff(), nil)
							return
						}
					}
				})
			})
		})
		ui.ScrollView().Style(diffBody).Children(func() {
			if c.GetDiffBytes() == 0 {
				v.diff(c)
				return
			}
			ui.Show(func() bool { return h.Detail.Get().Error != "" }, func() {
				ui.Row().Style(diffNote, danger).Children(func() {
					ui.Text(func() string { return h.Detail.Get().Error }).Style(s.Grow(1), s.MinWidth(0))
					retry(h)
				})
			}, func() {
				ui.Row().Style(diffNote).Children(func() {
					icon.Spinner(12, "加载中")
					ui.Text(fmt.Sprintf("正在加载（共 %s）…", format.Bytes(c.GetDiffBytes())))
				})
			})
		})
	})
}

// diffStat is the lines added and deleted, in their colors; aligned, in
// columns of their own.
func diffStat(st func() worklog.Stat, aligned bool) {
	ui.Row().Style(stat, s.When(aligned, s.Gap(8))).Label(func() string {
		return fmt.Sprintf("增加 %d 行，删除 %d 行", st().Adds, st().Dels)
	}).Children(func() {
		add := ui.Text(func() string { return fmt.Sprintf("+%d", st().Adds) }).Style(s.TextColor(theme.DiffAdd))
		del := ui.Text(func() string { return fmt.Sprintf("−%d", st().Dels) }).Style(s.TextColor(theme.DiffDel))
		if aligned {
			add.Style(statCol)
			del.Style(statCol)
		}
	})
}

// diff shows the change of a file, unified, in the diff viewer, made again
// as the window turns light or dark: the viewer mixes its tints of changes
// from colors of its own, which a token of the palette has none of until
// resolved.
func (v *view) diff(fc *nodev1.FileChange) {
	if fc.GetUnifiedDiff() == "" {
		return
	}
	patch, err := editor.ParsePatch(fc.GetUnifiedDiff())
	if err != nil {
		ui.Text("无法解析改动："+err.Error()).Style(theme.TextXS, danger, s.Padding(8, 12))
		return
	}
	ui.DynamicOn(func() [2]any { return [2]any{v.c.Theme().Dark, v.set.CodeColors()} }, func([2]any) {
		th := v.c.Theme()
		look := *theme.Editor
		look.Added, look.Deleted, look.Background = th.Resolve(theme.DiffAdd), th.Resolve(theme.DiffDel), th.Resolve(theme.Card)
		theme.ApplyCode(&look, v.set.CodeColors())
		// The diff's text is .code-surface's: the code font at 13 on 1.5 lines.
		d := &editor.DiffState{Layout: editor.DiffUnified, FitContent: true, Theme: &look, Font: editor.Font{Family: theme.Font, Size: 13}, LineHeight: 1.5}
		d.SetPatch(patch[0])
		lang := editor.LanguageFor(fc.GetPath())
		d.Old.SetLanguage(lang)
		d.New.SetLanguage(lang)
		pans(editor.DiffView(d).Style(s.Width(s.Fill)))
	})
}

// copier is a button that copies what get gives done, showing a check for a
// while once copied, a spinner while get waits, and failTitle if it failed.
func (v *view) copier(label, failTitle string, look s.Attr, get func(done func(string, error))) ui.Element {
	copied, waiting := ui.NewSignal(false), ui.NewSignal(false)
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	return ui.ButtonBase().Style(look).Disabled(waiting).Label(func() string {
		switch {
		case waiting.Get():
			return "正在加载"
		case copied.Get():
			return "已复制"
		}
		return label
	}).OnClick(func() {
		waiting.Set(true)
		get(func(text string, err error) {
			waiting.Set(false)
			if err != nil {
				toast.Show(v.c, toast.Toast{Title: failTitle, Description: toast.Message(err), Tone: toast.Error})
				return
			}
			v.c.WriteClipboard(text)
			copied.Set(true)
			cancel()
			cancel = v.c.After(copiedFor, func() { copied.Set(false) })
		})
	}).Children(func() {
		ui.Show(waiting, func() { icon.Spinner(12, "加载中") }, func() {
			ui.Show(copied, func() { icon.Of(icon.Check, 12) }, func() { icon.Of(icon.Copy, 12) })
		})
	})
}

// copyButton copies a text (CopyButton): ghost, icon-xs.
func (v *view) copyButton(label string, text func() string) ui.Element {
	return v.copier(label, "", copyLook, func(done func(string, error)) { done(text(), nil) })
}

// copyLook is a ghost button of an icon, icon-xs: size-6, its icon in the
// foreground at 80%.
var copyLook = s.Of(s.Width(24), s.Height(24), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), pointer,
	s.TextColor(s.Palette.Text.Alpha(0.8)), s.Hover(s.Background(s.Palette.SurfaceHover)))
