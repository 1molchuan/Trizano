// Package grep finds the lines of a text that match a search: the node's
// content search and the client's search of unsaved text share it, so both
// answer alike.
package grep

import (
	"bytes"
	"regexp"
	"slices"
	"unicode"
	"unicode/utf8"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// lineContext is how many bytes of a long line stay on each side of its first
// match, so a minified file does not bloat the results; a line up to twice
// that is kept whole.
const lineContext = 200

// Options is what to search for.
type Options struct {
	Query         string
	Regex         bool
	CaseSensitive bool
	WholeWord     bool
}

// Matcher finds the matches of a query. It is safe for concurrent use; scan
// with a Scanner each.
type Matcher struct {
	re        *regexp.Regexp
	needle    []byte
	foldASCII bool
	wholeWord bool
	// checkWord applies Unicode word-boundary filtering to regex matches (used
	// for non-ASCII case-insensitive literals with WholeWord).
	checkWord bool
}

// NewMatcher compiles a non-empty query; one that is not valid is
// INVALID_ARGUMENT.
func NewMatcher(opts Options) (*Matcher, error) {
	if opts.Regex {
		pat := "(?m)"
		if !opts.CaseSensitive {
			pat += "(?i)"
		}
		if opts.WholeWord {
			pat += `\b(?:` + opts.Query + `)\b`
		} else {
			pat += opts.Query
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			if _, qerr := regexp.Compile(opts.Query); qerr != nil {
				err = qerr
			}
			return nil, connect.Errorf(connect.CodeInvalidArgument, "正则表达式无效：%v", err)
		}
		return &Matcher{re: re}, nil
	}
	if !opts.CaseSensitive && !isASCII(opts.Query) {
		re, err := regexp.Compile("(?mi)" + regexp.QuoteMeta(opts.Query))
		if err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "搜索条件无效：%v", err)
		}
		return &Matcher{re: re, checkWord: opts.WholeWord}, nil
	}
	needle := []byte(opts.Query)
	foldASCII := !opts.CaseSensitive
	if foldASCII {
		asciiLower(needle, needle)
	}
	return &Matcher{needle: needle, foldASCII: foldASCII, wholeWord: opts.WholeWord}, nil
}

// Scanner scans texts for a Matcher, reusing its buffer from text to text. It
// belongs to one goroutine.
type Scanner struct {
	m     *Matcher
	lower []byte
}

// Scanner makes a scanner of the matcher.
func (m *Matcher) Scanner() *Scanner { return &Scanner{m: m} }

// Scan returns the matching lines of the UTF-8 text data and how many matches
// they hold, stopping at the first line that brings the count to limit.
func (sc *Scanner) Scan(data []byte, limit int) ([]*nodev1.LineMatch, int) {
	m := sc.m
	var lower []byte
	switch {
	case m.re != nil:
		// Skip whole-file prefilter on CRLF files so $ matches after trimming \r.
		if bytes.IndexByte(data, '\r') < 0 && !m.re.Match(data) {
			return nil, 0
		}
	case m.foldASCII:
		lower = slices.Grow(sc.lower[:0], len(data))[:len(data)]
		sc.lower = lower
		asciiLower(lower, data)
		if !bytes.Contains(lower, m.needle) {
			return nil, 0
		}
	default:
		if !bytes.Contains(data, m.needle) {
			return nil, 0
		}
	}

	var matches []*nodev1.LineMatch
	total := 0
	var lineNo int32 = 1
	for off := 0; off < len(data); {
		nl := bytes.IndexByte(data[off:], '\n')
		var lineEnd, nextOff int
		if nl < 0 {
			lineEnd = len(data)
			nextOff = len(data)
		} else {
			lineEnd = off + nl
			nextOff = lineEnd + 1
		}
		if lineEnd > off && data[lineEnd-1] == '\r' {
			lineEnd--
		}
		line := data[off:lineEnd]
		var ranges []*nodev1.IntRange
		if m.re != nil {
			for _, loc := range m.re.FindAllIndex(line, -1) {
				if m.checkWord && !hasWordBoundary(line, loc[0], loc[1]) {
					continue
				}
				ranges = append(ranges, &nodev1.IntRange{Start: int32(loc[0]), End: int32(loc[1])})
			}
		} else {
			hay := line
			if m.foldASCII {
				hay = lower[off:lineEnd]
			}
			for pos := 0; pos <= len(hay)-len(m.needle); {
				idx := bytes.Index(hay[pos:], m.needle)
				if idx < 0 {
					break
				}
				start := pos + idx
				end := start + len(m.needle)
				if !m.wholeWord || hasWordBoundary(line, start, end) {
					ranges = append(ranges, &nodev1.IntRange{Start: int32(start), End: int32(end)})
					pos = end
				} else {
					pos = start + 1
				}
			}
		}
		if len(ranges) > 0 {
			match := windowLine(line, ranges)
			match.Line = lineNo
			matches = append(matches, match)
			total += len(match.Ranges)
			if total >= limit {
				return matches, total
			}
		}
		off = nextOff
		lineNo++
	}
	return matches, total
}

// windowLine is the match a line makes: the line whole when it is short, else
// lineContext bytes either side of the first match with "…" for what is cut,
// and the ranges that fall in it.
func windowLine(line []byte, ranges []*nodev1.IntRange) *nodev1.LineMatch {
	if len(line) <= 2*lineContext {
		return &nodev1.LineMatch{Text: string(line), Ranges: ranges}
	}
	winStart := max(0, int(ranges[0].Start)-lineContext)
	for winStart < len(line) && !utf8.RuneStart(line[winStart]) {
		winStart++
	}
	winEnd := min(len(line), int(ranges[0].End)+lineContext)
	if winEnd < len(line) {
		for winEnd > winStart && !utf8.RuneStart(line[winEnd]) {
			winEnd--
		}
	}
	var prefix, suffix string
	if winStart > 0 {
		prefix = "…"
	}
	if winEnd < len(line) {
		suffix = "…"
	}
	shift := int32(len(prefix) - winStart)
	maxOff := int32(len(prefix) + winEnd - winStart)
	kept := make([]*nodev1.IntRange, 0, len(ranges))
	for _, r := range ranges {
		s, e := r.Start+shift, r.End+shift
		if s >= int32(len(prefix)) && e <= maxOff {
			kept = append(kept, &nodev1.IntRange{Start: s, End: e})
		}
	}
	return &nodev1.LineMatch{Text: prefix + string(line[winStart:winEnd]) + suffix, Ranges: kept, TextOffset: -shift}
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func asciiLower(dst, src []byte) {
	for i, b := range src {
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		dst[i] = b
	}
}

// IdentifierMatch reports whether the lower-case query occurs in data
// and whether any occurrence is a whole word.
func IdentifierMatch(data, query []byte) (found, whole bool) {
	lower := bytes.ToLower(data)
	for pos := 0; ; {
		i := bytes.Index(lower[pos:], query)
		if i < 0 {
			return found, false
		}
		start := pos + i
		if hasWordBoundary(lower, start, start+len(query)) {
			return true, true
		}
		found = true
		pos = start + 1
	}
}

func hasWordBoundary(line []byte, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRune(line[:start])
		if isWordRune(r) {
			return false
		}
	}
	if end < len(line) {
		r, _ := utf8.DecodeRune(line[end:])
		if isWordRune(r) {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}
