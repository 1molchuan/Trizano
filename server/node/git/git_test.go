package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

var ctx = context.Background()

// repo makes a git work tree on branch main, apart from the user's git
// settings.
func repo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q", "-b", "main")
	return dir
}

// gitT runs git in dir as user t and returns its output.
func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commit writes files and commits everything.
func commit(t *testing.T, dir, message string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		write(t, dir, name, content)
	}
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", message)
}

// git quotes a ref as given; a failure's message must still be UTF-8.
func TestRunErrorIsUTF8(t *testing.T) {
	dir := repo(t)
	_, err := run(ctx, dir, "show", "\xd6\xd0\xce\xc4")
	if err == nil || !utf8.ValidString(err.Error()) || !strings.Contains(err.Error(), "unknown revision") {
		t.Fatalf("run error %q", err)
	}
	_, err = runWrite(ctx, dir, nil, "checkout", "\xd6\xd0\xce\xc4")
	if err == nil || !utf8.ValidString(err.Error()) {
		t.Fatalf("runWrite error %q", err)
	}
}
