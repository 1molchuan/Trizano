package timeline

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The dock (AnnotationDock): chips in rows, mb-1.5 gap-1.5.
	dockBox = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 6, 0), s.Width(s.Fill))
	// A chip: glass, rounded-lg, py-1 ps-2 pe-1, text-xs.
	annChip = s.Of(s.Gap(6), s.Padding(4, 4, 4, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(theme.Glass), s.Shadow(s.BoxShadow{Y: 1, Color: theme.ShadowXS}), theme.TextXS, s.MinWidth(0))
	annOpen   = s.Of(s.Gap(6), s.MinWidth(0), pointer)
	annNumber = s.Of(s.Width(16), s.Height(16), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(theme.Clay.Alpha(0.15)),
		s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(theme.ClayForeground), s.FontFeatures("tnum"))
	annQuote = s.Of(oneLine, s.MaxWidth(160), s.TextColor(s.Palette.Text.Alpha(0.9)))
	annPlace = s.Of(oneLine, s.MaxWidth(208), theme.Mono, s.FontSize(11), s.TextColor(s.Palette.Text.Alpha(0.9)))
	annNote  = s.Of(oneLine, s.MaxWidth(144), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.FontSize(11), muted)
	annDrop  = s.Of(s.Width(20), s.Height(20), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), muted, pointer,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	annClear = s.Of(s.Padding(2, 6), s.Radius(theme.RadiusSM), s.FontSize(11), muted, pointer, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// diffLine is the item of a quote of a diff's line (diffAnnotationLine).
	diffLine = regexp.MustCompile(`^diff:(.+):(\d+)$`)
)

// annExcerpt is how long a quote's chip says it (annotationExcerpt's 36).
const annExcerpt = 36

// Dock is the quotes taken of a session's conversation, over its composer
// (AnnotationDock): a numbered chip each, which goes to what it quotes,
// and marks it in the conversation while the pointer is on it, goes on to
// another composer as to shows it, and lets it go; 清空引用 lets them all go.
func Dock(m *state.App, se *state.Session, to Reassign) {
	scope := scopeOf(se.Key)
	ps := panes.Use()
	quoteDock(scope, func(a *annotations.Annotation) {
		Reveal(ps, scope, layout.WsKey(se.Key.Node, se.Info.Peek().GetWorkspace()), a)
	}, func(a *annotations.Annotation, n func() int) { reassign(m, se, a, n, to) })
}

// Reveal shows what a quote taken in scope quotes: its file's lines, its
// line of the workspace's diff, or the item of the conversation.
func Reveal(ps *layout.Panes, scope, wsKey string, a *annotations.Annotation) {
	if l := a.Location; l != nil {
		ps.OpenFile(scope, wsKey, l.Path, l.StartLine)
		return
	}
	if m := diffLine.FindStringSubmatch(a.ItemID); m != nil {
		line, _ := strconv.Atoi(m[2])
		ps.ShowDiffLine(scope, wsKey, m[1], line)
		return
	}
	ps.ShowInTimeline(scope, a.ItemID)
}

// Named is how a chip names a quote: by its place, said when unsaved, or by
// its words cut to max characters.
func Named(a *annotations.Annotation, max int) string {
	if a.Location == nil {
		return annotations.Excerpt(a.Quote, max)
	}
	if a.Location.Dirty {
		return annotations.FormatLocation(a.Location) + " · 未保存"
	}
	return annotations.FormatLocation(a.Location)
}

// QuoteDock also serves a draft which has no session yet.
func QuoteDock(scope string, jump func(*annotations.Annotation)) { quoteDock(scope, jump, nil) }

// quoteDock is the dock of scope's quotes; hand, unless nil, is a chip's
// way to hand its quote on, given the chip's number.
func quoteDock(scope string, jump func(*annotations.Annotation), hand func(*annotations.Annotation, func() int)) {
	anns := annotations.Of(scope)
	hovered := annotations.Hovered(scope)
	ui.Show(func() bool { return len(anns.Get()) > 0 }, func() {
		ui.Row().Style(dockBox).Label("已添加的引用与批注").Children(func() {
			ui.For(anns, func(a *annotations.Annotation) *annotations.Annotation { return a }, func(a *annotations.Annotation) {
				n := func() int { return slices.Index(anns.Get(), a) + 1 }
				tip, label, ic, look := a.Quote, Named(a, annExcerpt), icon.Quote, annQuote
				if a.Note != "" {
					tip = "引用：" + a.Quote + "\n批注：" + a.Note
				}
				if a.Location != nil {
					tip, ic, look = label+"\n"+a.Quote, icon.FileCode, annPlace
				}
				ui.Row().Style(annChip).OnHover(func(in bool) {
					if a.Location == nil {
						hovered.Set(map[bool]string{true: a.ItemID}[in])
					}
				}).Children(func() {
					ui.Row().Style(annOpen).Role(ui.RoleButton).Label(label).Tooltip(tip).OnClick(func() { jump(a) }).Children(func() {
						ui.Text(func() string { return strconv.Itoa(n()) }).Style(annNumber)
						icon.Of(ic, 12).Style(muted, s.NoShrink(true))
						ui.Text(label).Style(look)
						if a.Note != "" {
							ui.Text(a.Note).Style(annNote)
						}
					})
					if hand != nil {
						hand(a, n)
					}
					ui.ButtonBase().Style(annDrop).Label(func() string { return fmt.Sprintf("移除引用 #%d", n()) }).
						OnClick(func() { annotations.Remove(scope, a.ID) }).Children(func() { icon.Of(icon.X, 12) })
				})
			})
			ui.Show(func() bool { return len(anns.Get()) > 1 }, func() {
				ui.ButtonBase().Style(annClear).OnClick(func() { annotations.Clear(scope) }).Children(func() { ui.Text("清空引用") })
			})
		})
	})
}
