package theme

import s "github.com/egoist/mygo/style"

var (
	// DiffAddBg and DiffDelBg are --diff-addition and --diff-deletion: the
	// tints of added and deleted lines, under the review's buttons too.
	DiffAddBg = prop("--diff-addition")
	DiffDelBg = prop("--diff-deletion")
	// ShadowPanelSM is --shadow-panel-sm's drop, under a small control
	// floating over the editor; its ring is the control's border.
	ShadowPanelSM = s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(11, 11, 11, 0.06)}, s.BoxShadow{Y: 2, Blur: 8, Color: ShadowColor})
)

// CodeText is the foreground of code as the web highlights it, Shiki's
// github-light and github-dark-dimmed, in a light or a dark window: a plain
// color, for what mixes it with others, as the diff's separators do.
func CodeText(dark bool) s.Color {
	if dark {
		return s.Hex("#adbac7")
	}
	return s.Hex("#24292e")
}
