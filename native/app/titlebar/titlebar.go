// Package titlebar is the title bar the desktop app draws itself: its window
// hides the system's, so the headers along the window's top edge drag the
// window, and those at its corners keep clear of the system's buttons (the web's
// data-drag-region, onDesktopDragMouseDown and titlebar-inset-start/end). Where
// there is no desktop shell, as in a browser, it does nothing.
package titlebar

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/shell"
)

// Active says the window draws its own title bar.
func Active() bool { return shell.Current != nil }

// gutter is a header's px-3, which stays beside the buttons' room
// (titlebar-inset-start/end add 0.75rem to it).
const gutter = 12

// Handle makes the header it is the first child of drag the window, and
// maximize it by a double click, while drag holds (nil: always). It lies
// beneath the header's other children, which keep their presses.
func Handle(drag func() bool) {
	if shell.Current == nil {
		return
	}
	if drag == nil {
		drag = func() bool { return true }
	}
	ui.Show(drag, func() {
		ui.Box().DragWindow().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0))
	})
}

// Strip is a strip along the window's top edge, height tall, that drags it,
// for a page with no header of its own: the first thing the page draws, so
// that all it draws is above it.
func Strip(height float32) {
	if shell.Current == nil {
		return
	}
	ui.Box().DragWindow().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(height))
}

// Inset keeps a header clear of the window's buttons: where start (end)
// holds, the padding at its left (right) is the room they take plus the
// header's px-3; else it is what the header has, from (to).
func Inset(start, end func() bool, from, to float32) s.Attr {
	if shell.Current == nil {
		return s.Of()
	}
	bar := ui.Current().TitleBar()
	room := func(on func() bool, base float32, side func(ui.TitleBar) float32) float32 {
		if on != nil && on() {
			return side(bar.Get()) + gutter
		}
		return base
	}
	return s.Dynamic(func() s.Attr {
		return s.Of(
			s.PaddingLeft(room(start, from, func(b ui.TitleBar) float32 { return b.Left })),
			s.PaddingRight(room(end, to, func(b ui.TitleBar) float32 { return b.Right })),
		)
	})
}

// Always is the condition of a header that is at the window's corner whatever
// the layout.
func Always() bool { return true }
