//go:build !js

package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/1molchuan/trizano/native/app/pdf"
	pdfworker "github.com/1molchuan/trizano/native/app/pdf/worker"
)

func runPDFWorker() bool {
	if len(os.Args) >= 2 && os.Args[1] == "pdf-worker" {
		if err := pdfworker.Serve(os.Stdin, os.Stdout, os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return true
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	pdf.CacheDir = filepath.Join(dir, "trizano-shot-pdfium-cache")
	pdf.WorkerSubcommand = "pdf-worker"
	return false
}
