//go:build !js

package main

import (
	"os"

	"github.com/1molchuan/trizano/native/desktop"
)

// subcommand runs the subcommand the command line names, and reports whether
// it named one.
func subcommand() bool {
	if len(os.Args) > 1 && os.Args[1] == "serve-web" {
		serveWeb(os.Args[2:])
		return true
	}
	return desktop.Subcommand()
}
