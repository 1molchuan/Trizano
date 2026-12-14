//go:build !js && !windows

package pdf

import "os/exec"

func configureProc(*exec.Cmd) {}
