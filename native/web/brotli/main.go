// Brotli compresses standard input to standard output, to precompress the
// browser build's WebAssembly for the hub to send.
package main

import (
	"flag"
	"io"
	"log"
	"os"

	"github.com/andybalholm/brotli"
)

func main() {
	quality := flag.Int("q", brotli.BestCompression, "quality, 0 to 11: the best takes minutes for the WebAssembly")
	flag.Parse()
	// 24 is the largest window of the format's standard, which browsers decode.
	w := brotli.NewWriterOptions(os.Stdout, brotli.WriterOptions{Quality: *quality, LGWin: 24})
	if _, err := io.Copy(w, os.Stdin); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}
}
