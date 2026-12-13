package editor

import (
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/snippets"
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
	// Vim is the status of the Vim mode of the editor shown, nil while the mode
	// is off or none shows.
	Vim *ui.Signal[*VimStatus]
	// Edits counts the changes of the text of the file shown, and is 0 while
	// none shows.
	Edits *ui.Signal[uint64]
	cur   *control
	// curVim is the Vim mode of the view shown, and vimBar says a status bar
	// has the place of its command bar.
	curVim *vimMode
	vimBar bool
	// menu opens the status bar's menu of encodings, nil while there is no
	// status bar; menus tells so, for what offers it.
	menu  func()
	menus *ui.Signal[bool]
}

// control is what a view of the editor does for the handle.
type control struct {
	run         func(editor.Command)
	convert     func(tabs bool)
	tabSize     func(int)
	spaces      func(bool)
	eol         func(string)
	language    func(string)
	revealPoint func(line, column int)
	goTop       func(line int)
	text        func() string
	// snippet puts a snippet in place of the selection, and says whether the
	// file has snippets at all.
	snippet func(snippets.Snippet)
	snips   func() bool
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
		h = &Handle{Status: ui.NewSignalFunc[*Status](nil, func(a, b *Status) bool { return a == b || a != nil && b != nil && *a == *b }), Vim: ui.NewSignal[*VimStatus](nil), Edits: ui.NewSignal(uint64(0)), menus: ui.NewSignal(false)}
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

// Trigger runs an action of the editor by its Monaco id, or a command of
// MyGo's editor by its name, with the focus in it.
func (h *Handle) Trigger(action string) {
	if h.cur != nil {
		cmd, ok := actions[action]
		if !ok {
			cmd, _ = editor.CommandNamed(action)
		}
		h.cur.run(cmd)
	}
}

// ConvertIndent makes the indentation of the file's lines tabs, or spaces,
// as one step of undo.
func (h *Handle) ConvertIndent(tabs bool) {
	if h.cur != nil {
		h.cur.convert(tabs)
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

// GoToLine puts the caret at the start of a line from 1, as far as the file
// has it, with the line at the top of the editor and the focus in it.
func (h *Handle) GoToLine(line int) {
	if h.cur != nil {
		h.cur.goTop(line)
	}
}

// Text is the text of the file shown, as its buffer holds it: read it where
// Edits says it changed.
func (h *Handle) Text() string {
	if h.cur == nil {
		return ""
	}
	return h.cur.text()
}

// take makes a view's control the handle's, until the view goes; version
// and status are what the view shows, which the handle follows while it is
// the one.
func (h *Handle) take(ctl *control, version func() uint64, status func() *Status) {
	h.cur = ctl
	ui.Watch(version, func(v, _ uint64) {
		if h.cur == ctl {
			h.Edits.Set(v)
		}
	})
	ui.Watch(status, func(st, _ *Status) {
		if h.cur == ctl {
			h.Status.Set(st)
		}
	})
	ui.OnCleanup(func() {
		if h.cur == ctl {
			h.cur = nil
			h.Status.Set(nil)
			h.Edits.Set(0)
		}
	})
}

// CanInsertSnippet says the file shown takes code snippets, as one of a
// workspace the editor makes does: not a large file, a setting's document or
// one outside the workspace.
func (h *Handle) CanInsertSnippet() bool { return h.cur != nil && h.cur.snips() }

// InsertSnippet puts a snippet in the file shown, in place of the selection,
// which it wraps when its body has the selection in it.
func (h *Handle) InsertSnippet(sn snippets.Snippet) {
	if h.cur != nil {
		h.cur.snippet(sn)
	}
}

// IsMarkdown says a language id, as Status.Language has it, is Markdown's:
// "md" and "markdown" both are.
func IsMarkdown(language string) bool { return canonical(language) == "markdown" }
