//go:build darwin

package selfupdate

import "golang.org/x/sys/unix"

func swapDirs(a, b string) error {
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}
