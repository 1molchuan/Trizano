package snippets

import "slices"

// The editor names a language as the web's picker does (Shiki's ids), and a
// snippet's scope as VS Code does. scopeOf maps a scope's name to the
// editor's where they differ, and the editor's id is its own scope's for the
// rest. A scope names every language of its family: shellscript is bash and
// zsh both.
var scopeOf = map[string]string{
	"typescriptreact": "tsx", "javascriptreact": "jsx",
	"shellscript": "bash", "shell": "bash", "sh": "bash", "zsh": "bash",
	"terraform": "hcl", "properties": "ini", "protobuf": "proto", "proto3": "proto",
	"vim": "viml", "ssh_config": "ssh-config", "env": "dotenv",
	"js": "javascript", "ts": "typescript", "py": "python", "rs": "rust", "rb": "ruby",
	"md": "markdown", "yml": "yaml", "kt": "kotlin", "cs": "csharp", "ps1": "powershell",
	"c++": "cpp", "text": "plaintext", "txt": "plaintext",
}

// canonical is the editor's id of a language as a scope or the editor names it.
func canonical(id string) string {
	if c, ok := scopeOf[id]; ok {
		return c
	}
	return id
}

// AppliesTo reports whether the snippet is for a language, by the editor's id.
func (s Snippet) AppliesTo(language string) bool {
	if len(s.Languages) == 0 {
		return true
	}
	language = canonical(language)
	return slices.ContainsFunc(s.Languages, func(l string) bool { return canonical(l) == language })
}
