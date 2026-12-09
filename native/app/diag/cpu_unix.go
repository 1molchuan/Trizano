//go:build !js && !windows

package diag

import "syscall"

// cpuSeconds is the CPU time the process has used, its threads' together.
func cpuSeconds() float64 {
	var ru syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return float64(ru.Utime.Nano()+ru.Stime.Nano()) / 1e9
}
