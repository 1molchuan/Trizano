//go:build !windows

package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeSessionCLI writes a 0700 wrapper script at <dir>/trizano-h3 that exports
// the session's orchestration env and execs the real TRIZANO_CLI with all args.
func writeSessionCLI(dir string, env []string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		fmt.Fprintf(&b, "export %s=%s\n", k, shQuote(v))
	}
	b.WriteString("exec \"$TRIZANO_CLI\" \"$@\"\n")
	path := filepath.Join(dir, "trizano-h3")
	if err := os.WriteFile(path, []byte(b.String()), 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o700); err != nil {
		return "", err
	}
	return path, nil
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
