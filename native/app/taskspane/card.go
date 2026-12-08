package taskspane

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The card's trigger is px-3 py-2, its row min-h-6 with gap-2.5.
	trigger  = s.Of(s.Padding(8, 12), s.Gap(2), s.Radius(theme.RadiusLG), s.Cursor(s.CursorPointer))
	titleRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.MinHeight(24))
	title    = s.Of(s.FontSize(15), s.SingleLine(true))
	muted    = s.TextColor(s.Palette.TextMuted)
	elapsed  = s.Of(theme.TextXS, muted, s.NoShrink(true), tnum)
	// The live line of a running subagent is ps-6, xs, truncated.
	activity = s.Of(s.Padding(0, 0, 0, 24), theme.TextXS, s.SingleLine(true), muted)
	// The details are space-y-2 under px-3 pb-3.
	details = s.Of(s.Gap(8), s.Padding(0, 12, 12, 12))
	meta    = s.Of(theme.TextXS, muted)
	buttons = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	outline = s.Of(theme.Outline, theme.ButtonXS)
	stop    = s.Of(outline, s.Margin(0, 0, 0, s.AutoMargin))
	// The output is a code surface of at most 240, text-xs on 17.
	surface = s.Of(s.MaxHeight(240), s.Padding(8), s.Radius(theme.RadiusMD), s.Background(theme.Code), theme.TextXS, s.FixedLineHeight(17), theme.Mono)
	copyBox = s.Of(s.Position(s.Absolute), s.Top(4), s.Right(4))
	copyBtn = s.Of(theme.IconButton, s.Background(theme.Code))
	failed  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), theme.TextXS, muted)
	ghost   = s.Of(theme.Ghost, theme.ButtonXS)
	danger  = s.TextColor(theme.DestructiveForeground)
	turn    = s.Rotate(90)
)

// kinds are what a task's kind is called.
var kinds = map[nodev1.TaskKind]string{
	nodev1.TaskKind_TASK_KIND_UNSPECIFIED: "任务",
	nodev1.TaskKind_TASK_KIND_SHELL:       "命令",
	nodev1.TaskKind_TASK_KIND_AGENT:       "子代理",
}

// group is a group's head (Group): its title and how many it holds, which
// a click folds.
func (v *pane) group(which string, open *ui.Signal[bool]) {
	name, n := "正在运行", v.running
	if which == "done" {
		name, n = "已完成", v.finished
	}
	co := ui.CollapsibleBase(open)
	co.Trigger.Style(groupHead, s.When(open.Get, s.Margin(0, 0, 4, 0))).Label(func() string { return name + " " + strconv.Itoa(len(n.Get())) }).Children(func() {
		icon.Of(icon.ChevronDown, 14).Style(s.When(func() bool { return !open.Get() }, turned))
		ui.Text(name)
		ui.Text(func() string { return strconv.Itoa(len(n.Get())) }).Style(tnum)
	})
}

// opened is the open state of a task's card, kept as long as the pane.
func (v *pane) opened(t *state.Task) *ui.Signal[bool] {
	if v.open[t] == nil {
		v.open[t] = ui.NewSignal(false)
	}
	return v.open[t]
}

// card is a task (TaskRow): a row that opens to its details, output and
// actions.
func (v *pane) card(t *state.Task) {
	open := v.opened(t)
	info := t.Info.Get
	running := func() bool { return isRunning(t) }
	agent := t.Info.Peek().GetKind() == nodev1.TaskKind_TASK_KIND_AGENT
	took := func() string {
		in := info()
		end := in.GetEndTime().AsTime()
		if running() {
			end = v.now.Get()
		}
		sec := end.Sub(in.GetCreateTime().AsTime()).Seconds()
		if sec < 1 {
			return "不到 1 秒"
		}
		return worklog.FormatElapsed(sec)
	}
	// What an agent's task adds: the tool call that spawned it, and the
	// steps under that call.
	parent := ui.NewMemo(func() *state.Item {
		id := info().GetToolItem()
		for _, it := range v.items.Get() {
			if id != "" && it.ID == id {
				return it
			}
		}
		return nil
	})
	children := ui.NewMemoFunc(func() []*state.Item {
		var out []*state.Item
		if id := info().GetToolItem(); agent && id != "" {
			for _, it := range v.items.Get() {
				if it.Value.Peek().GetParentToolId() == id {
					out = append(out, it)
				}
			}
		}
		return out
	}, slices.Equal)
	call := func() *nodev1.ToolCall {
		if p := parent.Get(); p != nil {
			return p.Value.Get().GetTool()
		}
		return nil
	}
	live := func() *worklog.SubagentActivity {
		var values []*nodev1.Item
		for _, c := range children.Get() {
			values = append(values, c.Value.Get())
		}
		return worklog.LiveSubagentActivity(values, call(), info(), func(it *nodev1.Item) string {
			for _, c := range children.Get() {
				if c.ID == it.GetId() {
					return c.Text.Get()
				}
			}
			return ""
		})
	}
	// toolUses and tokens are the most any of what tells them says.
	toolUses := func() int32 {
		n := int32(0)
		for _, c := range children.Get() {
			if c.Value.Peek().GetTool() != nil {
				n++
			}
		}
		return max(info().GetToolUses(), call().GetSubagent().GetToolUses(), n)
	}
	tokens := func() int64 { return max(info().GetTokens(), call().GetSubagent().GetTokens()) }
	line := func() string {
		sub := call().GetSubagent()
		var b strings.Builder
		b.WriteString(kinds[info().GetKind()])
		if sub.GetSubagentType() != "" {
			b.WriteString(" · " + sub.GetSubagentType())
		}
		if sub.GetModel() != "" {
			b.WriteString(" · " + sub.GetModel())
		}
		b.WriteString(" · " + took())
		if agent && tokens() > 0 {
			b.WriteString(" · " + format.Tokens(tokens()) + " tokens")
		}
		if agent && toolUses() > 0 {
			fmt.Fprintf(&b, " · %d 次工具调用", toolUses())
		}
		return b.String()
	}

	ui.Column().Style(card, spaceAfter).Children(func() {
		co := ui.CollapsibleBase(open)
		co.Trigger.Group().Style(trigger).Label(func() string { return info().GetTitle() }).Children(func() {
			ui.Row().Style(titleRow).Children(func() {
				icon.Of(icon.ChevronRight, 14).Style(muted, s.When(open.Get, turn))
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(func() string { return info().GetTitle() }).Style(title)
				})
				ui.DynamicOn(func() nodev1.TaskState { return info().GetState() }, func(st nodev1.TaskState) {
					switch st {
					case nodev1.TaskState_TASK_STATE_RUNNING:
						icon.Spinner(14, "正在运行").Style(muted)
					case nodev1.TaskState_TASK_STATE_FAILED:
						icon.Of(icon.CircleX, 14).Style(danger).Label("失败")
					case nodev1.TaskState_TASK_STATE_STOPPED:
						icon.Of(icon.CircleSlash, 14).Style(muted).Label("已停止")
					}
				})
				ui.Text(took).Style(elapsed)
			})
			if agent {
				ui.Show(func() bool { return !open.Get() && running() && live() != nil }, func() {
					ui.Text(func() string { return live().Text }).Style(activity, timeline.Shimmer())
				})
			}
		})
		co.Panel(func(ui.Element) {
			ui.Column().Style(details).Children(func() {
				ui.Text(line).Style(meta)
				if agent {
					v.trace(children, t, func() string {
						return cond(info().GetSummary() != "", info().GetSummary(), call().GetSubagent().GetProgress())
					}, func() string { return call().GetOutput() })
				} else {
					ui.Show(func() bool { return info().GetSummary() != "" }, func() {
						markdown.View(func() string { return info().GetSummary() }, v.md)
					})
				}
				if t.Info.Peek().GetKind() == nodev1.TaskKind_TASK_KIND_SHELL {
					v.output(t)
				}
				ui.Row().Style(buttons).Children(func() {
					ui.Show(func() bool { return parent.Get() != nil }, func() {
						ui.Button("").Label("在时间线中查看").Style(outline).OnClick(func() { v.showInTimeline(parent.Peek().ID) }).Children(func() {
							icon.Of(icon.List, 14)
							ui.Text("在时间线中查看")
						})
					})
					ui.Show(func() bool { return running() && info().GetStoppable() }, func() { v.stopButton(t) })
				})
			})
		})
	})
}

// showInTimeline scrolls the conversation to the call that started a task:
// over the chat (a sheet, a floating pane, a maximized one) the panes step
// aside first.
func (v *pane) showInTimeline(item string) {
	switch {
	case v.p.Place.Sheet:
		v.p.Place.Back()
	case v.ps.View(v.p.Scope).Mode == layout.ModeOverlay:
		v.ps.SetAway(v.p.Scope, true)
	default:
		v.ps.Maximize(v.p.Scope, "")
	}
	v.ps.ShowInTimeline(v.p.Scope, item)
}

// stopButton stops the task, waiting for the node's answer.
func (v *pane) stopButton(t *state.Task) {
	stopping := ui.NewSignal(false)
	ui.Button("").Label("停止此任务").Style(stop, s.Disabled(s.Opacity(0.64), s.Cursor(s.CursorDefault))).Disabled(stopping.Get).OnClick(func() {
		stopping.Set(true)
		v.rpc.Do(func(ctx context.Context) error {
			_, err := v.p.Act.Node(v.p.Key.Node).Sessions.StopTask(ctx, &nodev1.StopTaskRequest{Name: t.Name})
			return err
		}, func(err error) {
			stopping.Set(false)
			if err != nil {
				toast.Show(v.c, toast.Toast{Title: "无法停止任务", Description: toast.Message(err), Tone: toast.Error})
			}
		})
	}).Children(func() { ui.Text("停止此任务") })
}
