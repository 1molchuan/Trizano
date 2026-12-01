package terminal

import "os/exec"

// Windows has no pty here yet: creack/pty refuses to start one.
func hangUpGroup(cmd *exec.Cmd) bool { cmd.Process.Kill(); return false }

func killGroup(cmd *exec.Cmd) { cmd.Process.Kill() }
