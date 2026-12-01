package proc

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The kept stderr ends up in a session's error, a proto string: a cut through
// a character or a CLI writing a legacy code page must not make it invalid.
func TestTailSuffixIsUTF8(t *testing.T) {
	tl := &tail{max: 8}
	tl.Write([]byte("⠋⠙⠹")) // 9 bytes: the cut keeps 2 bytes of the first
	if s := tl.suffix(); !utf8.ValidString(s) || !strings.HasSuffix(s, "⠙⠹") {
		t.Fatalf("suffix %q", s)
	}
	tl = &tail{max: 64}
	tl.Write([]byte("\xcf\xb5\xcd\xb3\xd5\xd2\xb2\xbb\xb5\xbd")) // GBK
	if s := tl.suffix(); !utf8.ValidString(s) {
		t.Fatalf("suffix %q", s)
	}
}

func TestStartFailureIsUTF8(t *testing.T) {
	p, err := Start(t.TempDir(), "sh", "-c", `printf 'x\317\265' >&2; exit 3`)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	if err := p.Wait(); err == nil || !utf8.ValidString(err.Error()) {
		t.Fatalf("Wait %q", err)
	}
}
