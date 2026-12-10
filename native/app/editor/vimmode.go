package editor

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/vim"
)

// VimStatus is what the status bar tells of the Vim mode of the editor in
// use; the handle has none while the mode is off.
type VimStatus struct {
	// Mode is NORMAL, INSERT, VISUAL or V-LINE.
	Mode string
	// Pending is the keys typed of a command not yet done, as "2d".
	Pending string
	// Message says why the last command did not run, for a few seconds.
	Message string
	// Prompt is ":", "/" or "?" while the command bar takes a line, else "".
	Prompt string
}

// messageTime is how long the status bar keeps the words of a command that
// did not run: long enough to read a short sentence.
const messageTime = 3 * time.Second

// vimMode is the Vim mode of one plain editor: the session of vim's keys, and
// the editor it acts on. The editor's keys come to it first (key, input).
type vimMode struct {
	v    *view
	e    *Entry
	st   *editor.State
	sess vim.Session
	// focus gives the focus back to the editor.
	focus func()
	// on follows the device setting; the rest of the fields mean something
	// only while it is.
	on bool
	// sel is where the selection was left, which tells one moved from outside.
	sel     editor.Selection
	snap    *ui.Signal[*VimStatus]
	cleared func()
}

// vimOf makes the editor st take its keys as Vim's modes do while the setting
// asks, and tells the handle of the window of its status.
func (v *view) vimOf(e *Entry, st *editor.State) *vimMode {
	vm := &vimMode{v: v, e: e, st: st, snap: ui.NewSignalFunc[*VimStatus](nil, func(a, b *VimStatus) bool { return a == b || a != nil && b != nil && *a == *b }), cleared: func() {}}
	st.OnInput = vm.input
	ui.Watch(v.set.EditorVim.Get, func(on, _ bool) { vm.enable(on) })
	Active().takeVim(vm)
	ui.OnCleanup(func() { vm.cleared() })
	return vm
}

// enable turns the mode on, in Normal mode, or off, leaving the editor as it
// was without it.
func (vm *vimMode) enable(on bool) {
	if vm.on == on {
		return
	}
	vm.on = on
	if !on {
		vm.sess = vim.Session{}
		vm.cleared()
		vm.sel = vm.st.Selection()
		vm.st.Select(vm.sel.Head, vm.sel.Head)
	}
	vm.refresh()
}

// shape is the shape of the carets and whether input methods are off, as the
// mode asks: the settings' shape while the mode is off and in Insert mode,
// where the person types, else a block, or an underline for a command waiting
// for its object.
func (vm *vimMode) shape() (editor.CursorShape, bool) {
	shape, noIME := shapes[vm.v.set.EditorCursorShape.Peek()], false
	if vm.on {
		status := vm.sess.Status()
		noIME = status.Mode != vim.Insert
		switch {
		case status.Mode == vim.Insert:
		case status.Operator != vim.OperatorNone || status.Awaiting != vim.AwaitingNone:
			shape = editor.CursorUnderline
		default:
			shape = editor.CursorBlock
		}
	}
	return shape, noIME
}

// reshape puts the carets' shape the mode asks for in the editor.
func (vm *vimMode) reshape() {
	shape, noIME := vm.shape()
	if vm.st.CursorShape != shape || vm.st.NoInputMethod != noIME {
		vm.st.CursorShape, vm.st.NoInputMethod = shape, noIME
		vm.st.Refresh()
	}
}

// refresh tells the editor and the status bar of the mode the session is in:
// the carets' shape and whether input methods are off follow it.
func (vm *vimMode) refresh() {
	status := vm.sess.Status()
	var snap *VimStatus
	if vm.on {
		snap = &VimStatus{Mode: modeLabels[status.Mode], Pending: status.PendingKeys, Message: status.Message.Text(), Prompt: promptLabels[status.PromptKind]}
	}
	vm.reshape()
	vm.sel = vm.st.Selection()
	vm.snap.Set(snap)
	vm.cleared()
	if snap != nil && snap.Message != "" {
		vm.cleared = vm.v.c.After(messageTime, func() {
			vm.sess.Finish(vim.Result{})
			vm.refresh()
		})
	} else {
		vm.cleared = func() {}
	}
}

var (
	modeLabels   = map[vim.Mode]string{vim.Normal: "NORMAL", vim.Insert: "INSERT", vim.Visual: "VISUAL", vim.VisualLine: "V-LINE"}
	promptLabels = map[vim.PromptKind]string{vim.PromptEx: ":", vim.PromptForward: "/", vim.PromptBackward: "?"}
)

// controls are the keys with Control that Vim takes from the window and the
// editor in Normal and Visual mode: the others with Control, which Vim has no
// command for, stay with theirs.
var controls = []struct {
	keys string
	kind vim.KeyKind
}{{"ctrl+d", vim.KeyHalfDown}, {"ctrl+u", vim.KeyHalfUp}, {"ctrl+r", vim.KeyRedo}}

// arrows are the keys Vim moves by without a modifier, and the keys that
// would type or edit and which Normal mode takes without a command of them.
var arrows = map[ui.Key]vim.KeyKind{
	ui.KeyLeft: vim.KeyLeft, ui.KeyDown: vim.KeyDown, ui.KeyUp: vim.KeyUp, ui.KeyRight: vim.KeyRight,
	ui.KeyEnter: vim.KeyEnter, ui.KeyBackspace: vim.KeyBackspace, ui.KeyDelete: vim.KeyDelete, ui.KeyTab: vim.KeyTab,
}

// key is the editor's first look at a key, before the window's shortcuts and
// the editor's own. Escape, the keys of Vim's with Control and the keys that
// move or edit are its in Normal and Visual mode; every other key with a
// modifier is left to its owner, and the keys that type come to input.
func (vm *vimMode) key(k ui.KeyEvent) bool {
	if !vm.on {
		return false
	}
	if k.Key == ui.KeyEscape && k.Mods == 0 {
		return vm.escape()
	}
	if vm.sess.Status().Mode == vim.Insert {
		return false
	}
	if kind, ok := arrows[k.Key]; ok && k.Mods == 0 {
		return vm.feed(vim.Key{Kind: kind})
	}
	for _, c := range controls {
		if keys.Match(k, c.keys) {
			return vm.feed(vim.Key{Kind: c.kind})
		}
	}
	return false
}

// escape closes what the editor has open first, a completion, a hover, the
// find bar, a snippet's stops; only the next Escape is Vim's.
func (vm *vimMode) escape() bool {
	before := vm.st.Selection()
	if vm.st.Run(editor.Cancel) {
		// With a selection, the editor's Cancel only collapses it when nothing
		// else was open: Vim's Visual mode ends on that.
		after := vm.st.Selection()
		if before.Anchor == before.Head || after.Anchor != after.Head {
			return true
		}
		vm.sel = after
	}
	return vm.feed(vim.Key{Kind: vim.KeyEscape})
}

// input sees the text typed at the carets: in Normal and Visual mode the
// commands of Vim, in Insert mode the text itself, which the editor types.
func (vm *vimMode) input(ev editor.InputEvent) bool {
	return vm.on && ev.Kind == editor.InputText && vm.feed(vim.Key{Kind: vim.KeyText, Text: ev.Text})
}

// feed gives the session a key and carries out the command it completes, and
// reports whether Vim took the key.
func (vm *vimMode) feed(key vim.Key) bool {
	if mode := vm.sess.Status().Mode; (mode == vim.Visual || mode == vim.VisualLine) && vm.st.Selection() != vm.sel {
		// The selection was moved from outside, as by the pointer: it is no
		// longer Vim's.
		vm.sess.SetMode(vim.Normal)
		vm.refresh()
	}
	req, consumed := vm.sess.Feed(key)
	if !consumed {
		return false
	}
	vm.sess.Execute(req, vm)
	if vm.sess.Status().PromptKind != vim.PromptNone && !Active().vimBar {
		vm.sess.CancelPrompt()
		toast.Show(vm.v.c, toast.Toast{Title: "这里没有状态栏，无法输入 Vim 命令"})
	}
	vm.refresh()
	return true
}

// Draft, submit and cancel are the command bar's: the line typed, entered and
// given up.
func (vm *vimMode) draft(text string) { vm.sess.SetPromptText(text) }

func (vm *vimMode) submit() {
	req, _ := vm.sess.SubmitPrompt()
	vm.sess.Execute(req, vm)
	vm.refresh()
	vm.focus()
}

func (vm *vimMode) cancel() {
	vm.sess.CancelPrompt()
	vm.refresh()
	vm.focus()
}

// The host the session acts on: the editor and its buffer.

func (vm *vimMode) Frame() vim.Frame {
	return vim.Frame{Text: vm.e.Buffer.Snapshot(), Primary: vimSelection(vm.st.Selection()), SelectionCount: len(vm.st.Selections())}
}

func vimSelection(s editor.Selection) vim.Selection {
	return vim.Selection{Anchor: s.Anchor, Head: s.Head}
}

func (vm *vimMode) Select(s vim.Selection) { vm.st.Select(s.Anchor, s.Head) }

func (vm *vimMode) Apply(c vim.Change) {
	vm.e.Buffer.Edit(editor.Edit{Start: c.Start, End: c.End, Text: c.Text})
	vm.st.Select(c.After.Anchor, c.After.Head)
}

func (vm *vimMode) OpenLine(above bool) int {
	cmd := editor.NewlineBelow
	if above {
		cmd = editor.NewlineAbove
	}
	vm.st.Run(cmd)
	return vm.st.Cursor()
}

func (vm *vimMode) History(redo bool) (int, bool) {
	cmd := editor.Undo
	if redo {
		cmd = editor.Redo
	}
	return vm.st.Cursor(), vm.st.Run(cmd)
}

func (vm *vimMode) VisibleLines() int {
	first, last := vm.st.VisibleLines()
	return last - first + 1
}

// Scroll moves the view by lines, as far as there are lines.
func (vm *vimMode) Scroll(lines int) {
	first, _ := vm.st.VisibleLines()
	to := max(0, min(first+lines, vm.e.Buffer.LineCount()-1))
	vm.st.SetScrollY(vm.st.ScrollY() + vm.st.LineTop(to) - vm.st.LineTop(first))
}

// Ex does an Ex command: save, close the tab (which asks about unsaved edits
// as closing it otherwise does), or go to a line.
func (vm *vimMode) Ex(ex vim.Ex) {
	switch ex.Action {
	case vim.Save:
		vm.v.save(false)
	case vim.Close:
		vm.v.tab.OnClose()
	case vim.SaveAndClose:
		vm.v.save(false, vm.v.tab.OnClose)
	case vim.GoToLine:
		line := min(ex.Line, vm.e.Buffer.LineCount()) - 1
		text := vm.e.Buffer.Line(line)
		vm.st.GoTo(editor.Pos{Line: line, Col: len(text) - len(strings.TrimLeft(text, " \t"))})
	}
}

// Register is the system clipboard, linewise when its text ends in a line
// break, as Vim's clipboard=unnamedplus has it from other programs.
func (vm *vimMode) Register() vim.Register {
	text := vm.v.c.Clipboard().Text()
	switch {
	case text == "":
		return vim.Register{}
	case strings.HasSuffix(text, "\n"):
		return vim.Register{Kind: vim.RegisterLinewise, Text: strings.TrimSuffix(text, "\n")}
	}
	return vim.Register{Kind: vim.RegisterCharacterwise, Text: text}
}

func (vm *vimMode) SetRegister(r vim.Register) {
	if r.Kind == vim.RegisterLinewise {
		r.Text += "\n"
	}
	vm.v.c.WriteClipboard(r.Text)
}

// Handle: the status bar and the command bar reach the mode of the editor in
// use through the window's handle.

// takeVim makes the mode of a view the handle's, until the view goes.
func (h *Handle) takeVim(vm *vimMode) {
	h.curVim = vm
	ui.Watch(vm.snap.Get, func(s, _ *VimStatus) {
		if h.curVim == vm {
			h.Vim.Set(s)
		}
	})
	ui.OnCleanup(func() {
		if h.curVim == vm {
			h.curVim = nil
			h.Vim.Set(nil)
		}
	})
}

// ServeVimBar says the status bar being made has the place of the command
// bar, for as long as it shows.
func (h *Handle) ServeVimBar() {
	h.vimBar = true
	ui.OnCleanup(func() { h.vimBar = false })
}

// VimDraft, VimSubmit and VimCancel are the command bar's line typed,
// entered and given up.
func (h *Handle) VimDraft(text string) {
	if h.curVim != nil {
		h.curVim.draft(text)
	}
}

func (h *Handle) VimSubmit() {
	if h.curVim != nil {
		h.curVim.submit()
	}
}

func (h *Handle) VimCancel() {
	if h.curVim != nil {
		h.curVim.cancel()
	}
}
