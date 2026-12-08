package diff

import (
	"fmt"
	"strings"
	"testing"
)

func numberedLines(n int) []string {
	out := make([]string, n)
	for i := range n {
		out[i] = fmt.Sprintf("line %d", i+1)
	}
	return out
}

func joinLines(ls []string) string {
	if len(ls) == 0 {
		return ""
	}
	return strings.Join(ls, "\n") + "\n"
}

func TestUnifiedSingleEditInLargeFile(t *testing.T) {
	before := numberedLines(5000)
	after := append([]string(nil), before...)
	after[2499] = "line 2500 edited"

	got := Unified("large.go", joinLines(before), joinLines(after))
	want := strings.Join([]string{
		"--- a/large.go",
		"+++ b/large.go",
		"@@ -2497,7 +2497,7 @@",
		" line 2497",
		" line 2498",
		" line 2499",
		"-line 2500",
		"+line 2500 edited",
		" line 2501",
		" line 2502",
		" line 2503",
	}, "\n") + "\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if n := strings.Count(got, "\n"); n != 11 {
		t.Fatalf("line count = %d, want 11", n)
	}
}

func TestUnifiedHunkSplittingAndMerging(t *testing.T) {
	t.Run("far apart splits into two hunks", func(t *testing.T) {
		before := numberedLines(30)
		// Replace line 5 with two lines (+1 line shift) and edit line 25 (19 unchanged lines between).
		after := make([]string, 0, 31)
		after = append(after, before[:4]...)
		after = append(after, "line 5a", "line 5b")
		after = append(after, before[5:]...)
		after[25] = "line 25 edited"

		got := Unified("f.txt", joinLines(before), joinLines(after))
		if h := strings.Count(got, "\n@@ "); h != 2 {
			t.Fatalf("hunk count = %d, want 2:\n%s", h, got)
		}
		if !strings.Contains(got, "@@ -2,7 +2,8 @@\n") || !strings.Contains(got, "@@ -22,7 +23,7 @@\n") {
			t.Fatalf("unexpected hunk headers:\n%s", got)
		}
	})

	t.Run("six unchanged lines between edits merges into one hunk", func(t *testing.T) {
		before := numberedLines(20)
		after := append([]string(nil), before...)
		// Lines 5 and 12 edited: lines 6..11 (6 unchanged lines) sit between them.
		after[4] = "line 5 edited"
		after[11] = "line 12 edited"

		got := Unified("f.txt", joinLines(before), joinLines(after))
		if h := strings.Count(got, "\n@@ "); h != 1 {
			t.Fatalf("hunk count = %d, want 1:\n%s", h, got)
		}
		if !strings.Contains(got, "@@ -2,14 +2,14 @@\n") {
			t.Fatalf("unexpected hunk header:\n%s", got)
		}
	})

	t.Run("seven unchanged lines between edits splits into two hunks", func(t *testing.T) {
		before := numberedLines(20)
		after := append([]string(nil), before...)
		// Lines 5 and 13 edited: lines 6..12 (7 unchanged lines) sit between them.
		after[4] = "line 5 edited"
		after[12] = "line 13 edited"

		got := Unified("f.txt", joinLines(before), joinLines(after))
		if h := strings.Count(got, "\n@@ "); h != 2 {
			t.Fatalf("hunk count = %d, want 2:\n%s", h, got)
		}
		if !strings.Contains(got, "@@ -2,7 +2,7 @@\n") || !strings.Contains(got, "@@ -10,7 +10,7 @@\n") {
			t.Fatalf("unexpected hunk headers:\n%s", got)
		}
	})
}

func TestUnifiedEdgeCases(t *testing.T) {
	t.Run("new file", func(t *testing.T) {
		got := Unified("new.txt", "", "alpha\nbeta\ngamma\n")
		want := "--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1,3 @@\n+alpha\n+beta\n+gamma\n"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("identical returns empty", func(t *testing.T) {
		if got := Unified("same.txt", "a\nb\n", "a\nb\n"); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("edit on first line", func(t *testing.T) {
		before := numberedLines(10)
		after := append([]string(nil), before...)
		after[0] = "line 1 edited"

		got := Unified("f.txt", joinLines(before), joinLines(after))
		want := strings.Join([]string{
			"--- a/f.txt",
			"+++ b/f.txt",
			"@@ -1,4 +1,4 @@",
			"-line 1",
			"+line 1 edited",
			" line 2",
			" line 3",
			" line 4",
		}, "\n") + "\n"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("edit on last line", func(t *testing.T) {
		before := numberedLines(10)
		after := append([]string(nil), before...)
		after[9] = "line 10 edited"

		got := Unified("f.txt", joinLines(before), joinLines(after))
		want := strings.Join([]string{
			"--- a/f.txt",
			"+++ b/f.txt",
			"@@ -7,4 +7,4 @@",
			" line 7",
			" line 8",
			" line 9",
			"-line 10",
			"+line 10 edited",
		}, "\n") + "\n"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestUnifiedEditDistanceCap(t *testing.T) {
	const pad = 20
	const mid = myersMaxD/2 + 100 // 600 replaced lines => edit distance 1200 > myersMaxD

	before := make([]string, 0, 2*pad+mid)
	after := make([]string, 0, 2*pad+mid)
	for i := range pad {
		l := fmt.Sprintf("head %d", i+1)
		before = append(before, l)
		after = append(after, l)
	}
	for i := range mid {
		before = append(before, fmt.Sprintf("old %d", i+1))
		after = append(after, fmt.Sprintf("new %d", i+1))
	}
	for i := range pad {
		l := fmt.Sprintf("tail %d", i+1)
		before = append(before, l)
		after = append(after, l)
	}

	got := Unified("big.txt", joinLines(before), joinLines(after))

	// Identical prefix/suffix outside the 3-line context must not appear.
	if strings.Contains(got, "head 1\n") || strings.Contains(got, "head 17\n") {
		t.Fatalf("trimmed prefix leaked into diff")
	}
	if strings.Contains(got, "tail 4\n") || strings.Contains(got, "tail 20\n") {
		t.Fatalf("trimmed suffix leaked into diff")
	}
	// Context immediately around the replaced middle is kept, and the middle is one replace block.
	wantHeader := fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", pad-contextLines+1, mid+2*contextLines, pad-contextLines+1, mid+2*contextLines)
	if !strings.Contains(got, wantHeader) {
		t.Fatalf("missing expected hunk header %q", wantHeader)
	}
	if dels, adds := strings.Count(got, "\n-old "), strings.Count(got, "\n+new "); dels != mid || adds != mid {
		t.Fatalf("del=%d add=%d, want %d each", dels, adds, mid)
	}
	// All deletions precede all additions in the fallback replace block.
	lastDel := strings.LastIndex(got, "\n-old ")
	firstAdd := strings.Index(got, "\n+new ")
	if lastDel == -1 || firstAdd == -1 || lastDel > firstAdd {
		t.Fatalf("expected contiguous delete block before add block (lastDel=%d firstAdd=%d)", lastDel, firstAdd)
	}
}
