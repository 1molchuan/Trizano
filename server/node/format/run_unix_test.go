//go:build !windows && !js

package format

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// workspace is a directory with the fake formatter script and a file of the
// text "hello" in it; run gets the script's arguments.
func workspace(t *testing.T, script string) string {
	t.Helper()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "fmt.sh"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func run(ws string, f *nodev1.FormatterSettings, text string) (string, error) {
	return Run(context.Background(), Job{Name: "fake", Formatter: f, Workspace: ws, File: "a.txt", Text: text, TabSize: 4, InsertSpaces: true})
}

func TestStdinFormatter(t *testing.T) {
	ws := workspace(t, "tr a-z A-Z\n")
	// The program is a path with a slash, so relative to the workspace.
	got, err := run(ws, &nodev1.FormatterSettings{Command: []string{"./fmt.sh"}}, "one\r\ntwo\n")
	if err != nil || got != "ONE\nTWO\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestInPlaceFormatterEditsACopy(t *testing.T) {
	// Writes the upper-cased text over the file it is given.
	ws := workspace(t, "tr a-z A-Z <\"$1\" >\"$1.new\" && mv \"$1.new\" \"$1\"\n")
	got, err := run(ws, &nodev1.FormatterSettings{Command: []string{"./fmt.sh", "${file}"}, Input: "file"}, "from the buffer")
	if err != nil || got != "FROM THE BUFFER" {
		t.Errorf("got %q, %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "a.txt")); string(b) != "hello" {
		t.Errorf("the file in the workspace became %q", b)
	}
}

func TestCommandVariablesAndWorkspaceDirectory(t *testing.T) {
	ws := workspace(t, "printf '%s\\n' \"$@\"; pwd\n")
	ws, _ = filepath.EvalSymlinks(ws)
	got, err := run(ws, &nodev1.FormatterSettings{
		Command: []string{"${workspaceFolder}/fmt.sh", "${file}", "${fileBasename}", "${fileDirname}", "${workspaceFolder}", "${tabSize}", "${insertSpaces}"},
	}, "x")
	want := strings.Join([]string{filepath.Join(ws, "a.txt"), "a.txt", ws, ws, "4", "true", ws}, "\n") + "\n"
	if err != nil || got != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

func TestFormatterEnvironment(t *testing.T) {
	ws := workspace(t, "printf '%s' \"$FMT_MODE\"\n")
	got, err := run(ws, &nodev1.FormatterSettings{Command: []string{"./fmt.sh"}, Env: []string{"FMT_MODE=strict"}}, "x")
	if err != nil || got != "strict" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestFormatterNotInstalled(t *testing.T) {
	_, err := run(t.TempDir(), &nodev1.FormatterSettings{Command: []string{"no-such-formatter-program", "-"}}, "x")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "no-such-formatter-program") {
		t.Errorf("got %v", err)
	}
}

func TestFormatterTimesOutAndItsProcessesEnd(t *testing.T) {
	defer func(d time.Duration) { Timeout = d }(Timeout)
	Timeout = 300 * time.Millisecond
	// The shell starts a child that outlives it unless the group is killed.
	ws := workspace(t, "sleep 30 &\nwait\n")
	start := time.Now()
	_, err := run(ws, &nodev1.FormatterSettings{Command: []string{"./fmt.sh"}}, "x")
	if connect.CodeOf(err) != connect.CodeDeadlineExceeded {
		t.Errorf("got %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestFormatterErrorCarriesTheEndOfStderr(t *testing.T) {
	ws := workspace(t, "i=1; while [ $i -le 20 ]; do echo \"line $i\" >&2; i=$((i+1)); done; exit 2\n")
	_, err := run(ws, &nodev1.FormatterSettings{Command: []string{"./fmt.sh"}}, "x")
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("got %v", err)
	}
	if m := err.Error(); !strings.Contains(m, "line 20") || strings.Contains(m, "line 1\n") || !strings.Contains(m, "fake") {
		t.Errorf("message %q", m)
	}
}

func TestEmptyOutputOfNonEmptyTextIsAFailure(t *testing.T) {
	ws := workspace(t, "cat >/dev/null\n")
	_, err := run(ws, &nodev1.FormatterSettings{Command: []string{"./fmt.sh"}}, "text")
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Errorf("got %v", err)
	}
	if got, err := run(ws, &nodev1.FormatterSettings{Command: []string{"./fmt.sh"}}, " \n"); err != nil || got != "" {
		t.Errorf("empty text: %q, %v", got, err)
	}
}
