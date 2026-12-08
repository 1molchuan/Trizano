//go:build !js

package main

import (
	"os"
	"slices"

	"github.com/1molchuan/trizano/native/app/markdown"
)

// useFixture reports whether the command line asks for the built-in sample
// data (--fixture) instead of a hub.
func useFixture() bool { return slices.Contains(os.Args[1:], "--fixture") }

// subcommand runs the subcommand the command line names, and reports whether
// it named one.
func subcommand() bool {
	if len(os.Args) < 2 {
		return false
	}
	switch os.Args[1] {
	case "serve-web":
		serveWeb(os.Args[2:])
	case markdown.MermaidSubcommand:
		serveMermaid()
	default:
		return false
	}
	return true
}
