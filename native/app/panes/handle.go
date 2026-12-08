package panes

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

// keyStep is how far an arrow key moves a handle, as the web's 16px.
const keyStep = 16

var (
	handleLine = s.Of(s.NoShrink(true), s.Background(theme.Divider), s.ZIndex(10),
		s.Hover(s.Background(s.Palette.Focus.Alpha(0.6))), s.FocusVisible(s.Background(s.Palette.Focus)))
	handleDragging = s.Background(s.Palette.Focus)
	handleV        = s.Of(handleLine, s.Width(1), s.Align(s.Stretch))
	handleH        = s.Of(handleLine, s.Height(1))
	// The grip reaches 3 DIPs past the line on either side.
	gripV = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(-3), s.Right(-3), s.Cursor(s.CursorResizeColumn))
	gripH = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(-3), s.Bottom(-3), s.Cursor(s.CursorResizeRow))
)

// Handle is a 1 DIP dividing line with a 7 DIP grip (ResizeHandle),
// vertical between things side by side. While it is dragged, drag gets how
// far it is from where the drag began, in DIPs (right or down is positive);
// releasing it, or losing the pointer, commits once with the final offset.
// The arrow keys move it 16 DIPs at a time, each a drag of its own.
func Handle(vertical bool, label string, drag, commit func(offset float32)) ui.Element {
	dragging := ui.NewSignal(false)
	var start, offset float32
	at := func(p ui.Point) float32 {
		if vertical {
			return p.X
		}
		return p.Y
	}
	line, grip, back, ahead := handleH, gripH, ui.KeyUp, ui.KeyDown
	if vertical {
		line, grip, back, ahead = handleV, gripV, ui.KeyLeft, ui.KeyRight
	}
	return ui.Box().Style(line, s.When(dragging, handleDragging)).Role(ui.RoleSplitter).Label(label).Focusable().
		OnKey(func(ev ui.KeyEvent) bool {
			step := map[ui.Key]float32{back: -keyStep, ahead: keyStep}[ev.Key]
			if step == 0 {
				return false
			}
			drag(step)
			commit(step)
			return true
		}).
		Children(func() {
			ui.Box().Style(grip).OnPointer(func(ev ui.PointerEvent) {
				switch {
				case ev.Kind == ui.PointerPress && ev.Button == 0:
					start, offset = at(ev.Window), 0
					dragging.Set(true)
				case !dragging.Peek():
				case ev.Kind == ui.PointerMove:
					offset = at(ev.Window) - start
					drag(offset)
				case ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel:
					dragging.Set(false)
					drag(offset)
					commit(offset)
				}
			})
		})
}
