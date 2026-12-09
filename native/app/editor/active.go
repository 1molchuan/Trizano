package editor

import (
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Status is what the status bar shows of the editor in use (EditorStatus):
// the caret's line and column from 1, the column in UTF-16 units as the
// web's, the indentation, the line ending ("LF" or "CRLF") and the
// language's id, and the encoding the file is in (Entry.Encoding) with
// whether it is lossy.
type Status struct {
	WsKey, Path  string
	Line, Column int
	TabSize      int
	InsertSpaces bool
	EOL          string
	Language     string
	Encoding     string
	Lossy        bool
}

// Handle is the editor shown last, for the IDE's menus, status bar and
// command palette, which act on it without holding it (activeEditor). Its
// methods do nothing while none shows.
type Handle struct {
	// Status is nil while no editor shows.
	Status *ui.Signal[*Status]
	cur    *control
	// menu opens the status bar's menu of encodings, nil while there is no
	// status bar; menus tells so, for what offers it.
	menu  func()
	menus *ui.Signal[bool]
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
		h = &Handle{Status: ui.NewSignalFunc[*Status](nil, func(a, b *Status) bool { return a == b || a != nil && b != nil && *a == *b }), menus: ui.NewSignal(false)}
		handles[c] = h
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

// ServeEncodingMenu says the status bar being made has a menu of encodings,
// which open opens, for as long as it shows.
func (h *Handle) ServeEncodingMenu(open func()) {
	h.menu = open
	ui.Watch(func() bool { return true }, func(bool, bool) { h.menus.Set(true) })
	ui.OnCleanup(func() {
		h.menu = nil
		h.menus.Set(false)
	})
}

// HasEncodingMenu tells whether a status bar offers the menu of encodings;
// a binding reading it follows that.
func (h *Handle) HasEncodingMenu() bool { return h.menus.Get() }

// OpenEncodingMenu opens the status bar's menu of encodings.
func (h *Handle) OpenEncodingMenu() { h.menu() }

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
