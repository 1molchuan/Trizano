//go:build !js

package desktop

import (
	"os"

	"github.com/1molchuan/trizano/native/app/pdf"
)

// Subcommand runs the subcommand the program's own is, the one that renders
// PDF pages, and reports whether it was named. A desktop program calls it
// first, before it makes anything of its own.
func Subcommand() bool {
	if len(os.Args) < 2 || os.Args[1] != pdf.WorkerSubcommand {
		return false
	}
	servePDF()
	return true
}
