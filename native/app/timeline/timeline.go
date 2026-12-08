// Package timeline shows the timeline of the open session.
package timeline

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// estimate is the height of a row not yet measured: a work line with the
// room below it, the most common row.
const estimate = 32

var (
	pane    = s.Of(s.Grow(1), s.MinHeight(0))
	loading = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted))
	// The rows keep to the chat's column, centered in the lane's gutters
	// (lane), with pt-2 above the first and 16 below the last.
	list   = s.Of(s.Grow(1), s.Padding(8, 0, 16, 0))
	rowBox = s.Align(s.Center)
	column = s.Of(s.Width(s.Fill), s.MaxWidth(theme.ChatWidth))
	// earlier is the button that loads the turns before: a pill of text-xs.
	earlier = s.Of(s.AlignSelf(s.Center), s.Margin(0, 0, 12, 0), s.Height(26), s.Padding(0, 12), s.Gap(6), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Transparent), theme.TextXS, s.FontWeight(s.Regular), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfaceHover)))
	muted  = s.TextColor(s.Palette.TextMuted)
	subtle = s.TextColor(theme.Subtle)
	danger = s.TextColor(theme.DestructiveForeground)
	strong = s.FontWeight(s.Medium)

	// The room below each kind of row, as the web's spacing has it.
	below = map[string]float32{"user": 8, "assistant": 12, "work": 4, "approval": 8, "answered": 4, "todos": 12, "notice": 12, "end": 8}
)

// View makes the timeline of the open session, anew as another opens, and
// nothing while none is.
func View(m *state.App, act state.Actions) {
	ui.DynamicOn(m.Open.Get, func(key state.SessionKey) {
		if key == (state.SessionKey{}) {
			return
		}
		t := m.Timeline(key)
		ui.Column().Style(pane).Children(func() {
			ui.Show(t.Loaded, func() { timeline(t, act) }, func() {
				ui.Column().Style(loading).Children(func() { icon.Spinner(16, "加载中") })
			})
		})
	})
}

// rows makes the rows of one timeline's list.
type rows struct {
	t    *state.Timeline
	act  state.Actions
	list *ui.ListElement[*state.Item, *state.Item]
	// first is the item of the row the turns not loaded head. The row after
	// it keeps its place as they load above it and the heading goes, until
	// a fold opens or closes, which keeps the place of its own line instead.
	first *state.Item
	// lane is the gutter on either side of the column.
	lane *ui.Memo[float32]
	// hover is whether the pointer hovers: without, the chevrons of folds
	// show at all times, as on the web's touch screens.
	hover func() bool
}

func timeline(t *state.Timeline, act state.Actions) {
	c := ui.Current()
	size := c.Size()
	// The steps of subagents are left out. An item's parent never changes,
	// so it is read once, and a delta wakes nothing here.
	shown := ui.NewMemoFunc(func() []*state.Item {
		var out []*state.Item
		for _, it := range t.Items.Get() {
			if it.Value.Peek().GetParentToolId() == "" {
				out = append(out, it)
			}
		}
		return out
	}, slices.Equal)
	lane := ui.NewMemo(func() float32 {
		if size.Get().Width >= theme.LaneBreak {
			return theme.LaneWide
		}
		return theme.LaneNarrow
	})
	r := &rows{t: t, act: act, lane: lane, hover: func() bool { return c.Preferences().Hover() }}
	r.list = ui.List(shown, func(it *state.Item) *state.Item { return it }, r.row).
		FollowEnd().EstimatedRowHeight(estimate).Style(list).
		HoldRow(func() (int, float32, bool) {
			i := slices.Index(shown.Peek(), r.first)
			return i + 1, 0, i >= 0 && i+1 < len(shown.Peek())
		})
}

// row makes the row of an item, which the first row heads with the turns
// not loaded. The kind of an item never changes; what changes within it is
// bound.
func (r *rows) row(it *state.Item, lr ui.ListRow) {
	kind := "work"
	var col ui.Element
	ui.Column().Style(rowBox, s.Padding(func() s.Edges { return s.Pad(0, r.lane.Get()) })).Children(func() { col = ui.Column().Style(column) })
	col.Children(func() {
		ui.Show(func() bool { return lr.Index() == 0 && r.t.Earlier.Get() > 0 }, func() {
			r.first = it
			ui.Button(func() string { return fmt.Sprintf("显示更早的 %d 轮对话", r.t.Earlier.Get()) }).
				Style(earlier).OnClick(func() { r.act.LoadEarlier(r.t.Key) })
		})
		switch it.Value.Peek().GetBody().(type) {
		case *nodev1.Item_User:
			kind = "user"
			user(it)
		case *nodev1.Item_Text:
			kind = "assistant"
			pans(markdown.Stream(it.Text, func() bool { return !it.Value.Get().GetText().GetStreaming() }, theme.Markdown).Element.Style(s.Padding(0, 2)))
		case *nodev1.Item_Reasoning:
			r.reasoning(it)
		case *nodev1.Item_Tool:
			r.tool(it)
		case *nodev1.Item_Prompt:
			kind = "approval"
			r.prompt(it)
		case *nodev1.Item_Todos:
			kind = "todos"
			todos(it)
		case *nodev1.Item_Notice:
			kind = "notice"
			notice(it)
		case *nodev1.Item_TurnEnd:
			kind = "end"
			turnEnd(it)
		case *nodev1.Item_Discussion, *nodev1.Item_DiscussionProgress, *nodev1.Item_DiscussionGraph:
			ui.Text("（讨论条目，原型未实现）").Style(muted)
		}
	})
	col.Style(s.Padding(0, 0, below[kind], 0))
}

var (
	// A work line: text-sm on 24, its label's verb lighter than its target,
	// a chevron after it that shows while the line is hovered or open.
	line    = s.Of(s.Gap(6), s.Padding(2, 0), s.Radius(theme.RadiusMD), theme.TextSM, s.FixedLineHeight(24), s.Cursor(s.CursorPointer))
	label   = s.Of(s.Gap(4), s.MinWidth(0))
	chevron = s.Of(muted, s.Opacity(0), s.GroupHover(s.Opacity(1)))
	opened  = s.Of(s.Opacity(1), s.Rotate(90))
	details = s.Of(s.Gap(8), s.Padding(4, 0))
	oneLine = s.Of(s.SingleLine(true), s.MinWidth(0))
	// shimmerTime is a sweep of the web's shimmer over a live label, which
	// the label's fade stands in for.
	shimmerTime = 3 * time.Second
)

// pans lets a finger scroll the timeline from text that can be selected. A
// finger that rests on such text before it moves would select instead, where
// the text is taller than wide: a long message on a phone. Told that it only
// follows fingers going sideways, the text leaves the others to the list.
func pans(el ui.Element) ui.Element { return el.DragAxis(s.Horizontal) }

// shimmer fades a label in and out while what it names goes on.
func shimmer() s.Attr {
	return ui.LiveOpacity(ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: shimmerTime / 2, Value: 0.45}, {At: shimmerTime, Value: 1}},
		ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))
}

// toggled keeps the place of the line clicked, rather than follow the list's
// end, as a fold opens or closes.
func (r *rows) toggled() {
	r.first = nil
	r.list.HoldPlace()
}

// fold is a work line of what head makes, with what tail makes at its end,
// which a click opens to what body makes below it.
func (r *rows) fold(open *ui.Signal[bool], head, tail, body func()) {
	co := ui.CollapsibleBase(open)
	co.Trigger.Group().Style(line).OnChange(r.toggled).Children(func() {
		ui.Row().Style(label).Children(head)
		icon.Of(icon.ChevronRight, 14).Style(chevron, s.When(func() bool { return open.Get() || !r.hover() }, s.Opacity(1)), s.When(open, opened))
		ui.Spacer()
		tail()
	})
	co.Panel(func(p ui.Element) {
		p.Style(details)
		body()
	})
}

func (r *rows) reasoning(it *state.Item) {
	r.fold(ui.NewSignal(false), func() {
		ui.DynamicOn(func() bool { return it.Value.Get().GetReasoning().GetStreaming() }, func(live bool) {
			if live {
				ui.Text("正在思考").Style(muted, shimmer())
				return
			}
			ui.Text("已思考").Style(subtle)
		})
	}, func() {}, func() {
		pans(ui.Text(it.Text).Selectable().Style(muted, theme.TextSM))
	})
}
