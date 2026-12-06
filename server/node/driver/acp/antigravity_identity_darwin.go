//go:build darwin

package acp

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

const macKeychainTimeout = 3 * time.Second

func readAntigravityIdentity(ctx context.Context) string {
	cctx, cancel := context.WithTimeout(ctx, macKeychainTimeout)
	defer cancel()
	out, err := exec.CommandContext(cctx, "security", "find-generic-password", "-s", "gemini", "-a", "antigravity", "-w").Output()
	if err == nil {
		return parseAntigravityEmail(out)
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 44 {
		if raw, ferr := readAntigravityTokenFile(); ferr == nil {
			return parseAntigravityEmail(raw)
		}
	}
	return ""
}
