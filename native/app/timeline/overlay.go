package timeline

import (
	"cmp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The overlay (SubagentOverlay): over the conversation, which fades
	// under it, a card in the chat's column 8 above the composer, from
	// top-2, top-14 once the overlay is 32rem wide (px-2 below).
	overBox   = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.ZIndex(15))
	overScrim = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(s.Palette.Background.Alpha(0.6)))
	overLane  = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(8), s.Align(s.Center))
	overCard  = s.Of(column, s.Grow(1), s.MinHeight(0), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), theme.ShadowPanel, s.Overflow(s.Clip))
	overHead  = s.Of(s.Height(40), s.NoShrink(true), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(0, 14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider.Alpha(0.6)))
	overTitle = s.Of(oneLine, theme.TextXS, strong, s.TextColor(s.Palette.Text.Alpha(0.85)))
	overIcon  = s.Of(theme.Ghost, theme.ButtonIconXS, muted, s.Hover(s.TextColor(s.Palette.Text)))
	overBody  = s.Of(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background))
	overEmpty = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), theme.TextSM, muted)
)

const (
	// overWide is the overlay's width from which its card stands 56 from
	// its top and in the chat's gutters (@[32rem]); overTop and overTopWide
	// are top-2 and top-14.
	overWide, overTop, overTopWide = 512, 8, 56
	// overGutter is the card's gutter in a narrow overlay (px-2).
	overGutter = 8
)

// subagentOverlay shows the subagent opened over the conversation: the
// timeline of a delegated session, or the run of a native subagent as one,
// whose subagents open in its place; Escape, the page around it and its X
// close it.
func subagentOverlay(m *state.App, act state.Actions, key state.SessionKey, hooks Hooks, o opts) {
	c := ui.Current()
	ui.DynamicOn(o.sub.Get, func(sub *Subagent) {
		if sub == nil {
			return
		}
		close := func() { o.sub.Set(nil) }
		overlay.Use(overlay.Pane, close, o.focused)
		inner := opts{inner: true, sub: o.sub, focused: o.focused, end: OverlayEndOf(key)}
		box := ui.Box().Style(overBox)
		boxSize := box.Size()
		wide := func() bool { return boxSize.Get().Width >= overWide }
		box.Children(func() {
			ui.Box().Style(overScrim).OnClick(close)
			ui.Column().Style(overLane, s.Top(func() s.Length {
				if wide() {
					return overTopWide
				}
				return overTop
			}), s.Padding(func() s.Edges {
				switch {
				case !wide():
					return s.Pad(0, overGutter)
				case c.Size().Get().Width >= theme.LaneBreak:
					return s.Pad(0, theme.LaneWide)
				}
				return s.Pad(0, theme.LaneNarrow)
			})).PassThrough(true).Children(func() {
				ui.Column().Style(overCard).Children(func() {
					if sub.Tool == "" {
						delegatedOverlay(m, act, sub.Key, hooks, inner, close)
						return
					}
					nativeOverlay(m, act, *sub, hooks, inner, close)
				})
			})
		})
	})
}

// overlayFrame is the overlay's card: its title, a spinner while the
// subagent runs, what opens its session's page and what closes it.
func overlayFrame(title func() string, running func() bool, expand, close func(), body func()) {
	ui.Row().Style(overHead).Children(func() {
		ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
			ui.Show(running, func() { icon.SubagentSpinner(14, s.Palette.TextMuted) })
			ui.Text(title).Style(overTitle)
		})
		ui.Row().Style(s.Gap(2), s.NoShrink(true)).Children(func() {
			if expand != nil {
				ui.Button("").Label("在会话页打开").Tooltip("在会话页打开").Style(overIcon).OnClick(expand).Children(func() { icon.Of(icon.Maximize2, 14) })
			}
			ui.Button("").Label("关闭子代理详情").Tooltip("关闭 (Esc)").Style(overIcon).OnClick(close).Children(func() { icon.Of(icon.X, 14) })
		})
	})
	ui.Column().Style(overBody).Children(body)
}

// delegatedOverlay is a delegated session's timeline, which counts as
// seen while it shows.
func delegatedOverlay(m *state.App, act state.Actions, child state.SessionKey, hooks Hooks, o opts, close func()) {
	se := ui.NewMemo(func() *state.Session { return m.Session(child) })
	info := func() *nodev1.Session {
		if x := se.Get(); x != nil {
			return x.Info.Get()
		}
		return nil
	}
	ui.Watch(func() uint64 { return info().GetRev() }, func(rev, _ uint64) {
		if se.Peek() != nil {
			seen.Use().Mark(child, rev)
		}
	})
	n := nav.Use()
	overlayFrame(func() string { return info().GetTitle() }, func() bool { return info().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING },
		func() {
			close()
			n.Go(nav.SessionOf(child))
		}, close, func() {
			ui.Show(func() bool { return se.Get() != nil }, func() { frame(m, act, child, hooks, o) }, func() {
				ui.Column().Style(overEmpty).Children(func() {
					ui.Show(func() bool { return m.Stream.Get() == state.Live }, func() { ui.Text("找不到这个子代理会话") }, func() { icon.Spinner(16, "加载中") })
				})
			})
		})
}

// nativeOverlay is a native subagent's run as a conversation of its own:
// its brief, its steps, then its answer and how it ended.
func nativeOverlay(m *state.App, act state.Actions, sub Subagent, hooks Hooks, o opts, close func()) {
	parent := m.Timeline(sub.Key)
	tool := ui.NewMemo(func() *state.Item {
		for _, it := range parent.Items.Get() {
			if it.ID == sub.Tool {
				return it
			}
		}
		return nil
	})
	task := ui.NewMemo(func() *nodev1.Task { return m.TaskForTool(sub.Key, sub.Tool) })
	call := func() *nodev1.ToolCall {
		if it := tool.Get(); it != nil {
			return it.Value.Get().GetTool()
		}
		return nil
	}
	title := func() string { return cmp.Or(call().GetTitle(), task.Get().GetTitle(), "子代理") }
	st := func() subState { return nativeState(call(), task.Get()) }
	running := func() bool { return st() == subRunning }
	o.info = func() *nodev1.Session {
		se := m.Session(sub.Key)
		if se == nil {
			return nil
		}
		x := proto.Clone(se.Info.Get()).(*nodev1.Session)
		x.Name += "/subagents/" + sub.Tool
		x.Title, x.Attention, x.Handoff, x.Plan = title(), false, nil, false
		x.State = nodev1.SessionState_SESSION_STATE_IDLE
		if running() {
			x.State = nodev1.SessionState_SESSION_STATE_RUNNING
		}
		return x
	}
	// The dock can receive the task before the timeline has its tool. Codex
	// may also report the agent's name and progress without a brief.
	empty := func() {
		ui.Column().Style(overEmpty).Children(func() {
			ui.Text(func() string {
				if call() == nil && task.Get() == nil {
					return "暂无子代理记录"
				}
				return cmp.Or(task.Get().GetSummary(), call().GetSubagent().GetProgress(), statusLine(st(), nil, false, ""))
			})
		})
	}
	overlayFrame(title, running, nil, close, func() {
		ui.DynamicOn(tool.Get, func(it *state.Item) {
			if it == nil {
				empty()
				return
			}
			t := run(parent, it, task.Get, st)
			ui.Show(func() bool { return len(t.Items.Get()) > 0 }, func() { show(m, act, t, hooks, o) }, empty)
		})
	})
}

// run is the timeline of a native subagent's run, which follows its call,
// its steps and its task (NativeOverlayContent's synthetic items): items
// of its own for its brief, its answer and its end, and its steps made
// steps of the run's one turn, sharing their streamed text.
func run(parent *state.Timeline, call *state.Item, task func() *nodev1.Task, st func() subState) *state.Timeline {
	t := &state.Timeline{
		Key: parent.Key, Loaded: ui.NewSignal(true), Items: ui.NewSignalFunc[[]*state.Item](nil, slices.Equal), Earlier: ui.NewSignal(0),
		EarlierChanges: ui.NewSignalFunc[*nodev1.FileChangeTotals](nil, nil), Commands: ui.NewSignalFunc[[]*nodev1.SlashCommand](nil, nil),
	}
	type step struct {
		v    *nodev1.Item
		text *ui.Signal[string]
	}
	made := map[string]*state.Item{}
	ui.WatchFunc(func() []step {
		id := call.ID
		turn := "sub-" + id
		cv := call.Value.Get()
		start := cv.GetCreateTime()
		if tk := task(); tk.GetCreateTime() != nil {
			start = tk.GetCreateTime()
		}
		var out []step
		if prompt := cv.GetTool().GetSubagent().GetPrompt(); strings.TrimSpace(prompt) != "" {
			out = append(out, step{v: &nodev1.Item{Id: "sub-prompt-" + id, Turn: turn, CreateTime: start,
				Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: prompt}}}})
		}
		var lastText *state.Item
		for _, it := range parent.Items.Get() {
			v := it.Value.Get()
			if v.GetParentToolId() != id {
				continue
			}
			c := proto.Clone(v).(*nodev1.Item)
			c.ParentToolId, c.Turn = "", turn
			out = append(out, step{c, it.Text})
			if v.GetText() != nil {
				lastText = it
			}
		}
		ended := st()
		if ended == subRunning {
			return out
		}
		// Agents that stream no text of a subagent's tell its answer as the
		// call's output alone.
		if output := call.Text.Get(); output != "" && (lastText == nil || strings.TrimSpace(lastText.Text.Get()) != strings.TrimSpace(output)) {
			at := cv.GetCreateTime()
			if tk := task(); tk.GetEndTime() != nil {
				at = tk.GetEndTime()
			}
			out = append(out, step{v: &nodev1.Item{Id: "sub-output-" + id, Turn: turn, CreateTime: at, Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: output}}}})
		}
		if len(out) == 0 {
			return nil
		}
		end := out[len(out)-1].v.GetCreateTime()
		if tk := task(); tk.GetEndTime() != nil {
			end = tk.GetEndTime()
		}
		outcome := map[subState]nodev1.TurnOutcome{subStopped: nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED, subFailed: nodev1.TurnOutcome_TURN_OUTCOME_FAILED}[ended]
		if outcome == nodev1.TurnOutcome_TURN_OUTCOME_UNSPECIFIED {
			outcome = nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED
		}
		return append(out, step{v: &nodev1.Item{Id: "sub-end-" + id, Turn: turn, CreateTime: end, Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{
			Outcome: outcome, Duration: durationpb.New(end.AsTime().Sub(start.AsTime())),
		}}}})
	}, func(steps, _ []step) {
		items := make([]*state.Item, len(steps))
		for i, st := range steps {
			it, ok := made[st.v.GetId()]
			switch {
			case !ok && st.text != nil:
				it = &state.Item{ID: st.v.GetId(), Value: ui.NewSignalFunc(st.v, nil), Text: st.text}
			case !ok:
				it = state.NewItem(st.v)
			case !proto.Equal(it.Value.Peek(), st.v):
				it.Value.Set(st.v)
				if st.text == nil {
					it.Text.Set(state.StreamedText(st.v))
				}
			}
			made[st.v.GetId()] = it
			items[i] = it
		}
		t.Items.Set(items)
	}, nil)
	return t
}
