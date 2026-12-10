package editor

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// The text at the end of the caret's line, which several parts of the editor
// want to show: the line's blame, and the problems a language server finds
// in it. Each hands over the text it has for a line (lineEnds.add) and
// lineEnds makes one inlay of them, in the order of their ranks, so that
// they do not cover each other. lineEnds alone sets the editor's inlays: the
// language server's inlay hints (inlayhints.go) go with that one.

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
	// hints are the language server's inlay hints (inlayhints.go), at
	// offsets of the text of at; set is what the editor was given last.
	hints []editor.Inlay
	at    editor.Snapshot
	set   []editor.Inlay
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
	l.show()
}

// setHints shows the language server's hints of the text of at, with the
// end of the caret's line.
func (l *lineEnds) setHints(at editor.Snapshot, hints []editor.Inlay) {
	l.hints, l.at = hints, at
	l.show()
}

// show gives the editor the hints and the text at the end of the caret's
// line. The editor moves its inlays with the edits but cannot tell where
// to, so hints of a text the buffer moved on from are moved here first.
func (l *lineEnds) show() {
	if now := l.buf.Snapshot(); len(l.hints) > 0 && l.at.Version() != now.Version() {
		l.hints, l.at = moved(l.hints, l.at.String(), now.String()), now
	}
	inlays := slices.Clone(l.hints)
	if l.shown != "" {
		end := l.buf.Offset(editor.Pos{Line: l.shownLine, Col: len(l.buf.Line(l.shownLine))})
		inlays = append(inlays, editor.Inlay{Offset: end, Text: endGap + l.shown, Trailing: true, Ellipsis: "…"})
	}
	l.set = inlays
	l.st.SetInlays(inlays)
}

// moved are inlays of the text old where the text now has them: those
// before the part that changed stay, those after it move as it grew or
// shrank, and those in it go.
func moved(inlays []editor.Inlay, old, now string) []editor.Inlay {
	pre := 0
	for pre < len(old) && pre < len(now) && old[pre] == now[pre] {
		pre++
	}
	suf := 0
	for suf < len(old)-pre && suf < len(now)-pre && old[len(old)-1-suf] == now[len(now)-1-suf] {
		suf++
	}
	var out []editor.Inlay
	for _, in := range inlays {
		switch {
		case in.Offset <= pre:
			out = append(out, in)
		case in.Offset >= len(old)-suf:
			in.Offset += len(now) - len(old)
			out = append(out, in)
		}
	}
	return out
}
