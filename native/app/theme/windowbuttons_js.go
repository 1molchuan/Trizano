//go:build js

package theme

import "github.com/egoist/mygo/ui"

// bindWindowButtons does nothing in a browser, which has no window controls
// of its own to draw.
func bindWindowButtons(ui.Reader[bool]) {}
