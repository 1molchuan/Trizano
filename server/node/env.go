package node

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	loginShellTimeout = 5 * time.Second
	pathMarker        = "__MOLCHUAN_PATH__"
)

// adoptLoginPath gives the daemon the PATH of the user's interactive login
// shell. A daemon started over ssh gets a minimal PATH, while agent CLIs
// usually live in directories the shell's rc files add (~/.local/bin, nvm,
// Homebrew). Directories already on PATH keep their precedence.
func adoptLoginPath() {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginShellTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-ilc", `printf '\n`+pathMarker+`%s\n' "$PATH"`)
	cmd.Stdin = nil
	out, err := cmd.Output()
	if err != nil {
		slog.Warn("could not read the login shell's PATH, keeping the inherited one", "shell", shell, "err", err)
		return
	}
	var loginPath string
	for line := range strings.Lines(string(out)) {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), pathMarker); ok {
			loginPath = p
		}
	}
	merged := mergePath(os.Getenv("PATH"), loginPath)
	os.Setenv("PATH", merged)
	slog.Info("adopted login shell PATH", "path", merged)
}

// mergePath appends the directories of extra that first lacks.
func mergePath(first, extra string) string {
	seen := make(map[string]bool)
	var dirs []string
	for _, list := range []string{first, extra} {
		for _, d := range filepath.SplitList(list) {
			if d != "" && !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}
