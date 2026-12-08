package composer

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/agentoptions"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What this package puts in the composer's slots, as the web's
// SessionComposer does: the docks over it, the pickers and the context
// ring in its footer, the telemetry under it.

// AroundHooks are what the parts around the composer ask of other
// packages.
type AroundHooks struct {
	// OpenSubagent opens a running subagent in the overlay over the
	// conversation.
	OpenSubagent func(Subagent)
	// Handoff hands the session's context to another agent, in a new
	// session (the handoff dialog).
	Handoff func(se *state.Session, agent string)
	// ShowContext opens the context popover of the session's ring.
	ShowContext func(se *state.Session)
	// Dock makes a dock that goes after the others in their row, the
	// changes' (ChangesDock): whether it has anything to show, and how it
	// is drawn. Nil for none.
	Dock func(se *state.Session) (shown func() bool, view func())
}

// Subagent names a subagent a dock opens: the steps under a tool call of
// the session (Tool), or a delegated session.
type Subagent struct {
	Tool          string
	Node, Session string
}

// Around is the slots this package fills.
func Around(m *state.App, act state.Actions, h AroundHooks) Slots {
	return Slots{
		Above: func(se *state.Session) { Docks(m, se, h.OpenSubagent, h.Dock) },
		Model: func(se *state.Session, f Footer) {
			sessionModel(m, act, se, f, func(agent string) { h.Handoff(se, agent) })
		},
		Mode:    func(se *state.Session, f Footer) { sessionMode(m, act, se, f) },
		Plan:    func(se *state.Session, f Footer) { sessionPlan(m, act, se, f) },
		Context: func(se *state.Session, _ Footer) { Ring(se, func() { h.ShowContext(se) }) },
		Below:   Telemetry,
	}
}

func nodeOf(m *state.App, id string) *state.Node {
	return m.Nodes.Peek()[slices.IndexFunc(m.Nodes.Peek(), func(n *state.Node) bool { return n.ID == id })]
}

// optimistic is a setting shown as chosen while the node applies it, and
// as the session has it once the node answered (useOptimisticSetting):
// shown is the value, set chooses one, busy says one is on its way.
func optimistic[T any](now func() T, commit func(next T, done func())) (shown func() T, set func(T), busy func() bool) {
	next := ui.NewSignalFunc[T](*new(T), nil)
	going := ui.NewSignal(0)
	shown = func() T {
		if going.Get() > 0 {
			return next.Get()
		}
		return now()
	}
	set = func(v T) {
		next.Set(v)
		going.Set(going.Peek() + 1)
		commit(v, func() { going.Set(going.Peek() - 1) })
	}
	return shown, set, func() bool { return going.Get() > 0 }
}

// updater changes a session as UpdateSession does, taking the session it
// answers, or saying why it could not under title.
func updater(act state.Actions, se *state.Session) func(title string, req *nodev1.UpdateSessionRequest, done func()) {
	c, scope := ui.Current(), act.Scope()
	return func(title string, req *nodev1.UpdateSessionRequest, done func()) {
		req.Name = "sessions/" + se.Key.Session
		var got *nodev1.Session
		scope.Do(func(ctx context.Context) error {
			res, err := act.Node(se.Key.Node).Sessions.UpdateSession(ctx, req)
			got = res.GetSession()
			return err
		}, func(err error) {
			if err != nil {
				toast.Show(c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
			} else {
				act.PutSession(se.Key.Node, got)
			}
			done()
		})
	}
}

func sessionModel(m *state.App, act state.Actions, se *state.Session, f Footer, handoff func(string)) {
	update := updater(act, se)
	shown, set, busy := optimistic(func() Choice {
		i := se.Info.Get()
		return Choice{Agent: i.GetAgent(), Model: i.GetModel(), Options: i.GetOptions()}
	}, func(next Choice, done func()) {
		i := se.Info.Peek()
		req := &nodev1.UpdateSessionRequest{Options: agentoptions.Changes(i.GetOptions(), next.Options)}
		if next.Model != i.GetModel() {
			req.Model = &next.Model
		}
		update("无法切换模型", req, done)
	})
	ModelPicker(act, nodeOf(m, se.Key.Node), shown, set, PickerOptions{Locked: se.Info.Peek().GetAgent(), Handoff: handoff, Busy: busy, Footer: f})
}

// sessionAgent makes fn with the session's agent while the node offers it.
func sessionAgent(m *state.App, se *state.Session, fn func(*nodev1.Agent)) {
	node := nodeOf(m, se.Key.Node)
	ui.DynamicOn(func() *nodev1.Agent { return agentOf(node.Agents.Get(), se.Info.Get().GetAgent()) }, func(a *nodev1.Agent) {
		if a != nil {
			fn(a)
		}
	})
}

func sessionMode(m *state.App, act state.Actions, se *state.Session, f Footer) {
	update := updater(act, se)
	sessionAgent(m, se, func(a *nodev1.Agent) {
		shown, set, busy := optimistic(func() string { return se.Info.Get().GetMode() }, func(next string, done func()) {
			update("无法切换模式", &nodev1.UpdateSessionRequest{Mode: &next}, done)
		})
		ModeMenu(a, shown, set, busy, f)
	})
}

func sessionPlan(m *state.App, act state.Actions, se *state.Session, f Footer) {
	update := updater(act, se)
	sessionAgent(m, se, func(a *nodev1.Agent) {
		shown, set, busy := optimistic(func() bool { return se.Info.Get().GetPlan() }, func(next bool, done func()) {
			update("无法切换计划模式", &nodev1.UpdateSessionRequest{Plan: &next}, done)
		})
		PlanToggle(a, shown, set, busy, f)
	})
}

const (
	// todosWidth and subagentsWidth are the docks' popovers, w-80 and w-72;
	// dockListMax their lists' max-h-64.
	todosWidth, subagentsWidth, dockListMax = 320, 288, 256
	// ringRadius is the radius of the web's pie stroke, which runs from the
	// center out to twice it, 5.5; minSlice the least slice drawn once
	// anything is used, a thinner one reading as a line.
	ringRadius, minSlice = 2.75, 0.1
)

var (
	docks = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 6, 0))
	// pill is the docks' glass pill: the card at 82%, rounded-full, a
	// border at 80%, px-2.5 py-1 text-xs, shadow-panel-sm.
	pill = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(theme.Card.Alpha(0.82)), theme.TextXS, theme.PanelSM, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	pillOpen  = s.Background(s.Palette.SurfaceHover)
	pillWords = s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.FontFeatures("tnum"))
	dockPanel = s.Of(s.Padding(0), s.Gap(0), s.Radius(theme.RadiusLG), s.Overflow(s.Clip))
	todosHead = s.Of(s.Gap(6), s.Padding(8, 12), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), theme.TextXS, pillWords)
	todoList  = s.Of(s.MaxHeight(dockListMax), s.Padding(10, 12), s.Gap(6))
	todoRow   = s.Of(s.Gap(8), s.Align(s.Start), theme.TextSM)
	todoMark  = s.Margin(3, 0, 0, 0)
	subRow    = s.Of(s.Gap(8), s.Padding(6, 8), s.Radius(theme.RadiusMD), s.Align(s.Center), theme.TextXS, s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.Background(s.Palette.SurfaceHover)))
	// ring is the context's dial, size-7 rounded-full.
	ring = s.Of(s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	telemetry = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Justify(s.Center), s.GapX(8), s.GapY(2), s.Margin(6, 0, 0, 0), s.Padding(0, 8),
		s.FontSize(11), s.FixedLineHeight(16), s.TextColor(s.Palette.TextMuted.Alpha(0.8)), s.FontFeatures("tnum"))
)

// Docks are the subagents running, the turn's steps and the extra dock
// (changes), over the composer, in one row: nothing while none has anything.
func Docks(m *state.App, se *state.Session, open func(Subagent), extra func(*state.Session) (shown func() bool, view func())) {
	running := runningOf(m, se)
	todos := ui.NewMemoFunc(func() *worklog.ActiveTodos { return activeTodos(m.Timeline(se.Key)) }, func(a, b *worklog.ActiveTodos) bool {
		return a == b || a != nil && b != nil && a.Label == b.Label && slices.Equal(a.Todos, b.Todos)
	})
	shown, view := func() bool { return false }, func() {}
	if extra != nil {
		shown, view = extra(se)
	}
	ui.Row().Style(docks).Hidden(func() bool { return len(running.Get()) == 0 && todos.Get() == nil && !shown() }).Children(func() {
		subagentsDock(running, open)
		todosDock(todos)
		view()
	})
}

// activeTodos is the latest steps of the turn since the last message, read
// from its end, so that what it follows is the items of that turn alone.
func activeTodos(t *state.Timeline) *worklog.ActiveTodos {
	items := t.Items.Get()
	var tail []*nodev1.Item
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i].Value.Get()
		tail = append(tail, it)
		if u := it.GetUser(); u != nil && it.GetParentToolId() == "" && len(u.GetWatchCallbacks()) == 0 {
			break
		}
	}
	slices.Reverse(tail)
	return worklog.ActiveTodosOf(tail)
}

// runningSub is a subagent running: a native one by its task, or a session
// delegated to.
type runningSub struct {
	key, title string
	ref        Subagent
}

func runningOf(m *state.App, se *state.Session) *ui.Memo[[]runningSub] {
	return ui.NewMemoFunc(func() []runningSub {
		var out []runningSub
		var tasks []*nodev1.Task
		var children []*nodev1.Session
		childNode := map[*nodev1.Session]string{}
		for _, n := range m.Nodes.Get() {
			if n.ID == se.Key.Node {
				for _, t := range n.Tasks.Get() {
					if strings.HasPrefix(t.Name, "sessions/"+se.Key.Session+"/tasks/") {
						tasks = append(tasks, t.Info.Get())
					}
				}
			}
			for _, c := range n.Sessions.Get() {
				i := c.Info.Get()
				if p := i.GetParent(); p.GetSession() == "sessions/"+se.Key.Session && cmpOr(p.GetNodeId(), n.ID) == se.Key.Node {
					children = append(children, i)
					childNode[i] = n.ID
				}
			}
		}
		slices.SortStableFunc(tasks, func(a, b *nodev1.Task) int { return b.GetCreateTime().AsTime().Compare(a.GetCreateTime().AsTime()) })
		slices.SortStableFunc(children, func(a, b *nodev1.Session) int { return a.GetCreateTime().AsTime().Compare(b.GetCreateTime().AsTime()) })
		for _, t := range tasks {
			if t.GetKind() == nodev1.TaskKind_TASK_KIND_AGENT && t.GetState() == nodev1.TaskState_TASK_STATE_RUNNING {
				out = append(out, runningSub{t.GetName(), t.GetTitle(), Subagent{Tool: t.GetToolItem()}})
			}
		}
		for _, c := range children {
			if c.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
				n := childNode[c]
				out = append(out, runningSub{n + "/" + c.GetName(), c.GetTitle(), Subagent{Node: n, Session: strings.TrimPrefix(c.GetName(), "sessions/")}})
			}
		}
		return out
	}, slices.Equal)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// subagentsDock is "运行中 N" (SubagentsDock): a press opens the one
// running, or lists them when several run.
func subagentsDock(running *ui.Memo[[]runningSub], open func(Subagent)) {
	words := func() {
		icon.SubagentSpinner(12, s.Palette.TextMuted)
		ui.Text(func() string { return fmt.Sprintf("运行中 %d", len(running.Get())) }).Style(pillWords)
	}
	ui.DynamicOn(func() int { return min(len(running.Get()), 2) }, func(n int) {
		switch n {
		case 0:
		case 1:
			one := func() runningSub { return running.Get()[0] }
			ui.Row().Role(ui.RoleButton).Label(func() string { return one().title }).Tooltip(func() string { return one().title }).Style(pill).
				OnClick(func() { open(running.Peek()[0].ref) }).Children(words)
		default:
			shut := ui.NewSignal(false)
			anchor := ui.Row().Role(ui.RoleButton).Label(func() string { return fmt.Sprintf("查看 %d 个运行中的子代理", len(running.Get())) }).
				Style(pill, s.When(shut.Get, pillOpen)).OnClick(func() { shut.Set(!shut.Peek()) }).Children(words)
			ui.Popover(anchor, shut, func(panel ui.Element) {
				panel.Style(dockPanel, s.Width(subagentsWidth), s.Padding(4))
				ui.List(running, func(r runningSub) string { return r.key }, func(r runningSub, _ ui.ListRow) {
					ui.Row().Role(ui.RoleButton).Label(r.title).Style(subRow).OnClick(func() {
						shut.Set(false)
						open(r.ref)
					}).Children(func() {
						icon.SubagentSpinner(12, s.Palette.TextMuted)
						ui.Text(r.title).Style(oneLine, s.Grow(1), pillWords)
					})
				}).Label("运行中的子代理").Style(s.MaxHeight(dockListMax))
			}, ui.Placement{Side: ui.SideTop, Align: s.Start})
		}
	})
}

// todosDock is "本轮步骤 3/7" or "已完成 7/7" (TodosDock), which opens the
// steps.
func todosDock(todos *ui.Memo[*worklog.ActiveTodos]) {
	ui.Show(func() bool { return todos.Get() != nil }, func() {
		open := ui.NewSignal(false)
		label := func() string { return todos.Get().Label }
		anchor := ui.Row().Role(ui.RoleButton).Label(label).Style(pill, s.When(open.Get, pillOpen)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			icon.Of(icon.ListTodo, 14).Style(muted)
			ui.Text(label).Style(pillWords)
		})
		ui.Popover(anchor, open, func(panel ui.Element) {
			panel.Style(dockPanel, s.Width(todosWidth))
			ui.Row().Style(todosHead).Children(func() {
				icon.Of(icon.ListTodo, 14).Style(muted)
				ui.Text(label)
			})
			ui.ScrollView().Style(todoList).Children(func() {
				ui.Dynamic(func() {
					for _, td := range todos.Get().Todos {
						ui.Row().Style(todoRow).Children(func() {
							switch td.GetState() {
							case nodev1.TodoState_TODO_STATE_COMPLETED:
								icon.Of(icon.CircleCheck, 14).Style(todoMark, muted)
								ui.Text(td.GetText()).Style(muted, s.Strikethrough(true))
							case nodev1.TodoState_TODO_STATE_IN_PROGRESS:
								icon.Spinner(14, "进行中").Style(todoMark, s.TextColor(s.Palette.Text))
								ui.Text(td.GetText())
							default:
								icon.Of(icon.Circle, 14).Style(todoMark, muted)
								ui.Text(td.GetText())
							}
						})
					}
				})
			})
		}, ui.Placement{Side: ui.SideTop, Align: s.Start})
	})
}

// Ring is how full the session's context window is (ContextRing): a dial
// filling like a pie, hollow before the agent says how big the window is,
// which open opens the context popover of.
func Ring(se *state.Session, open func()) {
	share := func() float64 { return shareOf(se.Info.Get().GetContext()) }
	var dial ui.Element
	ui.Box().Role(ui.RoleButton).Label("上下文").Style(ring).OnClick(open).
		Tooltip(func() string {
			ctx := se.Info.Get().GetContext()
			if ctx.GetWindowTokens() <= 0 {
				return "上下文"
			}
			return fmt.Sprintf("上下文 %s / %s（%s%%）", formatTokens(ctx.GetUsedTokens()), formatTokens(ctx.GetWindowTokens()), usage.ToFixed(share()*100, 1))
		}).
		Children(func() {
			dial = ui.Box().Style(s.Width(16), s.Height(16)).Draw(func(p *ui.Painter, r ui.Rect) {
				sh := shareOf(se.Info.Peek().GetContext())
				c := s.Palette.TextMuted
				switch {
				case sh >= 0.9:
					c = s.Palette.Danger
				case sh >= 0.75:
					c = s.Palette.Warning
				}
				k := r.W / 16
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				p.StrokePath(new(ui.Path).Circle(cx, cy, 7*k), 1.25*k, c.Alpha(0.45))
				if sh > 0 {
					p.FillPath(pie(cx, cy, 2*ringRadius*k, math.Max(sh, minSlice)), c)
				}
			})
		})
	ui.Watch(share, func(float64, float64) { dial.Repaint() })
}

// pieSteps are the segments of a whole pie's arc.
const pieSteps = 64

// pie is a slice of a disc of radius r about (cx, cy), share of it,
// clockwise from the top.
func pie(cx, cy, r float32, share float64) *ui.Path {
	path := new(ui.Path).MoveTo(cx, cy)
	n := max(1, int(math.Ceil(share*pieSteps)))
	for i := range n + 1 {
		a := 2*math.Pi*share*float64(i)/float64(n) - math.Pi/2
		path.LineTo(cx+r*float32(math.Cos(a)), cy+r*float32(math.Sin(a)))
	}
	return path.Close()
}

// shareOf is how much of the window is used, 0 while its size is unknown.
func shareOf(ctx *nodev1.ContextUsage) float64 {
	if ctx.GetWindowTokens() <= 0 {
		return 0
	}
	return math.Min(1, float64(ctx.GetUsedTokens())/float64(ctx.GetWindowTokens()))
}

// formatTokens is a count of tokens as the web's formatTokens writes it:
// "9,876", "1.2万".
func formatTokens(n int64) string {
	if n < 10_000 {
		digits := strconv.FormatInt(n, 10)
		for i := len(digits) - 3; i > 0; i -= 3 {
			digits = digits[:i] + "," + digits[i:]
		}
		return digits
	}
	return strings.TrimSuffix(usage.ToFixed(float64(n)/10_000, 1), ".0") + "万"
}

// telemetryParts are what the telemetry bar says of a session's context
// (formatTelemetry): how full it is, the cache's hit rate, the speed of the
// last turn and the cost, each as it is known.
func telemetryParts(ctx *nodev1.ContextUsage) []string {
	var out []string
	if ctx.GetWindowTokens() > 0 && ctx.GetUsedTokens() > 0 {
		out = append(out, fmt.Sprintf("上下文 %d%%", min(100, usage.Round(float64(ctx.GetUsedTokens())/float64(ctx.GetWindowTokens())*100))))
	}
	if total, read := ctx.GetTotalInputTokens(), ctx.GetCacheReadTokens(); total > 0 && read > 0 {
		// Totals told before they counted the cached tokens are the
		// uncached ones alone.
		if cached := read + ctx.GetCacheWriteTokens(); cached > total {
			total += cached
		}
		out = append(out, fmt.Sprintf("CH %d%%", min(100, usage.Round(float64(read)/float64(total)*100))))
	}
	if tps := ctx.GetLastTokensPerSec(); tps > 0 {
		v := usage.ToFixed(tps, 1)
		if tps >= 100 {
			v = strconv.Itoa(usage.Round(tps))
		}
		out = append(out, v+" tok/s")
	}
	if cost := ctx.GetCostUsd(); cost > 0 {
		digits := 2
		if cost < 0.01 {
			digits = 4
		}
		out = append(out, "$"+usage.ToFixed(cost, digits))
	}
	return out
}

// Telemetry is the quiet line under the composer (TelemetryBar): nothing
// while nothing is known.
func Telemetry(se *state.Session) {
	parts := ui.NewMemoFunc(func() []string { return telemetryParts(se.Info.Get().GetContext()) }, slices.Equal)
	ui.Row().Style(telemetry).Label("会话遥测状态").Hidden(func() bool { return len(parts.Get()) == 0 }).Children(func() {
		ui.Dynamic(func() {
			for i, p := range parts.Get() {
				if i > 0 {
					ui.Text("·").Style(s.TextColor(s.Palette.TextMuted.Alpha(0.4))).Role(ui.RoleNone)
				}
				ui.Text(p)
			}
		})
	})
}
