package session

import (
	"testing"
	"unicode/utf8"
)

// A title CLI's output becomes a session's title or error: bytes in a legacy
// code page must not make those proto strings invalid.
func TestRunTitleCommandOutputIsUTF8(t *testing.T) {
	stdout, stderr, err := runTitleCommand(t.Context(), "sh", []string{"-c", `printf 'T\326\320'; printf 'E\326\320' >&2`}, t.TempDir(), "")
	if err != nil || !utf8.ValidString(stdout) || !utf8.ValidString(stderr) {
		t.Fatalf("stdout %q stderr %q err %v", stdout, stderr, err)
	}
}
