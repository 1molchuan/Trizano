package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// indentEdits are the edits that make the indentation of each line's start
// spaces or tabs, as wide as it was with a tab taking it to the next multiple
// of size: tabs fill what they can, and spaces the rest. What is in a line
// after its indentation stays as it is.
func indentEdits(text string, size int, tabs bool) []editor.Edit {
	var edits []editor.Edit
	at := 0
	for _, line := range strings.Split(text, "\n") {
		width := len(line) - len(strings.TrimLeft(line, " \t"))
		columns := 0
		for _, c := range line[:width] {
			if c == '\t' {
				columns += size - columns%size
			} else {
				columns++
			}
		}
		indent := strings.Repeat(" ", columns)
		if tabs {
			indent = strings.Repeat("\t", columns/size) + strings.Repeat(" ", columns%size)
		}
		if indent != line[:width] {
			edits = append(edits, editor.Edit{Start: at, End: at + width, Text: indent})
		}
		at += len(line) + 1
	}
	return edits
}

// convertIndent makes the indentation of the file's lines tabs or spaces, as
// wide as the file's indentation is, as one step of undo.
func (v *view) convertIndent(e *Entry, tabs bool) {
	e.Buffer.Edit(indentEdits(e.Buffer.String(), v.indentationOf(e).tabSize, tabs)...)
}

// pathMenu adds to the editor's context menu what the file's path allows,
// after the items already in it: copying it, whole or from the workspace, and
// showing the file in the tree. A document of this device has no path to give.
func (v *view) pathMenu(st *editor.State) {
	t := v.tab
	if t.OnCopyPath == nil {
		return
	}
	more := st.ContextMenu
	st.ContextMenu = func(m *ui.Menu) {
		more(m)
		m.Separator()
		m.Item("复制路径").OnClick(func() { t.OnCopyPath(false) })
		m.Item("复制相对路径").OnClick(func() { t.OnCopyPath(true) })
		m.Item("在文件树中显示").OnClick(t.OnReveal)
	}
}
