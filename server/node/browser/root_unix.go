//go:build !windows

package browser

import "os"

func isRoot() bool {
	return os.Geteuid() == 0
}
