// Text encodings of files. Text leaving the node is always UTF-8; which
// encoding the bytes on disk are in is the node's business, going both ways.
//
// Adapted from github.com/Licoy/huncrow internal/document/encoding.go
// (v0.6.0, commit 9d6b5c0), AGPL-3.0; modified for Trizano on 2026-12-09.
package files

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// The identifiers of the encodings, as the API names them.
const (
	UTF8     = "utf-8"
	UTF8BOM  = "utf-8-bom"
	UTF16LE  = "utf-16le"
	UTF16BE  = "utf-16be"
	GB18030  = "gb18030" // a superset of GBK
	Big5     = "big5"
	ShiftJIS = "shift-jis"
	Latin1   = "latin-1"
)

const (
	utf8Signature    = "\xef\xbb\xbf"
	utf16LESignature = "\xff\xfe"
	utf16BESignature = "\xfe\xff"
	// sniffSample is how much of a file the scoring of candidate encodings
	// looks at; more adds time, not certainty.
	sniffSample = 32 << 10
	// invalidPerMultibyte is how many invalid bytes per well-formed
	// multi-byte character a file may have and still be taken as UTF-8 with
	// a few damaged bytes: GBK text read as UTF-8 is far past it.
	invalidPerMultibyte = 8
)

// candidates are tried, in this order on a tie, for a file that is not UTF-8.
var candidates = []string{GB18030, Big5, ShiftJIS}

// codec returns the codec of a non-UTF-8 encoding and the byte order mark
// its files begin with, if any.
func codec(enc string) (encoding.Encoding, string) {
	switch enc {
	case UTF16LE:
		return unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), utf16LESignature
	case UTF16BE:
		return unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM), utf16BESignature
	case GB18030:
		return simplifiedchinese.GB18030, ""
	case Big5:
		return traditionalchinese.Big5, ""
	case ShiftJIS:
		return japanese.ShiftJIS, ""
	default:
		return charmap.ISO8859_1, ""
	}
}

// validEncoding fails for an encoding the API does not name; "" is none.
func validEncoding(enc string) error {
	if enc != "" && !slices.Contains([]string{UTF8, UTF8BOM, UTF16LE, UTF16BE, GB18030, Big5, ShiftJIS, Latin1}, enc) {
		return connect.Errorf(connect.CodeInvalidArgument, "不支持的编码 %q", enc)
	}
	return nil
}

// bomOf tells the encoding a byte order mark announces and its length.
func bomOf(data []byte) (string, int) {
	switch {
	case bytes.HasPrefix(data, []byte(utf8Signature)):
		return UTF8BOM, len(utf8Signature)
	case bytes.HasPrefix(data, []byte(utf16LESignature)):
		return UTF16LE, len(utf16LESignature)
	case bytes.HasPrefix(data, []byte(utf16BESignature)):
		return UTF16BE, len(utf16BESignature)
	}
	return "", 0
}

// Detect tells the encoding of data, the start of a file; atEOF says it is
// the whole file, else it may end in the middle of a character.
func Detect(data []byte, atEOF bool) string {
	if enc, _ := bomOf(data); enc != "" {
		return enc
	}
	if !atEOF {
		data = trimCut(data, true)
	}
	if utf8.Valid(data) {
		return UTF8
	}
	if damagedUTF8(data) {
		return UTF8
	}
	best, bestScore := Latin1, 0
	for _, enc := range candidates {
		text, _, lossy := decodeCodec(enc, data, atEOF)
		if lossy {
			continue
		}
		if score := score(enc, text[:min(len(text), sniffSample)]); score > bestScore {
			best, bestScore = enc, score
		}
	}
	return best
}

// damagedUTF8 tells that data is UTF-8 with a few bad bytes.
func damagedUTF8(data []byte) bool {
	multibyte, invalid := 0, 0
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		switch {
		case r == utf8.RuneError && size == 1:
			invalid++
		case size > 1:
			multibyte++
		}
		data = data[size:]
	}
	return multibyte > 0 && invalid*invalidPerMultibyte <= multibyte
}

// score rates how much text, data decoded as enc, reads like enc's own
// language: common characters count, characters that show up when bytes of
// another encoding are read as this one count against.
func score(enc string, text []byte) int {
	encoder, _ := codec(enc)
	enc1 := encoder.NewEncoder()
	var buf [4]byte
	total := 0
	for _, r := range string(text) {
		switch {
		case r >= 0x3040 && r <= 0x30ff: // kana
			if enc == ShiftJIS {
				total++
			} else {
				total--
			}
		case r >= 0xff61 && r <= 0xff9f, r >= 0xe000 && r <= 0xf8ff, // half-width kana, private use
			r >= 0x0370 && r <= 0x052f, r >= 0x2500 && r <= 0x257f, // Greek, Cyrillic, box drawing
			r >= 0xac00 && r <= 0xd7af: // Hangul
			total -= 2
		case r >= 0x3400 && r <= 0x9fff: // ideographs
			n, _, err := enc1.Transform(buf[:], []byte(string(r)), true)
			if err == nil && n == 2 && commonLead(enc, buf[0], buf[1]) {
				total++
			}
		}
	}
	return total
}

// commonLead tells whether a two-byte character of enc is in the part of
// its table that holds the characters in everyday use.
func commonLead(enc string, lead, trail byte) bool {
	switch enc {
	case GB18030:
		return lead >= 0xb0 && lead <= 0xd7 && trail >= 0xa1 // GB 2312 level 1
	case Big5:
		return lead >= 0xa4 && lead <= 0xc6 // Big5 level 1
	default:
		return lead >= 0x88 && lead <= 0x9f // JIS level 1
	}
}

// Decode makes UTF-8 of data, a whole file, in the encoding it is in.
func Decode(data []byte) string {
	text, _, _, _ := decode(data, "", true)
	return text
}

// Text is data as UTF-8: itself when it is that already.
func Text(data []byte) []byte {
	if utf8.Valid(data) {
		return data
	}
	return []byte(Decode(data))
}

// decode makes UTF-8 of data, the start of a file, in enc, which is Detect's
// answer when empty; atEOF as for Detect. It tells which encoding it used,
// how much of data it took (not the end of a cut character) and whether bytes
// it could not read were replaced.
func decode(data []byte, req string, atEOF bool) (text string, used int, lossy bool, enc string) {
	bom, bomSize := bomOf(data)
	switch {
	case req == "":
		enc = Detect(data, atEOF)
	case req == UTF8 && bom == UTF8BOM:
		enc = UTF8BOM
	default:
		enc = req
	}
	if enc == bom {
		data = data[bomSize:]
	} else {
		bomSize = 0
	}
	if enc == UTF8 || enc == UTF8BOM {
		if !atEOF {
			data = trimCut(data, true)
		}
		if utf8.Valid(data) {
			return string(data), bomSize + len(data), false, enc
		}
		// Ranging over a string gives one replacement for each bad byte.
		return strings.Map(func(r rune) rune { return r }, string(data)), bomSize + len(data), true, enc
	}
	out, n, lossy := decodeCodec(enc, data, atEOF)
	return string(out), bomSize + n, lossy, enc
}

// decodeCodec decodes data with the codec of enc.
func decodeCodec(enc string, data []byte, atEOF bool) (text []byte, used int, lossy bool) {
	c, _ := codec(enc)
	// Every encoding turns a byte into at most three bytes of UTF-8. With
	// atEOF false, ErrShortSrc only says that the end of data is a character
	// cut in half, which used excludes.
	dst := make([]byte, 3*len(data)+utf8.UTFMax)
	n, used, _ := c.NewDecoder().Transform(dst, data, atEOF)
	dst = dst[:n]
	return dst, used, hasSubstitutions(data[:used], dst, enc, c)
}

// hasSubstitutions tells whether a replacement character in decoded stands
// for bytes that could not be read, not for a replacement character that was
// written into the file: some codecs can encode one, so the bytes consumed
// for each are checked.
func hasSubstitutions(data, decoded []byte, enc string, c encoding.Encoding) bool {
	replacement := []byte("�")
	if !bytes.Contains(decoded, replacement) {
		return false
	}
	var literal []byte
	switch enc {
	case UTF16LE:
		literal = []byte{0xfd, 0xff}
	case UTF16BE:
		literal = []byte{0xff, 0xfd}
	case GB18030:
		literal = []byte{0x84, 0x31, 0xa4, 0x37}
	default:
		return true
	}
	decoder := c.NewDecoder()
	var runeBuffer [utf8.UTFMax]byte
	for {
		i := bytes.Index(decoded, replacement)
		if i < 0 {
			return false
		}
		if i > 0 {
			n, used, err := decoder.Transform(make([]byte, i), data, true)
			if n != i || !errors.Is(err, transform.ErrShortDst) {
				return true
			}
			data = data[used:]
		}
		n, used, _ := decoder.Transform(runeBuffer[:len(replacement)], data, true)
		if n != len(replacement) || !bytes.Equal(data[:used], literal) {
			return true
		}
		data, decoded = data[used:], decoded[i+len(replacement):]
	}
}

// Encode makes the bytes of a file of text in enc. A character enc cannot
// hold fails it, naming the first.
func Encode(text, enc string) ([]byte, error) {
	switch enc {
	case UTF8:
		return []byte(text), nil
	case UTF8BOM:
		return append([]byte(utf8Signature), text...), nil
	}
	c, bom := codec(enc)
	dst := make([]byte, 4*len(text)+4)
	n, used, err := c.NewEncoder().Transform(dst, []byte(text), true)
	if err != nil {
		r, _ := utf8.DecodeRuneInString(text[used:])
		return nil, unrepresentable(text, used, r, enc)
	}
	encoded := dst[:n]
	// Some mappings are one-way, such as GB18030's private use area: what
	// is written must read back as the same text.
	back, _, _ := decodeCodec(enc, encoded, true)
	if string(back) != text {
		at := firstDiff(text, string(back))
		r, _ := utf8.DecodeRuneInString(text[at:])
		return nil, unrepresentable(text, at, r, enc)
	}
	return append([]byte(bom), encoded...), nil
}

// firstDiff is the byte offset in a of the first rune that b does not have.
func firstDiff(a, b string) int {
	for i, ra := range a {
		rb, size := utf8.DecodeRuneInString(b)
		if ra != rb {
			return i
		}
		b = b[size:]
	}
	return len(a)
}

// names are how the encodings are called to people.
var names = map[string]string{
	UTF8: "UTF-8", UTF8BOM: "UTF-8 with BOM", UTF16LE: "UTF-16 LE", UTF16BE: "UTF-16 BE",
	GB18030: "GB18030", Big5: "Big5", ShiftJIS: "Shift JIS", Latin1: "ISO-8859-1",
}

// unrepresentable is the error for the character r at byte offset at of text.
func unrepresentable(text string, at int, r rune, enc string) error {
	line := 1 + strings.Count(text[:at], "\n")
	col := 1 + utf8.RuneCountInString(text[strings.LastIndex(text[:at], "\n")+1:at])
	return connect.Errorf(connect.CodeInvalidArgument, "%s 无法表示字符 %q（第 %d 行第 %d 列），未保存", names[enc], r, line, col)
}
