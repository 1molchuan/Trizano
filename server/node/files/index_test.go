package files

import (
	"context"
	"slices"
	"testing"
)

func searchPaths(t *testing.T, x *Index, dir, query string) []string {
	t.Helper()
	matches, err := x.Search(context.Background(), dir, query, 100)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range matches {
		got = append(got, m.Path)
		if m.Directory != (m.Path == "src" || m.Path == "x") {
			t.Errorf("%s: directory %v", m.Path, m.Directory)
		}
	}
	slices.Sort(got)
	return got
}

func TestSearchRepository(t *testing.T) {
	dir := workspace(t, map[string]string{
		".gitignore":        "node_modules/\n*.log\n",
		"src/tracked.go":    "",
		"src/untracked.go":  "",
		"src/debug.log":     "",
		"node_modules/m.js": "",
	})
	gitInit(t, dir)
	if out, err := git(context.Background(), dir, nil, "add", ".gitignore", "src/tracked.go"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var x Index
	if got, want := searchPaths(t, &x, dir, ""), []string{".gitignore", "src", "src/tracked.go", "src/untracked.go"}; !slices.Equal(got, want) {
		t.Errorf("paths %v, want %v", got, want)
	}
}

func TestSearchWalk(t *testing.T) {
	dir := workspace(t, map[string]string{
		"x/y.txt":           "",
		"top.txt":           "",
		"node_modules/m.js": "",
		".git/config":       "",
	})
	var x Index
	if got, want := searchPaths(t, &x, dir, ""), []string{"top.txt", "x", "x/y.txt"}; !slices.Equal(got, want) {
		t.Errorf("paths %v, want %v", got, want)
	}
	// Within indexTTL the listing is reused.
	write(t, dir, "later.txt", "")
	if got := searchPaths(t, &x, dir, "later"); len(got) != 0 {
		t.Errorf("a new file is found at once: %v", got)
	}
	var fresh Index
	if got := searchPaths(t, &fresh, dir, "later"); !slices.Equal(got, []string{"later.txt"}) {
		t.Errorf("a new index finds %v", got)
	}
}
