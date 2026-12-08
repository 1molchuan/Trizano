package timeline

import (
	"context"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// subState is how a subagent stands (lib/subagentStatus.ts); gone is a
// delegated session the client does not know.
type subState string

const (
	subRunning   subState = "running"
	subCompleted subState = "completed"
	subStopped   subState = "stopped"
	subFailed    subState = "failed"
	subGone      subState = "gone"
)

var ended = map[subState]string{subCompleted: "已完成", subStopped: "已停止", subFailed: "失败", subGone: "会话不可用"}

// nativeState is a subagent's of the session: its task's when the agent
// tells tasks, else its call's.
func nativeState(call *nodev1.ToolCall, task *nodev1.Task) subState {
	if task != nil {
		switch task.GetState() {
		case nodev1.TaskState_TASK_STATE_RUNNING:
			return subRunning
		case nodev1.TaskState_TASK_STATE_FAILED:
			return subFailed
		case nodev1.TaskState_TASK_STATE_STOPPED:
			return subStopped
		}
		return subCompleted
	}
	switch call.GetStatus() {
	case nodev1.ToolStatus_TOOL_STATUS_RUNNING:
		return subRunning
	case nodev1.ToolStatus_TOOL_STATUS_FAILED:
		return subFailed
	case nodev1.ToolStatus_TOOL_STATUS_CANCELED:
		return subStopped
	}
	return subCompleted
}

// delegatedState is a delegated session's own.
func delegatedState(se *nodev1.Session) subState {
	switch {
	case se == nil:
		return subGone
	case se.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING:
		return subRunning
	case se.GetState() == nodev1.SessionState_SESSION_STATE_FAILED || se.GetLastTurnOutcome() == nodev1.TurnOutcome_TURN_OUTCOME_FAILED:
		return subFailed
	case se.GetLastTurnOutcome() == nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED:
		return subStopped
	}
	return subCompleted
}

// latestSteps are the top-level items of a timeline's latest turn.
func latestSteps(items []*nodev1.Item) []*nodev1.Item {
	var root []*nodev1.Item
	for _, it := range items {
		if it.GetParentToolId() == "" {
			root = append(root, it)
		}
	}
	last := -1
	for i, it := range root {
		if it.GetUser() != nil {
			last = i
		}
	}
	return root[last+1:]
}

// statusLine is the line under a subagent: how it ended; running, waiting
// on the person, else the step it runs, else planning once it took one,
// else the progress it tells, else starting up.
func statusLine(st subState, steps []*nodev1.Item, attention bool, progress string) string {
	if st != subRunning {
		return ended[st]
	}
	if attention || slices.ContainsFunc(steps, func(it *nodev1.Item) bool {
		return it.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING
	}) {
		return "等待确认"
	}
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].GetTool().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING {
			l := worklog.EntryLabelOf(steps[i], nil)
			if l.Target != "" {
				return l.Verb + " " + l.Target
			}
			return l.Verb
		}
	}
	if len(steps) > 0 {
		return "正在规划下一步"
	}
	if first := strings.TrimSpace(strings.SplitN(progress, "\n", 2)[0]); first != "" {
		return first
	}
	return "启动中"
}

var (
	// A subagent (SubagentCard): two lines, the subagent and what it does,
	// which open it; 停止 shows on hover while it runs.
	subRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), s.Padding(4), s.Radius(theme.RadiusMD), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.4))))
	subOpen  = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2), pointer)
	subHead  = s.Of(s.Gap(8), s.MinWidth(0), theme.TextSM, s.LineHeight(1.375))
	subMark  = s.Of(s.Width(16), s.Height(16), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	subTitle = s.Of(oneLine, strong, s.TextColor(s.Palette.Text))
	subLine  = s.Of(oneLine, s.Padding(0, 0, 0, 24), theme.TextXS, s.LineHeight(1.375), muted)
	subStop  = s.Of(s.Margin(2, 0, 0, 0), s.Padding(2, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(s.Palette.SurfaceHover.Alpha(0.8)), theme.TextXS, s.TextColor(s.Palette.Text), pointer, s.NoShrink(true), hidden,
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.5)))
	// dots are where the six dots of a running subagent's mark are, in a
	// box of 12 (SubagentSpinner).
	dots = [6][2]float32{{4, 2.5}, {8, 2.5}, {8, 6}, {8, 9.5}, {4, 9.5}, {4, 6}}
)

// pulse is one beat of animate-pulse, which the dots take in turn 200 ms
// apart.
const pulse, pulseStep = 2 * time.Second, 200 * time.Millisecond

// subagent is a subagent of the session's, or a session it delegated to.
func (v *view) subagent(it *state.Item) {
	call := func() *nodev1.ToolCall { return it.Value.Get().GetTool() }
	ui.DynamicOn(func() state.SessionKey {
		if sub := call().GetSubagent(); sub.GetSession() != "" {
			return state.KeyOf(sub.GetNodeId(), sub.GetSession())
		}
		return state.SessionKey{}
	}, func(child state.SessionKey) {
		if child != (state.SessionKey{}) {
			v.delegated(call, child)
			return
		}
		v.native(it, call)
	})
}

// native is a subagent of the session's: its steps are the items under its
// call, its state its task's.
func (v *view) native(it *state.Item, call func() *nodev1.ToolCall) {
	task := func() *nodev1.Task { return v.ctx.Get().tasks[it.ID] }
	st := func() subState { return nativeState(call(), task()) }
	v.subRow(func() string { return call().GetTitle() }, func() string { return call().GetSubagent().GetSubagentType() }, st, func() string {
		var steps []*nodev1.Item
		for _, c := range v.ctx.Get().children[it.ID] {
			steps = append(steps, c.Value.Get())
		}
		progress := task().GetSummary()
		if progress == "" {
			progress = call().GetSubagent().GetProgress()
		}
		return statusLine(st(), steps, false, progress)
	}, Subagent{Tool: it.ID}, func() bool { return st() == subRunning && task().GetStoppable() }, func(done func()) {
		name := task().GetName()
		v.scope.Do(func(ctx context.Context) error {
			_, err := v.act.Node(v.key.Node).Sessions.StopTask(ctx, &nodev1.StopTaskRequest{Name: name})
			return err
		}, func(err error) {
			done()
			if err != nil {
				toast.Show(v.c, toast.Toast{Title: "无法停止子代理", Description: toast.Message(err), Tone: toast.Error})
			}
		})
	})
}

// delegated is a session the session delegated to, whose timeline is
// followed while it runs for the step it takes.
func (v *view) delegated(call func() *nodev1.ToolCall, child state.SessionKey) {
	info := func() *nodev1.Session {
		if se := v.m.Session(child); se != nil {
			return se.Info.Get()
		}
		return nil
	}
	st := func() subState { return delegatedState(info()) }
	running := func() bool { return st() == subRunning }
	ui.Show(running, func() { ui.OnCleanup(v.act.Watch(child)) })
	tl := v.m.Timeline(child)
	role := func() string {
		agent := info().GetAgent()
		for _, n := range v.m.Nodes.Get() {
			if n.ID != child.Node {
				continue
			}
			for _, a := range n.Agents.Get() {
				if a.GetId() == agent {
					return a.GetTitle()
				}
			}
		}
		return agent
	}
	v.subRow(func() string { return call().GetTitle() }, role, st, func() string {
		var items []*nodev1.Item
		if running() {
			for _, it := range tl.Items.Get() {
				items = append(items, it.Value.Get())
			}
		}
		return statusLine(st(), latestSteps(items), info().GetAttention(), "")
	}, Subagent{Node: child.Node, Session: child.Session}, running, func(done func()) {
		// Stopped by hand, its going idle is no news.
		notify.MarkInterrupted(child)
		v.act.Interrupt(child)
		done()
	})
}

// subRow is the two lines of a subagent, opening it, and 停止 while
// stoppable.
func (v *view) subRow(title, role func() string, st func() subState, status func() string, open Subagent, stoppable func() bool, stop func(done func())) {
	stopping := ui.NewSignal(false)
	ui.Row().Group().Style(subRow).Children(func() {
		ui.Column().Style(subOpen).Label(title).OnClick(func() { v.h.OpenSubagent(open) }).Children(func() {
			ui.Row().Style(subHead).Children(func() {
				ui.Box().Style(subMark).Children(func() {
					ui.DynamicOn(st, func(st subState) {
						if st == subRunning {
							subSpinner()
							return
						}
						face := s.Palette.TextMuted.Alpha(0.6)
						if st == subFailed {
							face = theme.DestructiveForeground
						}
						ui.Box().Style(theme.Dot, s.Background(face))
					})
				})
				ui.Text(title).Style(subTitle)
				ui.Text(role).Style(muted, oneLine, s.NoShrink(true)).Hidden(func() bool { return role() == "" })
			})
			ui.DynamicOn(func() bool { return st() == subRunning }, func(on bool) {
				line := ui.Text(status).Style(subLine)
				if on {
					line.Style(shimmer())
				}
			})
		})
		ui.Show(stoppable, func() {
			ui.Button("停止").Style(subStop, s.When(func() bool { return !v.hover() }, s.Opacity(1))).Disabled(stopping).OnClick(func() {
				stopping.Set(true)
				stop(func() { stopping.Set(false) })
			})
		})
	})
}

// subSpinner is the mark of a running subagent: six dots pulsing in turn.
func subSpinner() {
	ui.Box().Style(s.Width(14), s.Height(14), muted).Label("子代理运行中").Children(func() {
		for i, d := range dots {
			beat := ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: pulse / 2, Value: 0.5}, {At: pulse, Value: 1}},
				ui.KeyframeOptions{Repeat: ui.RepeatForever, Delay: time.Duration(i) * pulseStep, NonMotion: true})
			ui.Box().Style(s.Position(s.Absolute), s.Left((d[0]-1.05)*14/12), s.Top((d[1]-1.05)*14/12), s.Width(2.45), s.Height(2.45), s.Radius(1.25),
				s.Background(s.Palette.TextMuted), ui.LiveOpacity(beat))
		}
	})
}
