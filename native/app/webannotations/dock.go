package webannotations

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The dock (WebAnnotationDock): cards in rows, mb-1.5 gap-1.5.
	dockBox = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Stretch), s.Gap(6), s.Margin(0, 0, 6, 0), s.Width(s.Fill))
	// A card: glass, rounded-lg, max-w-80, gap-2 p-1.5, text-xs.
	card = s.Of(s.Align(s.Start), s.Gap(8), s.MaxWidth(320), s.Padding(6), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(theme.Glass), s.Shadow(s.BoxShadow{Y: 1, Color: theme.ShadowXS}), theme.TextXS, s.MinWidth(0))
	// The screenshot: size-11, rounded, on bg-accent/40.
	thumb = s.Of(s.Width(44), s.Height(44), s.NoShrink(true), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(0.4)), s.Overflow(s.Clip))
	// Its button: size-4, a round chip at top-0.5 right-0.5.
	dropShot = s.Of(s.Position(s.Absolute), s.Top(2), s.Right(2), s.Width(16), s.Height(16), s.Padding(0), s.BorderWidth(0), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.Background.Alpha(0.9)), muted, pointer, s.Hover(s.TextColor(s.Palette.Text)))
	body    = s.Of(s.Grow(1), s.MinWidth(0))
	head    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0))
	number  = s.Of(s.Width(16), s.Height(16), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(s.Palette.Accent.Alpha(0.15)))
	numeral = s.Of(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.FontFeatures("tnum"))
	title   = s.Of(oneLine, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	detail  = s.Of(oneLine, s.Margin(2, 0, 0, 0), theme.Mono, s.FontSize(10), muted)
	comment = s.Of(s.Margin(2, 0, 0, 0), s.FontSize(11), s.FixedLineHeight(16), s.MaxLines(2), s.TextColor(s.Palette.Text.Alpha(0.9)))
	drop    = s.Of(s.Width(20), s.Height(20), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), muted, pointer,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	clear   = s.Of(s.AlignSelf(s.Center), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.FontSize(11), muted, pointer, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	muted   = s.TextColor(s.Palette.TextMuted)
	pointer = s.Cursor(s.CursorPointer)
	oneLine = s.SingleLine(true)
)

// thumbSide is the longest side a screenshot is decoded to for its thumbnail:
// 44 DIPs at 3x.
const thumbSide = 132

// Dock is the notes taken on pages for a session's next message, over its
// composer (WebAnnotationDock): a card each, with its screenshot, which
// can go on its own, and a button to let the note go; 清空批注 lets them
// all go.
func Dock(m *state.App, act state.Actions, se *state.Session) {
	scope := se.Key.Node + "/sessions/" + se.Key.Session
	anns := Of(scope)
	rpc := act.Scope()
	ui.Show(func() bool { return len(anns.Get()) > 0 }, func() {
		ui.Row().Style(dockBox).Label("待发送的网页批注").Children(func() {
			ui.For(anns, func(a *Annotation) *Annotation { return a }, func(a *Annotation) {
				n := func() int { return slices.Index(anns.Get(), a) + 1 }
				ui.Row().Style(card).Children(func() {
					if a.IncludeScreenshot && a.Attachment != nil {
						shot(m, act, rpc, scope, se.Key.Node, a, n)
					}
					ui.Column().Style(body).Children(func() {
						ui.Row().Style(head).Children(func() {
							ui.Box().Style(number).Children(func() { ui.Text(func() string { return strconv.Itoa(n()) }).Style(numeral) })
							icon.Of(icon.Crosshair, 12).Style(muted, s.NoShrink(true))
							ui.Text(Title(a)).Style(title)
						})
						if d := Detail(a, " 个元素"); d != "" {
							ui.Text(d).Style(detail)
						}
						if a.Comment != "" {
							ui.Text(a.Comment).Style(comment)
						}
					})
					ui.ButtonBase().Style(drop).Label(func() string { return fmt.Sprintf("删除网页批注 #%d", n()) }).
						OnClick(func() { Remove(scope, a.ID) }).Children(func() { icon.Of(icon.X, 12) })
				})
			})
			ui.Show(func() bool { return len(anns.Get()) > 1 }, func() {
				ui.ButtonBase().Style(clear).OnClick(func() { Clear(scope) }).Children(func() { ui.Text("清空批注") })
			})
		})
	})
}

// shot is a note's screenshot, which the node has, with the button that
// takes it off the note.
func shot(m *state.App, act state.Actions, rpc state.Scope, scope, node string, a *Annotation, n func() int) {
	img := ui.NewSignalFunc[ui.ImageSource](nil, nil)
	var bm ui.ImageSource
	rpc.Do(func(ctx context.Context) error {
		data, err := fetch(ctx, act, act.Node(node).URL+"/attachments/"+url.PathEscape(a.Attachment.ID))
		if err == nil {
			bm, err = ui.DecodeBitmapScaled(data, thumbSide)
		}
		return err
	}, func(err error) {
		if err != nil {
			m.Report(err)
			return
		}
		img.Set(bm)
	})
	ui.Box().Style(thumb).Children(func() {
		ui.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		ui.ButtonBase().Style(dropShot).Tooltip("移除此条截图").Label(func() string { return fmt.Sprintf("移除批注 #%d 的截图", n()) }).
			OnClick(func() { RemoveScreenshot(scope, a.ID) }).Children(func() { icon.Of(icon.ImageOff, 10) })
	})
}

// fetch reads what url serves.
func fetch(ctx context.Context, act state.Actions, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := act.Hub().HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(res.Body)
}
