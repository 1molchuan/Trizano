// Ported from github.com/Licoy/huncrow internal/lsp/initialize_test.go (v0.6.0, commit
// 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestExpandWorkspaceFolder(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name string
		raw  string
		want any
	}{
		{
			"nested path",
			`{"typescript":{"tsdk":"${workspaceFolder}/node_modules/typescript/lib"}}`,
			map[string]any{"typescript": map[string]any{"tsdk": root + "/node_modules/typescript/lib"}},
		},
		{
			"array and multiple placeholders",
			`{"args":["${workspaceFolder}",{"dir":"a${workspaceFolder}b"}],"enabled":true}`,
			map[string]any{"args": []any{root, map[string]any{"dir": "a" + root + "b"}}, "enabled": true},
		},
		{
			"no placeholder",
			`{"args":["x"],"count":2}`,
			map[string]any{"args": []any{"x"}, "count": float64(2)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := expandWorkspaceFolder(json.RawMessage(tc.raw), root)
			if err != nil {
				t.Fatalf("expandWorkspaceFolder(%s) error: %v", tc.raw, err)
			}
			var decoded any
			if err := json.Unmarshal(got, &decoded); err != nil {
				t.Fatalf("decode expanded options: %v", err)
			}
			if !reflect.DeepEqual(decoded, tc.want) {
				t.Errorf("expanded options = %#v, want %#v", decoded, tc.want)
			}
		})
	}
	if got, err := expandWorkspaceFolder(nil, root); err != nil || got != nil {
		t.Errorf("nil options = %q, %v; want nil, nil", got, err)
	}
	if _, err := expandWorkspaceFolder(json.RawMessage(`{"dir":"${workspaceFolder}"`), root); err == nil {
		t.Error("invalid JSON options containing the placeholder should fail")
	}
}

func TestDecodeDiagnosticProvider(t *testing.T) {
	for _, tc := range []struct {
		name       string
		raw        string
		enabled    bool
		identifier string
		interFile  bool
		wantErr    bool
	}{
		{"empty", "", false, "", false, false},
		{"null", "null", false, "", false, false},
		{"false", "false", false, "", false, false},
		{"true", "true", true, "", false, false},
		{"tsgo object", `{"identifier":"typescript","interFileDependencies":true,"workspaceDiagnostics":false}`, true, "typescript", true, false},
		{"invalid", "42", false, "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enabled, id, interFile, err := decodeDiagnosticProvider(json.RawMessage(tc.raw))
			if (err != nil) != tc.wantErr {
				t.Fatalf("decodeDiagnosticProvider(%s) err = %v, wantErr %t", tc.raw, err, tc.wantErr)
			}
			if enabled != tc.enabled || id != tc.identifier || interFile != tc.interFile {
				t.Errorf("decodeDiagnosticProvider(%s) = (%t, %q, %t), want (%t, %q, %t)",
					tc.raw, enabled, id, interFile, tc.enabled, tc.identifier, tc.interFile)
			}
		})
	}
}
