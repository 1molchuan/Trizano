//go:build windows

package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// writeSessionCLI writes a batch wrapper at <dir>/trizano-h3.cmd that sets the
// session's orchestration env and invokes the real TRIZANO_CLI with all args.
func writeSessionCLI(dir string, env []string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("@echo off\r\nsetlocal\r\n")
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		fmt.Fprintf(&b, "set \"%s=%s\"\r\n", k, strings.ReplaceAll(v, "%", "%%"))
	}
	b.WriteString("\"%TRIZANO_CLI%\" %*\r\n")
	path := filepath.Join(dir, "trizano-h3.cmd")
	if err := os.WriteFile(path, []byte(b.String()), 0o700); err != nil {
		return "", err
	}
	return path, nil
}
