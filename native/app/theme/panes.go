package theme

import s "github.com/egoist/mygo/style"

// The split stage's and the panes' looks.
var (
	// ShadowPanel is --shadow-panel's drop (--popover-drop, the codex
	// palette's: deeper in the dark) under a column floating over the chat;
	// its ring is the column's border.
	ShadowPanel = s.Shadow(
		s.BoxShadow{Y: 8, Blur: 24, Color: s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(0, 0, 0, 0.32))},
		s.BoxShadow{Y: 2, Blur: 6, Color: s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(0, 0, 0, 0.2))},
	)
	// Backdrop is a sheet's backdrop, bg-black/32 (whose blur MyGo does not
	// draw).
	Backdrop = s.RGBA(0, 0, 0, 0.32)
	// Glass is .glass-surface, --card at 82% (whose blur MyGo does not draw).
	Glass = Card.Alpha(0.82)
)
