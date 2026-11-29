package files

import (
	"slices"
	"testing"
)

func TestRank(t *testing.T) {
	for _, tc := range []struct {
		query string
		cands []string
		want  []string
	}{
		// The file named for it, before one only its directory is named for.
		{"sess", []string{"sessions/messages.go", "messages.go", "server/session.go"}, []string{"server/session.go", "sessions/messages.go"}},
		{"node", []string{"node/main.go", "web/node.ts"}, []string{"web/node.ts", "node/main.go"}},
		// Words' starts count, camel case too.
		{"fm", []string{"src/form.go", "src/FileMatch.ts"}, []string{"src/FileMatch.ts", "src/form.go"}},
		// The same score goes to the shorter path.
		{"a", []string{"bb/a", "b/a"}, []string{"b/a", "bb/a"}},
		{"", []string{"long/path", "x"}, []string{"x", "long/path"}},
		{"zz", []string{"a.go"}, nil},
	} {
		var cands []candidate
		for _, p := range tc.cands {
			cands = append(cands, candidate{path: p})
		}
		var got []string
		for _, m := range rank(cands, tc.query, 10) {
			got = append(got, m.Path)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("rank(%q) = %v, want %v", tc.query, got, tc.want)
		}
	}
	cands := []candidate{{path: "a"}, {path: "b"}, {path: "c"}}
	if got := rank(cands, "", 2); len(got) != 2 {
		t.Errorf("limit 2: %d matches", len(got))
	}
}

func TestMatchPositions(t *testing.T) {
	for _, tc := range []struct {
		query, path string
		want        []int32
	}{
		{"sess", "server/session.go", []int32{7, 8, 9, 10}},
		{"SG", "session.go", []int32{3, 8}},
		{"文g", "a/中文.go", []int32{5, 9}},
	} {
		if _, got, ok := match(tc.query, tc.path); !ok || !slices.Equal(got, tc.want) {
			t.Errorf("match(%q, %q) = %v, %v; want %v", tc.query, tc.path, got, ok, tc.want)
		}
	}
}
