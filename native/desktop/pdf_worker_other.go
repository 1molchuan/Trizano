//go:build !js

package desktop

import (
	"log"
	"os"

	"github.com/1molchuan/trizano/native/app/pdf"
	pdfworker "github.com/1molchuan/trizano/native/app/pdf/worker"
)

func init() { pdf.WorkerSubcommand = "pdf-worker" }

// servePDF is the child process that renders PDF pages via PDFium WASM
// (pdf/worker.Serve). It exits when its stdin closes.
func servePDF() {
	cacheBase := ""
	if len(os.Args) >= 3 {
		cacheBase = os.Args[2]
	}
	if err := pdfworker.Serve(os.Stdin, os.Stdout, cacheBase); err != nil {
		log.Fatal(err)
	}
}
