package review

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
)

func TestProjectHumanEdit(t *testing.T) {
	for _, test := range []struct {
		name, base, disk, saved, want string
		overlap                       bool
	}{
		{"after insertion", "a\nb\n", "a\nx\ny\nb\n", "a\nx\ny\nB\n", "a\nB\n", false},
		{"after deletion", "a\nx\nb\n", "a\nb\n", "a\nB\n", "a\nx\nB\n", false},
		{"both sides", "a\nb\nc\n", "a\nagent\nc\n", "A\na\nagent\n", "A\na\nb\n", false},
		{"moved line", "a\nb\nold\nc\n", "a\nb\nnew\nc\n", "c\na\nb\nnew\n", "c\na\nb\nold\n", false},
		{"mixed", "old\nb\nc", "agent\nb\nc", "mine\nb\nC", "old\nb\nC", true},
		{"same gap", "a\nb\nc\n", "a\nc\n", "a\nB\nc\n", "a\nb\nc\n", true},
		{"inside new block", "a\n", "a\nb\nc\n", "a\nb\nx\nc\n", "a\n", true},
		{"ambiguous repeat", "a\nb\n", "a\na\nb\n", "A\na\nb\n", "a\nb\n", true},
		{"repeat far away", "a\nb\nc\n", "a\na\nb\nc\n", "a\na\nb\nC\n", "a\nb\nC\n", false},
		{"restored block", "a\nb\nc\n", "A\nb\nC\n", "a\nb\nC\n", "a\nb\nc\n", false},
		{"mixed endings", "a\r\nb\nc", "A\r\nb\nc", "A\r\nb\nC\r\n", "a\r\nb\nC\r\n", false},
		{"dependent newline", "a", "b\n", "b\nnew\n", "a", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, overlap := projectHumanEdit([]byte(test.base), []byte(test.disk), test.saved, "")
			if string(got) != test.want || overlap != test.overlap {
				t.Fatalf("baseline %q, overlap %t, want %q, %t", got, overlap, test.want, test.overlap)
			}
		})
	}
}

func TestProjectHumanEditBounded(t *testing.T) {
	base := strings.Repeat("old\n", 3000)
	disk := strings.Repeat("new\n", 3000)
	got, overlap := projectHumanEdit([]byte(base), []byte(disk), "edit\n"+disk[4:], "")
	if string(got) != base || !overlap {
		t.Fatalf("large unresolved edits should stay protected")
	}
}

func TestWriteFileKeepsHumanEditAfterReject(t *testing.T) {
	for _, enc := range []string{files.UTF8, files.UTF8BOM, files.UTF16LE, files.UTF16BE, files.GB18030} {
		t.Run(enc, func(t *testing.T) {
			encode := func(s string) []byte {
				data, err := files.Encode(s, enc)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			ctx, dir := t.Context(), t.TempDir()
			mgr, _ := openManager(t)
			const path = "sample.txt"
			writeDisk(t, dir, path, string(encode("原文\r\n旧值")))
			if _, err := mgr.GetReview(ctx, "w", dir); err != nil {
				t.Fatal(err)
			}
			disk := encode("原文\r\n新增\r\n旧值")
			writeDisk(t, dir, path, string(disk))
			if _, err := mgr.WriteFile(ctx, "w", dir, path, "原文\r\n新增\r\n新值", enc, files.SHA256(disk), false); err != nil {
				t.Fatal(err)
			}
			rev, err := mgr.GetReview(ctx, "w", dir)
			if err != nil || len(rev.Files) != 1 || rev.Files[0].ManualConflict || rev.Files[0].Added != 1 || rev.Files[0].Removed != 0 {
				t.Fatalf("review %v, %v", rev, err)
			}
			if _, err := mgr.RejectFiles(ctx, "w", dir, []string{path}); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, path))
			if err != nil || !bytes.Equal(got, encode("原文\r\n新值")) {
				t.Fatalf("restored bytes %x, %v", got, err)
			}
		})
	}
}

func TestWriteFileProtectsPendingCreationAndDeletion(t *testing.T) {
	ctx := t.Context()
	dir := gitRepo(t, map[string]string{"removed": "base\n"})
	mgr, st := openManager(t)
	if _, err := mgr.GetReview(ctx, "w", dir); err != nil {
		t.Fatal(err)
	}
	writeDisk(t, dir, "new", "agent\n")
	if err := os.Remove(filepath.Join(dir, "removed")); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.WriteFile(ctx, "w", dir, "new", "mine\n", "", files.SHA256([]byte("agent\n")), false); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.WriteFile(ctx, "w", dir, "removed", "other\n", "", "", false); err != nil {
		t.Fatal(err)
	}
	reopened := NewManager(st, mgr.blobs.dir, func(*nodev1.Event) {})
	defer reopened.Close()
	rev, err := reopened.GetReview(ctx, "w", dir)
	if err != nil || len(rev.Files) != 2 || !rev.Files[0].ManualConflict || !rev.Files[1].ManualConflict {
		t.Fatalf("expected both manual conflicts after reload, got %v, %v", rev, err)
	}
}
