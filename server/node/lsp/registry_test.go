// Ported from github.com/Licoy/huncrow internal/lsp/registry_test.go (v0.6.0, commit
// 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestTable(t *testing.T) {
	specs := table("linux")
	if len(specs) != 31 {
		t.Fatalf("table has %d servers, want 5 built-in and 26 presets", len(specs))
	}
	names := make(map[string]bool)
	for i, s := range specs {
		if names[s.Name] || s.Command == "" || len(s.Languages) == 0 || len(s.FileTypes) == 0 || s.InstallHint == "" && s.Name != "kotlin-lsp" {
			t.Errorf("incomplete or repeated server %d: %+v", i, s)
		}
		names[s.Name] = true
	}
	if first := specs[0]; first.Name != "gopls" || first.InstallHint != "go install golang.org/x/tools/gopls@latest" {
		t.Errorf("first server %+v", first)
	}
	if mac := table("darwin")[slices.IndexFunc(specs, func(s ServerSpec) bool { return s.Name == "sourcekit-lsp" })]; mac.Command != "xcrun" || !slices.Equal(mac.Args, []string{"sourcekit-lsp"}) {
		t.Errorf("sourcekit-lsp on macOS: %+v", mac)
	}
}

func TestSpecsOverridesAndCustomServers(t *testing.T) {
	settings := map[string]*nodev1.LanguageServerSettings{
		"gopls": {
			Command: "custom-go", Args: []string{"serve"}, Languages: []string{"custom-go", "go"},
			RootMarkers: []string{"workspace"}, FileTypes: []string{".GSH", ".go"},
			InitializationOptions: `{"init":true}`, Settings: `{"go":null}`, Env: []string{"A=first"}, Disabled: true,
		},
		"zulu":  {Command: "zulu-ls", Languages: []string{"custom-zulu"}, FileTypes: []string{"ZuluFile"}},
		"alpha": {Command: "alpha-server", FileTypes: []string{".alpha"}},
	}
	specs := Specs(settings, "linux")
	if n := len(specs); n != 33 || specs[31].Name != "alpha" || specs[32].Name != "zulu" {
		t.Fatalf("custom servers do not follow the table in name order: %d servers", n)
	}
	goServer := specs[0]
	if !goServer.Disabled || goServer.Command != "custom-go" || !slices.Equal(goServer.Args, []string{"serve"}) ||
		!slices.Equal(goServer.Languages, []string{"custom-go", "go"}) || !slices.Equal(goServer.RootMarkers, []string{"workspace"}) ||
		!maps.Equal(goServer.FileTypes, map[string]string{".go": "go", ".gsh": "custom-go"}) || !slices.Equal(goServer.Env, []string{"A=first"}) ||
		string(goServer.InitOptions) != `{"init":true}` || string(goServer.Settings) != `{"go":null}` {
		t.Errorf("unexpected gopls override: %+v", goServer)
	}
	if alpha := specs[31]; !slices.Equal(alpha.Languages, []string{"alpha"}) || alpha.FileTypes[".alpha"] != "alpha" {
		t.Errorf("unexpected custom server: %+v", alpha)
	}
	if zulu := specs[32]; zulu.FileTypes["ZuluFile"] != "custom-zulu" {
		t.Errorf("unexpected custom server: %+v", zulu)
	}
	settings["gopls"].Args[0] = "edited"
	if goServer.Args[0] != "serve" {
		t.Error("spec shares the settings' storage")
	}
}

func TestLanguageFor(t *testing.T) {
	specs := Specs(map[string]*nodev1.LanguageServerSettings{
		"pyright": {FileTypes: []string{".GO"}},
		"alpha":   {Command: "alpha", FileTypes: []string{".lua", "Dockerfile", ".rs"}, Disabled: true},
		"zulu":    {Command: "zulu", FileTypes: []string{".LUA", "Build.Lua", ".md"}},
	}, "linux")
	for path, want := range map[string]string{
		"Dockerfile": "dockerfile", "dockerfile": "", "example.LUA": "zulu", "Build.Lua": "zulu",
		"example.go": "python", "example.rs": "rust", "example.md": "zulu", "example.test.ts": "typescript",
		"App.tsx": "typescriptreact", ".bashrc": "shellscript", "example.CPP": "cpp", "example": "",
	} {
		if got := LanguageFor(specs, filepath.Join("nested", path)); got != want {
			t.Errorf("LanguageFor(%q) = %q, want %q", path, got, want)
		}
	}
}
