package editor

import (
	"strings"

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

// pathEntries are the context menu's items of the file's path: copying it,
// whole or from the workspace, and showing the file in the tree; none for a
// document of this device, which has no path to give.
func (v *view) pathEntries() (copies []menuEntry, reveal []menuEntry) {
	t := v.tab
	if t.OnCopyPath == nil {
		return nil, nil
	}
	return []menuEntry{{"复制路径", "", func() { t.OnCopyPath(false) }}, {"复制相对路径", "", func() { t.OnCopyPath(true) }}},
		[]menuEntry{{"在文件树中显示", "", t.OnReveal}}
}
