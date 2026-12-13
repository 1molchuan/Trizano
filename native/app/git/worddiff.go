package git

import "unicode/utf8"

// CharRange is a span of a line's text, in bytes, that a word diff marks.
type CharRange struct{ Start, End int }

// Token is a run of a line that one style colors, as a syntax highlighter
// cuts the line.
type Token struct {
	Text  string
	Style string
}

// DiffSpan is a piece of a line: a Token or part of one, told apart by whether
// the word diff marks it.
type DiffSpan struct {
	Text    string
	Style   string
	Changed bool
}

type wordToken struct {
	text       string
	start, end int
	ws         bool
}

// minSimilarity is the shared share of non-whitespace characters (Dice
// coefficient) under which a pair of lines is too unlike to mark words in.
const minSimilarity = 0.4

// maxDPCells caps the size of the middle DP matrix so that huge diverging
// lines stay fast.
const maxDPCells = 20_000

// isJSSpace is what a JavaScript \s matches, which the page's tokenizer splits on.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func isIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$'
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// tokenize cuts text into identifiers, numbers, whitespace runs, and single
// punctuation or CJK code points.
func tokenize(text string) []wordToken {
	var out []wordToken
	for i := 0; i < len(text); {
		j := i
		ws := false
		switch c := text[i]; {
		case isIdentStart(c):
			for j < len(text) && (isIdentStart(text[j]) || isDigit(text[j])) {
				j++
			}
		case isDigit(c):
			for j < len(text) && isDigit(text[j]) {
				j++
			}
		default:
			r, w := utf8.DecodeRuneInString(text[i:])
			if ws = isJSSpace(r); ws {
				for j < len(text) {
					r, w = utf8.DecodeRuneInString(text[j:])
					if !isJSSpace(r) {
						break
					}
					j += w
				}
			} else {
				j += w
			}
		}
		out = append(out, wordToken{text[i:j], i, j, ws})
		i = j
	}
	return out
}

// utf16Len is the length JavaScript gives a string, which the similarity of
// two lines counts in.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n
}

func unmatchedRanges(tokens []wordToken, match []bool) []CharRange {
	var ranges []CharRange
	for i, t := range tokens {
		if match[i] {
			continue
		}
		if n := len(ranges); n > 0 && ranges[n-1].End == t.start {
			ranges[n-1].End = t.end
		} else {
			ranges = append(ranges, CharRange{t.start, t.end})
		}
	}
	return ranges
}

// DiffLineWords is the word-level changed character ranges for a paired
// old/new line; empty when the pair is too dissimilar.
func DiffLineWords(oldText, newText string) (oldRanges, newRanges []CharRange) {
	if oldText == newText {
		return nil, nil
	}
	a, b := tokenize(oldText), tokenize(newText)

	pre := 0
	minLen := min(len(a), len(b))
	for pre < minLen && a[pre].text == b[pre].text {
		pre++
	}
	suf := 0
	for suf < minLen-pre && a[len(a)-1-suf].text == b[len(b)-1-suf].text {
		suf++
	}

	aMid, bMid := len(a)-pre-suf, len(b)-pre-suf
	if aMid*bMid > maxDPCells {
		return nil, nil
	}

	aMatch, bMatch := make([]bool, len(a)), make([]bool, len(b))
	for i := range pre {
		aMatch[i], bMatch[i] = true, true
	}
	for i := range suf {
		aMatch[len(a)-1-i], bMatch[len(b)-1-i] = true, true
	}

	if aMid > 0 && bMid > 0 {
		cols := bMid + 1
		dp := make([]int32, (aMid+1)*cols)
		for i := aMid - 1; i >= 0; i-- {
			row := i * cols
			next := row + cols
			at := a[pre+i].text
			for j := bMid - 1; j >= 0; j-- {
				if at == b[pre+j].text {
					dp[row+j] = dp[next+j+1] + 1
				} else {
					dp[row+j] = max(dp[next+j], dp[row+j+1])
				}
			}
		}
		i, j := 0, 0
		for i < aMid && j < bMid {
			switch {
			case a[pre+i].text == b[pre+j].text:
				aMatch[pre+i], bMatch[pre+j] = true, true
				i++
				j++
			case dp[(i+1)*cols+j] >= dp[i*cols+j+1]:
				i++
			default:
				j++
			}
		}
	}

	var matched, totalA, totalB int
	for i, t := range a {
		if t.ws {
			continue
		}
		n := utf16Len(t.text)
		totalA += n
		if aMatch[i] {
			matched += n
		}
	}
	for _, t := range b {
		if !t.ws {
			totalB += utf16Len(t.text)
		}
	}
	total := totalA + totalB
	if total == 0 || float64(2*matched)/float64(total) < minSimilarity {
		return nil, nil
	}
	return unmatchedRanges(a, aMatch), unmatchedRanges(b, bMatch)
}

// HunkWordDiffs is the word-diff ranges per line for every paired
// deletion/addition run across hunks.
func HunkWordDiffs(hunks []*DiffHunk) map[*DiffLine][]CharRange {
	m := map[*DiffLine][]CharRange{}
	for _, hunk := range hunks {
		for _, r := range SplitRows(hunk) {
			if r.Left == nil || r.Right == nil || r.Left.Kind != KindDel || r.Right.Kind != KindAdd {
				continue
			}
			o, n := DiffLineWords(r.Left.Text, r.Right.Text)
			if len(o) > 0 {
				m[r.Left] = o
			}
			if len(n) > 0 {
				m[r.Right] = n
			}
		}
	}
	return m
}

// OverlayRanges splits syntax tokens along changed character ranges while
// keeping each token's foreground style.
func OverlayRanges(tokens []Token, ranges []CharRange) []DiffSpan {
	out := make([]DiffSpan, 0, len(tokens))
	if len(ranges) == 0 {
		for _, t := range tokens {
			out = append(out, DiffSpan{t.Text, t.Style, false})
		}
		return out
	}
	pos, r := 0, 0
	for _, t := range tokens {
		off := 0
		tokEnd := pos + len(t.Text)
		for off < len(t.Text) {
			abs := pos + off
			for r < len(ranges) && ranges[r].End <= abs {
				r++
			}
			if r >= len(ranges) || ranges[r].Start >= tokEnd {
				out = append(out, DiffSpan{t.Text[off:], t.Style, false})
				break
			}
			cur := ranges[r]
			if abs < cur.Start {
				cut := cur.Start - pos
				out = append(out, DiffSpan{t.Text[off:cut], t.Style, false})
				off = cut
			} else {
				cut := min(cur.End, tokEnd) - pos
				out = append(out, DiffSpan{t.Text[off:cut], t.Style, true})
				off = cut
			}
		}
		pos = tokEnd
	}
	return out
}
