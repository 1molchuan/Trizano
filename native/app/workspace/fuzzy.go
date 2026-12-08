package workspace

import (
	"strings"
	"unicode"
)

// Subsequence matching with the node's scoring (server/node/files/fuzzy.go):
// characters that run on, start a word or lie after the last "/" score
// higher. The web's web/src/lib/fuzzy.ts.
const (
	scoreChar        = 1
	scoreConsecutive = 4
	scoreBoundary    = 3
	scoreFileName    = 2
)

// match is how well a query matches a text.
type match struct {
	score int
	// positions index the runes of the text that matched, ascending.
	positions []int
}

// fuzzyMatch reports whether query, ignoring case and spaces, is a
// subsequence of text, and how well it matches.
func fuzzyMatch(query, text string) (match, bool) {
	q := []rune(strings.ToLower(strings.Join(strings.Fields(query), "")))
	orig := []rune(text)
	t := []rune(strings.ToLower(text))
	// The match ending last starts where the characters lie latest, which keeps them in the file name when they can be.
	i, start := len(q)-1, len(t)-1
	for ; start >= 0 && i >= 0; start-- {
		if t[start] == q[i] {
			i--
		}
	}
	if i >= 0 {
		return match{}, false
	}

	name := len([]rune(text[:strings.LastIndex(text, "/")+1]))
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
		if j == 0 || strings.ContainsRune("/-_. ", orig[j-1]) || (unicode.IsLower(orig[j-1]) && unicode.IsUpper(orig[j])) {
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
