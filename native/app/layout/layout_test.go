package layout

import (
	"reflect"
	"testing"
	"time"

	"github.com/1molchuan/trizano/native/app/store"
)

// clock is a time that moves when a test says so.
type clock struct {
	now    time.Duration
	timers []*timer
}

type timer struct {
	at   time.Duration
	fn   func()
	done bool
}

func (c *clock) after(d time.Duration, fn func()) func() {
	t := &timer{c.now + d, fn, false}
	c.timers = append(c.timers, t)
	return func() { t.done = true }
}

func (c *clock) advance(d time.Duration) {
	c.now += d
	for _, t := range c.timers {
		if !t.done && t.at <= c.now {
			t.done = true
			t.fn()
		}
	}
}

func eq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func sessionContent(node, name string) Content {
	return Content{Kind: KindSession, Node: node, Name: name}
}

func ids(n *Node) []string {
	var out []string
	for _, l := range Leaves(n) {
		out = append(out, l.ID)
	}
	return out
}

func contents(n *Node) []Content {
	var out []Content
	for _, l := range Leaves(n) {
		out = append(out, l.Content)
	}
	return out
}

func newSplit() (*Split, *store.Store, *clock) {
	st, c := store.NewMemory(), &clock{}
	return NewSplit(st, c.after), st, c
}

func TestSplitTree(t *testing.T) {
	t.Run("splits along rows and columns, focuses the new leaf, and gates focus per pane", func(t *testing.T) {
		s, _, _ := newSplit()
		first := s.Focused.Peek()
		eq(t, s.PaneFocused(first), true)
		eq(t, s.PaneFocused(""), true)

		s.OpenSession("n1", "sessions/a")
		second := s.Split(first, Row, SplitOpts{})
		eq(t, CountLeaves(s.Root.Peek()), 2)
		eq(t, s.Focused.Peek(), second)
		eq(t, s.FocusedContent(), Content{Kind: KindNew})
		eq(t, s.PaneFocused(second), true)
		eq(t, s.PaneFocused(first), false)
		eq(t, s.PaneFocused(""), true)

		third := s.Split(second, Col, SplitOpts{Content: sessionContent("n1", "sessions/b"), Before: true})
		root := s.Root.Peek()
		eq(t, CountLeaves(root), 3)
		eq(t, ids(root), []string{first, third, second})
		eq(t, MinSize(root), Size{MinPaneWidth * 2, MinPaneHeight * 2})
	})

	t.Run("collapses parent branches on close and leaves a single pane intact", func(t *testing.T) {
		s, _, _ := newSplit()
		first := s.Focused.Peek()
		s.OpenSession("n1", "sessions/a")
		second := s.Split(first, Row, SplitOpts{Content: sessionContent("n1", "sessions/b")})
		third := s.Split(second, Col, SplitOpts{Content: sessionContent("n1", "sessions/c")})

		// Closing the focused leaf collapses its parent branch and moves focus to its sibling.
		s.Close(third)
		eq(t, CountLeaves(s.Root.Peek()), 2)
		eq(t, s.Focused.Peek(), second)

		s.Close(second)
		eq(t, s.Root.Peek().IsLeaf(), true)
		eq(t, s.Focused.Peek(), first)

		// Closing the sole remaining pane is a no-op.
		s.Close(first)
		eq(t, s.Root.Peek().IsLeaf(), true)
		eq(t, s.FocusedContent(), sessionContent("n1", "sessions/a"))
	})

	t.Run("enforces the 4-pane cap", func(t *testing.T) {
		s, _, _ := newSplit()
		p1 := s.Focused.Peek()
		p2 := s.Split(p1, Row, SplitOpts{})
		p3 := s.Split(p1, Col, SplitOpts{})
		p4 := s.Split(p2, Col, SplitOpts{})
		eq(t, CountLeaves(s.Root.Peek()), MaxPanes)
		eq(t, s.Split(p3, Row, SplitOpts{}), "")
		eq(t, s.Split(p4, Col, SplitOpts{}), "")
		eq(t, CountLeaves(s.Root.Peek()), MaxPanes)
	})

	t.Run("focuses an already-open session instead of duplicating it across panes", func(t *testing.T) {
		s, _, _ := newSplit()
		p1 := s.Focused.Peek()
		s.OpenSession("n1", "sessions/a")
		p2 := s.Split(p1, Row, SplitOpts{Content: sessionContent("n1", "sessions/b")})
		eq(t, s.Focused.Peek(), p2)

		// Opening or replacing with session a focuses p1 without replacing p2.
		eq(t, s.OpenSession("n1", "sessions/a"), p1)
		eq(t, s.Focused.Peek(), p1)
		eq(t, contents(s.Root.Peek()), []Content{sessionContent("n1", "sessions/a"), sessionContent("n1", "sessions/b")})

		// Splitting with session b focuses p2 without adding a 3rd pane.
		eq(t, s.Split(p1, Col, SplitOpts{Content: sessionContent("n1", "sessions/b")}), p2)
		eq(t, CountLeaves(s.Root.Peek()), 2)
		eq(t, s.Focused.Peek(), p2)
		eq(t, SessionKeys(s.Root.Peek()), map[string]struct{}{"n1/sessions/a": {}, "n1/sessions/b": {}})
	})

	t.Run("forgets deleted sessions or nodes, falling back to a single new-session pane when all go", func(t *testing.T) {
		s, _, _ := newSplit()
		p1 := s.Focused.Peek()
		s.OpenSession("n1", "sessions/a")
		p2 := s.Split(p1, Row, SplitOpts{Content: sessionContent("n1", "sessions/b")})
		p3 := s.Split(p2, Col, SplitOpts{Content: sessionContent("n2", "sessions/c")})

		// Unrelated forget leaves tree untouched.
		s.ForgetSession("n1", "sessions/other")
		s.ForgetNode("n3")
		eq(t, CountLeaves(s.Root.Peek()), 3)

		// Forgetting one session collapses just its leaf.
		s.ForgetSession("n1", "sessions/b")
		eq(t, CountLeaves(s.Root.Peek()), 2)
		eq(t, ids(s.Root.Peek()), []string{p1, p3})

		// Forgetting a whole node removes every leaf on it.
		s.ForgetNode("n1")
		eq(t, CountLeaves(s.Root.Peek()), 1)
		eq(t, s.Focused.Peek(), p3)

		// Forgetting the last remaining session falls back to a single new-session draft.
		s.ForgetSession("n2", "sessions/c")
		eq(t, CountLeaves(s.Root.Peek()), 1)
		eq(t, s.FocusedContent(), Content{Kind: KindNew})

		// Signing out resets the split tree too.
		s.OpenSession("n1", "sessions/x")
		s.Split(s.Focused.Peek(), Row, SplitOpts{})
		s.Reset()
		eq(t, CountLeaves(s.Root.Peek()), 1)
		eq(t, s.FocusedContent(), Content{Kind: KindNew})
	})

	t.Run("validates stored trees and clamps ratios and drop zones", func(t *testing.T) {
		eq(t, ClampRatio(0.01), 0.15)
		eq(t, ClampRatio(0.99), 0.85)
		if got := ClampRatioIn(0.1, 320, 320, 1000); got < 0.3199 || got > 0.3201 {
			t.Fatalf("ClampRatioIn = %v, want 0.32", got)
		}

		rect := Rect{0, 0, 400, 400}
		eq(t, DropZoneAt(rect, 200, 200, true, true), ZoneCenter)
		eq(t, DropZoneAt(rect, 40, 200, true, true), ZoneLeft)
		eq(t, DropZoneAt(rect, 360, 200, true, true), ZoneRight)
		eq(t, DropZoneAt(rect, 200, 40, true, true), ZoneTop)
		eq(t, DropZoneAt(rect, 200, 360, true, true), ZoneBottom)
		// Unsplittable axes fall back to center replace.
		eq(t, DropZoneAt(rect, 40, 200, false, true), ZoneCenter)

		parse := func(text string) (SplitState, bool) {
			raw, ok := decode(text)
			eq(t, ok, true)
			return SplitOf(raw)
		}
		valid, ok := parse(`{"focusedId":"p2","root":{"type":"branch","id":"b1","dir":"row","ratio":0.4,
			"a":{"type":"leaf","id":"p1","content":{"kind":"new"}},
			"b":{"type":"leaf","id":"p2","content":{"kind":"session","nodeId":"n1","sessionName":"sessions/a"}}}}`)
		eq(t, ok, true)
		eq(t, valid.Focused, "p2")

		// Duplicate session in persisted JSON is rejected.
		_, ok = parse(`{"focusedId":"p1","root":{"type":"branch","id":"b1","dir":"row","ratio":0.5,
			"a":{"type":"leaf","id":"p1","content":{"kind":"session","nodeId":"n1","sessionName":"sessions/a"}},
			"b":{"type":"leaf","id":"p2","content":{"kind":"session","nodeId":"n1","sessionName":"sessions/a"}}}}`)
		eq(t, ok, false)
	})
}
