package editor

// The tokenizer of batch files: commands and control words are keywords, %variables%
// variables, labels and :: comments.

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

func batLanguage() *editor.Language {
	return &editor.Language{Name: "Batch", LineComment: "REM", TabSize: 2,
		Brackets:  []editor.BracketPair{{Open: "(", Close: ")"}},
		AutoClose: append([]editor.BracketPair{{Open: "(", Close: ")"}}, quoted("\"")...),
		Tokenizer: lineTokenizer(batLine)}
}

// batKeywords are the commands and control words, in lower case: batch files
// take them in any case.
var batKeywords = words(`assoc break call cd chcp chdir choice cls color copy date del dir do echo else endlocal erase errorlevel
exist exit find findstr for ftype goto if in md mkdir mklink mode more move not path pause popd prompt pushd rd rem ren rename
rmdir set setlocal shift sort start time timeout title type ver verify vol xcopy defined equ neq lss leq gtr geq`)

// batVariable is a variable: %NAME%, %1, %%i in a loop, and !NAME! when
// expansion is delayed.
var batVariable = regexp.MustCompile(`^(?:%%[A-Za-z]|%[0-9*]|%[A-Za-z_][A-Za-z0-9_]*%|![A-Za-z_][A-Za-z0-9_]*!)`)

func batLine(line string, s *spans) {
	i := skipSpace(line, 0)
	switch {
	case strings.HasPrefix(line[i:], "::"):
		s.span(i, len(line), editor.TokenComment)
		return
	case strings.HasPrefix(line[i:], ":"):
		// A label, and what follows it, a name for goto.
		s.span(i, wordEnd(line, i+1, func(b byte) bool { return !isWordByte(b) }), editor.TokenKeyword)
		return
	}
	for i < len(line) {
		switch c := line[i]; {
		case c == '"':
			i = quotedString(s, line, i, strOpts{})
		case (c == '%' || c == '!') && batVariable.FindString(line[i:]) != "":
			end := i + len(batVariable.FindString(line[i:]))
			s.span(i, end, editor.TokenVariable)
			i = end
		case c == ':' && i+1 < len(line) && isWordByte(line[i+1]):
			end := wordEnd(line, i+1, func(b byte) bool { return !isWordByte(b) })
			s.span(i, end, editor.TokenKeyword)
			i = end
		case strings.IndexByte("<>|&=+", c) >= 0:
			end := wordEnd(line, i, func(b byte) bool { return strings.IndexByte("<>|&=+", b) < 0 })
			s.span(i, end, editor.TokenOperator)
			i = end
		case isWordByte(c) || c == '@':
			end := wordEnd(line, i+1, func(b byte) bool { return !isWordByte(b) })
			word := strings.ToLower(strings.TrimPrefix(line[i:end], "@"))
			switch {
			case word == "rem":
				s.span(i, end, editor.TokenKeyword)
				s.span(end, len(line), editor.TokenComment)
				return
			case batKeywords[word]:
				s.span(i, end, editor.TokenKeyword)
			case strings.Trim(word, "0123456789") == "":
				s.span(i, end, editor.TokenNumber)
			}
			i = end
		default:
			i++
		}
	}
}
