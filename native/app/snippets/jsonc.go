package snippets

// Modified for Trizano (2026-12-09) from github.com/Licoy/huncrow
// internal/snippets/jsonc.go (v0.6.0, commit 9d6b5c0, AGPL-3.0): the byte
// offsets for editing a file in place are gone, only the members are read.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// property is a member of the file's object, its value still JSON.
type property struct {
	name  string
	value json.RawMessage
}

// parseObject reads the members of a JSON object, written with comments and
// trailing commas as VS Code's snippet files are, in the order written.
func parseObject(source []byte) ([]property, error) {
	clean := bytes.Clone(source)
	if bytes.HasPrefix(clean, []byte("\xef\xbb\xbf")) {
		copy(clean, "   ")
	}
	if err := maskComments(clean); err != nil {
		return nil, err
	}
	maskTrailingCommas(clean)
	dec := json.NewDecoder(bytes.NewReader(clean))
	open, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if open != json.Delim('{') {
		return nil, errors.New("根节点必须是一个 JSON 对象")
	}
	var props []property
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		props = append(props, property{key.(string), value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("对象之后还有内容")
	}
	return props, nil
}

// maskComments blanks the comments, keeping the offsets and the lines of
// the rest, so that the decoder's errors point where the file has them.
func maskComments(data []byte) error {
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
				return fmt.Errorf("第 %d 字节处的块注释没有结束", at+1)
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
	return nil
}

// maskTrailingCommas blanks each comma that only the closing bracket follows.
func maskTrailingCommas(data []byte) {
	var previous byte
	for at := 0; at < len(data); at++ {
		char := data[at]
		switch char {
		case ' ', '\t', '\r', '\n':
			continue
		case '"':
			at = quotedEnd(data, at) - 1
		case ',':
			next := len(data) - len(bytes.TrimLeft(data[at+1:], " \t\r\n"))
			if previous != 0 && !bytes.ContainsRune([]byte("{[,:"), rune(previous)) && next < len(data) && (data[next] == '}' || data[next] == ']') {
				data[at] = ' '
			}
		}
		previous = char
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
