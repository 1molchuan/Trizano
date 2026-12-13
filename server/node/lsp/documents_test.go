// Ported from github.com/Licoy/huncrow internal/lsp/documents_test.go (v0.6.0, commit
// 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import "testing"

func TestIncrementalEditsPreserveDocumentText(t *testing.T) {
	tests := []struct {
		name, previous, full string
		edits                []Edit
		wantChanges          int
	}{
		{
			name: "endpoints touching", previous: "a😀p", full: "替yz",
			edits: []Edit{{Range{5, 6}, "z"}, {Range{0, 1}, "替"}, {Range{1, 5}, "y"}}, wantChanges: 3,
		},
		{
			name: "inserts at same point", previous: "a😀p", full: "a12😀p",
			edits: []Edit{{Range{1, 1}, "1"}, {Range{1, 1}, "2"}}, wantChanges: 2,
		},
		{
			name: "overlapping ranges", previous: "abc", full: "d",
			edits: []Edit{{Range{0, 2}, "d"}, {Range{1, 3}, "c"}}, wantChanges: 1,
		},
		{
			name: "edits from skipped version", previous: "abc", full: "axy",
			edits: []Edit{{Range{2, 3}, "y"}}, wantChanges: 1,
		},
		{
			name: "standalone CR becomes CRLF", previous: "a\rX", full: "a-\nX",
			edits: []Edit{{Range{1, 2}, "-"}, {Range{2, 2}, "\n"}}, wantChanges: 1,
		},
		{
			name: "CRLF midpoint", previous: "a\r\nX", full: "a\nX",
			edits: []Edit{{Range{1, 2}, ""}}, wantChanges: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			changes := incrementalChanges(tc.previous, tc.full, tc.edits, PositionUTF16)
			got := tc.previous
			for _, change := range changes {
				if change.Range == nil {
					t.Fatal("incremental content change needs a range")
				}
				r := change.Range.offsets(got, PositionUTF16)
				got = got[:r.Start] + change.Text + got[r.End:]
			}
			if got != tc.full || len(changes) != tc.wantChanges {
				t.Errorf("wire edits result %q (%d edits), want %q (%d edits)", got, len(changes), tc.full, tc.wantChanges)
			}
		})
	}
}
