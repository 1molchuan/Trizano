// Adapted from github.com/Licoy/huncrow internal/vim/editor_test.go, grapheme_test.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"strings"
	"testing"
)

// memoryText is a Text over a string.
type memoryText string

var _ Text = memoryText("")

func (m memoryText) Len() int                    { return len(m) }
func (m memoryText) LineCount() int              { return m.LineOf(len(m)) + 1 }
func (m memoryText) LineOf(offset int) int       { return strings.Count(string(m[:offset]), "\n") }
func (m memoryText) Slice(start, end int) string { return string(m[start:end]) }
func (m memoryText) LineStart(line int) int {
	start := 0
	for range line {
		start += strings.IndexByte(string(m[start:]), '\n') + 1
	}
	return start
}

func (m memoryText) LineEnd(line int) int {
	start := m.LineStart(line)
	end := strings.IndexByte(string(m[start:]), '\n')
	if end < 0 {
		return len(m)
	}
	return start + end
}

type editState struct {
	text      string
	selection Selection
}

type editStep struct{ before, after editState }

// editView is a Host over a string, with the history of a buffer.
type editView struct {
	state    editState
	session  Session
	register Register
	steps    []editStep
	step     int
	// scrolled is the lines Scroll was asked to move by, in all.
	scrolled int
	// applies counts the changes the host was given.
	applies int
	// exes are the Ex commands the host was given.
	exes []Ex
}

var _ Host = (*editView)(nil)

func newEditView(doc editState, reg ...Register) *editView {
	view := &editView{state: doc}
	if len(reg) > 0 {
		view.register = reg[0]
	}
	return view
}

func (view *editView) Frame() Frame {
	return Frame{Text: memoryText(view.state.text), Primary: view.state.selection, SelectionCount: 1}
}

func (view *editView) Select(selection Selection) { view.state.selection = selection }

func (view *editView) Apply(change Change) {
	view.applies++
	doc := view.state.text
	view.record(editState{doc[:change.Start] + change.Text + doc[change.End:], change.After})
}

func (view *editView) OpenLine(above bool) int {
	doc := memoryText(view.state.text)
	line := doc.LineOf(view.state.selection.Head)
	start, end := doc.LineStart(line), doc.LineEnd(line)
	content := doc.Slice(start, end)
	indent := content[:len(content)-len(strings.TrimLeft(content, " \t"))]
	at, replacement, head := end, "\n"+indent, end+1+len(indent)
	if above {
		at, replacement, head = start, indent+"\n", start+len(indent)
	}
	view.record(editState{doc.Slice(0, at) + replacement + doc.Slice(at, doc.Len()), caret(head)})
	return head
}

func (view *editView) record(after editState) {
	view.steps = append(view.steps[:view.step], editStep{view.state, after})
	view.state = after
	view.step++
}

func (view *editView) History(redo bool) (int, bool) {
	if redo && view.step == len(view.steps) || !redo && view.step == 0 {
		return 0, false
	}
	step := view.step
	var next editState
	if redo {
		next = view.steps[step].after
		step++
	} else {
		step--
		next = view.steps[step].before
	}
	view.state, view.step = next, step
	return next.selection.Head, true
}

func (view *editView) VisibleLines() int        { return 10 }
func (view *editView) Scroll(lines int)         { view.scrolled += lines }
func (view *editView) Ex(ex Ex)                 { view.exes = append(view.exes, ex) }
func (view *editView) Register() Register       { return view.register }
func (view *editView) SetRegister(reg Register) { view.register = reg }

// insertText types into the text at the caret, as the editor does in Insert
// mode.
func (view *editView) insertText(value string) {
	head := view.state.selection.Head
	doc := view.state.text
	view.record(editState{doc[:head] + value + doc[head:], caret(head + len(value))})
}

// run feeds keys: "<Esc>", "<C-R>", "<CR>", "<C-D>", "<C-U>" are the special
// ones, "<draft>: text" sets the prompt's text, the rest are typed.
func (view *editView) run(t *testing.T, keys ...string) {
	t.Helper()
	for _, token := range keys {
		if draft, ok := strings.CutPrefix(token, ": "); ok {
			view.session.SetPromptText(draft)
			continue
		}
		key := keyOf(token)
		req, consumed := view.session.Feed(key)
		if !consumed {
			mode := view.session.Status().Mode
			if mode == Insert && key.Kind == KeyText {
				view.insertText(token)
				continue
			}
			t.Fatalf("key %q not consumed in mode %v", token, mode)
		}
		view.session.Execute(req, view)
	}
}

func keyOf(token string) Key {
	switch token {
	case "<Esc>":
		return Key{Kind: KeyEscape}
	case "<C-R>":
		return Key{Kind: KeyRedo}
	case "<CR>":
		return Key{Kind: KeyEnter}
	case "<C-D>":
		return Key{Kind: KeyHalfDown}
	case "<C-U>":
		return Key{Kind: KeyHalfUp}
	}
	return Key{Kind: KeyText, Text: token}
}

func (view *editView) assertState(t *testing.T, doc string, head int, mode Mode, steps int, register Register) {
	t.Helper()
	want := editState{doc, caret(head)}
	if status := view.session.Status(); view.state != want || status.Mode != mode || view.step != steps || view.register != register {
		t.Fatalf("state = %+v, mode %v, history %d, register %+v; want %+v, mode %v, history %d, register %+v",
			view.state, status.Mode, view.step, view.register, want, mode, steps, register)
	}
}

// code is the code of the message the last command left, "" for none.
func (view *editView) code() MessageCode { return view.session.Status().Message.Code }
