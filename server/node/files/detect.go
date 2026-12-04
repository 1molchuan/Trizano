package files

import (
	"bytes"
	"cmp"
	"mime"
	"net/http"
	"path/filepath"
	"unicode/utf8"
)

// sniffLen is how much of a file is looked at for a NUL.
const sniffLen = 8 << 10

// mimeType tells a file's type by its name, else by its first bytes.
func mimeType(name string, head []byte) string {
	return cmp.Or(mime.TypeByExtension(filepath.Ext(name)), http.DetectContentType(head))
}

// IsBinary reports whether head, the start of a file, is not text. cut says
// the file goes on, so head may end in the middle of a character.
func IsBinary(head []byte, cut bool) bool { return isBinary(head, cut) }

// isBinary reports whether head, the start of a file, is not text. cut says
// the file goes on, so head may end in the middle of a character.
func isBinary(head []byte, cut bool) bool {
	if bytes.IndexByte(head[:min(len(head), sniffLen)], 0) >= 0 {
		return true
	}
	return !utf8.Valid(trimCut(head, cut))
}

// trimCut drops a character left incomplete at the end of head when cut.
func trimCut(head []byte, cut bool) []byte {
	if !cut {
		return head
	}
	for i := len(head) - 1; i >= max(0, len(head)-utf8.UTFMax); i-- {
		if utf8.RuneStart(head[i]) {
			if !utf8.FullRune(head[i:]) {
				return head[:i]
			}
			break
		}
	}
	return head
}
