package terminal

import s "github.com/egoist/mygo/style"

// ansi are the 16 colors programs use, in a light window and a dark one
// (xtermTheme.ts): Claude's palette, with a cyan of the same saturation,
// which it lacks. Black, red, green, yellow, blue, magenta, cyan and white,
// then their bright kinds.
var ansi = [2][16]string{
	{"#1a1a1a", "#ff3a30", "#1e9e3c", "#98801f", "#0073e6", "#cd2054", "#1b8da6", "#999999",
		"#666666", "#ff5047", "#1e9e3c", "#98801f", "#0078f0", "#8e6bd9", "#2aa9c4", "#d6d6d6"},
	{"#262626", "#ff3a30", "#32d74b", "#ffd014", "#0099ff", "#ff2c56", "#3cc3db", "#a6a6a6",
		"#525252", "#ff5047", "#32d74b", "#ffd014", "#0087ee", "#b796ff", "#5ad4e8", "#ededed"},
}

// paletteOf is the 16 colors of a light window or a dark one.
func paletteOf(dark bool) (out [16]s.Color) {
	i := 0
	if dark {
		i = 1
	}
	for n, hex := range ansi[i] {
		out[n] = s.Hex(hex)
	}
	return out
}
