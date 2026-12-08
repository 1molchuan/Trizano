// Package fuzzy matches what is typed against a name the way the node's
// file search does (server/node/files/fuzzy.go), as web/src/lib/fuzzy.ts.
package fuzzy

import (
	"strings"
	"unicode"
)

// Scores of the matching: a matched character, one that runs on from the
// one before, one that starts a word, and one in the file name.
const (
	scoreChar, scoreConsecutive, scoreBoundary, scoreFileName = 1, 4, 3, 2
)

// Match is how well a query fits a text, and which characters it matched.
type Match struct {
	Score int
	// Positions are the indexes of the matched characters, in runes,
	// ascending.
	Positions []int
}

func isLower(r rune) bool { return r != unicode.ToUpper(r) && r == unicode.ToLower(r) }
func isUpper(r rune) bool { return r != unicode.ToLower(r) && r == unicode.ToUpper(r) }

// Find reports whether query, ignoring case and spaces, is a subsequence of
// text, and how well it matches.
func Find(query, text string) (Match, bool) {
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
		return Match{}, false
	}
	name := 0
	for j, r := range runes {
		if r == '/' {
			name = j + 1
		}
	}
	var m Match
	prev := -2
	for j, k := start+1, 0; k < len(q); j++ {
		if t[j] != q[k] {
			continue
		}
		m.Score += scoreChar
		if j == prev+1 {
			m.Score += scoreConsecutive
		}
		if j == 0 || strings.ContainsRune("/-_. ", runes[j-1]) || isLower(runes[j-1]) && isUpper(runes[j]) {
			m.Score += scoreBoundary
		}
		if j >= name {
			m.Score += scoreFileName
		}
		m.Positions = append(m.Positions, j)
		prev = j
		k++
	}
	return m, true
}
