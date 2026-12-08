package theme

import (
	"testing"

	s "github.com/egoist/mygo/style"
)

// TestPalette checks the window's background, the body's text and the
// accent against the tokens of web/src/index.css that they stand for:
// --background, --foreground and --primary of the codex theme.
func TestPalette(t *testing.T) {
	for _, c := range []struct {
		name string
		got  s.Color
		want string
	}{
		{"light background", lightTheme.Background, "#ffffff"},
		{"light text", lightTheme.Text, "#111318"},
		{"light accent", lightTheme.Accent, "#111318"},
		{"dark background", darkTheme.Background, "#141518"},
		{"dark text", darkTheme.Text, "#eceef2"},
		{"dark accent", darkTheme.Accent, "#eef0f4"},
	} {
		if c.got != s.Hex(c.want) {
			t.Errorf("%s is %v, want %s", c.name, c.got, c.want)
		}
	}
}
