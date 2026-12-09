package editor

// Word completions, as the web's Monaco offers them by default: as a word is
// typed, the other words of the file that it matches, which the editor
// filters and ranks as typing goes on. Monaco knows no keywords of a language
// without a language service, and offers none while the caret is in a string or
// a comment, unless asked to with Ctrl+Space.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

// completer answers an editor's requests for completions with the words of
// its buffer. The words of a version are found once, and the words typed at the
// caret are not among them.
type completer struct {
	st      *editor.State
	buf     *editor.Buffer
	version uint64
	text    string
	words   []string
}

func newCompleter(st *editor.State, buf *editor.Buffer) *completer {
	return &completer{st: st, buf: buf, version: ^uint64(0)}
}

// request is the editor's OnCompletion.
func (c *completer) request(r editor.CompletionRequest) {
	if !r.Explicit && c.inStringOrComment(r.Offset) {
		return
	}
	if v := c.buf.Version(); v != c.version {
		c.version, c.text = v, c.buf.String()
		c.words = wordsOf(c.text, c.wordChars())
	}
	current := wordAround(c.text, r.Offset, c.wordChars())
	items := make([]editor.Completion, 0, len(c.words))
	for _, w := range c.words {
		if w != current {
			items = append(items, editor.Completion{Label: w, Kind: editor.CompletionText})
		}
	}
	c.st.ShowCompletions(r.Offset-len(r.Prefix), items)
}

// wordChars are the characters other than letters, digits and _ the buffer's
// language has words hold.
func (c *completer) wordChars() string {
	if l := c.buf.Language(); l != nil {
		return l.WordChars
	}
	return ""
}

// inStringOrComment reports whether the byte before off is in a string or a
// comment of the buffer's language, which it finds by tokenizing from the start
// of the text.
func (c *completer) inStringOrComment(off int) bool {
	l := c.buf.Language()
	if l == nil {
		return false
	}
	pos := c.buf.Pos(off)
	var state uint64
	var toks []editor.Token
	for i := 0; i <= pos.Line; i++ {
		toks, state = l.Tokenizer.Tokenize(c.buf.Line(i), state, toks[:0])
	}
	// The token holding the byte before the caret, or at it at the line's start.
	at := max(pos.Col-1, 0)
	for _, t := range toks {
		if at < t.End {
			return t.Kind == editor.TokenString || t.Kind == editor.TokenComment || t.Kind == editor.TokenRegexp
		}
	}
	return false
}

// isWordRune reports whether r is in a word.
func isWordRune(r rune, extra string) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(extra, r)
}

// wordsOf are the different words of text but the numbers, in the order of
// their names, ignoring case.
func wordsOf(text, extra string) []string {
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !isWordRune(r, extra) }) {
		if strings.Trim(w, "0123456789") != "" {
			seen[w] = true
		}
	}
	words := make([]string, 0, len(seen))
	for w := range seen {
		words = append(words, w)
	}
	slices.SortFunc(words, func(a, b string) int {
		if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return words
}

// wordAround is the whole word at off in text, which is empty off a word.
func wordAround(text string, off int, extra string) string {
	start, end := off, off
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		if !isWordRune(r, extra) {
			break
		}
		start -= size
	}
	for end < len(text) {
		r, size := utf8.DecodeRuneInString(text[end:])
		if !isWordRune(r, extra) {
			break
		}
		end += size
	}
	return text[start:end]
}
