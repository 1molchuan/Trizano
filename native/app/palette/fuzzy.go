package palette

import (
	"strings"
	"unicode"
)

// Scores of the matching, as web/src/lib/fuzzy.ts has them from the node's
// file search: a matched character, one that runs on from the one before,
// one that starts a word, and one in the file name.
const (
	scoreChar, scoreConsecutive, scoreBoundary, scoreFileName = 1, 4, 3, 2
)

// match is how well a query fits a text, and which characters it matched.
type match struct {
	score int
	// positions are the indexes of the matched characters, in runes.
	positions []int
}

func isLower(r rune) bool { return r != unicode.ToUpper(r) && r == unicode.ToLower(r) }
func isUpper(r rune) bool { return r != unicode.ToLower(r) && r == unicode.ToUpper(r) }

// fuzzy reports whether query, ignoring case and spaces, is a subsequence of
// text, and how well it matches.
func fuzzy(query, text string) (match, bool) {
	q := []rune(strings.ToLower(strings.Join(strings.Fields(query), "")))
	runes := []rune(text)
	t := make([]rune, len(runes))
	for i, r := range runes {
		t[i] = unicode.ToLower(r)
	}
	// The match ending last starts where the characters lie latest, which
	// keeps them in the file name when they can be.
	i, start := len(q)-1, len(t)-1
	for ; start >= 0 && i >= 0; start-- {
		if t[start] == q[i] {
			i--
		}
	}
	if i >= 0 {
		return match{}, false
	}
	name := 0
	for j, r := range runes {
		if r == '/' {
			name = j + 1
		}
	}
	var m match
	prev := -2
	for j, k := start+1, 0; k < len(q); j++ {
		if t[j] != q[k] {
			continue
		}
		m.score += scoreChar
		if j == prev+1 {
			m.score += scoreConsecutive
		}
		if j == 0 || strings.ContainsRune("/-_. ", runes[j-1]) || isLower(runes[j-1]) && isUpper(runes[j]) {
			m.score += scoreBoundary
		}
		if j >= name {
			m.score += scoreFileName
		}
		m.positions = append(m.positions, j)
		prev = j
		k++
	}
	return m, true
}
