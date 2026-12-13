// Adapted from github.com/Licoy/huncrow internal/vim/grapheme.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import (
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// graphemeBoundaries returns the UTF-8 byte boundaries of a logical line,
// including 0 and the line length. The buffer's text is valid UTF-8 but for a
// line undo restores from bytes it kept; such a line is cut at its runes.
func graphemeBoundaries(line string) []int {
	var seg segmenter.Segmenter
	boundaries := []int{0}
	if seg.InitWithString(line) != nil {
		for i := 0; i < len(line); {
			_, width := utf8.DecodeRuneInString(line[i:])
			i += width
			boundaries = append(boundaries, i)
		}
		return boundaries
	}
	iter := seg.GraphemeIterator()
	for iter.Next() {
		cluster := iter.Grapheme()
		boundaries = append(boundaries, cluster.OffsetInBytes+cluster.LengthInBytes)
	}
	return boundaries
}
