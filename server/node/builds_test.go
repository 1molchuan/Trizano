package node

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
)

func TestPruneBuilds(t *testing.T) {
	root := t.TempDir()
	program := filepath.Join(root, "program")
	if err := os.WriteFile(program, []byte("node program"), 0o700); err != nil {
		t.Fatal(err)
	}
	build, err := buildid.Of(program)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for name, age := range map[string]time.Duration{
		"aaaaaaaaaaaa": 3 * time.Hour,
		"bbbbbbbbbbbb": time.Hour,
		"cccccccccccc": 2 * time.Hour,
		"not-a-build":  4 * time.Hour,
		build:          0,
	} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(root, build, "molchuan-node")
	if err := os.Rename(program, exe); err != nil {
		t.Fatal(err)
	}

	pruneBuilds(exe)
	var left []string
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	want := map[string]bool{build: true, "bbbbbbbbbbbb": true, "not-a-build": true}
	if len(left) != len(want) {
		t.Fatalf("left %v, want %v", left, want)
	}
	for _, name := range left {
		if !want[name] {
			t.Fatalf("left %v, want %v", left, want)
		}
	}

	// A program outside a build directory leaves its directory alone.
	other := filepath.Join(t.TempDir(), "molchuan-node")
	os.WriteFile(other, []byte("node program"), 0o700)
	os.Mkdir(filepath.Join(filepath.Dir(other), "dddddddddddd"), 0o700)
	pruneBuilds(other)
	if _, err := os.Stat(filepath.Join(filepath.Dir(other), "dddddddddddd")); err != nil {
		t.Fatal(err)
	}
}
