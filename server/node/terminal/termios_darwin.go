//go:build darwin

package terminal

import "golang.org/x/sys/unix"

const getTermios = unix.TIOCGETA
