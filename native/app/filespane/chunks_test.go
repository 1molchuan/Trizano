package filespane

import (
	"slices"
	"testing"
)

// The cases of web/src/components/panes/files/largeText.test.ts.

func splitAt(b []byte, cuts []int, base int) []byteChunk {
	var chunks []byteChunk
	prev := 0
	for _, cut := range append(slices.Clone(cuts), len(b)) {
		chunks = append(chunks, byteChunk{base + prev, b[prev:cut]})
		prev = cut
	}
	return chunks
}

func lines(chunks []byteChunk, atStart, atEnd bool) []string {
	return sliceChunksToLines(chunks, atStart, atEnd).lines
}

func equal(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSliceJoinsLinesSplitAcrossChunksAndTrimsUnalignedEdges(t *testing.T) {
	full := []byte("alpha\nbeta-gamma\ndelta\nepsilon\n")
	equal(t, lines(splitAt(full, []int{11, 25}, 0), true, true), []string{"alpha", "beta-gamma", "delta", "epsilon"})

	mid := sliceChunksToLines(splitAt(full[:26], []int{11}, 100), false, false)
	equal(t, mid.lines, []string{"beta-gamma", "delta"})
	if !mid.alignedStart {
		t.Error("the middle window starts after a newline")
	}

	raw, next := []byte("head-frag\nline1\npartA"), []byte("partB\nline3\ntail-frag")
	equal(t, lines([]byteChunk{{50, raw}, {50 + len(raw), next}}, false, false), []string{"line1", "partApartB", "line3"})
}

func TestSliceDecodesMultiByteCharactersSplitAcrossChunks(t *testing.T) {
	// 3-byte CJK and 4-byte emoji.
	b := []byte("prefix-中文测试\nemoji-🚀🎉-end\n")
	want := []string{"prefix-中文测试", "emoji-🚀🎉-end"}
	for cut := 1; cut < len(b); cut++ {
		equal(t, lines(splitAt(b, []int{cut}, 0), true, true), want)
	}
	// One 4-byte emoji across 3 chunks (1 + 2 + 1 bytes).
	start := slices.Index(b, 0xf0)
	equal(t, lines(splitAt(b, []int{start + 1, start + 3}, 0), true, true), want)
}

func TestSliceNormalizesCRLFIncludingOneSplitAcrossChunks(t *testing.T) {
	crlf := []byte("first\r\nsecond\r\n\r\nfourth\r\n")
	equal(t, lines(splitAt(crlf, []int{6, 16}, 0), true, true), []string{"first", "second", "", "fourth"})
	equal(t, lines(splitAt([]byte("a\r\nb"), []int{2}, 0), true, true), []string{"a", "b"})

	// A window ending right after "\r" holds that incomplete line back until the next chunk arrives.
	part1, part2 := []byte("one\r\ntwo\r"), []byte("\nthree\r\n")
	equal(t, lines([]byteChunk{{0, part1}}, true, false), []string{"one"})
	equal(t, lines([]byteChunk{{0, part1}, {len(part1), part2}}, true, true), []string{"one", "two", "three"})
}
