// Ported from github.com/Licoy/huncrow internal/lsp/registry.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import (
	"encoding/json"
	"maps"
	stdpath "path"
	"slices"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// ServerSpec describes a language server and how to launch it.
type ServerSpec struct {
	Name      string
	Languages []string
	// Command is found on the node's PATH unless absolute.
	Command     string
	Args        []string
	Env         []string // KEY=VALUE entries added to the node's environment.
	RootMarkers []string
	// FileTypes maps lowercase extensions and exact base names to language ids.
	FileTypes   map[string]string
	InitOptions json.RawMessage // May hold ${workspaceFolder}.
	Settings    json.RawMessage // Answers workspace/configuration.
	InstallHint string
	Disabled    bool
	// configured are the file types the node's settings added: they win over
	// the table's mappings of other servers.
	configured map[string]bool
}

func (s ServerSpec) clone() ServerSpec {
	s.Languages = slices.Clone(s.Languages)
	s.Args = slices.Clone(s.Args)
	s.Env = slices.Clone(s.Env)
	s.RootMarkers = slices.Clone(s.RootMarkers)
	s.FileTypes = maps.Clone(s.FileTypes)
	s.InitOptions = slices.Clone(s.InitOptions)
	s.Settings = slices.Clone(s.Settings)
	s.configured = maps.Clone(s.configured)
	return s
}

// builtinSpecs are the servers huncrow starts without configuration. The
// presets follow them in table.
func builtinSpecs(goos string) []ServerSpec {
	return []ServerSpec{
		{
			Name: "gopls", Languages: []string{"go"}, Command: "gopls",
			RootMarkers: []string{"go.mod"}, InstallHint: "go install golang.org/x/tools/gopls@latest",
			FileTypes: map[string]string{".go": "go"},
			// gopls reads its initialization options as settings, under those
			// of workspace/configuration.
			InitOptions: hintsOfGopls,
		},
		{
			Name: "typescript-language-server", Languages: []string{"typescript", "typescriptreact", "javascript", "javascriptreact"},
			Command: "typescript-language-server", Args: []string{"--stdio"}, RootMarkers: []string{"package.json", "tsconfig.json"},
			InstallHint: "npm install -g typescript@6 typescript-language-server",
			FileTypes: map[string]string{
				".ts": "typescript", ".mts": "typescript", ".cts": "typescript",
				".tsx": "typescriptreact", ".jsx": "javascriptreact",
				".js": "javascript", ".mjs": "javascript", ".cjs": "javascript",
			},
			Settings: hintsOfTypeScript,
		},
		{
			Name: "pyright", Languages: []string{"python"}, Command: "pyright-langserver", Args: []string{"--stdio"},
			RootMarkers: []string{"pyproject.toml", "setup.py"}, InstallHint: "npm install -g pyright",
			FileTypes: map[string]string{".py": "python"},
		},
		{
			Name: "rust-analyzer", Languages: []string{"rust"}, Command: "rust-analyzer",
			RootMarkers: []string{"Cargo.toml"}, InstallHint: "rustup component add rust-analyzer",
			FileTypes: map[string]string{".rs": "rust"},
		},
		{
			Name: "clangd", Languages: []string{"c", "cpp"}, Command: "clangd",
			RootMarkers: []string{"compile_commands.json", ".clangd"}, InstallHint: clangdInstallHint(goos),
			FileTypes: map[string]string{
				".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".cxx": "cpp", ".hpp": "cpp", ".hh": "cpp",
			},
		},
	}
}

// The settings that have a server give inlay hints, which some give only
// when asked to: they cost nothing until a client asks for hints. A server
// the node's settings give settings or initialization options of their own
// takes those instead. rust-analyzer and clangd give hints unasked.
var (
	// hintsOfGopls are gopls's hints but those of the types of composite
	// literals, which write out whole anonymous struct types, and of the
	// errors calls ignore, a comment after each.
	hintsOfGopls = json.RawMessage(`{"hints":{"parameterNames":true,"assignVariableTypes":true,"rangeVariableTypes":true,` +
		`"compositeLiteralFields":true,"constantValues":true,"functionTypeParameters":true}}`)
	// hintsOfTypeScript name the parameters of literal arguments that are
	// not named alike, and give the types the code leaves out.
	hintsOfTypeScript = func() json.RawMessage {
		hints := `{"inlayHints":{"includeInlayParameterNameHints":"literals","includeInlayParameterNameHintsWhenArgumentMatchesName":false,` +
			`"includeInlayFunctionParameterTypeHints":true,"includeInlayVariableTypeHints":true,"includeInlayVariableTypeHintsWhenTypeMatchesName":false,` +
			`"includeInlayPropertyDeclarationTypeHints":true,"includeInlayFunctionLikeReturnTypeHints":true,"includeInlayEnumMemberValueHints":true}}`
		return json.RawMessage(`{"typescript":` + hints + `,"javascript":` + hints + `}`)
	}()
	hintsOfLua = json.RawMessage(`{"Lua":{"hint":{"enable":true}}}`)
)

func clangdInstallHint(goos string) string {
	switch goos {
	case "darwin":
		return "brew install llvm"
	case "windows":
		return "winget install LLVM.LLVM"
	}
	return "sudo apt install clangd"
}

// table is the node's own servers for goos: the built-in ones, then the
// presets by language. A language is served by the first of its servers that
// is installed.
func table(goos string) []ServerSpec {
	return append(builtinSpecs(goos), presets(goos)...)
}

// Specs is the table with the node's settings applied: a server named in the
// settings has the fields set there replaced, and the other names follow in
// name order.
func Specs(settings map[string]*nodev1.LanguageServerSettings, goos string) []ServerSpec {
	specs := table(goos)
	for i, spec := range specs {
		if entry := settings[spec.Name]; entry != nil {
			specs[i] = applySettings(spec, entry)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		if !slices.ContainsFunc(specs, func(s ServerSpec) bool { return s.Name == name }) {
			specs = append(specs, applySettings(ServerSpec{Name: name, Languages: []string{name}}, settings[name]))
		}
	}
	return specs
}

func applySettings(spec ServerSpec, entry *nodev1.LanguageServerSettings) ServerSpec {
	spec = spec.clone()
	if entry.Command != "" {
		spec.Command, spec.Args = entry.Command, slices.Clone(entry.Args)
	}
	if len(entry.Languages) != 0 {
		spec.Languages = slices.Clone(entry.Languages)
	}
	if len(entry.RootMarkers) != 0 {
		spec.RootMarkers = slices.Clone(entry.RootMarkers)
	}
	if entry.InitializationOptions != "" {
		spec.InitOptions = json.RawMessage(entry.InitializationOptions)
	}
	if entry.Settings != "" {
		spec.Settings = json.RawMessage(entry.Settings)
	}
	spec.Env = append(spec.Env, entry.Env...)
	spec.Disabled = entry.Disabled
	if len(entry.FileTypes) != 0 {
		if spec.FileTypes == nil {
			spec.FileTypes = make(map[string]string, len(entry.FileTypes))
		}
		spec.configured = make(map[string]bool, len(entry.FileTypes))
		for _, name := range entry.FileTypes {
			if strings.HasPrefix(name, ".") {
				name = strings.ToLower(name)
			}
			spec.FileTypes[name] = fileTypeLanguage(spec, name)
			spec.configured[name] = true
		}
	}
	return spec
}

// fileTypeLanguage is the language of spec a file type it was given in the
// settings maps to: the one the table maps it to, else its first.
func fileTypeLanguage(spec ServerSpec, name string) string {
	if lang := spec.FileTypes[name]; slices.Contains(spec.Languages, lang) {
		return lang
	}
	for _, s := range table("") {
		if lang := s.FileTypes[name]; slices.Contains(spec.Languages, lang) {
			return lang
		}
	}
	return spec.Languages[0]
}

// LanguageFor returns the language id for path under specs, or "". Exact base
// names precede extensions, and mappings from the settings precede the
// table's.
func LanguageFor(specs []ServerSpec, path string) string {
	base := stdpath.Base(strings.ReplaceAll(path, `\`, "/"))
	if base != "." && base != "/" && !strings.HasPrefix(base, ".") {
		if lang := languageForFileType(specs, base); lang != "" {
			return lang
		}
	}
	if ext := stdpath.Ext(base); ext != "" {
		return languageForFileType(specs, strings.ToLower(ext))
	}
	return ""
}

func languageForFileType(specs []ServerSpec, name string) string {
	var first string
	for _, spec := range specs {
		lang := spec.FileTypes[name]
		if lang == "" || spec.Disabled {
			continue
		}
		if spec.configured[name] {
			return lang
		}
		if first == "" {
			first = lang
		}
	}
	return first
}
