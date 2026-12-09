package editor_test

// Word completion, as the web's Monaco offers it: typing a few letters of a
// word of the file offers the words that match, Tab takes one in place of what
// was typed, nothing pops up while the caret is in a comment unless Ctrl+Space
// asks, and no keyword that the file does not hold is offered.

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func (b *bench) menu() []string {
	var out []string
	for _, s := range b.tt.Texts() {
		if s == "greeting" || s == "return" || s == "range" {
			out = append(out, s)
		}
	}
	return out
}

func TestTypingAWordOffersTheWordsOfTheFile(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.tt.Type("gre")
	b.tt.Frame()
	if got := b.menu(); !slices.Contains(got, "greeting") {
		t.Fatalf("menu %q after typing gre: %q", got, b.tt.Texts())
	}
	b.key(0, ui.KeyTab)
	if text, _ := b.p.Text(wsKey, "src/main.go"); !strings.HasPrefix(text, "greetingpackage main") {
		t.Fatalf("text %q", text[:30])
	}
}

func TestNoCompletionInACommentUntilAsked(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.tt.Type("// gre")
	b.tt.Frame()
	if got := b.menu(); len(got) > 0 {
		t.Fatalf("menu %q in a comment", got)
	}
	b.key(ui.Ctrl, ui.KeySpace)
	if got := b.menu(); !slices.Contains(got, "greeting") {
		t.Fatalf("menu %q after Ctrl+Space", got)
	}
}

func TestNoKeywordsAreOffered(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.tt.Type("retu")
	b.tt.Frame()
	if got := b.menu(); slices.Contains(got, "return") {
		t.Fatalf("menu %q offers a keyword the file does not hold", got)
	}
}
