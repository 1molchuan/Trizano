package settings

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
)

// An external editor's ID is also its URL scheme.
type ExternalEditor struct {
	ID    Editor
	Title string
}

// EditorLinks are the built-in URL adapters, in preference order.
var EditorLinks = []ExternalEditor{
	{EditorVSCode, "VS Code"},
	{EditorCursor, "Cursor"},
	{EditorWindsurf, "Windsurf"},
	{EditorVSCodeInsiders, "VS Code Insiders"},
	{EditorZed, "Zed"},
}

// PreferredEditor preserves a saved preference when its app is unavailable.
func (s *Settings) PreferredEditor() ExternalEditor {
	editors, preferred := s.Editors.Get(), s.Editor.Get()
	for _, ed := range editors {
		if ed.ID == preferred {
			return ed
		}
	}
	if len(editors) == 0 {
		return ExternalEditor{}
	}
	return editors[0]
}

func (s *Settings) CanOpenIn(c *ui.Context) bool {
	return len(s.Editors.Get()) > 0 && (c.Size().Get().Width >= screen.WideMin || c.Preferences().Pointer != ui.PointerCoarse)
}

func (s *Settings) EditorStatus() string {
	if s.Editors.Get() == nil {
		return "正在探测本机编辑器…"
	}
	return "未检测到可用的外部编辑器"
}
