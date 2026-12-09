package timeline

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// A fold's line: its button, and the turn's actions at its end.
	foldLine   = s.Of(s.Gap(4), s.Padding(2, 0))
	foldButton = s.Of(s.Gap(4), theme.TextSM, s.FixedLineHeight(24), s.Radius(theme.RadiusMD), muted, s.NoShrink(true), s.FontFeatures("tnum"), pointer,
		s.Hover(s.TextColor(s.Palette.Text)), s.Disabled(s.Cursor(s.CursorDefault), muted))
	watchLine = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(2), s.MinHeight(24), s.Padding(2, 0), theme.TextSM, s.FixedLineHeight(24))
	// A subagent named in a watch's line: subtle, underlined on hover.
	childLink = s.Of(oneLine, subtle, pointer, s.Hover(s.TextColor(s.Palette.Text), s.Underline(true)))
	// What a turn's line shows on hover: its cost, its handoff, its lines.
	actions   = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.Gap(8), s.MinWidth(0))
	hoverMeta = s.Of(hidden)
	rowAction = s.Of(s.Gap(4), s.Padding(2, 6), s.Radius(theme.RadiusMD), muted, theme.TextXS, pointer, hidden,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	statButton = s.Of(s.Padding(0, 4), s.Radius(theme.RadiusMD), pointer, s.NoShrink(true), hidden, s.Hover(s.Background(s.Palette.SurfaceHover)))
	tones      = map[worklog.Tone]s.Attr{worklog.ToneMuted: muted, worklog.ToneWarning: s.TextColor(theme.WarningForeground)}
)

// turnFold is a finished turn's work folded behind "已工作 …" (TurnFold),
// with the turn's actions on hover.
func (v *view) turnFold(sl *slot) {
	r := func() *worklog.Row { return sl.row.Get() }
	open := v.fold(sl.key, false)
	empty := func() bool { return len(r().Rows) == 0 }
	ui.Row().Group().Style(foldLine).Children(func() {
		ui.ButtonBase().Style(foldButton).Disabled(empty).Expanded(open).OnClick(func() { open.Set(!open.Peek()); v.toggled() }).Children(func() {
			ui.Text(func() string { return "已工作 " + worklog.FormatDuration(worklog.Seconds(r().End.GetDuration())) })
			v.chevron(open.Get, true).Hidden(empty)
		})
		v.turnActions(func() *nodev1.TurnEnd { return r().End }, func() int { return v.ctx.Get().indices[r().Turn] })
	})
	ui.Show(open, func() { v.rowsOf(sl) })
}

// turnActions are a finished turn's cost, its handoff and its lines
// changed, which show the session's changes, all on hover.
func (v *view) turnActions(end func() *nodev1.TurnEnd, turn func() int) {
	ui.Row().Style(actions).Hidden(func() bool { return !v.hover() }).Children(func() {
		ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
			ui.Text(func() string {
				e := end()
				cost := strconv.FormatFloat(e.GetCostUsd(), 'f', 2, 64)
				if e.GetCostUsd() < 0.01 {
					cost = strconv.FormatFloat(e.GetCostUsd(), 'f', 4, 64)
				}
				return "$" + cost + " · " + worklog.CompactCount(e.GetInputTokens()+e.GetOutputTokens()) + " tokens"
			}).Style(theme.TextXS, muted, s.FontFeatures("tnum"), hoverMeta).Hidden(func() bool { return end().GetCostUsd() <= 0 })
			// The overlay hands nothing off.
			if !v.o.inner {
				handoff := func() string { return fmt.Sprintf("从第 %d 轮交接上下文", turn()) }
				ui.Row().Style(rowAction).Label(handoff).Tooltip(handoff).OnClick(func() { v.h.Handoff(turn()) }).Children(func() {
					icon.Of(icon.ArrowRightLeft, 12)
					ui.Text("交接")
				})
			}
		})
		stat := func() worklog.Stat { return v.ctx.Get().stats[end()] }
		ui.Row().Style(statButton).Label("在Git 窗格中查看本会话的改动").Tooltip("在Git 窗格中查看本会话的改动").Hidden(func() bool { st := stat(); return st.Adds+st.Dels == 0 }).
			OnClick(func() { v.h.ShowChanges() }).Children(func() { diffStat(stat, false) })
	})
}

// watchTurn is the line an auto-resumed watch turn heads with (WatchTurnRow):
// "已完成 N 个子代理" and their names, folding the turn once it ended, and a
// line for each alert of a subagent.
func (v *view) watchTurn(sl *slot) {
	open := v.fold(sl.key, false)
	ui.DynamicOn(sl.row.Get, func(r *worklog.Row) {
		var terminal, alerts []*nodev1.WatchCallback
		for _, cb := range r.Callbacks {
			if worklog.IsTerminalWatchOutcome(cb.GetOutcome()) {
				terminal = append(terminal, cb)
			} else {
				alerts = append(alerts, cb)
			}
		}
		foldable := len(r.Rows) > 0
		header := r.FinishedCount > 0
		turn := func() int { return v.ctx.Get().indices[r.Turn] }
		toggle := func() { open.Set(!open.Peek()); v.toggled() }
		ui.Column().Style(s.Gap(2)).Children(func() {
			if header {
				ui.Row().Group().Style(watchLine).Children(func() {
					ui.ButtonBase().Style(foldButton).Disabled(!foldable).OnClick(toggle).Children(func() {
						ui.Text(fmt.Sprintf("已完成 %d 个子代理", r.FinishedCount))
						if foldable {
							v.chevron(open.Get, true)
						}
					})
					if len(terminal) > 0 {
						ui.Row().Style(s.Wrap(true), s.Gap(4), s.MinWidth(0), theme.TextXS, muted).Children(func() {
							ui.Text("·")
							for i, cb := range terminal {
								if i > 0 {
									ui.Text("、")
								}
								v.childName(cb, 192, worklog.TerminalOutcomeSuffix(cb.GetOutcome()))
							}
						})
					}
					if r.End != nil {
						v.turnActions(func() *nodev1.TurnEnd { return r.End }, turn)
					}
				})
			}
			for i, cb := range alerts {
				first := !header && i == 0
				ui.Row().Group().Style(watchLine).Children(func() {
					v.childName(cb, 224, "")
					node := cb.GetNodeId()
					if node == "" {
						node = v.key.Node
					}
					var live *nodev1.Session
					if se := v.m.Session(state.KeyOf(node, cb.GetSession())); se != nil {
						live = se.Info.Get()
					}
					label, tone := worklog.WatchAlert(cb.GetOutcome(), v.ctx.Get().latest[node+"/"+cb.GetSession()] == r.Item.GetId(), live,
						v.info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING)
					ui.Text(label).Style(theme.TextXS, tones[tone])
					if cb.GetNote() != "" {
						ui.Text("· "+cb.GetNote()).Style(theme.TextXS, muted, oneLine)
					}
					if first && foldable {
						ui.ButtonBase().Style(s.Padding(2), s.Radius(theme.RadiusMD), muted, pointer, s.Hover(s.TextColor(s.Palette.Text))).Label(func() string {
							if open.Get() {
								return "收起本轮过程"
							}
							return "展开本轮过程"
						}).OnClick(toggle).Children(func() { v.chevron(open.Get, true) })
					}
					if first && r.End != nil {
						v.turnActions(func() *nodev1.TurnEnd { return r.End }, turn)
					}
				})
			}
			if foldable {
				ui.Show(open, func() { v.rowsOf(sl) })
			}
		})
	})
}

// childName is a delegated subagent's name, which opens it, at most wide.
func (v *view) childName(cb *nodev1.WatchCallback, wide float32, suffix string) {
	node := cb.GetNodeId()
	if node == "" {
		node = v.key.Node
	}
	name := cb.GetTitle()
	if name == "" {
		name = cb.GetSession()
	}
	ui.Text(name+suffix).Style(childLink, s.MaxWidth(wide)).OnClick(func() { v.o.sub.Set(&Subagent{Key: state.KeyOf(node, cb.GetSession())}) })
}
