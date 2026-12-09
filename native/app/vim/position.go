// Adapted from github.com/Licoy/huncrow internal/vim/target_position.go (v0.6.0, commit 9d6b5c0), AGPL-3.0;
// modified for Trizano 2026-12-10.

package vim

import "sort"

// targetText keeps only the most recently read line. Points retain the line
// they came from, so scanning across lines needs no whole-document copy.
type targetText struct {
	Text
	last *targetLine
}

func (text *targetText) line(number int) *targetLine {
	if text.last != nil && text.last.number == number {
		return text.last
	}
	start, end := text.LineStart(number), text.LineEnd(number)
	content := text.Slice(start, end)
	text.last = &targetLine{number: number, start: start, content: content, bounds: graphemeBoundaries(content)}
	return text.last
}

func (text *targetText) point(offset int) targetPoint {
	offset = min(max(offset, 0), text.Len())
	line := text.line(text.LineOf(offset))
	index := sort.Search(len(line.bounds), func(i int) bool {
		return line.start+line.bounds[i] > offset
	}) - 1
	return targetPoint{line, index}
}

func (text *targetText) lineSpan(first, last int) Span {
	end := text.Len()
	if last+1 < text.LineCount() {
		end = text.LineStart(last + 1)
	}
	return Span{Start: text.LineStart(first), End: end}
}

type targetLine struct {
	number  int
	start   int
	content string
	bounds  []int
}

func (line *targetLine) count() int { return len(line.bounds) - 1 }

func (line *targetLine) end() targetPoint { return targetPoint{line, line.count()} }

func (line *targetLine) firstNonBlank() targetPoint {
	return (targetPoint{line, 0}).skipIndent()
}

func (point targetPoint) skipIndent() targetPoint {
	for point.index < point.line.count() {
		base := point.cluster()[0]
		if base != ' ' && base != '\t' {
			break
		}
		point.index++
	}
	return point
}

// A point can also represent the insertion boundary just after the last
// grapheme. An empty line has one point that serves as both cursor and boundary.
type targetPoint struct {
	line  *targetLine
	index int
}

func (point targetPoint) offset() int {
	return point.line.start + point.line.bounds[point.index]
}

func (point targetPoint) character() targetPoint {
	point.index = min(point.index, max(0, point.line.count()-1))
	return point
}

func (point targetPoint) after() targetPoint {
	point.index = min(point.index+1, point.line.count())
	return point
}

func (point targetPoint) cluster() string {
	return point.line.content[point.line.bounds[point.index]:point.line.bounds[point.index+1]]
}

type rangeEndpoint struct {
	Span
	line int
}

func endpointOf(point targetPoint) rangeEndpoint {
	return rangeEndpoint{Span: Span{point.offset(), point.after().offset()}, line: point.line.number}
}

// endpoint is the grapheme at offset; in Normal mode the one before when the
// offset is at a line's end.
func (text *targetText) endpoint(offset int, normal bool) rangeEndpoint {
	point := text.point(offset)
	if normal {
		point = point.character()
	}
	return endpointOf(point)
}
