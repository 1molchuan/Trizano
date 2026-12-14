package sidechat

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
)

var (
	chip    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.AlignSelf(s.Start), s.Padding(2, 2, 2, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), theme.Text2XS)
	toggle  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer))
	listed  = s.Of(s.MaxHeight(160), s.Gap(2), s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card))
	excerpt = s.Of(s.Grow(1), s.MinWidth(0), s.Padding(4, 6), s.Radius(theme.RadiusSM), theme.Text2XS, s.TextColor(s.Palette.Text.Alpha(0.9)), s.SingleLine(true), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	small = s.Of(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	turned = s.Rotate(180)
	// A quote's note, after its words in the list.
	note = s.Of(s.MinWidth(0), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.TextMuted))
)

// chips folds the excerpts to ask about into one chip that opens their
// list; each leads back to where it was said in the conversation.
func (k *chat) chips() {
	scope := k.p.Scope
	qs := annotations.Of(k.dscope)
	open := ui.NewSignal(false)
	jump := func(q *annotations.Annotation) {
		// A pane over the conversation steps aside so the jump shows.
		if k.ps.View(scope).Mode != layout.ModeColumns {
			k.ps.SetAway(scope, true)
		}
		timeline.Reveal(k.p.M, k.ps, scope, k.p.WsKey(), q)
	}
	ui.Column().Style(s.Gap(4), s.Margin(0, 0, 6, 0)).Children(func() {
		ui.Show(open, func() {
			ui.ScrollView().Style(listed).Label("已选文本片段").Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.For(qs, func(q *annotations.Annotation) string { return q.ID }, func(q *annotations.Annotation) {
						label, tip := timeline.Named(q, 80), q.Quote
						if q.Note != "" {
							tip += "\n批注：" + q.Note
						}
						ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
							ui.Button("").Label(label).Tooltip(tip).Style(excerpt).OnClick(func() { jump(q) }).Children(func() {
								ui.Text(label)
								if q.Note != "" {
									ui.Text(q.Note).Style(note)
								}
							})
							ui.Button("").Label("移除片段").Style(small).OnClick(func() { annotations.Remove(k.dscope, q.ID) }).Children(func() { icon.Of(icon.X, 12) })
						})
					})
				})
			})
		})
		ui.Row().Style(chip).Children(func() {
			ui.ButtonBase().Style(toggle).Label("已选文本片段").OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				icon.Of(icon.Quote, 12).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return strconv.Itoa(len(qs.Get())) + " 个已选文本片段" })
				icon.Of(icon.ChevronDown, 12).Style(s.TextColor(s.Palette.TextMuted), s.When(open.Get, turned))
			})
			ui.Button("").Label("移除全部片段").Style(small).OnClick(func() { annotations.Clear(k.dscope) }).Children(func() { icon.Of(icon.X, 12) })
		})
	})
}
