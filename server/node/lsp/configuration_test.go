// Ported from github.com/Licoy/huncrow internal/lsp/configuration_test.go (v0.6.0, commit
// 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"encoding/json"
	"testing"
)

func TestConfigurationSection(t *testing.T) {
	const settings = `{"python":{"analysis":{"extraPaths":["/lib"]},"enabled":false,"empty":null}}`
	input, err := decodeConfiguration(json.RawMessage(settings))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, section string
		input         map[string]any
		want          string
	}{
		{"whole tree", "", input, settings},
		{"single key", "python", input, `{"analysis":{"extraPaths":["/lib"]},"enabled":false,"empty":null}`},
		{"nested key", "python.analysis.extraPaths", input, `["/lib"]`},
		{"missing key", "python.analysis.missing", input, "null"},
		{"non-object parent", "python.enabled.missing", input, "null"},
		{"array parent", "python.analysis.extraPaths.0", input, "null"},
		{"null parent", "python.empty.missing", input, "null"},
		{"unset tree", "", nil, "null"},
		{"unset section", "python", nil, "null"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := json.Marshal(configurationSection(c.input, c.section))
			if err != nil {
				t.Fatal(err)
			}
			assertConfigurationJSON(t, got, c.want)
		})
	}
}
