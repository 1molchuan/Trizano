package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// palette holds the variables of web/src/index.css that the native parts
// use, from the codex variant the web app shows by default, so that they
// look as the page beside them.
type palette struct {
	background, sidebar, foreground, muted, border, accent, selected, ring,
	primary, primaryText, added, deleted, warning string
}

var light = palette{
	background: "#ffffff", sidebar: "#f6f7f9", foreground: "#111318", muted: "#6b7280",
	border: "#0f172a14", accent: "#0f172a0d", selected: "#2563eb18", ring: "#2563eb",
	primary: "#111318", primaryText: "#ffffff", added: "#15803d", deleted: "#b91c1c", warning: "#d97706",
}

var dark = palette{
	background: "#141518", sidebar: "#0e0f12", foreground: "#eceef2", muted: "#7a8191",
	border: "#ffffff12", accent: "#ffffff0e", selected: "#ffffff1a", ring: "#5b8ef4",
	primary: "#eef0f4", primaryText: "#0e0f12", added: "#4ade80", deleted: "#f87171", warning: "#f59e0b",
}

// look is a palette made into the themes of the window and of its editors.
type look struct {
	ui                                        *ui.Theme
	code                                      *editor.Theme
	sidebar, accent, selected, added, deleted ui.Color
}

func newLook(base *ui.Theme, p palette) look {
	t := *base
	t.Background, t.Text, t.TextMuted, t.Border = ui.Hex(p.background), ui.Hex(p.foreground), ui.Hex(p.muted), ui.Hex(p.border)
	t.Surface, t.SurfaceHover, t.SurfacePressed = ui.Hex(p.accent), ui.Hex(p.selected), ui.Hex(p.selected)
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = ui.Hex(p.primary), ui.Hex(p.primary), ui.Hex(p.primary), ui.Hex(p.primaryText)
	t.Focus, t.Warning, t.Font, t.FontSize = ui.Hex(p.ring), ui.Hex(p.warning), sans, 13
	code := editor.DefaultTheme(&t)
	code.Background, code.ActiveLine = t.Background, ui.Hex(p.accent)
	code.Added, code.Deleted = ui.Hex(p.added), ui.Hex(p.deleted)
	return look{ui: &t, code: code, sidebar: ui.Hex(p.sidebar), accent: ui.Hex(p.accent), selected: ui.Hex(p.selected),
		added: ui.Hex(p.added), deleted: ui.Hex(p.deleted)}
}

// looks are the light and the dark one, by Theme.Dark.
var looks = map[bool]look{false: newLook(ui.LightTheme(), light), true: newLook(ui.DarkTheme(), dark)}

// sans is --font-sans.
const sans = "Maple Mono CN, Maple Mono, system-ui, Segoe UI Variable Text, Segoe UI, Roboto, PingFang SC, Hiragino Sans GB, Microsoft YaHei, sans-serif"

// mono is --font-mono-stack, at 13 DIPs as --code-font-size.
var mono = ui.Font{Family: "Maple Mono CN, Maple Mono, SF Mono, Menlo, Consolas, PingFang SC, Microsoft YaHei, monospace", Size: 13}
