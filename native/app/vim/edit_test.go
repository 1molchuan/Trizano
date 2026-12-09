// Adapted from github.com/Licoy/huncrow internal/vim/edit_test.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"strings"
	"testing"
)

func TestVimOperators(t *testing.T) {
	for _, tc := range []struct {
		keys                string
		before, after, copy string
		start, end, steps   int
		mode                Mode
	}{
		{"2 d 3 w", "a b c d e f g h", "g h", "a b c d e f ", 0, 0, 1, Normal},
		{"d i w", "one  two", "  two", "one", 1, 0, 1, Normal},
		{"d a w", "one  two", "two", "one  ", 1, 0, 1, Normal},
		{"d b", "abc def", "abc ef", "d", 5, 4, 1, Normal},
		{"c w", "aa bb", " bb", "aa", 0, 0, 1, Insert},
		{"c i w", "aa bb", " bb", "aa", 1, 0, 1, Insert},
		{"c a w", "aa bb", "bb", "aa ", 1, 0, 1, Insert},
		{"y w", "abc def", "abc def", "c ", 2, 2, 0, Normal},
		{"y b", "abc def", "abc def", "d", 5, 4, 0, Normal},
		{"y i w", "one  two", "one  two", "one", 1, 0, 0, Normal},
		{"y a w", "one  two", "one  two", "one  ", 1, 0, 0, Normal},
		{"v h d", "a界e\u0301!", "a!", "界e\u0301", 4, 1, 1, Normal},
		{"v l c", "abcd", "ad", "bc", 1, 1, 1, Insert},
		{"v h y", "abcd", "abcd", "bc", 2, 1, 0, Normal},
		{"x", "a界z", "az", "界", 1, 1, 1, Normal},
		{"3 x", "ae\u0301界\ncd", "a\ncd", "e\u0301界", 1, 0, 1, Normal},
	} {
		t.Run(tc.keys, func(t *testing.T) {
			view := newEditView(editState{tc.before, caret(tc.start)})
			view.run(t, strings.Fields(tc.keys)...)
			view.assertState(t, tc.after, tc.end, tc.mode, tc.steps, Register{RegisterCharacterwise, tc.copy})
			if view.applies != tc.steps {
				t.Fatalf("applies = %d, want %d", view.applies, tc.steps)
			}
		})
	}
}

func TestVimLineRegister(t *testing.T) {
	for _, tc := range []struct {
		name, keys, before, after, copy string
		start, end, steps               int
		mode                            Mode
	}{
		{"dd middle", "d d", "abc\n   def\nghi", "   def\nghi", "abc", 1, 3, 1, Normal},
		{"dd EOF without LF", "d d", "  abc\ndef", "  abc", "def", 8, 2, 1, Normal},
		{"dd EOF with LF", "d d", "  abc\ndef\n", "  abc\n", "def", 8, 2, 1, Normal},
		{"dd only line", "d d", "abc", "", "abc", 1, 0, 1, Normal},
		{"dd only line with LF", "d d", "abc\n", "", "abc", 1, 0, 1, Normal},
		{"dd empty in the middle", "d d", "abc\n\ndef", "abc\ndef", "", 4, 4, 1, Normal},
		{"dd final empty line", "d d", "abc\n", "abc", "", 4, 0, 1, Normal},
		{"yy normal caret", "y y", "abc", "abc", "abc", 1, 1, 0, Normal},
		{"yy LF terminated", "y y", "abc\n", "abc\n", "abc", 1, 1, 0, Normal},
		{"yy empty document", "y y", "", "", "", 0, 0, 0, Normal},
		{"yy empty line", "y y", "abc\n\ndef", "abc\n\ndef", "", 4, 4, 0, Normal},
		{"Vj yank", "V j y", "abc\n  def\nghi", "abc\n  def\nghi", "abc\n  def", 1, 0, 0, Normal},
		{"Vk yank", "V k y", "  abc\n  def", "  abc\n  def", "  abc\n  def", 8, 2, 0, Normal},
		{"V includes terminal empty", "V j y", "abc\n", "abc\n", "abc\n", 1, 0, 0, Normal},
		{"cc keeps separator", "c c", "\tabc\ndef", "\ndef", "\tabc", 2, 0, 1, Insert},
		{"cc EOF without LF", "c c", "abc\ndef", "abc\n", "def", 5, 4, 1, Insert},
		{"cc EOF with LF", "c c", "abc\ndef\n", "abc\n\n", "def", 5, 4, 1, Insert},
		{"cc only line", "c c", "abc", "", "abc", 1, 0, 1, Insert},
		{"cc empty", "c c", "abc\n\ndef", "abc\n\ndef", "", 4, 4, 0, Insert},
		{"2cc one blank", "2 c c", "a\nb\nc", "\nc", "a\nb", 0, 0, 1, Insert},
		{"visual line change", "V j c", "abc\ndef\nghi", "\nghi", "abc\ndef", 1, 0, 1, Insert},
		{"visual line delete", "V j d", "abc\ndef\nghi", "ghi", "abc\ndef", 1, 0, 1, Normal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := newEditView(editState{tc.before, caret(tc.start)})
			view.run(t, strings.Fields(tc.keys)...)
			view.assertState(t, tc.after, tc.end, tc.mode, tc.steps, Register{RegisterLinewise, tc.copy})
			if view.applies != tc.steps {
				t.Fatalf("applies = %d, want %d", view.applies, tc.steps)
			}
		})
	}
}

func TestVimPut(t *testing.T) {
	for _, tc := range []struct {
		name, keys, before, after string
		reg                       Register
		start, end                int
	}{
		{"p after cluster", "p", "a界z", "a界e\u0301Zz", Register{RegisterCharacterwise, "e\u0301Z"}, 1, 7},
		{"P before cluster", "P", "a界z", "a界界z", Register{RegisterCharacterwise, "界"}, 1, 1},
		{"2p counts", "2 p", "ab", "a界Z界Zb", Register{RegisterCharacterwise, "界Z"}, 0, 8},
		{"2P counts", "2 P", "ab", "a界Z界Zb", Register{RegisterCharacterwise, "界Z"}, 1, 8},
		{"p empty", "p", "", "界Z", Register{RegisterCharacterwise, "界Z"}, 0, 3},
		{"p with LF", "p", "abc\ndef", "abA\nBc\ndef", Register{RegisterCharacterwise, "A\nB"}, 1, 2},
		{"2P with LF", "2 P", "abc", "aA\nBA\nBbc", Register{RegisterCharacterwise, "A\nB"}, 1, 1},
		{"p starts with LF", "p", "abc", "abc\nB", Register{RegisterCharacterwise, "\nB"}, 2, 2},
		{"p below unterminated", "2 p", "a\nB", "a\nB\n  界\nq\n  界\nq", Register{RegisterLinewise, "  界\nq"}, 2, 6},
		{"p below terminated", "p", "a\nB\n", "a\nB\nX\n", Register{RegisterLinewise, "X"}, 2, 4},
		{"p at terminal empty", "p", "a\n", "a\n\nX", Register{RegisterLinewise, "X"}, 2, 3},
		{"P above first", "P", "abc", "   q\nabc", Register{RegisterLinewise, "   q"}, 2, 3},
		{"P above middle", "P", "a\nB\nc", "a\nq\nB\nc", Register{RegisterLinewise, "q"}, 2, 2},
		{"P empty line", "P", "\ndef", "\n\ndef", Register{RegisterLinewise, ""}, 0, 0},
		{"p empty line", "p", "\ndef", "\n\ndef", Register{RegisterLinewise, ""}, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := newEditView(editState{tc.before, caret(tc.start)}, tc.reg)
			view.run(t, strings.Fields(tc.keys)...)
			view.assertState(t, tc.after, tc.end, Normal, 1, tc.reg)
			view.run(t, "u")
			view.assertState(t, tc.before, tc.start, Normal, 0, tc.reg)
			if view.applies != 1 {
				t.Fatalf("applies %d", view.applies)
			}
		})
	}
	t.Run("yy p at EOF", func(t *testing.T) {
		for _, tc := range []struct {
			before, want, copy string
			head, end          int
		}{
			{"a\nB", "a\nB\nB", "B", 2, 4},
			{"a\nB\n", "a\nB\nB\n", "B", 2, 4},
			{"", "\n", "", 0, 1},
		} {
			view := newEditView(editState{tc.before, caret(tc.head)})
			view.run(t, "y", "y", "p")
			view.assertState(t, tc.want, tc.end, Normal, 1, Register{RegisterLinewise, tc.copy})
		}
	})
}

func TestVimEditFailure(t *testing.T) {
	view := newEditView(editState{"a", caret(0)})
	view.run(t, "p")
	if view.code() != NoRegister {
		t.Fatalf("no register: %q", view.code())
	}
	view.assertState(t, "a", 0, Normal, 0, Register{})
}
