// Adapted from github.com/Licoy/huncrow internal/vim/search.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"iter"
	"slices"
	"strings"
)

// SearchRequest describes a case-sensitive literal search on one snapshot.
// Origin is a UTF-8 byte offset, and Count is the one-based occurrence to seek.
type SearchRequest struct {
	Query     string
	Direction Direction
	Origin    int
	Count     int
}

// FindLiteral finds the Count-th grapheme-aligned match strictly after or
// before Origin, comparing match starts. It wraps across the document ends.
// A match may start at Origin after wrapping.
func FindLiteral(text Text, q SearchRequest) (Match, error) {
	var starts []int
	for match := range searchCycle(text, q) {
		if len(starts) == q.Count-1 {
			return match, nil
		}
		starts = append(starts, match.Start)
	}
	if len(starts) == 0 {
		return Match{}, commandError(NotFound, q.Query)
	}
	// A complete cycle has the same hit order on every subsequent lap.
	start := starts[(q.Count-1)%len(starts)]
	return Match{Start: start, End: start + len(q.Query), Wrapped: true}, nil
}

// searchCycle yields matches until the traversal returns to its starting point.
// The origin line is visited in two parts, split by the match start offset.
func searchCycle(text Text, q SearchRequest) iter.Seq[Match] {
	return func(yield func(Match) bool) {
		lineCount := text.LineCount()
		originLine := text.LineOf(q.Origin)
		step := 1
		if q.Direction == Backward {
			step = -1
		}
		for line, wrapped := originLine, false; ; {
			start := text.LineStart(line)
			lineText := text.Slice(start, text.LineEnd(line))
			starts := Span{End: max(0, len(lineText)-len(q.Query)+1)}
			if line == originLine {
				cut := q.Origin - start
				if q.Direction == Forward {
					cut++
				}
				if (q.Direction == Forward) != wrapped {
					starts.Start = min(starts.End, cut)
				} else {
					starts.End = min(starts.End, cut)
				}
			}
			for offset := range literalLineMatches(lineText, starts, q) {
				if !yield(Match{Start: start + offset, End: start + offset + len(q.Query), Wrapped: wrapped}) {
					return
				}
			}
			if wrapped && line == originLine {
				return
			}
			line += step
			if line == lineCount {
				line, wrapped = 0, true
			}
			if line < 0 {
				line, wrapped = lineCount-1, true
			}
		}
	}
}

func literalLineMatches(line string, starts Span, q SearchRequest) iter.Seq[int] {
	return func(yield func(int) bool) {
		var boundaries []int
		index := strings.Index
		if q.Direction == Backward {
			index = strings.LastIndex
		}
		for starts.Start < starts.End {
			segment := line[starts.Start : starts.End+len(q.Query)-1]
			relative := index(segment, q.Query)
			if relative < 0 {
				return
			}
			offset := starts.Start + relative
			if boundaries == nil {
				boundaries = graphemeBoundaries(line)
			}
			// Advance by start position so overlapping occurrences stay eligible.
			if q.Direction == Forward {
				starts.Start = offset + 1
			} else {
				starts.End = offset
			}
			_, alignedStart := slices.BinarySearch(boundaries, offset)
			_, alignedEnd := slices.BinarySearch(boundaries, offset+len(q.Query))
			if alignedStart && alignedEnd && !yield(offset) {
				return
			}
		}
	}
}
