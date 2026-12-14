package review

import (
	"bytes"
	"slices"
	"strings"

	"github.com/1molchuan/trizano/server/node/files"
)

// projectHumanEdit applies edits from disk to saved to the review baseline.
// Both sets of edits start at disk, so their coordinates agree even when an
// agent inserted or removed lines. Keep overlapping changes pending.
func projectHumanEdit(base, disk []byte, saved, encoding string) ([]byte, bool) {
	if max(len(base), len(disk), len(saved)) > files.MaxText || files.IsBinary(base) || files.IsBinary(disk) {
		return base, true
	}
	if encoding == "" {
		encoding = files.Detect(disk, true)
	}
	oldText, baseOK := losslessText(base, encoding)
	diskText, diskOK := losslessText(disk, encoding)
	if !baseOK || !diskOK {
		return base, true
	}
	old, current, edited := editLines(oldText), editLines(diskText), editLines(saved)
	pending := lineEdits(current, old)
	human := lineEdits(current, edited)
	var out []string
	var cursor, offset int
	var overlap bool
	for _, edit := range human {
		for len(pending) > 0 && pending[0].before(edit) {
			offset = pending[0].to - pending[0].end
			pending = pending[1:]
		}
		if len(pending) > 0 && !edit.before(pending[0]) {
			// A user may have restored this exact hunk to its baseline.
			p := pending[0]
			if edit.start != p.start || edit.end != p.end || !slices.Equal(edited[edit.from:edit.to], old[p.from:p.to]) {
				overlap = true
			}
			continue
		}
		out = append(out, old[cursor:edit.start+offset]...)
		out = append(out, edited[edit.from:edit.to]...)
		cursor = edit.end + offset
	}
	out = append(out, old[cursor:]...)
	// An agent may have introduced the newline a user's appended line needs.
	// Rejecting the agent edit must never concatenate two unrelated lines.
	for i := 0; i+1 < len(out); i++ {
		if !strings.HasSuffix(out[i], "\n") {
			return base, true
		}
	}
	next, err := files.Encode(strings.Join(out, ""), encoding)
	if err != nil {
		return base, true
	}
	return next, overlap
}

// Never rewrite a baseline through a lossy decoder or an uncertain codec.
func losslessText(raw []byte, encoding string) (string, bool) {
	text := files.Decode(raw)
	encoded, err := files.Encode(text, encoding)
	return text, err == nil && bytes.Equal(encoded, raw)
}

// Retaining each line's terminator preserves mixed CRLF/LF and a missing
// final newline when the edit is transferred to a different line number.
func editLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// A lineEdit replaces source[start:end] with target[from:to].
type lineEdit struct{ start, end, from, to int }

func (e lineEdit) before(other lineEdit) bool {
	// Two insertions into the same gap overlap.
	return e.end <= other.start && e.start < other.end
}

// lineEdits uses only unambiguous matches as boundaries. Guessing between
// identical lines could put a manual edit on the wrong side of a pending one.
func lineEdits(source, target []string) []lineEdit {
	// Trim up to unique common lines. A greedy prefix alone would treat the
	// first of two identical lines as the original when either could be new.
	count := make(map[string]int)
	for _, lines := range [][]string{source, target} {
		for _, line := range lines {
			count[line]++
		}
	}
	lead, tail := 0, 0
	for i := 0; i < min(len(source), len(target)) && source[i] == target[i]; i++ {
		if count[source[i]] == 2 {
			lead = i + 1
		}
	}
	for i := 1; i <= min(len(source), len(target))-lead && source[len(source)-i] == target[len(target)-i]; i++ {
		if count[source[len(source)-i]] == 2 {
			tail = i
		}
	}
	a, b := source[lead:len(source)-tail], target[lead:len(target)-tail]
	var edits []lineEdit
	start, from := lead, lead
	emit := func(end, to int) {
		if start != end || from != to {
			edits = append(edits, lineEdit{start, end, from, to})
		}
		start, from = end+1, to+1
	}
	for _, match := range commonLines(a, b) {
		if match.count == 1 {
			emit(lead+match.i, lead+match.j)
		}
	}
	emit(lead+len(a), lead+len(b))
	return edits
}

type lineMatch struct{ i, j, count int }

// commonLines counts the possible matches at each position of a longest
// common subsequence. A pair belongs to such a subsequence iff its prefix
// and suffix lengths plus one reach the optimum. Over budget, treat the
// untrimmed middle as one change, as diffLines does.
func commonLines(a, b []string) []lineMatch {
	n, m := len(a), len(b)
	if n == 0 || m == 0 || n > maxDiffCells/m {
		return nil
	}
	// min(n, m) is at most sqrt(maxDiffCells).
	width := m + 1
	suffix := make([]uint16, (n+1)*width)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			k := i*width + j
			if a[i] == b[j] {
				suffix[k] = 1 + suffix[k+width+1]
			} else {
				suffix[k] = max(suffix[k+1], suffix[k+width])
			}
		}
	}
	matches := make([]lineMatch, suffix[0])
	prefix := make([]uint16, width)
	for i := range a {
		var diagonal uint16
		for j := range b {
			above := prefix[j+1]
			if a[i] == b[j] {
				prefix[j+1] = diagonal + 1
				if diagonal+suffix[i*width+j] == suffix[0] {
					match := &matches[diagonal]
					match.i, match.j = i, j
					match.count++
				}
			} else {
				prefix[j+1] = max(prefix[j], above)
			}
			diagonal = above
		}
	}
	return matches
}
