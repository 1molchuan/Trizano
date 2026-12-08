// Package app is the window's view: the sessions on the left, the open
// session's timeline and the composer on the right.
package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/state"
)

// wideMin is the width in DIPs from which the sessions and the open session
// show side by side: 280 for the list leaves 440 for a timeline, and a phone
// held upright is under 450.
const wideMin = 720

// toastTime is how long an error stays up; long enough to read a sentence.
const toastTime = 8 * time.Second

var (
	window  = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	panes   = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinHeight(0))
	side    = s.Of(s.Width(280), s.NoShrink(true), s.MinHeight(0))
	sideAll = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	main    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	banner  = s.Of(s.Padding(6, 12), s.Background(s.Palette.Warning), s.TextColor(s.Palette.AccentText), s.FontSize(12))
	empty   = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted))
)

// View makes the window's content.
func View(m *state.App, act state.Actions) {
	c := ui.Current()
	size := c.Size()
	wide := ui.NewMemo(func() bool { return size.Get().Width >= wideMin })
	hasOpen := ui.NewMemo(func() bool { return m.Open.Get() != (state.SessionKey{}) })

	ui.WatchFunc(m.Failure.Get, func(err, _ error) {
		if err != nil {
			c.AddToast(ui.Toast{Description: err.Error(), Type: "error", Timeout: toastTime})
		}
	}, nil)

	ui.Column().Style(window).Children(func() {
		ui.Show(func() bool { return m.Stream.Get() != state.Live }, func() {
			ui.Text(func() string {
				if m.Stream.Get() == state.Reconnecting {
					return "重连中…"
				}
				return "连接中…"
			}).Style(banner)
		})
		ui.Row().Style(panes).Children(func() {
			// Narrow, the list and the open session take turns.
			ui.Column().Style(s.Dynamic(func() s.Attr {
				if wide.Get() {
					return side
				}
				return sideAll
			})).Hidden(func() bool { return !wide.Get() && hasOpen.Get() }).Children(func() { sidebar.View(m, act) })
			ui.Divider().Hidden(func() bool { return !wide.Get() })
			ui.Column().Style(main).Hidden(func() bool { return !wide.Get() && !hasOpen.Get() }).Children(func() {
				ui.Show(hasOpen, func() {
					header(m, wide)
					timeline.View(m, act)
					composer.View(m, act)
				}, func() {
					ui.Text("选择一个会话").Style(empty)
				})
			})
		})
	})
}
