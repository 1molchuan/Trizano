package editor

import "github.com/egoist/mygo/ui/editor"

// VimShape is the shape of the carets of the editor in use, and whether its
// input methods are off.
func VimShape(h *Handle) (shape string, noInputMethod bool) {
	st := h.curVim.st
	return map[editor.CursorShape]string{editor.CursorBar: "bar", editor.CursorBlock: "block", editor.CursorUnderline: "underline"}[st.CursorShape], st.NoInputMethod
}

// ShownState is the state of MyGo's editor the handle's plain editor shows.
func ShownState(h *Handle) *editor.State { return h.curVim.st }

// IndentEdits are the edits that make the indentation of a text spaces or
// tabs, applied to it.
func IndentEdits(text string, size int, tabs bool) string {
	edits := indentEdits(text, size, tabs)
	b := editor.NewBuffer(text)
	b.Edit(edits...)
	return b.String()
}
