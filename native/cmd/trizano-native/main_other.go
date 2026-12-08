//go:build !js

package main

import (
	"os"
	"slices"
)

// useFixture reports whether the command line asks for the built-in sample
// data (--fixture) instead of a hub.
func useFixture() bool { return slices.Contains(os.Args[1:], "--fixture") }

// subcommand runs the subcommand the command line names, and reports whether
// it named one.
func subcommand() bool {
	if len(os.Args) < 2 || os.Args[1] != "serve-web" {
		return false
	}
	serveWeb(os.Args[2:])
	return true
}
