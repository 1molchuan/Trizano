//go:build !windows

package node

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const loginShellTimeout = 5 * time.Second

// loginEnv returns the environment of the user's interactive login shell by
// invoking this binary's hidden dump-env subcommand inside it. Keys in exclude
// are stripped from the shell's inherited environment so variables removed
// from rc files do not linger from a previous adoption.
func loginEnv(exclude map[string]bool) (map[string]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginShellTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-ilc", shellQuote(exe)+" dump-env")
	cmd.Stdin = nil
	if len(exclude) > 0 {
		for _, kv := range os.Environ() {
			if k, _, ok := strings.Cut(kv, "="); ok && exclude[k] {
				continue
			}
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", shell, err)
	}
	lines := strings.Split(string(out), "\n")
	for i := len(lines) - 2; i >= 0; i-- {
		if strings.TrimRight(lines[i], "\r") == envMarker {
			var pairs []string
			if err := json.Unmarshal([]byte(lines[i+1]), &pairs); err != nil {
				return nil, fmt.Errorf("decode login env: %w", err)
			}
			return parseEnviron(pairs), nil
		}
	}
	return nil, fmt.Errorf("%s: missing %s marker", shell, envMarker)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
