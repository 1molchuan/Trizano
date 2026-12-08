// Package app is the window's view: the sessions on the left, the open
// session's timeline and the composer on the right.
package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/state"
)

// toastTime is how long an error stays up; long enough to read a sentence.
const toastTime = 8 * time.Second

var (
	window = s.Of(s.Width(s.Fill), s.Height(s.Fill), theme.Body, s.Background(s.Palette.Background))
	panes  = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinHeight(0))
	// The sidebar is a pane of its own color, a line at its right while the
	// open session shows beside it.
	sideBox  = s.Of(s.MinHeight(0), s.Background(theme.Sidebar))
	side     = s.Of(sideBox, s.Width(theme.SidebarWidth), s.NoShrink(true), s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.SidebarBorder))
	sideAll  = s.Of(sideBox, s.Grow(1), s.MinWidth(0))
	main     = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	empty    = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted))
	footer   = s.Of(s.Height(32), s.Padding(0, 8), s.Gap(6), s.Justify(s.End), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.SidebarBorder), theme.Text2XS, s.TextColor(s.Palette.TextMuted))
	streamOK = s.Background(s.Palette.Success)
)

// View makes the window's content.
func View(m *state.App, act state.Actions) {
	c := ui.Current()
	size := c.Size()
	wide := ui.NewMemo(func() bool { return size.Get().Width >= screen.WideMin })
	hasOpen := ui.NewMemo(func() bool { return m.Open.Get() != (state.SessionKey{}) })

	ui.WatchFunc(m.Failure.Get, func(err, _ error) {
		if err != nil {
			c.AddToast(ui.Toast{Description: err.Error(), Type: "error", Timeout: toastTime})
		}
	}, nil)

	ui.Row().Style(window, panes).Children(func() {
		// Narrow, the list and the open session take turns.
		ui.Column().Style(s.Dynamic(func() s.Attr {
			if wide.Get() {
				return side
			}
			return sideAll
		})).Hidden(func() bool { return !wide.Get() && hasOpen.Get() }).Children(func() {
			sidebar.View(m, act)
			stream(m)
		})
		ui.Column().Style(main).Hidden(func() bool { return !wide.Get() && !hasOpen.Get() }).Children(func() {
			ui.Show(hasOpen, func() {
				header(m, wide)
				timeline.View(m, act)
				composer.View(m, act)
			}, func() {
				ui.Column().Style(empty).Children(func() { ui.Text("选择一个会话") })
			})
		})
	})
}

// stream is the state of the connection to the hub, at the foot of the
// sidebar as the web's footer has it: a dot, and words while it is down.
func stream(m *state.App) {
	ui.Row().Style(footer).Children(func() {
		ui.Box().Style(theme.Dot, s.Dynamic(func() s.Attr {
			switch m.Stream.Get() {
			case state.Live:
				return streamOK
			case state.Reconnecting:
				return s.Background(s.Palette.Warning)
			}
			return s.Background(s.Palette.TextMuted)
		}))
		ui.Text(func() string {
			switch m.Stream.Get() {
			case state.Connecting:
				return "连接中…"
			case state.Reconnecting:
				return "重连中…"
			}
			return ""
		}).Hidden(func() bool { return m.Stream.Get() == state.Live })
	})
}
