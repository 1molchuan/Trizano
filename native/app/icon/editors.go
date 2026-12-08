package icon

import "github.com/egoist/mygo/ui"

// Editors are the marks of the editors "open in" starts, by the device
// setting's value (openIn.tsx's EDITORS): Image ones in their own colors,
// the others in the text's. Windsurf's is lucide's waves.
var Editors = map[string]struct {
	Image *ui.SVG
	Icon  *ui.SVG
}{
	"vscode":          {Image: svg("brand/vscode.svg")},
	"vscode-insiders": {Image: svg("brand/vscode-insiders.svg")},
	"cursor":          {Icon: svg("brand/cursor.svg")},
	"windsurf":        {Icon: Waves},
	"zed":             {Icon: svg("brand/zed.svg")},
}
