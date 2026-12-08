package fuzzy

// The cases of web/src/lib/fuzzy.test.ts.

import (
	"slices"
	"testing"
)

func TestMatchesASubsequenceIgnoringCaseAndSpaces(t *testing.T) {
	for _, c := range []struct {
		query, text string
		want        []int
	}{{"ABC", "a-b-c", []int{0, 2, 4}}, {"终端 字号", "终端 · 字号", []int{0, 1, 5, 6}}} {
		if m, ok := Find(c.query, c.text); !ok || !slices.Equal(m.Positions, c.want) {
			t.Errorf("Find(%q, %q) = %v %v, want %v", c.query, c.text, m, ok, c.want)
		}
	}
	if _, ok := Find("acb", "abc"); ok {
		t.Error("acb matched abc")
	}
}

func TestMatchesEverythingWithAnEmptyQuery(t *testing.T) {
	if m, ok := Find("", "x"); !ok || m.Score != 0 || len(m.Positions) != 0 {
		t.Errorf("Find(\"\", x) = %v %v", m, ok)
	}
}

func TestPrefersRunsWordStartsAndTheFileName(t *testing.T) {
	score := func(q, text string) int { m, _ := Find(q, text); return m.Score }
	if score("main", "src/main.go") <= score("main", "m/a/i/n.go") {
		t.Error("a run does not beat scattered letters")
	}
	if score("fb", "fooBar") <= score("fb", "fobar") {
		t.Error("a word start does not beat the middle of a word")
	}
	if m, _ := Find("main", "main/src/main.go"); !slices.Equal(m.Positions, []int{9, 10, 11, 12}) {
		t.Errorf("positions %v", m.Positions)
	}
}
