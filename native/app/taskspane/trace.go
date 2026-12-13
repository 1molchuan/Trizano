package taskspane

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The steps are ms-1 space-y-1 under a rule on their left, ps-3, at
	// most 288 high.
	steps = s.Of(s.MaxHeight(288), s.Margin(0, 0, 0, 4), s.Padding(0, 0, 0, 12), s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.Divider))
	step  = s.Padding(2, 2)
	// A step's line is min-h-6 gap-1.5 text-sm: an icon box of size-6, the
	// label truncated in text-subtle.
	line     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinHeight(24), theme.TextSM, s.Cursor(s.CursorPointer))
	plain    = s.Of(line, s.Cursor(s.CursorDefault))
	mark     = s.Of(s.Width(24), s.Height(24), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), muted)
	label    = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(theme.Subtle))
	preview  = s.TextColor(s.Palette.Text.Alpha(0.75))
	added    = s.TextColor(theme.DiffAdd)
	deleted  = s.TextColor(theme.DiffDel)
	thought  = s.Of(s.Margin(0, 0, 0, 28), s.MaxHeight(384), s.Padding(4, 2))
	clamp    = s.Of(s.Margin(0, 0, 0, 28), theme.TextXS, s.TextColor(s.Palette.TextMuted.Alpha(0.85)), s.MaxLines(3))
	reply    = s.Of(s.Padding(8, 10), s.Radius(theme.RadiusLG), s.Background(s.Palette.Background.Alpha(0.6)))
	empty    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), theme.TextXS, muted)
	returned = s.Of(s.Gap(4), s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider.Alpha(0.6)))
	heading  = s.Of(theme.Text2XS, s.FontWeight(s.Medium), muted)
	answer   = s.Of(s.MaxHeight(288))
)

// toolIcons are the icons of the kinds of tool a step is.
var toolIcons = map[nodev1.ToolKind]*ui.SVG{
	nodev1.ToolKind_TOOL_KIND_SHELL:  icon.Terminal,
	nodev1.ToolKind_TOOL_KIND_READ:   icon.Eye,
	nodev1.ToolKind_TOOL_KIND_EDIT:   icon.SquarePen,
	nodev1.ToolKind_TOOL_KIND_SEARCH: icon.Search,
	nodev1.ToolKind_TOOL_KIND_FETCH:  icon.Globe,
	nodev1.ToolKind_TOOL_KIND_TASK:   icon.Bot,
	nodev1.ToolKind_TOOL_KIND_SKILL:  icon.Sparkles,
}

// trace is the steps of a subagent (SubagentTrace): its thoughts, tool calls
// and what it said, or its summary while there are none, and what it
// returned when that is not what it said last.
func (v *pane) trace(children *ui.Memo[[]*state.Item], task *state.Task, summary, output func() string) {
	md := *v.md
	running := func() bool { return isRunning(task) }
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Show(func() bool { return len(children.Get()) > 0 }, func() {
			l := ui.List(children, func(it *state.Item) *state.Item { return it }, func(it *state.Item, _ ui.ListRow) {
				ui.Box().Style(step).Children(func() { v.step(it, children) })
			}).Style(steps).Label("子代理过程")
			if isRunningNow(task) {
				l.FollowEnd()
			}
		}, func() {
			ui.Row().Style(empty).Children(func() {
				ui.Show(running, func() { icon.Spinner(12, "正在运行").Style(muted) })
				ui.Show(func() bool { return summary() != "" }, func() {
					xs := md
					xs.Size, xs.LineHeight = 12, 16
					markdown.View(summary, &xs)
				}, func() {
					ui.Text(func() string { return cond(running(), "子代理正在执行…", "暂无详细过程记录") })
				})
			})
		})
		// What it returned shows apart when it is not what it said last.
		apart := func() bool {
			last := ""
			for _, c := range children.Get() {
				if t := c.Value.Get().GetText(); t != nil {
					last = strings.TrimSpace(c.Text.Get())
				}
			}
			out := strings.TrimSpace(output())
			return !running() && out != "" && out != last
		}
		ui.Show(apart, func() {
			ui.Column().Style(returned).Children(func() {
				ui.Text("返回结果").Style(heading)
				ui.ScrollView().Style(answer).Children(func() {
					pans(markdown.View(func() string { return strings.TrimSpace(output()) }, &md))
				})
			})
		})
	})
}

// traceRow is a step's line: an icon, a label, what trails it, and a
// chevron when it opens to more.
func traceRow(open *ui.Signal[bool], ic func(), lbl, trailing func(), more func()) {
	if more == nil {
		ui.Row().Style(plain).Children(func() {
			ui.Box().Style(mark).Children(ic)
			ui.Row().Style(label).Children(lbl)
			if trailing != nil {
				trailing()
			}
		})
		return
	}
	co := ui.CollapsibleBase(open)
	co.Trigger.Style(line).Children(func() {
		ui.Box().Style(mark).Children(ic)
		ui.Row().Style(label).Children(lbl)
		if trailing != nil {
			trailing()
		}
		icon.Of(icon.ChevronRight, 14).Style(muted, s.When(open.Get, turn))
	})
	co.Panel(func(ui.Element) { more() })
}

// step is one step of a subagent.
func (v *pane) step(it *state.Item, children *ui.Memo[[]*state.Item]) {
	open := ui.NewSignal(false)
	md := *v.md
	switch b := it.Value.Peek().GetBody().(type) {
	case *nodev1.Item_Reasoning:
		streaming := func() bool { return it.Value.Get().GetReasoning().GetStreaming() }
		text := func() string { return it.Text.Get() }
		ui.Column().Children(func() {
			var more func()
			if b.Reasoning.GetText() != "" || streaming() {
				more = func() {
					ui.ScrollView().Style(thought).Children(func() {
						xs := md
						xs.Size, xs.LineHeight, xs.Color = 12, 16, s.Palette.TextMuted
						pans(markdown.View(text, &xs))
					})
				}
			}
			traceRow(open, func() { icon.Of(icon.Brain, 16) }, func() {
				ui.RichText(func() {
					ui.Text(func() string { return cond(streaming(), "思考中…", "思考") })
					if p := worklog.ThoughtPreview(text()); p != "" {
						ui.Text(" " + p).Style(s.When(func() bool { return !streaming() }, preview))
					}
				})
			}, nil, more)
			ui.Show(func() bool {
				kids := children.Get()
				return streaming() && len(kids) > 0 && kids[len(kids)-1] == it && strings.TrimSpace(text()) != ""
			}, func() { ui.Text(func() string { return strings.TrimSpace(text()) }).Style(clamp) })
		})
	case *nodev1.Item_Tool:
		call := func() *nodev1.ToolCall { return it.Value.Get().GetTool() }
		active := func() bool { return call().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING }
		failedCall := func() bool { return call().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_FAILED }
		lbl := func() worklog.EntryLabel { return worklog.EntryLabelOf(it.Value.Get(), nil) }
		ic, ok := toolIcons[b.Tool.GetKind()]
		if !ok {
			ic = icon.Wrench
		}
		traceRow(open, func() {
			ui.Show(active, func() { icon.Spinner(14, "运行中").Style(s.TextColor(theme.Info)) }, func() { icon.Of(ic, 16) })
		}, func() {
			// A live label shimmers; the others have their target brighter.
			words := func() {
				ui.Text(func() string { return lbl().Verb }).Style(s.When(failedCall, danger))
				ui.Text(func() string { return cond(lbl().Target != "", " "+lbl().Target, "") }).Style(s.When(func() bool { return !active() }, preview))
			}
			ui.Show(active, func() { ui.RichText(words).Style(timeline.Shimmer()) }, func() { ui.RichText(words) })
		}, func() {
			st := func() worklog.Stat { return worklog.SumStats(worklog.ChangesOf(call())) }
			ui.Show(func() bool { return st().Adds+st().Dels > 0 }, func() {
				ui.Row().Style(s.Gap(4), theme.TextXS, s.FontFeatures("tnum")).Label(func() string {
					return fmt.Sprintf("增加 %d 行，删除 %d 行", st().Adds, st().Dels)
				}).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("+%d", st().Adds) }).Style(added)
					ui.Text(func() string { return fmt.Sprintf("−%d", st().Dels) }).Style(deleted)
				})
			})
			ui.Show(failedCall, func() { icon.Of(icon.X, 12).Style(danger) })
		}, nil)
	case *nodev1.Item_Text:
		ui.Show(func() bool { return strings.TrimSpace(it.Text.Get()) != "" }, func() {
			ui.Box().Style(reply).Children(func() { pans(markdown.View(func() string { return it.Text.Get() }, &md)) })
		})
	}
}
