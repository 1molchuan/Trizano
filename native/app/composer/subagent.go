package composer

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// readOnly is the bar in place of the composer under a subagent that takes
// no follow-up (ReadOnlySubagentComposer): rounded-composer, px-4 py-3,
// muted, and the card's face at 85% (readOnlyFace).
var (
	readOnly     = s.Of(theme.ComposerBox, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(12, 16), theme.TextSM, muted)
	readOnlyFace = theme.Veil(0.85)
)

// SubagentComposer is the composer under the subagent overlay of a
// session's (SubagentComposers.tsx): a delegated session takes follow-ups
// as any session does; a native subagent can only be stopped, while its
// task runs.
func SubagentComposer(m *state.App, act state.Actions, owner state.SessionKey, sub Subagent, slots Slots, hooks Hooks) {
	c := ui.Current()
	inLane := func(fn func()) {
		size := c.Size()
		ui.Column().Style(lane, s.Padding(func() s.Edges {
			if size.Get().Width >= theme.LaneBreak {
				return s.Pad(0, theme.LaneWide, 10, theme.LaneWide)
			}
			return s.Pad(0, theme.LaneNarrow, 10, theme.LaneNarrow)
		})).Children(func() { ui.Column().Style(column).Children(fn) })
	}
	if sub.Session != "" {
		key := state.SessionKey{Node: sub.Node, Session: sub.Session}
		ui.DynamicOn(func() bool { return m.Session(key) != nil }, func(known bool) {
			if !known {
				inLane(func() { readOnlyBar("子代理会话不可用，关闭浮层后可在主会话继续", nil) })
				return
			}
			hooks.Placeholder = "继续和子代理对话"
			View(m, act, key, slots, hooks)
		})
		return
	}
	scope := act.Scope()
	task := ui.NewMemo(func() *nodev1.Task {
		for _, t := range nodeOf(m, owner.Node).Tasks.Get() {
			if i := t.Info.Get(); i.GetToolItem() == sub.Tool {
				return i
			}
		}
		return nil
	})
	inLane(func() {
		ui.DynamicOn(func() bool {
			t := task.Get()
			return t.GetState() == nodev1.TaskState_TASK_STATE_RUNNING && t.GetStoppable()
		}, func(canStop bool) {
			var stop func(done func())
			if canStop {
				stop = func(done func()) {
					name := task.Peek().GetName()
					scope.Do(func(ctx context.Context) error {
						_, err := act.Node(owner.Node).Sessions.StopTask(ctx, &nodev1.StopTaskRequest{Name: name})
						return err
					}, func(err error) {
						done()
						if err != nil {
							toast.Show(c, toast.Toast{Title: "无法停止子代理", Description: toast.Message(err), Tone: toast.Error})
						}
					})
				}
			}
			readOnlyBar("原生子代理不支持直接追问，关闭浮层后可在主会话继续", stop)
		})
	})
}

// readOnlyBar says why nothing can be written, with a stop button when
// stop is given.
func readOnlyBar(message string, stop func(done func())) {
	ui.Row().Style(readOnly).Label(message).Children(func() {
		ui.Text(message).Style(oneLine, s.Grow(1))
		if stop != nil {
			stopping := ui.NewSignal(false)
			ui.Button("停止").Style(theme.Outline, theme.ButtonXS, s.NoShrink(true)).Disabled(stopping.Get).OnClick(func() {
				stopping.Set(true)
				stop(func() { stopping.Set(false) })
			})
		}
		ui.Box().Style(readOnlyFace).PassThrough(true)
	})
}
