//go:build !windows

package files

import (
	"path/filepath"
	"syscall"
	"testing"

	"connectrpc.com/connect/v2"
)

// A FIFO is refused rather than waited on.
func TestFIFO(t *testing.T) {
	dir := workspace(t, map[string]string{})
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir, "pipe"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("Read(pipe): %v", err)
	}
	if _, err := List(dir, "pipe"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("List(pipe): %v", err)
	}
}
