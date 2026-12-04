//go:build !windows

package main

import (
	"os"
	"syscall"

	"github.com/1molchuan/trizano/server/node"
)

func restartServe(exe string, layout node.Layout) error {
	return syscall.Exec(exe, []string{exe, "serve", "--root", layout.Root}, os.Environ())
}
