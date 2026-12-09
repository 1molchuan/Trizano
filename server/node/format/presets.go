// Ported from github.com/Licoy/huncrow internal/format/presets.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package format

import nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"

// titles are the tools' names as they are written, by the name of their
// preset; a formatter of the settings that is no preset has none.
var titles = map[string]string{
	"prettier": "Prettier", "shfmt": "shfmt", "ruff": "Ruff", "black": "Black",
	"clang-format": "clang-format", "stylua": "StyLua", "taplo": "Taplo", "nginx": "nginxfmt",
	"gofmt": "gofmt", "rustfmt": "rustfmt",
}

// presets are the formatters the node knows, which NodeSettings.formatters
// change by name. Each call makes new messages.
func presets() map[string]*nodev1.FormatterSettings {
	f := func(command, languages, fileTypes []string) *nodev1.FormatterSettings {
		return &nodev1.FormatterSettings{Command: command, Languages: languages, FileTypes: fileTypes}
	}
	list := func(s ...string) []string { return s }
	return map[string]*nodev1.FormatterSettings{
		"prettier": f(list("prettier", "--stdin-filepath", "${file}"),
			list("javascript", "javascriptreact", "typescript", "typescriptreact", "css", "html", "json", "markdown", "yaml", "vue"),
			list(".css", ".scss", ".less", ".html", ".htm", ".json", ".jsonc", ".md", ".markdown", ".mdx", ".yaml", ".yml", ".vue", ".graphql", ".gql")),
		"shfmt":        f(list("shfmt", "--filename", "${file}", "-"), list("shellscript"), list(".sh", ".bash", ".bashrc", ".bash_profile")),
		"ruff":         f(list("ruff", "format", "--stdin-filename", "${file}", "-"), list("python"), list(".py", ".pyi")),
		"black":        f(list("black", "--stdin-filename", "${file}", "-"), list("python"), list(".py", ".pyi")),
		"clang-format": f(list("clang-format", "--assume-filename=${file}"), list("c", "cpp", "csharp", "java"), list(".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".cs", ".java")),
		"stylua":       f(list("stylua", "--stdin-filepath", "${file}", "-"), list("lua"), list(".lua", ".luau")),
		"taplo":        f(list("taplo", "fmt", "-"), list("toml"), list(".toml")),
		"nginx":        f(list("nginxfmt", "-"), nil, list("nginx.conf")),
		"gofmt":        f(list("gofmt"), list("go"), list(".go")),
		// rustfmt reads no Cargo.toml for text on stdin, so the edition is
		// given: 2021 parses what 2015, its default, does not (async).
		"rustfmt": f(list("rustfmt", "--emit", "stdout", "--edition", "2021"), list("rust"), list(".rs")),
	}
}
