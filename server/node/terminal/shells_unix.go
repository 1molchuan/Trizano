//go:build !windows

package terminal

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// nonInteractiveShells are entries commonly listed in /etc/shells that are not
// usable interactive login shells (including multiplexers and restricted shells).
var nonInteractiveShells = map[string]bool{
	"nologin":   true,
	"false":     true,
	"true":      true,
	"sync":      true,
	"halt":      true,
	"shutdown":  true,
	"git-shell": true,
	"screen":    true,
	"tmux":      true,
	"rbash":     true,
	"rksh":      true,
	"rzsh":      true,
}

func probeShells() []shellSpec {
	return probeUnixShells(cmp.Or(os.Getenv("SHELL"), "/bin/sh"), "/etc/shells")
}

func probeUnixShells(defaultPath, etcShells string) []shellSpec {
	type dedupKey struct {
		realPath string
		base     string
	}
	seen := make(map[dedupKey]bool)
	usedID := make(map[string]bool)
	var out []shellSpec

	add := func(raw string, isDefault bool) {
		p := strings.TrimSpace(raw)
		if p == "" {
			return
		}
		base := filepath.Base(p)
		if !isDefault {
			if nonInteractiveShells[base] {
				return
			}
			info, err := os.Stat(p)
			if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
				return
			}
		}
		realPath := filepath.Clean(p)
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			realPath = resolved
		}
		key := dedupKey{realPath: realPath, base: base}
		if seen[key] {
			return
		}
		seen[key] = true

		id := base
		title := base
		if usedID[id] {
			id = p
			title = fmt.Sprintf("%s (%s)", base, p)
		}
		usedID[id] = true
		out = append(out, shellSpec{
			ID:        id,
			Title:     title,
			IsDefault: isDefault,
			Argv:      []string{p, "-l"},
		})
	}

	add(defaultPath, true)
	if data, err := os.ReadFile(etcShells); err == nil {
		for line := range strings.Lines(string(data)) {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			add(line, false)
		}
	}
	return out
}
