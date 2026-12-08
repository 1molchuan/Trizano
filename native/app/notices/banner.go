package notices

import (
	"net/url"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

const (
	// showAfter is how long the stream stays down before the banner shows
	// (decentralization-spec S18.4).
	showAfter = 10 * time.Second
	// maxLinks is how many other entries the banner offers.
	maxLinks = 3
)

var (
	// The bar: border-b border-warning/30 bg-warning/10 px-3 py-2 text-xs,
	// gap-3; px-4 from sm.
	bar     = s.Of(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.NoShrink(true), s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Warning.Alpha(0.3)), s.Background(s.Palette.Warning.Alpha(0.1)), theme.TextXS, s.TextColor(theme.WarningForeground))
	barWide = s.Padding(8, 16)
	words   = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(8), s.GapY(4), s.MinWidth(0))
	// A link: font-medium underline underline-offset-2, the text's color on
	// hover.
	link    = s.Of(s.FontWeight(s.Medium), s.TextColor(theme.WarningForeground), s.Underline(true), s.UnderlineOffset(2), s.Hover(s.TextColor(s.Palette.Text)))
	shut    = s.Of(theme.Ghost, theme.ButtonIconXS, s.NoShrink(true), s.TextColor(theme.WarningForeground), s.Hover(s.TextColor(s.Palette.Text)))
	bigShut = s.Of(s.Width(28), s.Height(28))
)

// Banner offers the other entries of the roster while the stream to this one
// has been down for ten seconds: the web client's EntryFallbackBanner. current
// is this entry's origin, which is left out. Closing it lasts until the stream
// is back. Show it in browsers alone: the desktop app changes entries itself.
func Banner(m *state.App, current string) {
	c := ui.Current()
	delayed, dismissed := ui.NewSignal(false), ui.NewSignal(false)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(m.Stream.Get, func(st, _ state.StreamState) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if st != state.Reconnecting {
			delayed.Set(false)
			dismissed.Set(false)
			return
		}
		cancel = c.After(showAfter, func() { delayed.Set(true) })
	})
	others := ui.NewMemoFunc(func() []*hubv1.Entry {
		var out []*hubv1.Entry
		for _, e := range m.Entries.Get() {
			if e.GetOrigin() != current {
				out = append(out, e)
			}
		}
		return out[:min(len(out), maxLinks)]
	}, slices.Equal)
	ui.Show(func() bool { return delayed.Get() && !dismissed.Get() && len(others.Get()) > 0 }, func() {
		ui.Row().Style(bar, s.Dynamic(func() s.Attr {
			if c.Size().Get().Width >= sm {
				return barWide
			}
			return s.Of()
		})).Role(ui.RoleStatus).Children(func() {
			ui.Row().Style(words).Children(func() {
				ui.Text("当前入口暂时连不上，可以改用其他入口：")
				ui.For(others, func(e *hubv1.Entry) *hubv1.Entry { return e }, func(e *hubv1.Entry) {
					ui.Link(e.GetTitle()+"（"+host(e.GetOrigin())+"）↗", e.GetOrigin()).Style(link)
				})
			})
			ui.Button("").Label("关闭提示").Style(shut, s.Dynamic(func() s.Attr {
				if c.Size().Get().Width >= sm {
					return s.Of()
				}
				return bigShut
			})).OnClick(func() { dismissed.Set(true) }).Children(func() { icon.Of(icon.X, 14) })
		})
	})
}

// host is the host and port of an origin: the URL's host.
func host(origin string) string {
	u, err := url.Parse(origin)
	if err != nil {
		panic(err)
	}
	return u.Host
}
