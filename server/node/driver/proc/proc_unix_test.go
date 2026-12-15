//go:build !windows

package proc

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// The reader of stdout writes to the CLI as it handles a line, while the CLI
// writes more than a pipe holds before it reads its stdin: neither may wait
// for the other.
func TestWriteWhileCLIWaitsForItsReader(t *testing.T) {
	const size = 300_000 // above a pipe's capacity, each way
	p, err := Start(t.TempDir(), "sh", "-c", `echo ready; head -c `+strconv.Itoa(size)+` /dev/zero | tr '\0' x; echo; wc -c`)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	read := make(chan error, 1)
	go func() {
		read <- p.ReadLines(func(line []byte) error {
			lines = append(lines, strings.TrimSpace(string(line)))
			switch len(lines) {
			case 1:
				return p.WriteJSON(strings.Repeat("y", size))
			case 2:
				go p.Close()
			}
			return nil
		})
	}()
	select {
	case err := <-read:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		p.group.Kill()
		t.Fatal("the reader and the CLI wait for each other")
	}
	// The line is the JSON string, its quotes and the newline.
	if len(lines) != 3 || lines[0] != "ready" || len(lines[1]) != size || lines[2] != strconv.Itoa(size+3) {
		t.Fatalf("got %d lines, the CLI read %q bytes", len(lines), lines[len(lines)-1])
	}
}
