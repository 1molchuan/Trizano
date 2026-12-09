//go:build !windows

package files

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"connectrpc.com/connect/v2"
)

// A FIFO is refused rather than waited on.
func TestFIFO(t *testing.T) {
	dir := workspace(t, map[string]string{})
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir, "pipe", ""); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("Read(pipe): %v", err)
	}
	if _, err := List(dir, "pipe"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("List(pipe): %v", err)
	}
}

func TestWritePreservesMode(t *testing.T) {
	dir := workspace(t, map[string]string{"run.sh": "#!/bin/sh\necho hi\n"})
	p := filepath.Join(dir, "run.sh")
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Read(dir, "run.sh", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Write(dir, "run.sh", "#!/bin/sh\necho bye\n", "", r.Sha256, false); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode = %o, want 755", info.Mode().Perm())
	}
}

// linked is what a write through a link must leave: the link a link, the text
// in the file it leads to.
func linked(t *testing.T, dir, link, target, text string) {
	t.Helper()
	if info, err := os.Lstat(filepath.Join(dir, link)); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%s is no longer a link: %v, %v", link, info, err)
	}
	if got := disk(t, dir, target); string(got) != text {
		t.Errorf("%s = %q, want %q", target, got, text)
	}
}

func TestWriteThroughLinks(t *testing.T) {
	dir := workspace(t, map[string]string{"AGENTS.md": "rules\n", "sub/real.txt": "real\n"})
	for _, l := range [][2]string{
		{"CLAUDE.md", "AGENTS.md"},                  // a relative link
		{"sub/up.txt", "../AGENTS.md"},              // up and out of its directory
		{"hop2.md", "CLAUDE.md"},                    // a link to a link
		{"hop3.md", "hop2.md"},                      // and one more
		{"abs.md", filepath.Join(dir, "AGENTS.md")}, // an absolute one
	} {
		if err := os.Symlink(l[1], filepath.Join(dir, l[0])); err != nil {
			t.Fatal(err)
		}
	}
	// os.Root does not follow an absolute link, so a read cannot, but a write can.
	if _, _, err := Write(dir, "abs.md", "absolute\n", "", "", true); err != nil {
		t.Fatal(err)
	}
	linked(t, dir, "abs.md", "AGENTS.md", "absolute\n")
	for i, link := range []string{"CLAUDE.md", "sub/up.txt", "hop3.md"} {
		res, err := Read(dir, link, "")
		if err != nil {
			t.Fatal(err)
		}
		text := "edited " + strconv.Itoa(i) + "\n"
		if _, _, err := Write(dir, link, text, "", res.Sha256, false); err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		linked(t, dir, link, "AGENTS.md", text)
	}
	// A link to nothing yet makes its target.
	if err := os.Symlink("sub/new.txt", filepath.Join(dir, "later.txt")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Write(dir, "later.txt", "new\n", "", "", false); err != nil {
		t.Fatal(err)
	}
	linked(t, dir, "later.txt", "sub/new.txt", "new\n")
}

func TestWriteThroughLinkOutside(t *testing.T) {
	outside := workspace(t, map[string]string{"secret.txt": "secret\n"})
	dir := workspace(t, map[string]string{})
	for link, to := range map[string]string{"rel.txt": "../" + filepath.Base(outside) + "/secret.txt", "abs.txt": filepath.Join(outside, "secret.txt")} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
		_, _, err := Write(dir, link, "changed\n", "", "", true)
		if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "工作区之外") {
			t.Errorf("%s: %v", link, err)
		}
		if got := disk(t, outside, "secret.txt"); string(got) != "secret\n" {
			t.Errorf("%s: the file outside is %q", link, got)
		}
		if info, err := os.Lstat(filepath.Join(dir, link)); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s is no longer a link", link)
		}
	}
}
