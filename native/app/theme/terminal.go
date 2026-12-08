package theme

import s "github.com/egoist/mygo/style"

// MonoStack is the page's monospaced fonts (--font-mono-stack): Maple Mono,
// then Symbols Nerd Font Mono for the icons of prompts that the system's
// fonts lack (registered on desktops, a @font-face of the page in
// browsers), then the systems' own.
const MonoStack = "Maple Mono CN, Maple Mono, Symbols Nerd Font Mono, SF Mono, Menlo, Consolas, PingFang SC, Microsoft YaHei, monospace"

// TerminalBackground is --terminal-background: the face of a terminal,
// around its grid too.
var TerminalBackground = prop("--terminal-background")

// TerminalColors are a terminal's colors in the palette a window shows,
// its --terminal-* tokens (xtermTheme.ts reads them).
type TerminalColors struct {
	Background, Foreground, Cursor, Selection s.Color
}

func terminalOf(v Vars) TerminalColors {
	return TerminalColors{v.Color("--terminal-background"), v.Color("--terminal-foreground"), v.Color("--terminal-cursor"), v.Color("--terminal-selection")}
}
