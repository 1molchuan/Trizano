// Package timeline shows the timeline of the open session.
package timeline

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// estimate is the height of a row not yet measured: about a tool's line,
// the most common row.
const estimate = 44

var (
	pane    = s.Of(s.Grow(1), s.MinHeight(0))
	loading = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	// A row is as wide as the list; it centers a column no wider than reads
	// well on a wide window: about 45 Chinese characters a line.
	rowBox  = s.Of(s.Align(s.Center), s.Padding(6, 16))
	column  = s.Of(s.Width(s.Fill), s.MaxWidth(760), s.Gap(8))
	earlier = s.Of(s.AlignSelf(s.Center))
	muted   = s.TextColor(s.Palette.TextMuted)
	danger  = s.TextColor(s.Palette.Danger)
	success = s.TextColor(s.Palette.Success)
	strong  = s.FontWeight(s.Semibold)

	// md is shared by the replies of every timeline.
	md markdown.Options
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
				ui.Column().Style(loading).Children(func() { ui.Spinner().Label("加载中") })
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
}

func timeline(t *state.Timeline, act state.Actions) {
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
	r := &rows{t: t, act: act}
	r.list = ui.List(shown, func(it *state.Item) *state.Item { return it }, r.row).
		FollowEnd().EstimatedRowHeight(estimate).RowStyle(rowBox).Style(s.Grow(1)).
		HoldRow(func() (int, float32, bool) {
			i := slices.Index(shown.Peek(), r.first)
			return i + 1, 0, i >= 0 && i+1 < len(shown.Peek())
		})
}

// row makes the row of an item, which the first row heads with the turns
// not loaded. The kind of an item never changes; what changes within it is
// bound.
func (r *rows) row(it *state.Item, lr ui.ListRow) {
	ui.Column().Style(column).Children(func() {
		ui.Show(func() bool { return lr.Index() == 0 && r.t.Earlier.Get() > 0 }, func() {
			r.first = it
			ui.Button(func() string { return fmt.Sprintf("加载更早的 %d 轮", r.t.Earlier.Get()) }).
				Style(earlier).OnClick(func() { r.act.LoadEarlier(r.t.Key) })
		})
		switch it.Value.Peek().GetBody().(type) {
		case *nodev1.Item_User:
			user(it)
		case *nodev1.Item_Text:
			pans(markdown.Stream(it.Text, func() bool { return !it.Value.Get().GetText().GetStreaming() }, &md).Element)
		case *nodev1.Item_Reasoning:
			r.reasoning(it)
		case *nodev1.Item_Tool:
			r.tool(it)
		case *nodev1.Item_Prompt:
			r.prompt(it)
		case *nodev1.Item_Todos:
			todos(it)
		case *nodev1.Item_Notice:
			notice(it)
		case *nodev1.Item_TurnEnd:
			turnEnd(it)
		case *nodev1.Item_Discussion, *nodev1.Item_DiscussionProgress, *nodev1.Item_DiscussionGraph:
			ui.Text("（讨论条目，原型未实现）").Style(muted)
		}
	})
}

var (
	trigger = s.Of(s.Align(s.Baseline), s.Gap(8), s.Padding(4, 8), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover)))
	panel   = s.Of(s.Gap(8), s.Padding(4, 8, 8, 24))
)

// pans lets a finger scroll the timeline from text that can be selected. A
// finger that rests on such text before it moves would select instead, where
// the text is taller than wide: a long message on a phone. Told that it only
// follows fingers going sideways, the text leaves the others to the list.
func pans(el ui.Element) ui.Element { return el.DragAxis(s.Horizontal) }

// fold is a line that shows what body makes below it while open, which a
// click on the line toggles. The list holds its place as it does, rather
// than follow its end, for the line clicked to stay under the pointer.
func (r *rows) fold(open *ui.Signal[bool], head, body func()) {
	co := ui.CollapsibleBase(open)
	co.Trigger.Style(trigger).OnChange(func() {
		r.first = nil
		r.list.HoldPlace()
	}).Children(func() {
		ui.Text(func() string {
			if open.Get() {
				return "▾"
			}
			return "▸"
		}).Style(muted)
		head()
	})
	co.Panel(func(p ui.Element) {
		p.Style(panel)
		body()
	})
}

func (r *rows) reasoning(it *state.Item) {
	r.fold(ui.NewSignal(false), func() {
		ui.Text("思考").Style(muted)
		ui.Show(func() bool { return it.Value.Get().GetReasoning().GetStreaming() }, func() { ui.Spinner().Label("思考中") })
	}, func() {
		pans(ui.Text(it.Text).Selectable().Style(muted))
	})
}
