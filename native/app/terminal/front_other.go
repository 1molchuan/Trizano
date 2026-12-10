//go:build !js

package terminal

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
)

// inFront says the window is in front: active, and in sight.
func inFront(c *ui.Context) bool { return c.WindowActive().Peek() && !screen.Hidden(c).Peek() }
