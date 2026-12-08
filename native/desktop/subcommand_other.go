//go:build !js

package desktop

import (
	"os"

	"github.com/1molchuan/trizano/native/app/markdown"
)

// Subcommand runs the subcommand the program's own is, the one that renders
// diagrams, and reports whether it was named. A desktop program calls it
// first, before it makes anything of its own.
func Subcommand() bool {
	if len(os.Args) < 2 || os.Args[1] != markdown.MermaidSubcommand {
		return false
	}
	serveMermaid()
	return true
}
