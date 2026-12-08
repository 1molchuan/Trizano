// Package app is the window's view: the sessions on the left, the open
// session's timeline and the composer on the right.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/state"
)

var (
	window = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal))
	side   = s.Of(s.Width(280), s.NoShrink(true))
	main   = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
)

// View makes the window's content.
func View(m *state.App, act state.Actions) {
	ui.Row().Style(window).Children(func() {
		ui.Column().Style(side).Children(func() { sidebar.View(m, act) })
		ui.Column().Style(main).Children(func() {
			timeline.View(m, act)
			composer.View(m, act)
		})
	})
}
