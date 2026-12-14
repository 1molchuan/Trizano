//go:build windows

package pdf

import (
	"os/exec"
	"syscall"
)

// configureProc hides the console window when spawning pdf-worker on Windows.
func configureProc(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
