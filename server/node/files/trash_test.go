package files

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
)

// trashed gives dir's trash and the workspace it was filled from.
func trashed(t *testing.T, files map[string]string) (dir, trash string) {
	return workspace(t, files), t.TempDir()
}

func TestTrashAndRestore(t *testing.T) {
	dir, trash := trashed(t, map[string]string{"a.txt": "hello", "d/x": "xx", "d/sub/y": "y"})
	got, err := Trash(dir, "a.txt", trash, "id1")
	if err != nil || got.Directory || got.Size != 5 || there(dir, "a.txt") {
		t.Fatalf("Trash file: %+v, %v", got, err)
	}
	if got, err = Trash(dir, "d", trash, "id2"); err != nil || !got.Directory || got.Items != 3 || got.Size != 3 || there(dir, "d") {
		t.Fatalf("Trash dir: %+v, %v", got, err)
	}
	if err := Restore(trash, "id1", dir, "a.txt"); err != nil || string(disk(t, dir, "a.txt")) != "hello" {
		t.Fatalf("Restore file: %v", err)
	}
	if err := Restore(trash, "id2", dir, "d"); err != nil || string(disk(t, dir, "d/sub/y")) != "y" || string(disk(t, dir, "d/x")) != "xx" {
		t.Fatalf("Restore dir: %v", err)
	}
	if there(trash, "id1") || there(trash, "id2") {
		t.Error("a restored entry is still in the trash")
	}
}

func TestRestoreSkipsATakenPlace(t *testing.T) {
	dir, trash := trashed(t, map[string]string{"a.txt": "old"})
	if _, err := Trash(dir, "a.txt", trash, "id1"); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.txt", "new")
	code(t, "taken", Restore(trash, "id1", dir, "a.txt"), connect.CodeAlreadyExists)
	if string(disk(t, dir, "a.txt")) != "new" || string(disk(t, trash, "id1/a.txt")) != "old" {
		t.Error("a taken place was overwritten, or the entry lost")
	}
}

// A move across file systems fails as a rename and goes by a copy that is whole
// before the original is removed.
func TestTrashAcrossFileSystems(t *testing.T) {
	failed := func(string, string) error { return errors.New("invalid cross-device link") }
	defer func(r func(string, string) error) { rename = r }(rename)
	rename = failed
	dir, trash := trashed(t, map[string]string{"d/x": "xx", "d/sub/y": "y"})
	if err := os.Symlink("x", filepath.Join(dir, "d", "ln")); err != nil {
		t.Fatal(err)
	}
	got, err := Trash(dir, "d", trash, "id")
	if err != nil || got.Items != 4 || there(dir, "d") {
		t.Fatalf("Trash: %+v, %v", got, err)
	}
	if string(disk(t, trash, "id/d/sub/y")) != "y" {
		t.Error("the copy lacks a file")
	}
	if to, err := os.Readlink(filepath.Join(trash, "id", "d", "ln")); err != nil || to != "x" {
		t.Errorf("the link in the copy: %q, %v", to, err)
	}
	if err := Restore(trash, "id", dir, "d"); err != nil || string(disk(t, dir, "d/x")) != "xx" || there(trash, "id") {
		t.Fatalf("Restore across: %v", err)
	}
}
