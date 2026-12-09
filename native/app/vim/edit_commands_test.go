// Adapted from github.com/Licoy/huncrow internal/vim/edit_commands_test.go, edit_review_test.go, editor_test.go, half_page_test.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"strings"
	"testing"
)

func TestVimOpenLine(t *testing.T) {
	seed := Register{RegisterCharacterwise, "keep"}
	for _, tc := range []struct {
		key, before, after string
		start, end         int
	}{
		{"o", "\tfoo\nbar", "\tfoo\n\t\nbar", 2, 6},
		{"O", "\tfoo\nbar", "\t\n\tfoo\nbar", 2, 1},
		{"O", "abc\nx", "\nabc\nx", 1, 0},
		{"o", "abc\n\tx", "abc\n\tx\n\t", 5, 8},
		{"O", "abc\n\tx", "abc\n\t\n\tx", 5, 5},
		{"o", "", "\n", 0, 1},
		{"O", "", "\n", 0, 0},
	} {
		t.Run(tc.key+"/"+tc.before, func(t *testing.T) {
			view := newEditView(editState{tc.before, caret(tc.start)}, seed)
			view.run(t, tc.key)
			view.assertState(t, tc.after, tc.end, Insert, 1, seed)
			if view.applies != 0 {
				t.Fatalf("applies = %d", view.applies)
			}
			view.run(t, "<Esc>", "u")
			view.assertState(t, tc.before, tc.start, Normal, 0, seed)
		})
	}
}

func TestVimOpenLineUsesHead(t *testing.T) {
	const doc = "a\nb\nc"
	for _, tc := range []struct {
		key, after string
		selection  Selection
		head       int
	}{
		{"o", "a\n\nb\nc", Selection{Anchor: len(doc), Head: 0}, 2},
		{"O", "a\nb\n\nc", Selection{Anchor: 0, Head: len(doc)}, 4},
	} {
		t.Run(tc.key, func(t *testing.T) {
			view := newEditView(editState{doc, tc.selection})
			view.run(t, tc.key)
			view.assertState(t, tc.after, tc.head, Insert, 1, Register{})
		})
	}
}

func TestVimReplaceChar(t *testing.T) {
	seed := Register{RegisterLinewise, "keep"}
	for _, tc := range []struct {
		keys, before, after string
		start, end          int
	}{
		{"3 r 界", "abcz", "界界界z", 0, 6},
		{"2 r 界", "éab", "界界b", 0, 3},
		{"2 r é", "abcz", "éécz", 0, 3},
		{"v j r 界", "ab\ncd", "a界\n界界", 1, 1},
		{"V 3 j r 👩‍💻", "a\n\ncd\n", "👩‍💻\n\n👩‍💻👩‍💻\n", 0, 0},
	} {
		t.Run(tc.keys, func(t *testing.T) {
			view := newEditView(editState{tc.before, caret(tc.start)}, seed)
			view.run(t, strings.Fields(tc.keys)...)
			view.assertState(t, tc.after, tc.end, Normal, 1, seed)
			view.run(t, "u")
			if view.state.text != tc.before || view.step != 0 || view.register != seed {
				t.Fatalf("undo did not restore %q: %+v", tc.before, view.state)
			}
		})
	}

	view := newEditView(editState{"ab\ncd", caret(1)}, seed)
	view.run(t, "3", "r", "界")
	if view.code() != NoMatch {
		t.Fatalf("out-of-range replace = %q", view.code())
	}
	view.assertState(t, "ab\ncd", 1, Normal, 0, seed)
	view.run(t, "r", "<CR>")
	if status := view.session.Status(); status.Message.Code != UnsupportedArgument || status.Awaiting != AwaitingNone {
		t.Fatalf("r Enter = %+v", status)
	}
	view.run(t, "r", "<Esc>")
	view.assertState(t, "ab\ncd", 1, Normal, 0, seed)

	same := newEditView(editState{"aaa", caret(0)}, seed)
	same.run(t, "3", "r", "a")
	same.assertState(t, "aaa", 2, Normal, 0, seed)
}

func TestVimJoinAndToggleCase(t *testing.T) {
	seed := Register{RegisterCharacterwise, "keep"}
	for _, tc := range []struct {
		keys, before, after string
		start, end, edits   int
	}{
		{"J", "ab\n \tcd\nef", "ab cd\nef", 0, 2, 1},
		{"3 J", "ab\n \tcd\nef", "ab cd ef", 0, 5, 1},
		{"9 J", "ab\n \tcd\nef", "ab cd ef", 0, 5, 1},
		{"J", "ab\t\ncd", "ab\tcd", 0, 3, 1},
		{"J", "ab  \ncd", "ab  cd", 1, 4, 1},
		{"J", "ab\n  )cd", "ab)cd", 0, 2, 1},
		{"J", "\n  ac", "ac", 0, 0, 1},
		{"J", "ac\n   ", "ac", 0, 1, 1},
		{"J", "a.\n x", "a. x", 0, 2, 1},
		{"V 2 j J", "ab\ncd\nef\nghi", "ab cd ef\nghi", 0, 5, 1},
		{"v J", "ab\ncd\nef", "ab cd\nef", 0, 2, 1},
		{"J", "ab\ncd", "ab\ncd", 4, 4, 0},
		{"3 ~", "aB界", "Ab界", 0, 2, 1},
		{"2 ~", "Ⱥſz", "ⱥSz", 0, 4, 1},
		{"9 ~", "aB界\nZ", "Ab界\nZ", 0, 2, 1},
		{"3 ~", "1234", "1234", 0, 3, 0},
		{"v j ~", "aB\ncD", "ab\nCd", 1, 1, 1},
		{"v k ~", "aB\ncD", "ab\nCd", 4, 1, 1},
		{"V k ~", "Ⱥſx\ncD", "ⱥSX\nCd", 7, 3, 1},
	} {
		t.Run(tc.keys+"/"+tc.before, func(t *testing.T) {
			view := newEditView(editState{tc.before, caret(tc.start)}, seed)
			view.run(t, strings.Fields(tc.keys)...)
			view.assertState(t, tc.after, tc.end, Normal, tc.edits, seed)
			if view.applies != tc.edits {
				t.Fatalf("applies = %d, want %d", view.applies, tc.edits)
			}
			if tc.edits != 0 {
				view.run(t, "u")
				if view.state.text != tc.before || view.step != 0 || view.register != seed {
					t.Fatalf("undo did not restore %q: %+v", tc.before, view.state)
				}
			}
		})
	}
}

func TestVimTerminatedLastLine(t *testing.T) {
	seed := Register{RegisterLinewise, "keep"}
	view := newEditView(editState{"a\nb\n", caret(2)}, seed)
	view.run(t, "2", "d", "d")
	if view.code() != NoMatch {
		t.Fatalf("2dd on the last real line left %q", view.code())
	}
	view.assertState(t, "a\nb\n", 2, Normal, 0, seed)
	view.run(t, "J")
	view.assertState(t, "a\nb\n", 2, Normal, 0, seed)
	if view.applies != 0 {
		t.Fatal("an edit used the zero-byte line after the terminal LF")
	}
	view.run(t, "k", "3", "J")
	view.assertState(t, "a b\n", 1, Normal, 1, seed)
}

func TestVimEmptyDeletes(t *testing.T) {
	t.Run("second dd keeps previous yank", func(t *testing.T) {
		view := newEditView(editState{"keep", caret(0)})
		reg := Register{RegisterLinewise, "keep"}
		view.run(t, "d", "d", "d", "d")
		view.assertState(t, "", 0, Normal, 1, reg)
		view.run(t, "p")
		view.assertState(t, "\nkeep", 1, Normal, 2, reg)
	})
	t.Run("character visual delete exits Visual", func(t *testing.T) {
		reg := Register{RegisterCharacterwise, "keep"}
		view := newEditView(editState{"", caret(0)}, reg)
		view.run(t, "v", "d")
		view.assertState(t, "", 0, Normal, 0, reg)
		view.run(t, "i", "Z", "<Esc>")
		view.assertState(t, "Z", 0, Normal, 1, reg)
	})
}

func TestVimYankUpPreservesColumn(t *testing.T) {
	const doc = "abcdef\nabcdef"
	view := newEditView(editState{doc, caret(len("abcdef\nabcd"))})
	view.run(t, "y", "k")
	view.assertState(t, doc, 4, Normal, 0, Register{RegisterLinewise, doc})
	if view.applies != 0 {
		t.Fatal("yk modified the text")
	}
}

func TestVimHistory(t *testing.T) {
	seed := Register{RegisterCharacterwise, "b"}
	view := newEditView(editState{"abcd", caret(0)})
	view.run(t, "x", "x")
	view.assertState(t, "cd", 0, Normal, 2, seed)
	view.run(t, "2", "u")
	view.assertState(t, "abcd", 0, Normal, 0, seed)
	view.run(t, "9", "<C-R>")
	view.assertState(t, "cd", 0, Normal, 2, seed)
	view.run(t, "u")
	view.run(t, "v", "$", "<C-R>")
	view.assertState(t, "cd", 0, Normal, 2, seed)
	view.run(t, "V")
	view.run(t, "<C-R>")
	if view.code() != NoRedo || view.session.Status().Mode != VisualLine {
		t.Fatalf("empty redo = %+v", view.session.Status())
	}
	view.run(t, "<Esc>", "9", "u", "u")
	if view.code() != NoUndo {
		t.Fatalf("empty undo = %q", view.code())
	}
}

func TestVimHalfPage(t *testing.T) {
	doc := strings.Repeat("ab\n", 30) + "ab"
	view := newEditView(editState{doc, caret(0)})
	view.run(t, "<C-D>")
	if view.state.selection != caret(15) || view.scrolled != 5 {
		t.Fatalf("half page down: %+v, scrolled %d", view.state.selection, view.scrolled)
	}
	view.run(t, "3", "<C-U>")
	if view.state.selection != caret(6) || view.scrolled != 2 {
		t.Fatalf("3 half page up: %+v, scrolled %d", view.state.selection, view.scrolled)
	}
	view.run(t, "<C-D>")
	if view.state.selection != caret(15) || view.scrolled != 5 || view.session.ScrollLines() != 3 {
		t.Fatalf("the count stays: %+v, scrolled %d", view.state.selection, view.scrolled)
	}
}
