package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"connectrpc.com/connect/v2"
)

func code(t *testing.T, what string, err error, want connect.Code) {
	t.Helper()
	if connect.CodeOf(err) != want {
		t.Errorf("%s: %v, want code %v", what, err, want)
	}
}

func there(dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, name))
	return err == nil
}

func TestRename(t *testing.T) {
	dir := workspace(t, map[string]string{"a.txt": "a", "b.txt": "b", "d/x": "x"})
	to, err := Rename(dir, "a.txt", "c.txt")
	if err != nil || to != "c.txt" || there(dir, "a.txt") || !there(dir, "c.txt") {
		t.Fatalf("Rename: %q, %v", to, err)
	}
	if to, err = Rename(dir, "d", "e"); err != nil || to != "e" || !there(dir, "e/x") {
		t.Fatalf("Rename dir: %q, %v", to, err)
	}
	_, err = Rename(dir, "b.txt", "c.txt")
	code(t, "taken name", err, connect.CodeAlreadyExists)
	if string(disk(t, dir, "c.txt")) != "a" {
		t.Error("a taken name was overwritten")
	}
	for _, name := range []string{"", "..", "x/y"} {
		_, err = Rename(dir, "b.txt", name)
		code(t, "name "+name, err, connect.CodeInvalidArgument)
	}
	_, err = Rename(dir, "../outside", "x")
	code(t, "outside", err, connect.CodeInvalidArgument)
	_, err = Rename(dir, "nope", "x")
	code(t, "missing", err, connect.CodeNotFound)
}

func TestMoveRefusals(t *testing.T) {
	dir := workspace(t, map[string]string{"a.txt": "a", "d/a.txt": "other", "d/sub/x": "x", "e/y": "y"})
	got, err := Move(dir, []string{"e"}, "d/sub")
	if err != nil || !slices.Equal(got, []string{"d/sub/e"}) || !there(dir, "d/sub/e/y") {
		t.Fatalf("Move: %v, %v", got, err)
	}
	_, err = Move(dir, []string{"a.txt"}, "d")
	code(t, "taken name", err, connect.CodeAlreadyExists)
	if !there(dir, "a.txt") || string(disk(t, dir, "d/a.txt")) != "other" {
		t.Error("a refused move changed something")
	}
	_, err = Move(dir, []string{"d"}, "d/sub")
	code(t, "into itself", err, connect.CodeInvalidArgument)
	_, err = Move(dir, []string{"d"}, "d")
	code(t, "into itself, equal", err, connect.CodeInvalidArgument)
	_, err = Move(dir, []string{"a.txt"}, "../out")
	code(t, "outside", err, connect.CodeInvalidArgument)
	_, err = Move(dir, []string{"../out"}, "d")
	code(t, "from outside", err, connect.CodeInvalidArgument)
	_, err = Move(dir, []string{"a.txt"}, "d/a.txt")
	code(t, "into a file", err, connect.CodeFailedPrecondition)
	// One refused entry stops the others.
	write(t, dir, "z.txt", "z")
	_, err = Move(dir, []string{"z.txt", "a.txt"}, "d")
	code(t, "second taken", err, connect.CodeAlreadyExists)
	if !there(dir, "z.txt") {
		t.Error("the first entry moved before the second was refused")
	}
}

func TestCopyNames(t *testing.T) {
	dir := workspace(t, map[string]string{"a.txt": "a", "pkg.tar.gz": "t", "types.d.ts": "d", "Makefile": "m", "d/x": "x", ".env": "e"})
	for _, tc := range []struct{ src, want string }{
		{"a.txt", "a copy.txt"},
		{"a.txt", "a copy 2.txt"},
		{"a.txt", "a copy 3.txt"},
		{"pkg.tar.gz", "pkg copy.tar.gz"},
		{"types.d.ts", "types copy.d.ts"},
		{"Makefile", "Makefile copy"},
		{"d", "d copy"},
		{"d", "d copy 2"},
		{".env", ".env copy"},
	} {
		got, err := Copy(dir, []string{tc.src}, "")
		if err != nil || !slices.Equal(got, []string{tc.want}) || !there(dir, tc.want) {
			t.Errorf("Copy(%s) = %v, %v, want %s", tc.src, got, err, tc.want)
		}
	}
	if string(disk(t, dir, "a copy 2.txt")) != "a" || !there(dir, "d copy 2/x") || !there(dir, "a.txt") {
		t.Error("a copy lost content or the original")
	}
	// Into another directory the name is free, and twice in one request it is not.
	got, err := Copy(dir, []string{"a.txt", "a.txt"}, "d")
	if err != nil || !slices.Equal(got, []string{"d/a.txt", "d/a copy.txt"}) {
		t.Errorf("Copy into d = %v, %v", got, err)
	}
	_, err = Copy(dir, []string{"d"}, "d")
	code(t, "into itself", err, connect.CodeInvalidArgument)
	_, err = Copy(dir, []string{"../out"}, "")
	code(t, "outside", err, connect.CodeInvalidArgument)
}

func TestOpsKeepSymlinks(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "secret", "s")
	dir := workspace(t, map[string]string{"real/f": "f", "d/keep": "k"})
	for name, target := range map[string]string{"link": "real", "out": outside, "file": "real/f"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	// A link is renamed and moved as itself; what it leads to stays.
	if _, err := Rename(dir, "link", "link2"); err != nil {
		t.Fatal(err)
	}
	if _, err := Move(dir, []string{"link2", "out"}, "d"); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"d/link2": "real", "d/out": outside} {
		if got, err := os.Readlink(filepath.Join(dir, name)); err != nil || got != target {
			t.Errorf("%s -> %q, %v, want %q", name, got, err, target)
		}
	}
	if !there(dir, "real/f") || !there(outside, "secret") {
		t.Error("what a link leads to was touched")
	}
	// A copy of a link is a link, and a copy of a directory does not enter the
	// links in it.
	got, err := Copy(dir, []string{"d"}, "")
	if err != nil || !slices.Equal(got, []string{"d copy"}) {
		t.Fatal(got, err)
	}
	if to, err := os.Readlink(filepath.Join(dir, "d copy", "out")); err != nil || to != outside {
		t.Errorf("copied link -> %q, %v", to, err)
	}
	if there(dir, "d copy/out/secret") && !there(dir, "d/out/secret") {
		t.Error("the copy entered the link")
	}
	if info, err := os.Lstat(filepath.Join(dir, "d copy", "out")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the copy of a link is no link: %v, %v", info, err)
	}
	// A path that goes through a link out of the workspace is refused.
	_, err = Rename(dir, "d/out/secret", "x")
	code(t, "through a link", err, connect.CodeInvalidArgument)
	if !there(outside, "secret") {
		t.Error("renamed through a link")
	}
}
