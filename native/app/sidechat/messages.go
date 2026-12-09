package sidechat

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The rows are gap-3 apart.
	rowGap = s.Margin(0, 0, 12, 0)
	// The person's message is a bubble at the end: rounded-xl bg-message
	// px-3 py-2 text-xs leading-relaxed.
	mine   = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	bubble = s.Of(s.Padding(8, 12), s.Radius(theme.RadiusXL), s.Background(theme.Message), s.TextColor(theme.MessageForeground), theme.TextXS, s.FixedLineHeight(19.5))
	// A tool call is a line: rounded-lg border bg-accent/40 px-2.5 py-1.5,
	// font-mono text-[11px] truncated.
	call = s.Of(s.Padding(6, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(0.4)),
		theme.Mono, theme.Text2XS, s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	aside   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), theme.Text2XS, s.TextColor(s.Palette.TextMuted))
	oneRow  = s.SingleLine(true)
	working = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), theme.TextXS, s.TextColor(s.Palette.TextMuted))
)

// row is a message of the side session, or the line that says it thinks.
type row struct {
	item     *state.Item
	thinking bool
}

// pans lets a finger scroll the list from text that can be selected.
func pans(el ui.Element) ui.Element { return el.DragAxis(s.Horizontal) }

// timelineView is the side session's messages: what is said, in its own
// short form (a tool call a line, a prompt a line), following the end
// while it is read there. It returns what scrolls to the end.
func timelineView(p panes.Props, key state.SessionKey, md *markdown.Options, running *ui.Memo[bool], pending func() bool) func() {
	t := p.M.Timeline(key)
	rows := ui.NewMemoFunc(func() []row {
		var out []row
		for _, it := range t.Items.Get() {
			switch it.Value.Peek().GetBody().(type) {
			case *nodev1.Item_User, *nodev1.Item_Text, *nodev1.Item_Tool, *nodev1.Item_Prompt, *nodev1.Item_Notice:
				out = append(out, row{item: it})
			}
		}
		if running.Get() && !pending() {
			out = append(out, row{thinking: true})
		}
		return out
	}, slices.Equal)
	// A message is at most 88% of the list's width.
	limit := ui.NewSignal[float32](280)
	l := ui.List(rows, func(r row) row { return r }, func(r row, _ ui.ListRow) {
		ui.Box().Style(rowGap).Children(func() {
			if r.thinking {
				ui.Row().Style(working).Children(func() {
					icon.Spinner(12, "正在思考")
					ui.Text("正在思考…")
				})
				return
			}
			it := r.item
			val := func() *nodev1.Item { return it.Value.Get() }
			switch it.Value.Peek().GetBody().(type) {
			case *nodev1.Item_User:
				ui.Row().Style(mine).Children(func() {
					ui.Box().Style(bubble, s.MaxWidth(func() s.Length { return s.Px(limit.Get()) })).Children(func() {
						pans(ui.Text(func() string { return val().GetUser().GetText() }).Selectable())
					})
				})
			case *nodev1.Item_Text:
				pans(markdown.Stream(func() string { return it.Text.Get() }, func() bool { return !val().GetText().GetStreaming() }, md))
			case *nodev1.Item_Tool:
				ui.Text(func() string {
					if t := val().GetTool(); t.GetTitle() != "" {
						return t.GetTitle()
					} else {
						return t.GetName()
					}
				}).Style(call)
			case *nodev1.Item_Prompt:
				ui.Row().Style(aside).Children(func() {
					icon.Of(icon.ShieldQuestion, 12)
					ui.Text(func() string {
						pr := val().GetPrompt()
						if pr.GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
							return "等待你的回应：" + pr.GetTitle()
						}
						return "已回应：" + pr.GetTitle()
					}).Style(oneRow)
				})
			case *nodev1.Item_Notice:
				ui.Text(func() string { return val().GetNotice().GetText() }).Style(aside)
			}
		})
	}).FollowEnd().EstimatedRowHeight(32).OnWidth(func(w float32) { limit.Set((w - 24) * 0.88) }).Style(scroll).Label("侧栏对话消息")
	// The reader's place is kept while the pane is away, as the web's
	// sideAnchors: back, the list shows the row it had at its top.
	c := ui.Current()
	if at, ok := left[key]; ok {
		c.Post(func() {
			if i := slices.IndexFunc(rows.Peek(), func(r row) bool { return r.item != nil && r.item.ID == at }); i >= 0 {
				l.ScrollTo(i, s.Start)
			}
		})
	}
	ui.OnCleanup(func() {
		delete(left, key)
		first, _ := l.Visible()
		if all := rows.Peek(); !l.AtEnd() && first < len(all) && all[first].item != nil {
			left[key] = all[first].item.ID
		}
	})
	return l.ScrollToEnd
}

// left is where the reader left each side session scrolled up, by the id of
// the row at the top of the view; one left at its end keeps none.
var left = map[state.SessionKey]string{}
