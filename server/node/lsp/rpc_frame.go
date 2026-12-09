// Ported from github.com/Licoy/huncrow internal/lsp/rpc_frame.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	// maxHeaderBytes bounds a frame's headers; real ones are under 100 bytes.
	maxHeaderBytes = 8 << 10
	// maxFrameBytes bounds one message a server sends, as huncrow does.
	maxFrameBytes = 64 << 20
)

// readFrame reads one Content-Length framed message: a server's output is
// untrusted, so anything else ends the connection.
func readFrame(r *bufio.Reader) ([]byte, error) {
	length, headerBytes := 0, 0
	for {
		line, err := r.ReadSlice('\n')
		if err != nil {
			if err == io.EOF && (headerBytes > 0 || len(line) > 0) {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		headerBytes += len(line)
		header, ok := strings.CutSuffix(string(line), "\r\n")
		if !ok || headerBytes > maxHeaderBytes {
			return nil, fmt.Errorf("invalid LSP frame header")
		}
		if header == "" {
			break
		}
		name, value, ok := strings.Cut(header, ":")
		if !ok || name == "" {
			return nil, fmt.Errorf("invalid LSP frame header")
		}
		if strings.EqualFold(name, "Content-Length") {
			size, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
			if length != 0 || err != nil || size == 0 || size > maxFrameBytes {
				return nil, fmt.Errorf("invalid LSP Content-Length %q", value)
			}
			length = int(size)
		}
	}
	if length == 0 {
		return nil, fmt.Errorf("missing LSP Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return body, nil
}

func writeFrame(w *bufio.Writer, body []byte) error {
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	return w.Flush()
}
