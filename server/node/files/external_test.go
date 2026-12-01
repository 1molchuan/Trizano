package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
)

func TestReadExternal(t *testing.T) {
	home := workspace(t, map[string]string{
		".gemini/antigravity-cli/brain/b1/plan.md": "# Plan\n",
		".claude/plans/p.md":                       "steps",
		".claude/.credentials.json":                `{"token":"x"}`,
		".codex/auth.json":                         `{"key":"x"}`,
		".ssh/config":                              "Host *",
		".agents/notes/server.key":                 "-----BEGIN",
		".agents/notes/.env.local":                 "SECRET=1",
		".agents/big.log":                          strings.Repeat("a", maxText+1),
		".agents/pic.png":                          "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
		"private/diary.txt":                        "not for agents",
	})
	ws := workspace(t, map[string]string{"src/a.go": "package a\n"})
	roots := []string{
		filepath.Join(home, ".gemini"), filepath.Join(home, ".claude"), filepath.Join(home, ".codex"),
		filepath.Join(home, ".agents"), filepath.Join(home, "missing"), ws,
	}
	link := func(name, target string) string {
		t.Helper()
		p := filepath.Join(home, ".agents", name)
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	toDiary := link("diary.md", filepath.Join(home, "private/diary.txt"))
	toSSH := link("cfg.md", filepath.Join(home, ".ssh/config"))
	toPlan := link("plan.md", filepath.Join(home, ".claude/plans/p.md"))

	for _, tc := range []struct {
		name, path, text string
		code             connect.Code
		binary, symlink  bool
	}{
		{name: "home relative", path: "~/.gemini/antigravity-cli/brain/b1/plan.md", text: "# Plan\n"},
		{name: "absolute", path: filepath.Join(home, ".claude/plans/p.md"), text: "steps"},
		{name: "workspace", path: filepath.Join(ws, "src/a.go"), text: "package a\n"},
		{name: "unclean", path: filepath.Join(home, ".claude/plans/../plans/p.md"), text: "steps"},
		{name: "symlink inside", path: toPlan, text: "steps", symlink: true},
		{name: "binary", path: filepath.Join(home, ".agents/pic.png"), binary: true},
		{name: "relative", path: "plans/p.md", code: connect.CodeInvalidArgument},
		{name: "missing", path: "~/.claude/nope.md", code: connect.CodeNotFound},
		{name: "directory", path: "~/.claude/plans", code: connect.CodeFailedPrecondition},
		{name: "too long", path: "~/.agents/big.log", code: connect.CodeFailedPrecondition},
		{name: "outside roots", path: "~/private/diary.txt", code: connect.CodePermissionDenied},
		{name: "escape by dots", path: "~/.claude/../private/diary.txt", code: connect.CodePermissionDenied},
		{name: "symlink out of roots", path: toDiary, code: connect.CodePermissionDenied},
		{name: "symlink to ssh", path: toSSH, code: connect.CodePermissionDenied},
		{name: "ssh", path: "~/.ssh/config", code: connect.CodePermissionDenied},
		{name: "claude credentials", path: "~/.claude/.credentials.json", code: connect.CodePermissionDenied},
		{name: "codex auth", path: "~/.codex/auth.json", code: connect.CodePermissionDenied},
		{name: "key", path: "~/.agents/notes/server.key", code: connect.CodePermissionDenied},
		{name: "env", path: "~/.agents/notes/.env.local", code: connect.CodePermissionDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := ReadExternal(home, tc.path, roots)
			if tc.code != 0 {
				if connect.CodeOf(err) != tc.code {
					t.Fatalf("err = %v, want code %v", err, tc.code)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if res.Text != tc.text || res.Binary != tc.binary || res.File.Symlink != tc.symlink {
				t.Errorf("got text %q binary %v symlink %v", res.Text, res.Binary, res.File.Symlink)
			}
			if !filepath.IsAbs(res.File.Path) || strings.Contains(res.File.Path, "~") {
				t.Errorf("path = %q, want it absolute", res.File.Path)
			}
		})
	}
}

func TestSecret(t *testing.T) {
	for path, want := range map[string]bool{
		"/home/u/.ssh/id_ed25519":          true,
		"/etc/shadow":                      true,
		"/srv/app/.env":                    true,
		"/srv/app/.envrc":                  true,
		"/srv/app/tls/cert.PEM":            true,
		"/home/u/backup/id_rsa.old":        true,
		"/home/u/.aws/config":              true,
		"/home/u/.gemini/oauth_creds.json": true,
		"/home/u/.claude/plans/env.md":     false,
		"/tmp/report.md":                   false,
		"/home/u/.ssh-notes.md":            false,
		"/home/u/keys/readme.md":           false,
		// A case-insensitive filesystem, as macOS's and Windows' are, opens
		// these as .env, .aws and auth.json.
		"/Users/u/app/.ENV":           true,
		"/Users/u/.AWS/config":        true,
		"C:/Users/u/.codex/Auth.json": true,
	} {
		if got := secret(path); got != want {
			t.Errorf("secret(%q) = %v, want %v", path, got, want)
		}
	}
}
