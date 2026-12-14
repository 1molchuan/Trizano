// Package annotations keeps the quotes a person took of a conversation, with
// a note each, to go before their next message (web/src/state/annotations.ts
// and lib/annotations.ts): in memory, by the scope they were taken in, as
// "<node>/sessions/<id>".
package annotations

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// Location identifies the source at capture time, independently of the
// conversation receiving it. Lines are inclusive. Columns are one-based
// UTF-16 positions (exclusive end), zero for whole-line quotes.
type Location struct {
	Node, Workspace, Root  string
	Path                   string
	StartLine, EndLine     int
	StartColumn, EndColumn int
	Version                uint64
	BaseSHA                string
	Dirty                  bool
	Side                   string // "old" or "new" for a diff
}

// Annotation is a quote of an item (ItemID), or of a file's lines, with
// the note written on it.
type Annotation struct {
	Source                  string
	ID, ItemID, Quote, Note string
	Location                *Location
}

var (
	scopes  = map[string]*ui.Signal[[]*Annotation]{}
	hovered = map[string]*ui.Signal[string]{}
	seq     int
)

// Of is the annotations of a scope, in the order they were taken. Call it
// on the main thread.
func Of(scope string) *ui.Signal[[]*Annotation] {
	sig, ok := scopes[scope]
	if !ok {
		sig = ui.NewSignalFunc[[]*Annotation](nil, slices.Equal)
		scopes[scope] = sig
	}
	return sig
}

// Hovered is the item whose annotation the pointer is on, for the
// conversation to mark it; empty for none.
func Hovered(scope string) *ui.Signal[string] {
	sig, ok := hovered[scope]
	if !ok {
		sig = ui.NewSignal("")
		hovered[scope] = sig
	}
	return sig
}

// Add takes a quote of an item, or of the lines at loc when not nil.
func Add(scope, itemID, quote, note string, loc *Location) {
	AddFrom(scope, "", itemID, quote, note, loc)
}

// AddFrom records the origin of a cross-session quote separately from its text.
func AddFrom(scope, source, itemID, quote, note string, loc *Location) {
	seq++
	a := &Annotation{Source: source, ID: fmt.Sprintf("ann-%d", seq), ItemID: itemID, Quote: quote, Note: note, Location: loc}
	sig := Of(scope)
	sig.Set(append(slices.Clip(sig.Peek()), a))
}

// Remove lets the annotation of an id go.
func Remove(scope, id string) {
	sig := Of(scope)
	sig.Set(slices.DeleteFunc(slices.Clone(sig.Peek()), func(a *Annotation) bool { return a.ID == id }))
}

// Clear lets all of a scope's annotations go.
func Clear(scope string) { Of(scope).Set(nil) }

// Replace the chip so an in-flight message keeps the note it captured.
func UpdateNote(scope string, a *Annotation, note string) {
	sig := Of(scope)
	list := slices.Clone(sig.Peek())
	for i, old := range list {
		if old == a {
			edited := *a
			edited.Note = strings.TrimSpace(note)
			list[i] = &edited
			sig.Set(list)
			return
		}
	}
}

// FormatLocation is "path:Lstart-Lend", or "path:Lline" for one line.
func FormatLocation(l *Location) string {
	if l.StartLine == 0 {
		return l.Path
	}
	if l.StartLine == l.EndLine {
		return fmt.Sprintf("%s:L%d", l.Path, l.StartLine)
	}
	return fmt.Sprintf("%s:L%d-L%d", l.Path, l.StartLine, l.EndLine)
}

var (
	fences = regexp.MustCompile("`{3,}")
	// spaces are JavaScript's \s.
	spaces = regexp.MustCompile(`[\s\v\p{Z}\x{feff}]+`)
)

// fence is a fence of backticks longer than any in text.
func fence(text string) string {
	n := 2
	for _, f := range fences.FindAllString(text, -1) {
		n = max(n, len(f))
	}
	return strings.Repeat("`", n+1)
}

// Excerpt is a quote on one line, cut to max characters with an ellipsis,
// as a chip shows it.
func Excerpt(quote string, max int) string {
	flat := strings.TrimSpace(spaces.ReplaceAllString(quote, " "))
	if utf8.RuneCountInString(flat) <= max {
		return flat
	}
	return string([]rune(flat)[:max-1]) + "…"
}

// ForPrompt puts the annotations before the person's words, as the agent
// is to read them: each quote under its header, its note after it.
func ForPrompt(anns []*Annotation, text string) string {
	text = strings.TrimSpace(text)
	if len(anns) == 0 {
		return text
	}
	blocks := make([]string, len(anns))
	for i, a := range anns {
		header := "[引用]"
		if len(anns) > 1 {
			header = fmt.Sprintf("[引用 #%d]", i+1)
		}
		note := strings.TrimSpace(a.Note)
		var block string
		if a.Location != nil {
			code := strings.TrimSuffix(a.Quote, "\n")
			f := fence(code)
			loc := a.Location
			header += " " + FormatLocation(loc)
			if loc.Side == "old" {
				header += "（改动前）"
			} else if loc.Side == "new" {
				header += "（改动后）"
			}
			if loc.Dirty {
				header += "（未保存的编辑器选区，磁盘内容可能不同）"
			}
			if loc.Root != "" {
				header += "（来源目录 " + loc.Root + "）"
			}
			block = header
			if a.Quote != "" {
				block += "\n" + f + "\n" + code + "\n" + f
			}
		} else {
			lines := strings.Split(strings.TrimSpace(a.Quote), "\n")
			for j, l := range lines {
				lines[j] = "> " + l
			}
			block = header + "\n" + strings.Join(lines, "\n")
		}
		if note != "" {
			block += "\n批注：" + note
		}
		blocks[i] = block
	}
	body := strings.Join(blocks, "\n\n")
	if text == "" {
		return body
	}
	return body + "\n\n" + text
}

// Outgoing puts the annotations of a scope before the words of a message
// (ForPrompt), and returns sent, which lets those go once the message
// went: annotations taken meanwhile stay for the next.
func Outgoing(scope, text string) (string, func()) {
	sig := Of(scope)
	anns := sig.Peek()
	return ForPrompt(anns, text), func() {
		sig.Set(slices.DeleteFunc(slices.Clone(sig.Peek()), func(a *Annotation) bool { return slices.Contains(anns, a) }))
	}
}
