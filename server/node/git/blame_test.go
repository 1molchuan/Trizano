package git

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"connectrpc.com/connect/v2"
)

func TestBlame(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"f.txt": "a\nb\nc\n"})
	commit(t, dir, "second", map[string]string{"f.txt": "a\nB\nc\n"})
	write(t, dir, "f.txt", "a\nB\nc\nd\ne\n")

	resp, err := Blame(ctx, dir, "f.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Head != gitT(t, dir, "rev-parse", "HEAD") {
		t.Errorf("head = %s", resp.Head)
	}
	sum := sha256.Sum256([]byte("a\nB\nc\nd\ne\n"))
	if resp.Sha256 != hex.EncodeToString(sum[:]) {
		t.Errorf("sha256 = %s", resp.Sha256)
	}
	if len(resp.Commits) != 2 || resp.Commits[0].Subject != "first" || resp.Commits[1].Subject != "second" || resp.Commits[0].Author != "t" || resp.Commits[0].AuthorEmail != "t@t" {
		t.Fatalf("commits = %v", resp.Commits)
	}
	type run struct {
		start, count int32
		uncommitted  bool
		commit       int32
	}
	want := []run{{0, 1, false, 0}, {1, 1, false, 1}, {2, 1, false, 0}, {3, 2, true, 0}}
	if len(resp.Ranges) != len(want) {
		t.Fatalf("ranges = %v", resp.Ranges)
	}
	for i, r := range resp.Ranges {
		if got := (run{r.Start, r.Count, r.Uncommitted, r.Commit}); got != want[i] {
			t.Errorf("range %d = %+v, want %+v", i, got, want[i])
		}
	}
}

func TestBlameStagedNewFile(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"f.txt": "a\n"})
	write(t, dir, "new.txt", "x\ny\n")
	gitT(t, dir, "add", "new.txt")

	resp, err := Blame(ctx, dir, "new.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Ranges) != 1 || !resp.Ranges[0].Uncommitted || resp.Ranges[0].Count != 2 || len(resp.Commits) != 0 {
		t.Fatalf("ranges = %v, commits = %v", resp.Ranges, resp.Commits)
	}
}

func TestBlameUntracked(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"f.txt": "a\n"})
	write(t, dir, "new.txt", "x\n")

	_, err := Blame(ctx, dir, "new.txt", "")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("err = %v", err)
	}
}
