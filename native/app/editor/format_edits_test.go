package editor

import (
	"strings"
	"testing"
)

// TestLineEditsMakeTheNewText: applied to the old text the edits give the new
// one, and each changes only what differs, so the carets in the lines that
// stay are left alone.
func TestLineEditsMakeTheNewText(t *testing.T) {
	for _, tc := range []struct {
		name, old, new string
		edits          int
	}{
		{"trailing space", "a  \nb\nc  \n", "a\nb\nc\n", 2},
		{"insert at the start", "b\nc\n", "a\nb\nc\n", 1},
		{"insert in the middle", "a\nc\n", "a\nb\nc\n", 1},
		{"append at the end", "a\nb\n", "a\nb\nc\n", 1},
		{"delete lines", "a\nx\ny\nb\n", "a\nb\n", 1},
		{"replace a line", "a\nold\nb\n", "a\nnew\nb\n", 1},
		{"final newline added", "a\nb", "a\nb\n", 1},
		{"final newline removed", "a\nb\n", "a\nb", 1},
		{"no final newline either side", "a\nb", "a\nc", 1},
		{"from empty", "", "a\n", 1},
		{"to empty", "a\n", "", 1},
		{"characters of other widths", "名字 = 1\n  y\n", "名字 = 1\ny\n", 1},
		{"far apart", "a  \n1\n2\n3\n4\n5\n6\n7\n8\n9\nz  \n", "a\n1\n2\n3\n4\n5\n6\n7\n8\n9\nz\n", 2},
		{"same", "a\n", "a\n", 0},
	} {
		edits := lineEdits(tc.old, tc.new)
		if len(edits) != tc.edits {
			t.Errorf("%s: %d edits, want %d: %v", tc.name, len(edits), tc.edits, edits)
		}
		var out strings.Builder
		at := 0
		for _, e := range edits {
			out.WriteString(tc.old[at:e.Start] + e.Text)
			at = e.End
		}
		if got := out.String() + tc.old[at:]; got != tc.new {
			t.Errorf("%s: gives %q, want %q", tc.name, got, tc.new)
		}
	}
	// Only the spaces go, not the line round them.
	if got := lineEdits("a  \nb\n", "a\nb\n"); len(got) != 1 || got[0].Start != 1 || got[0].End != 3 || got[0].Text != "" {
		t.Errorf("trailing spaces: %v", got)
	}
}
