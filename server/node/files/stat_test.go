package files

import (
	"os"
	"path/filepath"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestStat answers for a file as the caller holds it, one changed since,
// one gone and one never there.
func TestStat(t *testing.T) {
	dir := workspace(t, map[string]string{"same.txt": "same\n", "changed.txt": "before\n", "gone.txt": "gone\n"})
	stamps := []*nodev1.FileStamp{
		{Path: "same.txt", Sha256: SHA256([]byte("same\n"))},
		{Path: "changed.txt", Sha256: SHA256([]byte("before\n"))},
		{Path: "gone.txt", Sha256: SHA256([]byte("gone\n"))},
		{Path: "src/never.go"},
	}
	write(t, dir, "changed.txt", "after\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	res, err := Stat(dir, stamps)
	if err != nil {
		t.Fatal(err)
	}
	want := []*nodev1.FileStat{
		{Path: "same.txt", Exists: true, Sha256: SHA256([]byte("same\n"))},
		{Path: "changed.txt", Exists: true, Sha256: SHA256([]byte("after\n"))},
		{Path: "gone.txt"},
		{Path: "src/never.go"},
	}
	for i, got := range res.Files {
		if got.Path != want[i].Path || got.Exists != want[i].Exists || got.Sha256 != want[i].Sha256 {
			t.Errorf("%d: %v, want %v", i, got, want[i])
		}
	}
}
