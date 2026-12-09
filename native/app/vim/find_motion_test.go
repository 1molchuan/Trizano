// Adapted from github.com/Licoy/huncrow internal/vim/find_motion_test.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"errors"
	"testing"
)

func hasCommandError(err error, code MessageCode) bool {
	var command *CommandError
	return errors.As(err, &command) && command.Code == code
}

func TestVimCharFindRepeat(t *testing.T) {
	t.Run("explicit counts and transient direction", func(t *testing.T) {
		view := newTargetView("aXaXaX", 0)
		for _, step := range []struct {
			keys []string
			head int
		}{
			{[]string{"2", "f", "X"}, 3}, {[]string{";"}, 5}, {[]string{","}, 3}, {[]string{";"}, 5},
			{[]string{"0"}, 0}, {[]string{"t", "X"}, 0}, {[]string{";"}, 2},
			{[]string{"$"}, 5}, {[]string{"T", "X"}, 4}, {[]string{";"}, 2}, {[]string{","}, 4},
			{[]string{"$"}, 5}, {[]string{"2", "F", "X"}, 1},
		} {
			if got := view.run(t, step.keys...); got.Cursor.Head != step.head {
				t.Fatalf("%v: got %+v, want head %d", step.keys, got, step.head)
			}
		}
		if history := view.state.Status().CharFind; history != (CharFind{Char: "X", Direction: Backward}) {
			t.Fatalf("remembered find: %+v", history)
		}
	})
	t.Run("operator endpoints", func(t *testing.T) {
		for _, tc := range []struct {
			head int
			keys []string
			span Span
		}{
			{0, []string{"d", "f", "X"}, Span{0, 2}}, {0, []string{"d", "t", "X"}, Span{0, 1}},
			{0, []string{"d", "2", "t", "X"}, Span{0, 3}}, {4, []string{"d", "F", "X"}, Span{3, 4}},
			{5, []string{"d", "T", "X"}, Span{4, 5}}, {4, []string{"d", "T", "X"}, Span{4, 4}},
			{0, []string{"c", "f", "X"}, Span{0, 2}},
		} {
			got := newTargetView("aXaXaX", tc.head).run(t, tc.keys...)
			if got.Span != tc.span || got.Kind != Characterwise {
				t.Errorf("%v at %d: got %+v, want characterwise span %+v", tc.keys, tc.head, got, tc.span)
			}
		}
		view := newTargetView("ae\u0301👩‍💻be\u0301", 0)
		if got := view.run(t, "f", "e\u0301"); got.Cursor.Head != 1 {
			t.Fatalf("first combining grapheme: %+v", got)
		}
		if got := view.run(t, "d", ";"); got.Span != (Span{1, 19}) {
			t.Fatalf("operator repeat includes the second full grapheme: %+v", got)
		}
		if got := view.run(t, "y", "f", "👩‍💻"); got.Span != (Span{1, 15}) {
			t.Fatalf("yank complete ZWJ grapheme: %+v", got)
		}
	})
	t.Run("unmatched and canceled requests", func(t *testing.T) {
		view := newTargetView("aXa\nZ", 0)
		view.feed(t, "/")
		view.state.SetPromptText("search only")
		if req, consumed := view.state.SubmitPrompt(); !consumed || req.Kind != RequestSearch {
			t.Fatalf("search request: %+v, consumed %v", req, consumed)
		}
		if req := view.feed(t, ";"); req.Kind != RequestNone || view.state.Status().Message.Code != NoPreviousCharFind {
			t.Fatalf("; after search only: %+v, status %+v", req, view.state.Status())
		}
		view.run(t, "f", "X")
		view.feed(t, "t", "<Esc>")
		if history := view.state.Status().CharFind; history != (CharFind{Char: "X", Direction: Forward}) {
			t.Fatalf("canceled find changed history: %+v", history)
		}
		before := view.frame.Primary
		req := view.feed(t, "d", "f", "Z")
		status := view.state.Status()
		if got, err := ResolveTarget(view.frame, req, status.Cursor); got != (Target{}) || !hasCommandError(err, NoMatch) {
			t.Fatalf("operator find must stay on the same line: %+v, %v", got, err)
		}
		if view.frame.Primary != before || status.Cursor.Head != before.Head || status.Mode != Normal ||
			status.CharFind.Char != "Z" || status.LastQuery != "search only" {
			t.Fatalf("failed find state: selection %+v, status %+v", view.frame.Primary, status)
		}
		if req := view.feed(t, ";"); req.CharArg != "Z" || req.Motion != MotionRepeatFind {
			t.Fatalf("repeat of failed explicit find: %+v", req)
		}
		view.frame.Primary = Selection{}
		req = view.feed(t, "d", "2", "f", "X")
		if got, err := ResolveTarget(view.frame, req, status.Cursor); got != (Target{}) || !hasCommandError(err, NoMatch) {
			t.Fatalf("insufficient count must fail atomically: %+v, %v", got, err)
		}
	})
}

func TestVimMatchPairOperator(t *testing.T) {
	view := newTargetView("(a[b]c)", 0)
	for _, head := range []int{6, 0} {
		if got := view.run(t, "%"); got.Selection != (Selection{head, head}) {
			t.Fatalf("%%: %+v, want head %d", got, head)
		}
	}
	if got := view.run(t, "y", "%"); got.Span != (Span{0, 7}) || got.Kind != Characterwise {
		t.Fatalf("y%%: %+v", got)
	}
	for _, tc := range []struct {
		head int
		keys []string
		dest int
		span Span
	}{
		{0, []string{"%"}, 9, Span{9, 9}},
		{9, []string{"%"}, 1, Span{1, 1}},
		{6, []string{"%"}, 8, Span{8, 8}},
		{2, []string{"%"}, 4, Span{4, 4}},
		{9, []string{"d", "%"}, 1, Span{1, 10}},
		{0, []string{"c", "%"}, 9, Span{0, 10}},
	} {
		got := newTargetView("p({x}\n(y))\nz", tc.head).run(t, tc.keys...)
		if got.Cursor.Head != tc.dest || got.Span != tc.span || got.Kind != Characterwise {
			t.Errorf("%v at %d: got %+v, want head %d and range %+v", tc.keys, tc.head, got, tc.dest, tc.span)
		}
	}
	for _, text := range []string{"word\n(x)", "(x\n(y)", "x]"} {
		view := newTargetView(text, 0)
		req := view.feed(t, "d", "%")
		if got, err := ResolveTarget(view.frame, req, CursorState{}); got != (Target{}) || !hasCommandError(err, NoMatch) {
			t.Errorf("unmatched %q: %+v, %v", text, got, err)
		}
	}
	view = newTargetView("(a[b]c)", 6)
	view.run(t, "v")
	got := view.run(t, "%")
	if got.Selection != (Selection{7, 0}) || got.Span != (Span{0, 7}) ||
		got.Cursor != (CursorState{Anchor: 6, Head: 0}) || view.state.Status().Mode != Visual {
		t.Fatalf("reverse Visual %%: %+v", got)
	}
}
