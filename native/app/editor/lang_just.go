package editor

// The tokenizer of justfiles: settings, assignments, recipes, and the
// recipes' bodies, which are shell commands with {{ interpolations }}.

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

func justLanguage() *editor.Language {
	return &editor.Language{Name: "Just", LineComment: "#", TabSize: 4,
		Brackets:  []editor.BracketPair{{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"}},
		AutoClose: append([]editor.BracketPair{{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"}}, quoted("\"", "'", "`")...),
		Tokenizer: justTokenizer{}}
}

// A justfile's line is in a recipe's body once a recipe's line has come and
// no line that is not indented since; the shell's state in the body goes above
// this bit.
const justBody uint64 = 1

var justKeywords = words("set export unexport alias import mod if else")

type justTokenizer struct{}

func (justTokenizer) Tokenize(line string, state uint64, toks []editor.Token) ([]editor.Token, uint64) {
	s := newSpans(toks)
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return s.toks, state
	}
	if line[0] == ' ' || line[0] == '\t' {
		if state&justBody == 0 {
			return s.toks, state
		}
		return justBodyLine(s, line, state>>1)
	}
	switch {
	case line[0] == '#':
		s.to(len(line), editor.TokenComment)
	case line[0] == '[':
		justAttribute(s, line)
	default:
		return justStatement(s, line)
	}
	return s.toks, 0
}

// justAttribute covers an attribute line, [private] or [group('x')]: a name
// that is a constant, and the strings of its arguments.
func justAttribute(s *spans, line string) {
	name := wordEnd(line, 1, func(b byte) bool { return !(isWordByte(b) || b == '-') })
	s.span(1, name, editor.TokenConstant)
	justExpr(s, line, name, len(line))
}

// justStatement covers a line that is not indented: a setting, an assignment
// or a recipe's line, which opens its body.
func justStatement(s *spans, line string) ([]editor.Token, uint64) {
	first := wordEnd(line, 0, func(b byte) bool { return !isWordByte(b) })
	if justKeywords[line[:first]] {
		s.span(0, first, editor.TokenKeyword)
		justExpr(s, line, first, len(line))
		return s.toks, 0
	}
	colon := justColon(line)
	switch {
	case colon < 0:
		justExpr(s, line, 0, len(line))
		return s.toks, 0
	case strings.HasPrefix(line[colon:], ":="):
		justExpr(s, line, 0, len(line))
		return s.toks, 0
	}
	i := 0
	if line[0] == '@' || line[0] == '-' {
		s.span(0, 1, editor.TokenOperator)
		i = 1
	}
	name := wordEnd(line, i, func(b byte) bool { return !(isWordByte(b) || b == '-') })
	s.span(i, name, editor.TokenFunction)
	justExpr(s, line, name, colon)
	s.span(colon, colon+1, editor.TokenOperator)
	// What is after the colon, the recipes it depends on, are recipes' names.
	for i := colon + 1; i < len(line); {
		if isSpace(line[i]) {
			i++
			continue
		}
		end := wordEnd(line, i, func(b byte) bool { return isSpace(b) })
		if strings.Trim(line[i:end], "&()") != "" || end == i {
			s.span(i, end, editor.TokenFunction)
		}
		i = end
	}
	return s.toks, justBody
}

// justColon is the index of the colon that ends the name and parameters of a
// recipe's line, which is not one of an assignment's := or in a string, -1
// when the line has none.
func justColon(line string) int {
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '"', '\'', '`':
			i += strings.IndexByte(line[i+1:], c) + 1
		case ':':
			return i
		case '#':
			return -1
		}
	}
	return -1
}

// justExpr covers what an expression is made of in line[from:to]: strings,
// backticks, functions, operators and the keywords if and else.
func justExpr(s *spans, line string, from, to int) {
	for i := from; i < to; {
		switch c := line[i]; {
		case c == '"' || c == '\'':
			i = quotedString(s, line, i, strOpts{escapes: c == '"'})
		case c == '`':
			end := min(i+1+strings.IndexByte(line[i+1:], '`')+1, len(line))
			s.span(i, end, editor.TokenString)
			i = end
		case c == '#':
			s.span(i, len(line), editor.TokenComment)
			return
		case isWordByte(c):
			end := wordEnd(line, i, func(b byte) bool { return !(isWordByte(b) || b == '-') })
			switch {
			case end < len(line) && line[end] == '(':
				s.span(i, end, editor.TokenConstant)
			case line[i:end] == "if" || line[i:end] == "else":
				s.span(i, end, editor.TokenKeyword)
			}
			i = end
		case strings.IndexByte("+*=&|!~/:", c) >= 0:
			end := wordEnd(line, i, func(b byte) bool { return strings.IndexByte("+*=&|!~/:", b) < 0 })
			s.span(i, end, editor.TokenOperator)
			i = end
		default:
			i++
		}
	}
}

// justBodyLine covers a line of a recipe's body: a shebang, else shell with the
// {{ interpolations }} that are strings in it. The shell's state, which
// shell is in, continues from the line before.
func justBodyLine(s *spans, line string, inner uint64) ([]editor.Token, uint64) {
	if strings.HasPrefix(strings.TrimLeft(line, " \t"), "#!") {
		s.to(len(line), editor.TokenComment)
		return s.toks, justBody | inner<<1
	}
	for i := 0; i < len(line); {
		open := strings.Index(line[i:], "{{")
		end := strings.Index(line[i:], "}}")
		if open < 0 || end < open {
			inner = justShell(s, line, i, len(line), inner)
			break
		}
		open += i
		end = min(open+strings.Index(line[open:], "}}")+2, len(line))
		inner = justShell(s, line, i, open, inner)
		s.span(open, end, editor.TokenString)
		i = end
	}
	return s.toks, justBody | inner<<1
}

// justShell covers line[from:to] as the shell's, from its state, and returns the
// state it ends in.
func justShell(s *spans, line string, from, to int, inner uint64) uint64 {
	rest, inner := shellTokenizer().Tokenize(line[from:to], inner, nil)
	for _, t := range rest {
		s.to(from+t.End, t.Kind)
	}
	return inner
}
