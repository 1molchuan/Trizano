//go:build !js

package keys

// The keys of zooming the window: the desktop's own, as the web's browser
// has them for its page.
const (
	zoomInKeys      = "mod+="
	zoomInShiftKeys = "mod+shift+="
	zoomOutKeys     = "mod+-"
	zoomResetKeys   = "mod+0"
)
