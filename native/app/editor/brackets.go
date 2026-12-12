package editor

// Bracket pair colorization, which the web's Monaco has on: a bracket takes
// one of six colors by how deep it is, outside strings and comments, and a
// closing bracket nothing opened is red. MyGo's editor colors tokens by their
// kind, and has no kind for this, so a tokenizer wraps the language's own and
// splits the brackets out of its tokens as kinds of tokens that Markdown and
// Diff are the only languages to use, which the theme then colors by depth
// (colors).

import (
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/editor"
)

// bracketKinds are the kinds a bracket takes by its depth, round a list of six
// as Monaco's colors are; unexpectedBracket is a closing bracket with no opening
// one. Markdown and Diff, the only languages to use them, are left as they are
// (withBrackets). TokenCode is not among them: MyGo matches no bracket in a
// token of that kind, as none in a string. TokenLink is the last, the bluest
// of the colors: the word a click with the modifier goes from is drawn in it.
var bracketKinds = [...]editor.TokenKind{
	editor.TokenHeading, editor.TokenEmphasis, editor.TokenStrong, editor.TokenInserted, editor.TokenDeleted, editor.TokenLink,
}

const unexpectedBracket = editor.TokenInvalid

// The depth a line starts in is held in bits 56 to 61 of the state, which no
// tokenizer of MyGo's uses (its markup's reach bit 55, and a template's or an Astro file's 62 and 63).
const (
	depthShift = 56
	depthMask  = 1<<6 - 1
)

// Monaco's colors of brackets by depth, from the web's theme.ts, and of the
// unexpected one, from Monaco's own theme.
var (
	lightBrackets = [...]string{"#0431fa", "#319331", "#7b3814", "#8250df", "#bf3989", "#0550ae"}
	darkBrackets  = [...]string{"#ffd700", "#da70d6", "#179fff", "#7ee787", "#ffa657", "#d2a8ff"}
	unexpectedRGB = "#ff1212cc"
)

// bracketTokenizer is a language's tokenizer that sets its brackets apart.
type bracketTokenizer struct {
	base        editor.Tokenizer
	open, close string // the bracket bytes: the opening and closing ones
}

func (t bracketTokenizer) Tokenize(line string, state uint64, toks []editor.Token) ([]editor.Token, uint64) {
	depth := int(state >> depthShift & depthMask)
	n0 := len(toks)
	toks, next := t.base.Tokenize(line, state&^(depthMask<<depthShift), toks)
	if !strings.ContainsAny(line, t.open+t.close) {
		return toks, next | uint64(depth)<<depthShift
	}
	base := append([]editor.Token(nil), toks[n0:]...)
	toks = toks[:n0]
	start := 0
	for _, tk := range base {
		if tk.Kind == editor.TokenString || tk.Kind == editor.TokenComment {
			toks = append(toks, tk)
			start = tk.End
			continue
		}
		from := start
		for i := start; i < tk.End; i++ {
			var kind editor.TokenKind
			switch c := line[i]; {
			case strings.IndexByte(t.open, c) >= 0:
				kind = bracketKinds[depth%len(bracketKinds)]
				depth = min(depth+1, depthMask)
			case strings.IndexByte(t.close, c) >= 0 && depth == 0:
				kind = unexpectedBracket
			case strings.IndexByte(t.close, c) >= 0:
				depth--
				kind = bracketKinds[depth%len(bracketKinds)]
			default:
				continue
			}
			if i > from {
				toks = append(toks, editor.Token{End: i, Kind: tk.Kind})
			}
			toks = append(toks, editor.Token{End: i + 1, Kind: kind})
			from = i + 1
		}
		if from < tk.End {
			toks = append(toks, editor.Token{End: tk.End, Kind: tk.Kind})
		}
		start = tk.End
	}
	return toks, next | uint64(depth)<<depthShift
}

// bracketed caches the languages made by withBrackets.
var bracketed sync.Map

// withBrackets is l with its brackets colored by depth: the one made first for
// it, as editors compare languages, or l itself when it has no brackets of one
// byte, or is Markdown or Diff, whose kinds the brackets would take.
func withBrackets(l *editor.Language) *editor.Language {
	if made, ok := bracketed.Load(l); ok {
		return made.(*editor.Language)
	}
	var open, close string
	for _, p := range l.Brackets {
		if len(p.Open) == 1 && len(p.Close) == 1 {
			open, close = open+p.Open, close+p.Close
		}
	}
	if open == "" || l.Name == "Markdown" || l.Name == "Diff" {
		return l
	}
	made := *l
	made.Tokenizer = bracketTokenizer{base: l.Tokenizer, open: open, close: close}
	got, _ := bracketed.LoadOrStore(l, &made)
	return got.(*editor.Language)
}

// hasBrackets reports whether l is made by withBrackets.
func hasBrackets(l *editor.Language) bool {
	if l == nil {
		return false
	}
	_, ok := l.Tokenizer.(bracketTokenizer)
	return ok
}

// bracketColors gives the theme the colors of the brackets by depth.
func bracketColors(th *editor.Theme, dark bool, scheme string) {
	colors := lightBrackets
	if dark {
		colors = darkBrackets
	}
	for i, k := range bracketKinds {
		color := s.Hex(colors[i])
		switch scheme {
		case "soft":
			color = color.Mix(th.Text, 0.65)
		case "plain":
			color = th.Text
		}
		th.Tokens[k] = editor.TokenStyle{Color: color}
	}
	th.Tokens[unexpectedBracket] = editor.TokenStyle{Color: s.Hex(unexpectedRGB)}
}
