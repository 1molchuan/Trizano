//go:build !js

package main

import (
	"log"
	"os"

	"github.com/1molchuan/trizano/native/app/pdf"
	pdfworker "github.com/1molchuan/trizano/native/app/pdf/worker"
)

func runPDFWorker() bool {
	if len(os.Args) >= 2 && os.Args[1] == "pdf-worker" {
		cache := ""
		if len(os.Args) >= 3 {
			cache = os.Args[2]
		}
		if err := pdfworker.Serve(os.Stdin, os.Stdout, cache); err != nil {
			log.Fatal(err)
		}
		return true
	}
	pdf.WorkerSubcommand = "pdf-worker"
	return false
}
