package settings

// Modified for Trizano (2026-12-09) from github.com/Licoy/huncrow
// internal/settings/jsonc.go (v0.6.0, commit 9d6b5c0, AGPL-3.0): only the
// masking is kept, which lets the decoder of encoding/json read a text written
// with comments and trailing commas, and tell where an error is in it.

import "bytes"

// MaskComments blanks the comments, keeping the offsets and the lines of the
// rest; it reports the offset of a block comment that has no end.
func MaskComments(data []byte) (unterminated int, ok bool) {
	for at := 0; at < len(data); {
		start := at
		switch {
		case data[at] == '"':
			at = quotedEnd(data, at)
			continue
		case bytes.HasPrefix(data[at:], []byte("//")):
			end := bytes.IndexAny(data[at:], "\r\n")
			if end < 0 {
				end = len(data) - at
			}
			at += end
		case bytes.HasPrefix(data[at:], []byte("/*")):
			end := bytes.Index(data[at+2:], []byte("*/"))
			if end < 0 {
				return at, false
			}
			at += end + 4
		default:
			at++
			continue
		}
		for i := start; i < at; i++ {
			if data[i] != '\r' && data[i] != '\n' {
				data[i] = ' '
			}
		}
	}
	return 0, true
}

// MaskTrailingCommas blanks each comma that only the closing bracket follows.
func MaskTrailingCommas(data []byte) {
	previous := byte(0)
	for at := 0; at < len(data); at++ {
		switch char := data[at]; char {
		case ' ', '\t', '\r', '\n':
			continue
		case '"':
			at = quotedEnd(data, at) - 1
			previous = '"'
			continue
		case ',':
			next := len(data) - len(bytes.TrimLeft(data[at+1:], " \t\r\n"))
			if previous != 0 && !bytes.ContainsRune([]byte("{[,:"), rune(previous)) && next < len(data) && (data[next] == '}' || data[next] == ']') {
				data[at] = ' '
			}
			previous = char
		default:
			previous = char
		}
	}
}

// quotedEnd is the offset after the string that starts at start.
func quotedEnd(data []byte, start int) int {
	for at := start + 1; at < len(data); at++ {
		switch data[at] {
		case '\\':
			at++
		case '"':
			return at + 1
		}
	}
	return len(data)
}
