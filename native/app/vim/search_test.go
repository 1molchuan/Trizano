// Adapted from github.com/Licoy/huncrow internal/vim/search_test.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"errors"
	"testing"
)

func TestVimLiteralSearch(t *testing.T) {
	for _, tt := range []struct {
		name string
		text memoryText
		q    SearchRequest
		want Match
		code MessageCode
	}{
		{name: "forward", text: "aa bb aa", q: SearchRequest{"aa", Forward, 0, 1}, want: Match{6, 8, false}},
		{name: "only hit", text: "aa bb", q: SearchRequest{"aa", Forward, 0, 1}, want: Match{0, 2, true}},
		{name: "case sensitive", text: "x AA aa", q: SearchRequest{"aa", Forward, 0, 1}, want: Match{5, 7, false}},
		{name: "literal punctuation", text: `x .[\`, q: SearchRequest{`.[\`, Forward, 0, 1}, want: Match{2, 5, false}},
		{name: "Chinese", text: "x\n中文", q: SearchRequest{"中文", Forward, 0, 1}, want: Match{2, 8, false}},
		{name: "earlier line", text: "中文\nx", q: SearchRequest{"中文", Backward, 7, 1}, want: Match{0, 6, false}},
		{name: "line wrap", text: "aa\n\nxx\naa", q: SearchRequest{"aa", Forward, 4, 2}, want: Match{0, 2, true}},
		{name: "from EOF", text: "aa\n", q: SearchRequest{"aa", Backward, 3, 1}, want: Match{0, 2, false}},
		{name: "overlap forward", text: "aaaa", q: SearchRequest{"aa", Forward, 0, 2}, want: Match{2, 4, false}},
		{name: "overlap backward", text: "aaaa", q: SearchRequest{"aa", Backward, 2, 1}, want: Match{1, 3, false}},
		{name: "overlap wraps at origin", text: "aaaa", q: SearchRequest{"aa", Backward, 1, 3}, want: Match{1, 3, true}},
		{name: "aligned end only", text: "xe\u0301 e", q: SearchRequest{"e", Forward, 0, 1}, want: Match{5, 6, false}},
		{name: "aligned start only", text: "xe\u0301👩‍💻💻", q: SearchRequest{"💻", Forward, 0, 1}, want: Match{15, 19, false}},
		{name: "full cluster", text: "x👩‍💻", q: SearchRequest{"👩‍💻", Forward, 0, 1}, want: Match{1, 12, false}},
		{name: "split cluster", text: "xe\u0301", q: SearchRequest{"\u0301", Backward, 4, 1}, code: NotFound},
		{name: "no line joins", text: "a\na", q: SearchRequest{"aa", Forward, 0, 1}, code: NotFound},
		{name: "empty document", q: SearchRequest{"a", Forward, 0, 1}, code: NotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FindLiteral(tt.text, tt.q)
			if got != tt.want || searchErrorCode(t, err) != tt.code {
				t.Fatalf("FindLiteral = %+v, %v, want %+v, %s", got, err, tt.want, tt.code)
			}
		})
	}
}

func TestVimSearchRepeat(t *testing.T) {
	var s Session
	for _, tt := range []struct {
		keys      []string
		query     string
		origin    int
		count     int
		direction Direction
		remember  Direction
		want      Match
	}{
		{[]string{"/"}, "aa", 0, 1, Forward, Forward, Match{6, 8, false}},
		{[]string{"n"}, "", 6, 1, Forward, Forward, Match{0, 2, true}},
		{[]string{"N"}, "", 0, 1, Backward, Forward, Match{6, 8, true}},
		{[]string{"?"}, "", 0, 1, Backward, Backward, Match{6, 8, true}},
		{[]string{"n"}, "", 6, 1, Backward, Backward, Match{0, 2, false}},
		{[]string{"N"}, "", 0, 1, Forward, Backward, Match{6, 8, false}},
		{[]string{"2", "n"}, "", 6, 2, Backward, Backward, Match{6, 8, true}},
	} {
		var req Request
		switch tt.keys[0] {
		case "/", "?":
			req = submitVimSearch(t, &s, tt.keys[0], tt.query)
		default:
			req = feedText(t, &s, tt.keys...)
		}
		if req.Kind != RequestSearch || req.PromptText != "aa" || req.Direction != tt.direction || req.Count != tt.count {
			t.Fatalf("%v request = %+v", tt.keys, req)
		}
		match, err := runSearchRequest(req, memoryText("aa bb aa"), tt.origin)
		if err != nil || match != tt.want {
			t.Fatalf("%v match = %+v, %v, want %+v", tt.keys, match, err, tt.want)
		}
		s.Finish(Result{Success: true, Match: &match})
		if status := s.Status(); status.LastQuery != "aa" || status.LastDirection != tt.remember || status.Match == nil || *status.Match != match {
			t.Fatalf("%v status = %+v", tt.keys, status)
		}
	}
	var fresh Session
	if req := feedText(t, &fresh, "n"); req.Kind != RequestNone || fresh.Status().Message.Code != NoPreviousSearch {
		t.Fatalf("repeat without a query = %+v, %+v", req, fresh.Status())
	}
	feedText(t, &fresh, "/")
	if req, consumed := fresh.SubmitPrompt(); !consumed || req.Kind != RequestNone || fresh.Status().Message.Code != NoPreviousSearch {
		t.Fatalf("submit without a query = %+v, %v, %+v", req, consumed, fresh.Status())
	}

	match, err := FindLiteral(memoryText("aa\nxx\naa"), SearchRequest{"aa", Forward, 0, 9999})
	if err != nil || match != (Match{6, 8, true}) {
		t.Fatalf("count across wraps = %+v, %v", match, err)
	}
}

func TestVimVisualSearch(t *testing.T) {
	for _, mode := range []Mode{Visual, VisualLine} {
		var s Session
		const text memoryText = "hit\nmid\nlast"
		cursor := CursorState{Anchor: 8, Head: 4}
		s.Finish(Result{Success: true, Mode: &mode, Cursor: &cursor})
		req := submitVimSearch(t, &s, "?", "absent")
		match, err := runSearchRequest(req, text, cursor.Head)
		if code := searchErrorCode(t, err); match != (Match{}) || code != NotFound {
			t.Fatalf("visual no-match = %+v, %v", match, err)
		}
		s.Finish(Result{Message: Message{Code: NotFound}})
		if status := s.Status(); status.Cursor != cursor || status.Mode != mode || status.LastQuery != "absent" {
			t.Fatalf("failed search changed visual state: %+v", status)
		}
		if retry := feedText(t, &s, "n"); retry.PromptText != "absent" || retry.Direction != Backward || retry.Mode != mode {
			t.Fatalf("retry after no match = %+v", retry)
		}
		req = submitVimSearch(t, &s, "?", "hit")
		match, err = runSearchRequest(req, text, cursor.Head)
		if req.Mode != mode || err != nil || match != (Match{0, 3, false}) || s.Status().Cursor != cursor {
			t.Fatalf("visual search = %+v, %+v, %v, status %+v", req, match, err, s.Status())
		}
		// The host reports the new logical active end after applying its selection.
		cursor.Head = match.Start
		s.Finish(Result{Success: true, Match: &match, Cursor: &cursor})
		if status := s.Status(); status.Cursor != cursor || status.Mode != mode {
			t.Fatalf("visual finish = %+v, want cursor %+v and mode %d", status, cursor, mode)
		}
	}
}

func submitVimSearch(t *testing.T, s *Session, key, query string) Request {
	t.Helper()
	feedText(t, s, key)
	s.SetPromptText(query)
	req, consumed := s.SubmitPrompt()
	if !consumed || req.Kind != RequestSearch {
		t.Fatalf("submit %s%s = %+v, %v, status %+v", key, query, req, consumed, s.Status())
	}
	return req
}

func runSearchRequest(req Request, text Text, origin int) (Match, error) {
	return FindLiteral(text, SearchRequest{req.PromptText, req.Direction, origin, req.Count})
}

func searchErrorCode(t *testing.T, err error) MessageCode {
	t.Helper()
	if err == nil {
		return ""
	}
	var command *CommandError
	if !errors.As(err, &command) {
		t.Fatalf("expected a command error, got %T: %v", err, err)
	}
	return command.Code
}
