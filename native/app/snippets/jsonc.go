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

	"github.com/1molchuan/trizano/native/app/settings"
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
	if at, ok := settings.MaskComments(clean); !ok {
		return nil, fmt.Errorf("第 %d 字节处的块注释没有结束", at+1)
	}
	settings.MaskTrailingCommas(clean)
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
