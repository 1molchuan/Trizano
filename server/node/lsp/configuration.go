// Ported from github.com/Licoy/huncrow internal/lsp/configuration.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// decodeConfiguration decodes a server's settings, which answer its
// workspace/configuration requests: one JSON object, or nothing.
func decodeConfiguration(settings json.RawMessage) (map[string]any, error) {
	if len(settings) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(settings))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil {
		return nil, fmt.Errorf("decode configuration: %w", err)
	}
	if object == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		return nil, errors.New("configuration must be a single JSON object")
	}
	return object, nil
}

// configurationSection is the value at a dotted section, e.g. "python.analysis",
// or the whole settings for "".
func configurationSection(settings map[string]any, section string) any {
	if section == "" {
		return settings
	}
	var value any = settings
	for key := range strings.SplitSeq(section, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[key]
	}
	return value
}
