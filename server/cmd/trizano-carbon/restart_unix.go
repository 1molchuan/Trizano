//go:build !windows

package main

import (
	"os"
	"syscall"
)

func restartHub(exe string) error {
	return syscall.Exec(exe, os.Args, os.Environ())
}
