package timeline

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// A work line (WorkLine): text-sm on 24, its label one line of the
	// lighter verb and the darker target, a chevron after it, what trails
	// at its end.
	line     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(2, 0), s.Radius(theme.RadiusMD), theme.TextSM, s.FixedLineHeight(24), s.MinWidth(0))
	pointer  = s.Cursor(s.CursorPointer)
	labelBox = s.Of(s.Gap(4), s.MinWidth(0), subtle)
	oneLine  = s.Of(s.SingleLine(true), s.MinWidth(0))
	trail    = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.Gap(6), s.NoShrink(true))
	hidden   = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
	turned   = s.Of(s.Opacity(1), s.Rotate(90))
	// detailBox is what a work line opens to (WorkDetails): py-1, as high as
	// 384 before it scrolls.
	detailBox = s.Of(s.MaxHeight(384), s.Padding(4, 0))
	segment   = s.Of(s.Margin(8, 0, 0, 0), s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider.Alpha(0.6)))
	qa        = s.Of(s.Gap(4), s.Padding(0, 0, 4, 0), theme.TextXS)
	// shimmerTime is a sweep of the web's shimmer over a live label, which
	// the label's fade stands in for.
	shimmerTime = 3 * time.Second
)

// shimmer fades a label in and out while what it names goes on.
func shimmer() s.Attr {
	return ui.LiveOpacity(ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: shimmerTime / 2, Value: 0.45}, {At: shimmerTime, Value: 1}},
		ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))
}

// workLabel is an entry's or a group's label: the verb lighter than the
// target, red when it failed, both shimmering while it is active.
func workLabel(l func() worklog.EntryLabel, active bool, failed func() bool) {
	rt := ui.RichText(func() {
		verb := ui.Text(func() string { return l().Verb }).Style(s.When(failed, danger))
		target := ui.Text(func() string {
			if t := l().Target; t != "" {
				return " " + t
			}
			return ""
		})
		if !active {
			verb.Style(subtle, s.When(failed, danger))
			target.Style(muted)
		}
	}).Style(oneLine)
	if active {
		rt.Style(muted, shimmer())
	}
}

// chevron turns down while open; hoverOnly, it shows while its row is
// hovered or open, and at all times without a pointer that hovers.
func (v *view) chevron(open func() bool, hoverOnly bool) ui.Element {
	el := icon.Of(icon.ChevronRight, 14)
	if hoverOnly {
		el.Style(hidden, s.When(func() bool { return !v.hover() }, s.Opacity(1)))
	}
	return el.Style(s.When(open, turned))
}

// logRow is a work line (LogRow): label makes its label and trailing what
// is at its end; with details, a click opens it to what details makes.
func (v *view) logRow(open *ui.Signal[bool], label, trailing, body func()) {
	tail := func() {
		if trailing != nil {
			ui.Row().Style(trail).Children(trailing)
		}
	}
	if body == nil {
		ui.Row().Style(line).Children(func() {
			ui.Row().Style(labelBox).Children(label)
			tail()
		})
		return
	}
	co := ui.CollapsibleBase(open)
	co.Trigger.Group().Style(line, pointer).OnChange(v.toggled).Children(func() {
		ui.Row().Style(labelBox).Children(func() {
			label()
			v.chevron(open.Get, true).Style(muted)
		})
		tail()
	})
	co.Panel(func(ui.Element) { body() })
}

// workDetails is what a work line opens to, scrolling past 384.
func workDetails(body func()) {
	ui.ScrollView().Style(detailBox).Children(body)
}

// work is a work group (WorkGroup): thoughts under one line, an entry
// alone under the group's label, or the group's line opening to its
// entries.
func (v *view) work(sl *slot) {
	const (
		thoughts = iota
		alone
		group
	)
	ui.DynamicOn(func() int {
		switch r := sl.row.Get(); {
		case r.Bucket == worklog.BucketReasoning:
			return thoughts
		case len(r.Entries) == 1:
			return alone
		}
		return group
	}, func(shape int) {
		switch shape {
		case thoughts:
			v.thoughts(sl)
		case alone:
			v.entry(v.byID(sl.row.Peek().Entries[0].GetId()), func() worklog.EntryLabel { return sl.row.Get().Summary }, func() bool { return sl.row.Get().Live })
		default:
			v.group(sl)
		}
	})
}

// thoughts are adjacent thoughts under one "已思考 …" line.
func (v *view) thoughts(sl *slot) {
	segments := func() []*state.Item {
		var out []*state.Item
		for _, e := range sl.row.Get().Entries {
			if it := v.byID(e.GetId()); it.Text.Get() != "" {
				out = append(out, it)
			}
		}
		return out
	}
	ui.DynamicOn(func() bool { return len(segments()) > 0 }, func(has bool) {
		label := func() {
			ui.DynamicOn(func() bool { return sl.row.Get().Live }, func(live bool) {
				workLabel(func() worklog.EntryLabel { return sl.row.Get().Summary }, live, func() bool { return false })
			})
		}
		var body func()
		if has {
			body = func() { v.thoughtsBody(segments) }
		}
		v.logRow(v.fold(sl.key, false), label, nil, body)
	})
}

// thoughtsBody is the text of thoughts, a rule between each two.
func (v *view) thoughtsBody(segments func() []*state.Item) {
	workDetails(func() {
		ui.Dynamic(func() {
			for i, it := range segments() {
				ui.Column().Style(s.When(i > 0, segment)).Children(func() {
					v.markdown(it.Text, nil, theme.MarkdownMuted)
				})
			}
		})
	})
}

// group is a group's line, its failures and lines changed, which opens to
// its entries; it starts open as the settings say.
func (v *view) group(sl *slot) {
	open := v.fold(sl.key, v.set.ExpandWorkGroups.Peek())
	r := func() *worklog.Row { return sl.row.Get() }
	co := ui.CollapsibleBase(open)
	co.Trigger.Group().Style(line, pointer).OnChange(v.toggled).Children(func() {
		ui.Row().Style(labelBox).Children(func() {
			ui.DynamicOn(func() bool { return r().Live }, func(live bool) {
				workLabel(func() worklog.EntryLabel { return r().Summary }, live, func() bool { return r().Failed > 0 && !r().Live })
			})
			ui.Text(func() string { return fmt.Sprintf("（%d 个失败）", r().Failed) }).Style(danger, s.NoShrink(true)).Hidden(func() bool { return r().Failed == 0 })
			v.chevron(open.Get, true).Style(muted)
		})
		ui.Row().Style(trail).Hidden(func() bool { return r().Adds+r().Dels == 0 }).Children(func() {
			diffStat(func() worklog.Stat { return worklog.Stat{Adds: r().Adds, Dels: r().Dels} }, false)
		})
	})
	co.Panel(func(p ui.Element) {
		p.Style(s.Gap(2), s.PaddingTop(2))
		ui.For(func() []*state.Item {
			entries := r().Entries
			out := make([]*state.Item, len(entries))
			for i, e := range entries {
				out[i] = v.byID(e.GetId())
			}
			return out
		}, func(it *state.Item) *state.Item { return it }, func(it *state.Item) {
			v.entry(it, nil, func() bool { return true })
		})
	})
}

// entry is one work entry (EntryRow): its line, and what it opens to. An
// answered prompt is the line of its answer.
func (v *view) entry(it *state.Item, label func() worklog.EntryLabel, active func() bool) {
	if it.Value.Peek().GetPrompt() != nil {
		v.answered(it)
		return
	}
	if label == nil {
		label = func() worklog.EntryLabel { return worklog.EntryLabelOf(it.Value.Get(), nil) }
	}
	tool := func() *nodev1.ToolCall { return it.Value.Get().GetTool() }
	failed := func() bool { return tool().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_FAILED }
	stat := func() worklog.Stat { return worklog.SumStats(worklog.ChangesOf(tool())) }
	ui.DynamicOn(func() bool { return hasDetails(it) }, func(has bool) {
		var body func()
		if has {
			body = func() { v.detailsOf(it) }
		}
		v.logRow(v.fold("entry:"+it.ID, false), func() {
			ui.DynamicOn(func() bool { return active() && worklog.Active(it.Value.Get()) }, func(on bool) { workLabel(label, on, failed) })
		}, func() {
			ui.Show(func() bool { st := stat(); return st.Adds+st.Dels > 0 }, func() { diffStat(stat, false) })
			ui.Show(failed, func() { icon.Of(icon.X, 12).Style(danger).Label("失败") })
		}, body)
	})
}

// hasDetails says an entry opens to something: a tool but a skill that
// said nothing, a thought with text, a list of steps.
func hasDetails(it *state.Item) bool {
	switch b := it.Value.Get().GetBody().(type) {
	case *nodev1.Item_Tool:
		return b.Tool.GetKind() != nodev1.ToolKind_TOOL_KIND_SKILL || it.Text.Get() != "" || len(b.Tool.GetInput().GetFields()) > 0
	case *nodev1.Item_Reasoning:
		return it.Text.Get() != ""
	case *nodev1.Item_Todos:
		return true
	}
	return false
}

func (v *view) detailsOf(it *state.Item) {
	switch it.Value.Peek().GetBody().(type) {
	case *nodev1.Item_Tool:
		v.toolDetail(it)
	case *nodev1.Item_Reasoning:
		v.thoughtsBody(func() []*state.Item { return []*state.Item{it} })
	case *nodev1.Item_Todos:
		workDetails(func() { todoList(func() []*nodev1.Todo { return it.Value.Get().GetTodos().GetTodos() }) })
	}
}

// gated is the tool call a prompt gated, if the timeline still holds it.
func (v *view) gated(item string) *nodev1.ToolCall {
	if it := v.byID(item); it != nil {
		return it.Value.Peek().GetTool()
	}
	return nil
}

// answered is a prompt someone answered, or the turn canceled (AnsweredRow):
// what was decided, a plan opening to itself, a question's answers below.
func (v *view) answered(it *state.Item) {
	ui.DynamicOn(it.Value.Get, func(val *nodev1.Item) {
		p := val.GetPrompt()
		l := worklog.EntryLabelOf(val, v.gated(p.GetToolItem()))
		var body func()
		if p.GetKind() == nodev1.PromptKind_PROMPT_KIND_PLAN {
			body = func() { v.planCard(p.GetBody, nil) }
		}
		ui.Column().Children(func() {
			v.logRow(v.fold("entry:"+it.ID, false), func() {
				ui.RichText(func() {
					ui.Text(l.Verb).Style(s.When(worklog.Refused(p), danger))
					if l.Target != "" {
						ui.Text(" " + l.Target).Style(muted)
					}
				}).Style(oneLine)
			}, func() { v.rowTime(val.GetCreateTime(), false) }, body)
			if p.GetKind() != nodev1.PromptKind_PROMPT_KIND_QUESTION {
				return
			}
			ui.Column().Style(qa).Children(func() {
				for _, q := range p.GetQuestions() {
					ui.Text(q.GetQuestion()).Style(muted)
					answer := "—"
					if len(q.GetAnswer()) > 0 {
						answer = strings.Join(q.GetAnswer(), "、")
					}
					ui.Text(answer).Style(s.TextColor(s.Palette.Text), s.Margin(0, 0, 4, 0))
				}
			})
		})
	})
}
