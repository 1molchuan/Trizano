package theme

import s "github.com/egoist/mygo/style"

// Tokens of the knowledge pane's: --success-surface and --success-foreground
// (a plan whose steps are all done), and a dialog's backdrop, bg-white/48
// (bg-black/28 in the dark).
var (
	SuccessSurface    = prop("--success-surface")
	SuccessForeground = prop("--success-foreground")
	Scrim             = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
)

// FieldFace is the face of a field and of an outlined badge: the
// background, --input at 32% in the dark.
var FieldFace = fieldFace
