//go:build !js

package desktop

import (
	"os"

	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/pdf"
)

// Subcommand runs the subcommand the program's own is (formula typesetting or
// PDF rendering), and reports whether one was named. A desktop program calls
// it first, before it makes anything of its own.
func Subcommand() bool {
	if len(os.Args) < 2 {
		return false
	}
	switch os.Args[1] {
	case markdown.MathSubcommand:
		serveMath()
		return true
	case pdf.WorkerSubcommand:
		servePDF()
		return true
	}
	return false
}
