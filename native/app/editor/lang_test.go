package editor

// One sample per language this package tokenizes: the big classes (comment,
// string, key, value, keyword) land in the right kinds. A case is a line, the
// text of a token in it, and the kind that text must have; lines go on from
// each other's state.

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/fixture"
)

type mark struct {
	text string
	kind editor.TokenKind
}

// checkLines tokenizes the lines of a sample in order and checks that the
// first occurrence of each mark's text in its line has the mark's kind.
func checkLines(t *testing.T, id string, lines []string, marks [][]mark) {
	t.Helper()
	l := syntaxOf(id)
	if l == nil {
		t.Fatalf("%s: no highlighting", id)
	}
	var state uint64
	for i, line := range lines {
		var toks []editor.Token
		toks, state = l.Tokenizer.Tokenize(line, state, toks)
		for _, m := range marks[i] {
			at := strings.Index(line, m.text)
			if at < 0 {
				t.Fatalf("%s line %d: no %q in %q", id, i, m.text, line)
			}
			for _, tk := range toks {
				if at < tk.End {
					if tk.Kind != m.kind {
						t.Errorf("%s line %d: %q in %q is kind %d, want %d", id, i, m.text, line, tk.Kind, m.kind)
					}
					break
				}
			}
		}
	}
}

func TestAstroHighlighting(t *testing.T) {
	checkLines(t, "astro", []string{
		"---",
		"const title = \"Hi\";",
		"---",
		"<h1 class=\"big\">{title}</h1>",
		"---",
	}, [][]mark{
		{{"---", editor.TokenMeta}},
		{{"const", editor.TokenKeyword}, {"\"Hi\"", editor.TokenString}},
		{{"---", editor.TokenMeta}},
		{{"h1", editor.TokenTag}, {"class", editor.TokenAttribute}},
		{{"---", editor.TokenText}},
	})
}

func TestCMakeHighlighting(t *testing.T) {
	checkLines(t, "cmake", []string{
		"# a comment",
		"if(WIN32)",
		"add_executable(app \"main.cpp\" ${SRC})",
		"endif()",
	}, [][]mark{
		{{"a comment", editor.TokenComment}},
		{{"if", editor.TokenKeyword}},
		{{"add_executable", editor.TokenFunction}, {"\"main.cpp\"", editor.TokenString}, {"${SRC}", editor.TokenVariable}},
		{{"endif", editor.TokenKeyword}},
	})
}

// TestSamplesAreHighlighted: each sample file of the fixture is found by its
// path as the language its name says, which the picker lists as highlighted,
// and the highlighting colors something in it.
func TestSamplesAreHighlighted(t *testing.T) {
	for path, text := range fixture.LanguageSamples() {
		id := Detect(path, "")
		l := syntaxOf(id)
		if l == nil || !Highlighted(id) {
			t.Errorf("%s: language %q has no highlighting", path, id)
			continue
		}
		var state uint64
		colored := false
		for _, line := range strings.Split(text, "\n") {
			var toks []editor.Token
			toks, state = l.Tokenizer.Tokenize(line, state, toks)
			for _, tk := range toks {
				colored = colored || tk.Kind != editor.TokenText
			}
		}
		if !colored {
			t.Errorf("%s: nothing colored", path)
		}
	}
}
