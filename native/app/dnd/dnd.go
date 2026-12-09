// Package dnd names what is dragged within the window, for the views that
// let go of it and the ones that take it: a session's row dropped on a pane
// of the split, or on the composer; a file of the tree dropped on the
// composer. See docs/ui/drag-and-drop.md of MyGo for Element.Drag and OnDrop.
package dnd

import (
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
)

// Session is a session dragged by its row.
type Session struct {
	Key state.SessionKey
}

// Terminal is a terminal dragged by its row; Name is its resource name.
type Terminal struct {
	Node string
	Name string
}

// File is a file or a directory of a workspace dragged from the file tree;
// Path is relative to the workspace.
type File struct {
	Node      string
	Workspace string
	Path      string
	Dir       bool
}

// Forget has MyGo let go of the drop handlers of the window's elements that
// went, as the frame ends: it keeps them, and all they hold (a file pane, a
// terminal's screen), until a drop target's data formats change. A data drop
// of no formats on the window's root changes them, and takes nothing. Call it
// as a component whose elements take files goes.
func Forget(c *ui.Context) { c.Root().OnDataDrop(transfer.DropOptions{}, nil) }
