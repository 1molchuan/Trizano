package editor

// The tokenizer of nginx configuration: a directive's name is a keyword, its
// arguments strings, numbers, variables and, after a location's ~, a regular
// expression.

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

func nginxLanguage() *editor.Language {
	brackets := []editor.BracketPair{{Open: "{", Close: "}"}, {Open: "(", Close: ")"}, {Open: "[", Close: "]"}}
	return &editor.Language{Name: "Nginx", LineComment: "#", Brackets: brackets, AutoClose: append(brackets, quoted("\"", "'")...),
		TabSize: 4, Tokenizer: lineTokenizer(nginxLine)}
}

// nginxNumber is a number of an argument, with the unit it may have: 30s,
// 10m, 1k.
var nginxNumber = regexp.MustCompile(`^\d+(?:\.\d+)?[a-zA-Z]{0,2}$`)

var nginxConstants = words("on off true false")

// nginxVariableAt reports whether line has a variable at i: a $ and a name or
// a brace.
func nginxVariableAt(line string, i int) bool {
	return line[i] == '$' && i+1 < len(line) && (isWordByte(line[i+1]) || line[i+1] == '{')
}

func nginxLine(line string, s *spans) {
	statement := true // the next word is a directive's name
	inRegexp := false // the next word is a regular expression
	for i := 0; i < len(line); {
		switch c := line[i]; {
		case isSpace(c):
			i++
		case c == '#':
			s.span(i, len(line), editor.TokenComment)
			return
		case c == ';' || c == '{' || c == '}':
			statement = true
			inRegexp = false
			i++
		case c == '"' || c == '\'':
			i = quotedString(s, line, i, strOpts{escapes: true})
			statement = false
		case nginxVariableAt(line, i):
			end := wordEnd(line, i+1, func(b byte) bool { return !isWordByte(b) })
			if line[i+1] == '{' {
				end = min(strings.IndexByte(line[i:], '}')+i+1, len(line))
			}
			s.span(i, end, editor.TokenVariable)
			i = end
			statement = false
		default:
			end := i
			for end < len(line) && !isSpace(line[end]) && strings.IndexByte(";{}\"'", line[end]) < 0 && (end == i || !nginxVariableAt(line, end)) {
				end++
			}
			if inRegexp {
				// A regular expression may hold a $ that is its end's, and braces.
				end = wordEnd(line, i, isSpace)
			}
			word := line[i:end]
			switch {
			case statement:
				s.span(i, end, editor.TokenKeyword)
			case inRegexp:
				s.span(i, end, editor.TokenRegexp)
			case word == "~" || word == "~*" || word == "^~" || word == "=":
				s.span(i, end, editor.TokenOperator)
			case nginxNumber.MatchString(word):
				s.span(i, end, editor.TokenNumber)
			case nginxConstants[word]:
				s.span(i, end, editor.TokenConstant)
			}
			inRegexp = !statement && (word == "~" || word == "~*")
			statement = false
			i = end
		}
	}
}
