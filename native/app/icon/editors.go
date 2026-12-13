package icon

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var editorMarks = map[string]*ui.SVG{
	"vscode":          svg("brand/vscode.svg"),
	"vscode-insiders": svg("brand/vscode-insiders.svg"),
	"cursor":          svg("brand/cursor.svg"),
	"windsurf":        Waves,
	"zed":             svg("brand/zed.svg"),
}

// Editor draws VS Code marks in their original colors and other marks in the text color.
func Editor(id string, size float32) ui.Element {
	mark := editorMarks[id]
	switch id {
	case "vscode", "vscode-insiders":
		return ui.Image(mark).Style(s.Width(size), s.Height(size), s.NoShrink(true))
	}
	if mark == nil {
		mark = CodeXml
	}
	return Of(mark, size)
}
