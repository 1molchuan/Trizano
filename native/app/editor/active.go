package editor

import (
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/egoist/mygo/ui/editor"
)

// Status is what the status bar shows of the editor in use (EditorStatus):
// the caret's line and column from 1, the column in UTF-16 units as the
// web's, the indentation, the line ending ("LF" or "CRLF") and the
// language's id.
type Status struct {
	WsKey, Path  string
	Line, Column int
	TabSize      int
	InsertSpaces bool
	EOL          string
	Language     string
}

// Handle is the editor shown last, for the IDE's menus, status bar and
// command palette, which act on it without holding it (activeEditor). Its
// methods do nothing while none shows.
type Handle struct {
	// Status is nil while no editor shows.
	Status *ui.Signal[*Status]
	cur    *control
}

// control is what a view of the editor does for the handle.
type control struct {
	run         func(editor.Command)
	tabSize     func(int)
	spaces      func(bool)
	eol         func(string)
	language    func(string)
	revealPoint func(line, column int)
}

var (
	handlesMu sync.Mutex
	handles   = map[*ui.Context]*Handle{}
)

// Active returns the handle of the window whose view is being made.
func Active() *Handle {
	handlesMu.Lock()
	defer handlesMu.Unlock()
	c := ui.Current()
	h, ok := handles[c]
	if !ok {
		h = &Handle{Status: ui.NewSignalFunc[*Status](nil, func(a, b *Status) bool { return a == b || a != nil && b != nil && *a == *b })}
		handles[c] = h
		screen.OnClose(c, func() { handlesMu.Lock(); delete(handles, c); handlesMu.Unlock() })
	}
	return h
}

// actions are the Monaco ids of the actions the app's commands run, and the
// editor's commands that do them.
var actions = map[string]editor.Command{
	"undo":                                 editor.Undo,
	"redo":                                 editor.Redo,
	"actions.find":                         editor.Find,
	"editor.action.startFindReplaceAction": editor.FindReplace,
	"editor.action.selectAll":              editor.SelectAll,
	"editor.action.addSelectionToNextFindMatch": editor.SelectNext,
	"editor.action.insertCursorBelow":           editor.AddCursorBelow,
	"editor.action.gotoLine":                    editor.GoToLine,
}

// Trigger runs an action of the editor by its Monaco id, with the focus in
// it.
func (h *Handle) Trigger(action string) {
	if h.cur != nil {
		h.cur.run(actions[action])
	}
}

// SetTabSize and SetInsertSpaces change the file's indentation.
func (h *Handle) SetTabSize(n int) {
	if h.cur != nil {
		h.cur.tabSize(n)
	}
}

func (h *Handle) SetInsertSpaces(on bool) {
	if h.cur != nil {
		h.cur.spaces(on)
	}
}

// SetEOL changes the line ending of every line, "LF" or "CRLF", as an edit.
func (h *Handle) SetEOL(eol string) {
	if h.cur != nil {
		h.cur.eol(eol)
	}
}

// SetLanguage highlights the file as a language of Languages.
func (h *Handle) SetLanguage(id string) {
	if h.cur != nil {
		h.cur.language(id)
	}
}

// RevealPosition puts the caret at a line and a column from 1, as far as
// the file has them, in the middle of the editor, with the focus in it.
func (h *Handle) RevealPosition(line, column int) {
	if h.cur != nil {
		h.cur.revealPoint(line, column)
	}
}

// take makes a view's control the handle's, until the view goes; status is
// what the view shows, which the handle follows while it is the one.
func (h *Handle) take(ctl *control, status func() *Status) {
	h.cur = ctl
	ui.Watch(status, func(st, _ *Status) {
		if h.cur == ctl {
			h.Status.Set(st)
		}
	})
	ui.OnCleanup(func() {
		if h.cur == ctl {
			h.cur = nil
			h.Status.Set(nil)
		}
	})
}
