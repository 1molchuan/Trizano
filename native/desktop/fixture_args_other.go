//go:build !js

package desktop

import (
	"os"
	"slices"
)

// useFixture reports whether the command line asks for the built-in sample
// data (--fixture) instead of a hub.
func useFixture() bool { return slices.Contains(os.Args[1:], "--fixture") }
