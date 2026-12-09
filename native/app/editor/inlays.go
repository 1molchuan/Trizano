package editor

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// The text at the end of the caret's line, which several parts of the editor
// want to show: the line's blame now, and later the problems a language
// server finds in it. Each hands over the text it has for a line (lineEnds.add)
// and lineEnds makes one inlay of them, in the order of their ranks, so that
// they do not cover each other.

// endGap is the room between a line's text and what lineEnds shows after it.
const endGap = "    "

// endSep joins the texts of the parts.
const endSep = " • "

// Ranks of the parts that show at the end of a line, the lowest first. A
// part of problems takes a rank below rankBlame.
const rankBlame = 10

type lineEnd struct {
	rank int
	text func(line int) string
}

// lineEnds is the inlay at the end of the caret's line of one editor.
type lineEnds struct {
	st    *editor.State
	buf   *editor.Buffer
	parts []lineEnd
	// shown is the text of the inlay now, "" for none, and the line it is
	// at; out is where the text goes for the pool to tell.
	shown     string
	shownLine int
	out       *string
}

// add makes a part show what text says of the caret's line: "" for nothing.
func (l *lineEnds) add(rank int, text func(line int) string) {
	l.parts = append(l.parts, lineEnd{rank, text})
	for i := len(l.parts) - 1; i > 0 && l.parts[i].rank < l.parts[i-1].rank; i-- {
		l.parts[i], l.parts[i-1] = l.parts[i-1], l.parts[i]
	}
}

// refresh shows the texts of the parts for the caret's line, in place of what
// showed.
func (l *lineEnds) refresh() {
	line := l.buf.Pos(l.st.Cursor()).Line
	var texts []string
	for _, p := range l.parts {
		if t := p.text(line); t != "" {
			texts = append(texts, t)
		}
	}
	text := strings.Join(texts, endSep)
	if text == l.shown && (text == "" || line == l.shownLine) {
		return
	}
	l.shown, l.shownLine, *l.out = text, line, text
	if text == "" {
		l.st.SetInlays(nil)
		return
	}
	end := l.buf.Offset(editor.Pos{Line: line, Col: len(l.buf.Line(line))})
	l.st.SetInlays([]editor.Inlay{{Offset: end, Text: endGap + text, Trailing: true, Ellipsis: "…"}})
}
