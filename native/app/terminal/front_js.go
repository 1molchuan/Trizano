package terminal

import (
	"syscall/js"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
)

// inFront says the page is in front: in sight, and the browser's window has
// the keyboard. The window's own active state will not do: it is off while
// xterm.js, beside the canvas, has the keyboard.
func inFront(c *ui.Context) bool {
	return !screen.Hidden(c).Peek() && js.Global().Get("document").Call("hasFocus").Bool()
}
