package editor

import "github.com/egoist/mygo/ui/editor"

// VimShape is the shape of the carets of the editor in use, and whether its
// input methods are off.
func VimShape(h *Handle) (shape string, noInputMethod bool) {
	st := h.curVim.st
	return map[editor.CursorShape]string{editor.CursorBar: "bar", editor.CursorBlock: "block", editor.CursorUnderline: "underline"}[st.CursorShape], st.NoInputMethod
}
