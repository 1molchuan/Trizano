// Adapted from github.com/Licoy/huncrow internal/vim/ex_test.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import "testing"

func TestVimEx(t *testing.T) {
	for _, tt := range []struct {
		text string
		want Ex
	}{
		{"w", Ex{Action: Save}},
		{"q", Ex{Action: Close}},
		{"wq", Ex{Action: SaveAndClose}},
		{" x ", Ex{Action: SaveAndClose}},
		{"12", Ex{Action: GoToLine, Line: 12}},
		{"0", Ex{Action: GoToLine, Line: 1}},
		{"", Ex{}},
		{"\t\u3000", Ex{}},
	} {
		if got, err := ParseEx(tt.text); err != nil || got != tt.want {
			t.Errorf("ParseEx(%q) = %v, %v, want %v", tt.text, got, err, tt.want)
		}
	}
	for _, text := range []string{"w file", "q!", "s/a/b/", "%s", "W", ":w", "-3", "redo"} {
		_, err := ParseEx(text)
		if command, ok := err.(*CommandError); !ok || command.Code != NotEditorCommand || command.Text() != "不是编辑器命令："+text {
			t.Errorf("ParseEx(%q) = %#v", text, err)
		}
	}
}
