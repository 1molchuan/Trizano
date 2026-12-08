package filespane

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// Pure byte-chunk slicing for the large-file viewer (largeText.ts): aligns a
// contiguous window of Range-fetched byte chunks to newline boundaries,
// decodes UTF-8 across chunk splits, and normalizes CRLF line endings.

const (
	// chunkBytes is 256 KiB per Range fetch: fast over remote links while
	// covering several screens of lines.
	chunkBytes = 256 * 1024
	// maxChunks keeps at most 4 chunks (~1 MiB) in memory, matching ReadFile's
	// cap with room for sliding overlap.
	maxChunks = 4
)

// byteChunk is bytes read from a file at an offset.
type byteChunk struct {
	offset int
	bytes  []byte
}

func (c byteChunk) end() int { return c.offset + len(c.bytes) }

// slicedWindow is a window of chunks as lines.
type slicedWindow struct {
	lines []string
	// startOffset is where lines[0] begins in the file; endOffset right after
	// the last decoded line, its terminator included.
	startOffset, endOffset int
	// alignedStart is true when startOffset is byte 0 or follows a "\n".
	alignedStart bool
}

// findFirstLF is the offset of the first "\n" at or after from, -1 if none.
func findFirstLF(chunks []byteChunk, from int) int {
	for _, c := range chunks {
		if c.end() <= from {
			continue
		}
		if i := bytes.IndexByte(c.bytes[max(0, from-c.offset):], '\n'); i != -1 {
			return c.offset + max(0, from-c.offset) + i
		}
	}
	return -1
}

// findLastLF is the offset of the last "\n" in [from, to), -1 if none.
func findLastLF(chunks []byteChunk, from, to int) int {
	for i := len(chunks) - 1; i >= 0; i-- {
		c := chunks[i]
		if c.offset >= to {
			continue
		}
		if c.end() <= from {
			break
		}
		lo, hi := max(0, from-c.offset), min(len(c.bytes), to-c.offset)
		if at := bytes.LastIndexByte(c.bytes[lo:hi], '\n'); at != -1 {
			return c.offset + lo + at
		}
	}
	return -1
}

func byteAt(chunks []byteChunk, at int) int {
	for _, c := range chunks {
		if rel := at - c.offset; rel >= 0 && rel < len(c.bytes) {
			return int(c.bytes[rel])
		}
	}
	return -1
}

// skipContinuation skips up to 3 leading UTF-8 continuation bytes
// (10xxxxxx) when landing mid-character with no "\n".
func skipContinuation(chunks []byteChunk, from, limit int) int {
	pos, most := from, min(limit, from+3)
	for pos < most && byteAt(chunks, pos)&0xc0 == 0x80 {
		pos++
	}
	return pos
}

// sliceChunksToLines slices a contiguous window of raw byte chunks into
// complete lines: it drops a leading partial line unless atStart and a
// trailing one unless atEnd, joins lines and multi-byte characters split
// across chunk boundaries, and strips "\r" from CRLF endings without
// splitting on a lone "\r".
func sliceChunksToLines(chunks []byteChunk, atStart, atEnd bool) slicedWindow {
	if len(chunks) == 0 {
		return slicedWindow{alignedStart: atStart}
	}
	winStart, winEnd := chunks[0].offset, chunks[len(chunks)-1].end()
	if winEnd == winStart {
		return slicedWindow{startOffset: winStart, endOffset: winStart, alignedStart: atStart}
	}
	sliceStart, aligned := winStart, true
	if !atStart {
		if lf := findFirstLF(chunks, winStart); lf != -1 {
			sliceStart = lf + 1
		} else {
			sliceStart, aligned = skipContinuation(chunks, winStart, winEnd), false
		}
	}
	sliceEnd, endedOnLF := winEnd, false
	if !atEnd {
		if lf := findLastLF(chunks, sliceStart, winEnd); lf != -1 {
			sliceEnd, endedOnLF = lf+1, true
		} else if sliceStart == winEnd {
			return slicedWindow{startOffset: sliceStart, endOffset: sliceStart, alignedStart: aligned}
		}
	}
	var raw []byte
	for _, c := range chunks {
		if c.end() <= sliceStart || c.offset >= sliceEnd {
			continue
		}
		raw = append(raw, c.bytes[max(0, sliceStart-c.offset):min(len(c.bytes), sliceEnd-c.offset)]...)
	}
	// What stays unflushed, a character cut mid-line at the end, waits for the next chunk.
	if !atEnd && !endedOnLF {
		raw = raw[:len(raw)-incompleteTail(raw)]
	}
	if len(raw) == 0 {
		return slicedWindow{startOffset: sliceStart, endOffset: sliceEnd, alignedStart: aligned}
	}
	text := string(raw)
	if !utf8.Valid(raw) {
		// Each byte that is no character is a replacement character, as a browser's decoder has it.
		text = string([]rune(text))
	}
	// A trailing LF terminates the last line rather than starting an empty one.
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return slicedWindow{lines: lines, startOffset: sliceStart, endOffset: sliceEnd, alignedStart: aligned}
}

// incompleteTail is how many bytes at the end of b begin a character that b
// does not finish.
func incompleteTail(b []byte) int {
	for n := 1; n <= min(3, len(b)); n++ {
		tail := b[len(b)-n:]
		if utf8.RuneStart(tail[0]) {
			if !utf8.FullRune(tail) {
				return n
			}
			return 0
		}
	}
	return 0
}

// countNewlinesBetween counts "\n" bytes in [from, to) of chunks, which keeps
// the scroll and the line numbers exact across evictions.
func countNewlinesBetween(chunks []byteChunk, from, to int) int {
	count := 0
	if to <= from {
		return 0
	}
	for _, c := range chunks {
		if c.end() <= from {
			continue
		}
		if c.offset >= to {
			break
		}
		count += bytes.Count(c.bytes[max(0, from-c.offset):min(len(c.bytes), to-c.offset)], []byte{'\n'})
	}
	return count
}
