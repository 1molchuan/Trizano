// Package taskspane is the background tasks pane (web/src/components/panes/
// tasks): the session's to-dos, then its running tasks and the finished
// ones, each task a card that opens in place to its details, its output and
// its actions.
package taskspane

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the pane's Markdown and traces ask of the panes and
// dialogs of other packages; each is given the pane's session.
type Hooks struct {
	// OpenFile opens a file of the session's workspace in the files pane,
	// at a line, 0 for none.
	OpenFile func(p panes.Props, path string, line int)
	// RunCommand runs a command in the workspace's terminal, or puts it
	// there unrun when insert.
	RunCommand func(p panes.Props, command string, insert bool)
	// Media is the address an image the text names by path loads from.
	Media func(p panes.Props, path string, download bool) string
}

// Install registers the pane, with the hooks the shell makes.
func Install(h Hooks) {
	panes.Register(layout.Tasks, func(p panes.Props) { view(p, h) })
}

const (
	// recent is how many finished tasks show before "显示全部", as RECENT.
	recent = 20
	// every is how often the time a running task has run is told again.
	every = time.Second
	// estimate is the height of a row not yet measured: a task card, the
	// most common row.
	estimate = 44
)

var (
	// The list is px-3 py-2.
	listBox = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(8, 12))
	// A group's head is h-7 gap-1 text-[13px] in text-subtle.
	groupHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Gap(4), s.Radius(theme.RadiusMD), s.FontSize(13), s.TextColor(theme.Subtle), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	turned     = s.Rotate(-90)
	tnum       = s.FontFeatures("tnum")
	spaceAfter = s.Margin(0, 0, 12, 0)
	// The cards are mb-3 rounded-lg bg-card-fill, a little lighter or darker
	// under the pointer (hover:bg-foreground/5).
	card    = s.Of(s.Radius(theme.RadiusLG), s.Background(theme.CardFill), s.Hover(s.Background(s.Palette.Text.Alpha(0.05))))
	more    = s.Of(theme.Ghost, theme.ButtonXS, s.TextColor(theme.Subtle), s.Margin(0, 0, 8, 0), s.AlignSelf(s.Start))
	headBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(0, 0, 4, 0))
)

// kind is what an entry of the list is.
type kind uint8

const (
	todos kind = iota
	head
	task
	rest
)

// entry is a row of the list: the to-dos, a group's head, a task, or the
// button that shows the rest of the finished ones. group is "run" or "done".
type entry struct {
	kind  kind
	group string
	task  *state.Task
}

// pane is a view of the pane: the session's tasks, and what its rows share.
type pane struct {
	p     panes.Props
	hooks Hooks
	c     *ui.Context
	ps    *layout.Panes
	rpc   state.Scope
	md    *markdown.Options
	// tasks are the session's, running ones and finished ones not cleared.
	running, finished *ui.Memo[[]*state.Task]
	items             *ui.Memo[[]*state.Item]
	// open is the cards that are open, by task, as long as the pane lasts.
	open map[*state.Task]*ui.Signal[bool]
	// now is the time as the running tasks tell how long they ran.
	now *ui.Signal[time.Time]
}

func isRunning(t *state.Task) bool {
	return t.Info.Get().GetState() == nodev1.TaskState_TASK_STATE_RUNNING
}

func endMs(t *state.Task) int64 { return t.Info.Get().GetEndTime().AsTime().UnixMilli() }

func view(p panes.Props, hooks Hooks) {
	c := ui.Current()
	ps := panes.Use()
	v := &pane{p: p, hooks: hooks, c: c, ps: ps, rpc: p.Act.Scope(), open: map[*state.Task]*ui.Signal[bool]{}, now: ui.NewSignal(c.Now())}
	v.md = &markdown.Options{
		OpenFile:   func(path string, line int) { hooks.OpenFile(p, path, line) },
		RunCommand: func(command string, insert bool) { hooks.RunCommand(p, command, insert) },
		Media:      func(path string, download bool) string { return hooks.Media(p, path, download) },
		App:        p.M, Act: p.Act, Size: 14, LineHeight: 20,
	}
	release := p.Act.Watch(p.Key)
	ui.OnCleanup(release)
	t := p.M.Timeline(p.Key)
	v.items = ui.NewMemoFunc(t.Items.Get, slices.Equal)

	all := ui.NewMemoFunc(func() []*state.Task {
		var out []*state.Task
		for _, n := range p.M.Nodes.Get() {
			if n.ID == p.Key.Node {
				for _, tk := range n.Tasks.Get() {
					if strings.HasPrefix(tk.Name, "sessions/"+p.Key.Session+"/tasks/") {
						out = append(out, tk)
					}
				}
			}
		}
		return out
	}, slices.Equal)
	v.running = ui.NewMemoFunc(func() []*state.Task {
		return slices.DeleteFunc(slices.Clone(all.Get()), func(t *state.Task) bool { return !isRunning(t) })
	}, slices.Equal)
	// The finished ones that ended after the clear, latest first: the clear
	// is a time of the node's clock, as the ends are.
	v.finished = ui.NewMemoFunc(func() []*state.Task {
		cleared := ps.TasksClearedAt(p.Scope)
		out := slices.DeleteFunc(slices.Clone(all.Get()), func(t *state.Task) bool { return isRunning(t) || endMs(t) <= cleared })
		slices.SortStableFunc(out, func(a, b *state.Task) int { return int(endMs(b) - endMs(a)) })
		return out
	}, slices.Equal)

	// Elapsed times tick while one runs.
	var stop func()
	var tick func()
	tick = func() { stop = c.After(every, func() { v.now.Set(c.Now()); tick() }) }
	ui.Watch(func() bool { return len(v.running.Get()) > 0 }, func(on, _ bool) {
		if on && stop == nil {
			v.now.Set(c.Now())
			tick()
		}
		if !on && stop != nil {
			stop()
			stop = nil
		}
	})
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})

	todo := ui.NewMemo(func() *state.Item {
		for _, it := range slices.Backward(v.items.Get()) {
			if it.Value.Peek().GetTodos() != nil {
				return it
			}
		}
		return nil
	})
	runOpen, doneOpen, showAll := ui.NewSignal(true), ui.NewSignal(true), ui.NewSignal(false)
	rows := ui.NewMemoFunc(func() []entry {
		var out []entry
		if todo.Get() != nil {
			out = append(out, entry{kind: todos})
		}
		if run := v.running.Get(); len(run) > 0 {
			out = append(out, entry{kind: head, group: "run"})
			if runOpen.Get() {
				for _, t := range run {
					out = append(out, entry{kind: task, task: t})
				}
			}
		}
		if done := v.finished.Get(); len(done) > 0 {
			out = append(out, entry{kind: head, group: "done"})
			if doneOpen.Get() {
				for _, t := range done[:min(len(done), cond(showAll.Get(), len(done), recent))] {
					out = append(out, entry{kind: task, task: t})
				}
				if !showAll.Get() && len(done) > recent {
					out = append(out, entry{kind: rest})
				}
			}
		}
		return out
	}, slices.Equal)

	panes.Frame(p, layout.Tasks, panes.FrameOptions{
		Actions: func() {
			clear := panes.Button(icon.Trash2, "清除已完成的任务").Disabled(func() bool { return len(v.finished.Get()) == 0 })
			clear.OnClick(func() { ps.ClearCompletedTasks(p.Scope, endMs(v.finished.Peek()[0])) })
		},
	}, func() {
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			panes.Empty(icon.List, "后台任务会显示在这里", "", nil)
		}, func() {
			ui.List(rows, func(e entry) entry { return e }, func(e entry, _ ui.ListRow) {
				switch e.kind {
				case todos:
					ui.Box().Style(spaceAfter).Children(func() {
						timeline.TodosCard(todo.Peek(), timeline.TodosOptions{Open: ui.NewSignal(true), Label: "本轮步骤"})
					})
				case head:
					v.group(e.group, cond(e.group == "run", runOpen, doneOpen))
				case task:
					v.card(e.task)
				case rest:
					ui.Button("显示全部").Style(more).OnClick(func() { showAll.Set(true) })
				}
			}).EstimatedRowHeight(estimate).Label("后台任务").Style(listBox)
		})
	})
}

func cond[T any](ok bool, yes, no T) T {
	if ok {
		return yes
	}
	return no
}
