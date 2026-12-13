package editor

// Word completions, as the web's Monaco offers them by default: as a word is
// typed, the other words of the file that it matches, which the editor
// filters and ranks as typing goes on. Monaco knows no keywords of a language
// without a language service, and offers none while the caret is in a string or
// a comment, unless asked to with Ctrl+Space. A file whose language server
// completes has its server's completions instead (completions.go), and the
// words only where the server has none.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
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
	// ls is the file's language service, nil for none: its server's
	// completions go before the words (completions.go).
	ls *session
	// snips is the file's snippets, nil for none (snippets.go).
	snips *snippetSource
	// docs says the documentation of the completion chosen shows beside the
	// list, which the server's and the snippets' share; focus gives the
	// editor the keyboard.
	docs  *ui.Signal[bool]
	focus func()
}

func newCompleter(st *editor.State, buf *editor.Buffer, ls *session, snips *snippetSource) *completer {
	c := &completer{st: st, buf: buf, version: ^uint64(0), ls: ls, snips: snips, docs: ui.NewSignal(false), focus: func() {}}
	if ls != nil {
		c.docs = ls.docs
	}
	st.RenderCompletions = c.menu
	return c
}

// request is the editor's OnCompletion: the server's completions, the file's
// words when it has none or no server answers.
func (c *completer) request(r editor.CompletionRequest) {
	if c.st.Label == settings.IDEJSONPath && c.settingKey(r) {
		return
	}
	typing := !r.Explicit && r.Prefix != ""
	if typing && c.inStringOrComment(r.Offset) {
		return
	}
	if c.ls != nil && c.ls.complete(r, func() { c.wordsAt(r) }) {
		return
	}
	if !r.Explicit && c.inStringOrComment(r.Offset) {
		return
	}
	c.wordsAt(r)
}

func (c *completer) settingKey(r editor.CompletionRequest) bool {
	text := c.buf.String()
	before := text[:r.Offset]
	start := strings.LastIndexAny(before, "{,\n") + 1
	key := strings.TrimLeft(before[start:], " \t\r\n")
	prefix, quoted := strings.CutPrefix(key, `"`)
	if (!quoted && !r.Explicit) || strings.ContainsAny(prefix, "\": \t\r\n") {
		return false
	}
	names := settings.Use().IDEKeys(before[:r.Offset-len(key)])
	if len(names) == 0 {
		return false
	}
	items := make([]editor.Completion, 0, len(names))
	for _, name := range names {
		insert := name
		if !quoted {
			insert = `"` + name + `": `
		}
		items = append(items, editor.Completion{Label: name, Insert: insert, Kind: editor.CompletionField})
	}
	c.st.ShowCompletions(r.Offset-len(prefix), items)
	return true
}

// wordsAt shows the words of the buffer.
func (c *completer) wordsAt(r editor.CompletionRequest) {
	if c.ls != nil {
		c.ls.list = nil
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
	if c.snips != nil {
		items = withSnippets(items, c.snips.offered(r), r.Prefix)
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
