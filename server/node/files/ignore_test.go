package files

import (
	"context"
	"slices"
	"testing"
)

func TestWalkHonorsGitignoreWithoutGit(t *testing.T) {
	dir := workspace(t, map[string]string{
		".gitignore":                "*.log\n/build\ntmp/\n!keep.log\n",
		"a.go":                      "",
		"debug.log":                 "",
		"keep.log":                  "",
		"build/out.txt":             "",
		"src/build/inner.txt":       "",
		"tmp/x.txt":                 "",
		"src/tmp":                   "a file, not a directory",
		"src/.gitignore":            "*.gen.go\n!/important.gen.go\nlocal/\n",
		"src/b.go":                  "",
		"src/b.gen.go":              "",
		"src/important.gen.go":      "",
		"src/deep/c.gen.go":         "",
		"src/deep/important.gen.go": "",
		"src/local/d.go":            "",
		"src/deep/local/e.go":       "",
		"other/c.gen.go":            "",
		"other/debug.log":           "",
	})
	got, err := walk(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	// The "!/important.gen.go" of src/.gitignore is anchored to src.
	want := []string{".gitignore", "a.go", "keep.log", "other/c.gen.go", "src/.gitignore", "src/b.go", "src/build/inner.txt", "src/important.gen.go", "src/tmp"}
	if !slices.Equal(got, want) {
		t.Errorf("paths\n got %v\nwant %v", got, want)
	}
}
