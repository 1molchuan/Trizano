package theme

import s "github.com/egoist/mygo/style"

// The Git pane's tokens: the tints of lines added and deleted
// (--diff-addition, --diff-deletion), success's words and surface, and the
// faces of the info and error badges (--info and --destructive at 8%, 16%
// in the dark, as the web's Badge).
var (
	DiffAddBg         = prop("--diff-addition")
	DiffDelBg         = prop("--diff-deletion")
	SuccessForeground = prop("--success-foreground")
	SuccessSurface    = prop("--success-surface")
	InfoBadge         = dyn(func(v Vars, dark bool) s.Color { return badge(v, dark, "--info") })
	ErrorBadge        = dyn(func(v Vars, dark bool) s.Color { return badge(v, dark, "--destructive") })
)

// badge is a token at 8%, 16% in the dark.
func badge(v Vars, dark bool, name string) s.Color {
	if dark {
		return v.Color(name).Alpha(0.16)
	}
	return v.Color(name).Alpha(0.08)
}
