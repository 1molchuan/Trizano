package editor

// Bracket pair colorization: brackets take a kind by their depth, round a list
// of six, outside strings and comments, over lines; a closing one with no
// opening is unexpected; the theme colors those kinds as Monaco does, and
// leaves Markdown's own.

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// bracketKindsOf are the kinds of the brackets of the lines, in order.
func bracketKindsOf(t *testing.T, id string, lines ...string) []editor.TokenKind {
	t.Helper()
	l := syntaxOf(id)
	var state uint64
	var kinds []editor.TokenKind
	for _, line := range lines {
		var toks []editor.Token
		toks, state = l.Tokenizer.Tokenize(line, state, toks)
		start := 0
		for _, tk := range toks {
			if tk.End-start == 1 && (tk.Kind == unexpectedBracket || slices.Contains(bracketKinds[:], tk.Kind)) {
				kinds = append(kinds, tk.Kind)
			}
			start = tk.End
		}
	}
	return kinds
}

func TestBracketsTakeKindsByDepth(t *testing.T) {
	k := bracketKinds
	got := bracketKindsOf(t, "go", `f(a[b{c}]) // (not this`, `x := "(" + ")"`, `(((((((`, `)`)
	want := []editor.TokenKind{
		k[0], k[1], k[2], k[2], k[1], k[0], // f(a[b{c}])
		k[0], k[1], k[2], k[3], k[4], k[5], k[0], // seven deep: the colors go round
		k[0], // the last of them closed
	}
	if len(got) != len(want) {
		t.Fatalf("kinds %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bracket %d is kind %d, want %d", i, got[i], want[i])
		}
	}
	if got := bracketKindsOf(t, "go", "x)", "y("); got[0] != unexpectedBracket || got[1] != bracketKinds[0] {
		t.Errorf("an unopened closing bracket: %v", got)
	}
}

// MyGo pairs a bracket with its match only in a token it takes for code: a
// bracket of any depth must stay one, so that from before each opening bracket
// the caret goes past the one that closes it, not to the end of the pair
// around it.
func TestBracketsOfEveryDepthStillMatch(t *testing.T) {
	// The bracket d deep opens at 2d and closes at 23-2d.
	b := editor.NewBuffer("(a(a(a(a(a(ax)a)a)a)a)a)a")
	b.SetLanguage(syntaxOf("go"))
	st := &editor.State{Buffer: b}
	tt := ui.NewTester(func() { editor.View(st).Style(fill) }, 400, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	for depth := range 6 {
		st.Select(2*depth, 2*depth)
		st.Run(editor.MoveToBracket)
		if got, want := st.Cursor(), 24-2*depth; got != want {
			t.Errorf("from the bracket %d deep the caret goes to %d, want %d", depth, got, want)
		}
	}
}

func TestBracketColorsAreMonacosAndLeaveMarkdownAlone(t *testing.T) {
	for _, dark := range []bool{false, true} {
		v, _ := theme.Derive(theme.Codex, theme.Custom{}, dark)
		th := colors(v, dark, false, true, &settings.CodeColors{})
		want := lightBrackets
		if dark {
			want = darkBrackets
		}
		for i, kind := range bracketKinds {
			if got := th.Tokens[kind].Color; got != s.Hex(want[i]) {
				t.Errorf("dark=%v: depth %d is %v, want %s", dark, i, got, want[i])
			}
		}
		if plain := colors(v, dark, false, false, &settings.CodeColors{}); plain.Tokens[editor.TokenEmphasis].Color == th.Tokens[editor.TokenEmphasis].Color {
			t.Errorf("dark=%v: a language without colored brackets takes their colors", dark)
		}
	}
	if hasBrackets(syntaxOf("markdown")) || !hasBrackets(syntaxOf("go")) || hasBrackets(syntaxOf("plaintext")) {
		t.Error("only languages other than Markdown, and with brackets, have them colored")
	}
}
