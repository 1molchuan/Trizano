package workspace

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/1molchuan/trizano/native/app/fuzzy"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The directory browser of the add-workspace dialog apart from its view: its
// history, how it ranks and finds directories, and what keys do in it
// (web/src/components/workspaceBrowser.ts).

// history is the directories browsed, as a browser's history: back and
// forward move along it.
type history struct {
	paths []string
	at    int
}

// noHistory is the history before the first directory is listed.
var noHistory = history{at: -1}

// visit is the history after browsing to path, as the node gave it, from
// where it is: the paths ahead are dropped, and the path it is at is not
// added again.
func visit(h history, path string) history {
	if h.at >= 0 && h.paths[h.at] == path {
		return h
	}
	paths := append(slices.Clone(h.paths[:h.at+1]), path)
	return history{paths, len(paths) - 1}
}

// entryToward is the entry on the way down to previous, the directory
// browsed before, when it lies inside the one listed: the list highlights it
// after going up, so going down again leads back.
func entryToward(entries []*nodev1.DirectoryEntry, previous string) *nodev1.DirectoryEntry {
	i := slices.IndexFunc(entries, func(e *nodev1.DirectoryEntry) bool { return e.GetDirectory() && isWithin(previous, e.GetPath()) })
	if i < 0 {
		return nil
	}
	return entries[i]
}

// ranked is a directory as the list shows it, with the characters of its
// name the filter matched.
type ranked struct {
	entry *nodev1.DirectoryEntry
	// positions index the runes of the name, ascending.
	positions []int
}

// Names compare as Intl.Collator's numeric, base-sensitivity order does: by
// punctuation, then digits (numbers by value), then letters, ignoring case.
func compareNames(a, b string) int {
	x, y := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	for len(x) > 0 && len(y) > 0 {
		if unicode.IsDigit(x[0]) && unicode.IsDigit(y[0]) {
			var n, m []rune
			n, x = span(x, unicode.IsDigit)
			m, y = span(y, unicode.IsDigit)
			if c := compareNumbers(string(n), string(m)); c != 0 {
				return c
			}
			continue
		}
		if c := rank(x[0]) - rank(y[0]); c != 0 {
			return c
		}
		if x[0] != y[0] {
			if x[0] < y[0] {
				return -1
			}
			return 1
		}
		x, y = x[1:], y[1:]
	}
	return len(x) - len(y)
}

// rank orders the kinds of characters: punctuation before digits before letters.
func rank(r rune) int {
	switch {
	case unicode.IsLetter(r):
		return 2
	case unicode.IsDigit(r):
		return 1
	}
	return 0
}

func span(r []rune, in func(rune) bool) (run, rest []rune) {
	n := 0
	for n < len(r) && in(r[n]) {
		n++
	}
	return r[:n], r[n:]
}

// compareNumbers compares two runs of digits by value.
func compareNumbers(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

// rankDirectories are the directories among entries that match query, best
// first: those whose names start with it (after a leading dot too), then
// those with a word that does, then the others by fuzzy score, each by name.
// Without a query, all of them by name.
func rankDirectories(entries []*nodev1.DirectoryEntry, query string) []ranked {
	var dirs []*nodev1.DirectoryEntry
	for _, e := range entries {
		if e.GetDirectory() {
			dirs = append(dirs, e)
		}
	}
	if strings.TrimSpace(query) == "" {
		slices.SortStableFunc(dirs, func(a, b *nodev1.DirectoryEntry) int { return compareNames(a.GetName(), b.GetName()) })
		out := make([]ranked, len(dirs))
		for i, e := range dirs {
			out[i] = ranked{entry: e}
		}
		return out
	}
	q := []rune(strings.ToLower(query))
	span := func(from int) []int {
		p := make([]int, len(q))
		for i := range p {
			p[i] = from + i
		}
		return p
	}
	type scored struct {
		ranked
		tier, score int
	}
	var all []scored
	for _, e := range dirs {
		name := []rune(strings.ToLower(e.GetName()))
		// ".config" starts with "conf" as "config" does.
		from := 0
		if name[0] == '.' && q[0] != '.' {
			from = 1
		}
		word := from
		if !hasPrefixAt(name, q, from) {
			word = wordStart(e.GetName(), q)
		}
		if word >= 0 {
			tier := 1
			if word == from {
				tier = 0
			}
			all = append(all, scored{ranked{e, span(word)}, tier, 0})
			continue
		}
		if m, ok := fuzzy.Find(string(q), e.GetName()); ok {
			all = append(all, scored{ranked{e, m.Positions}, 2, m.Score})
		}
	}
	slices.SortStableFunc(all, func(a, b scored) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		if a.score != b.score {
			return b.score - a.score
		}
		return compareNames(a.entry.GetName(), b.entry.GetName())
	})
	out := make([]ranked, len(all))
	for i, s := range all {
		out[i] = s.ranked
	}
	return out
}

func hasPrefixAt(s, prefix []rune, at int) bool {
	return at+len(prefix) <= len(s) && slices.Equal(s[at:at+len(prefix)], prefix)
}

// wordStart is where a word of name starting with q, in lower case, starts,
// as fuzzy.Find tells words: after "-", "_", ".", a space, or at a capital
// after a small letter. -1 when none does.
func wordStart(name string, q []rune) int {
	orig := []rune(name)
	lower := []rune(strings.ToLower(name))
	for i := 1; i < len(orig); i++ {
		prev := orig[i-1]
		camel := unicode.IsLower(prev) && unicode.IsUpper(orig[i])
		if (strings.ContainsRune("-_. ", prev) || camel) && hasPrefixAt(lower, q, i) {
			return i
		}
	}
	return -1
}

// typedNames is what was typed to find a name in the list, and when last.
type typedNames struct {
	typed string
	at    time.Duration
}

// typeAheadPause is how long a pause starts what is typed afresh, as Finder does.
const typeAheadPause = time.Second

// typeAhead is where typing key moves the highlight among names from
// current, as in Finder: keys typed in quick succession make a prefix, found
// from the current name on; one letter typed again and again goes from name
// to name starting with it. The highlight stays when no name matches. now is
// the time as the caller counts it.
func typeAhead(names []string, current int, state *typedNames, key string, now time.Duration) (int, typedNames) {
	typed := strings.ToLower(key)
	if state != nil && now-state.at < typeAheadPause {
		typed = state.typed + typed
	}
	chars := []rune(typed)
	find := func(prefix string, from int) int {
		for i := range names {
			at := (from + i) % len(names)
			if strings.HasPrefix(strings.ToLower(names[at]), prefix) {
				return at
			}
		}
		return -1
	}
	index := 0
	if !slices.ContainsFunc(chars, func(r rune) bool { return r != chars[0] }) {
		index = find(string(chars[0]), current+1)
	} else {
		index = find(typed, max(current, 0))
	}
	if index == -1 {
		index = current
	}
	return index, typedNames{typed, now}
}

// keyPlace is where a key was pressed: the list or a button about it, the
// filter box, or another text box.
type keyPlace uint8

const (
	inList keyPlace = iota
	onButton
	inFilter
	inText
)

// action is what a key does in the browser.
type action uint8

const (
	noAction action = iota
	// goUp is to the parent directory.
	goUp
	// goIn is into the highlighted directory.
	goIn
	// moveUp, moveDown, moveFirst and moveLast move the highlight a row, or to the ends.
	moveUp
	moveDown
	moveFirst
	moveLast
	// typeName is typing to find a name.
	typeName
	// clearFilter is clearing the filter instead of closing the dialog.
	clearFilter
	// editPath is editing the path as text.
	editPath
	// useDir is adding the listed directory as the workspace.
	useDir
)

// keyPress is a key as the web's KeyboardEvent tells it: its name, and the
// modifiers held. Mod is the one shortcuts use (Command on a Mac, else
// Control), Ctrl and Meta are Control and the Windows or Command key.
type keyPress struct {
	key                  string
	mod, ctrl, meta, alt bool
}

// browserKey is what a key does in the browser, by where it was pressed. "\"
// and "/", which no directory name has, go up and down from the filter box
// too; there the arrows do only while it is empty, and Backspace and letters
// edit it. Other text boxes keep their keys but for mod+Enter and mod+L.
func browserKey(e keyPress, place keyPlace, query string) action {
	if e.mod && e.key == "Enter" {
		return useDir
	}
	if e.mod && strings.EqualFold(e.key, "l") {
		return editPath
	}
	// Other shortcuts are not ours. AltGr reads as Ctrl+Alt on Windows and types "\" on many layouts.
	if e.meta || (e.ctrl && !e.alt) || place == inText {
		return noAction
	}
	list := place == inList || place == onButton
	empty := query == ""
	switch e.key {
	case `\`:
		return goUp
	case "/":
		return goIn
	case "ArrowLeft":
		if list || empty {
			return goUp
		}
		return noAction
	case "ArrowRight":
		if list || empty {
			return goIn
		}
		return noAction
	case "Backspace":
		if list {
			return goUp
		}
		return noAction
	case "Enter":
		// A button takes Enter itself.
		if place == onButton {
			return noAction
		}
		return goIn
	case "ArrowUp":
		return moveUp
	case "ArrowDown":
		return moveDown
	case "Home":
		if list {
			return moveFirst
		}
		return noAction
	case "End":
		if list {
			return moveLast
		}
		return noAction
	case "Escape":
		if place == inFilter && !empty {
			return clearFilter
		}
		return noAction
	}
	if list && len([]rune(e.key)) == 1 && e.key != " " {
		return typeName
	}
	return noAction
}
