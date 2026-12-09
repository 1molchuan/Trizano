package editor

import (
	"path"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui/editor"
)

// Language is a language the status bar's picker offers: the web's id (a
// Shiki language's) and its label.
type Language struct{ ID, Label string }

// Languages are the picker's 67 languages (EDITOR_LANGUAGES). Those MyGo has
// no highlighting of show as plain text (Highlighted).
var Languages = []Language{
	{"plaintext", "纯文本"}, {"typescript", "TypeScript"}, {"tsx", "TypeScript JSX"}, {"javascript", "JavaScript"},
	{"jsx", "JavaScript JSX"}, {"go", "Go"}, {"python", "Python"}, {"rust", "Rust"}, {"c", "C"}, {"cpp", "C++"},
	{"csharp", "C#"}, {"java", "Java"}, {"kotlin", "Kotlin"}, {"swift", "Swift"}, {"dart", "Dart"}, {"ruby", "Ruby"},
	{"php", "PHP"}, {"lua", "Lua"}, {"perl", "Perl"}, {"r", "R"}, {"scala", "Scala"}, {"elixir", "Elixir"},
	{"clojure", "Clojure"}, {"julia", "Julia"}, {"zig", "Zig"}, {"haskell", "Haskell"}, {"groovy", "Groovy"},
	{"html", "HTML"}, {"css", "CSS"}, {"scss", "SCSS"}, {"less", "Less"}, {"vue", "Vue"}, {"svelte", "Svelte"},
	{"astro", "Astro"}, {"xml", "XML"}, {"json", "JSON"}, {"jsonc", "JSONC"}, {"json5", "JSON5"}, {"yaml", "YAML"},
	{"toml", "TOML"}, {"ini", "INI"}, {"dotenv", "Dotenv"}, {"markdown", "Markdown"}, {"mdx", "MDX"},
	{"bash", "Shell / Bash"}, {"zsh", "Zsh"}, {"fish", "Fish"}, {"powershell", "PowerShell"}, {"bat", "Batch"},
	{"awk", "AWK"}, {"sql", "SQL"}, {"graphql", "GraphQL"}, {"proto", "Protobuf"}, {"dockerfile", "Dockerfile"},
	{"makefile", "Makefile"}, {"cmake", "CMake"}, {"just", "Just"}, {"hcl", "HCL / Terraform"}, {"nix", "Nix"},
	{"nginx", "Nginx"}, {"viml", "VimL"}, {"systemd", "Systemd"}, {"git-commit", "Git Commit"},
	{"git-rebase", "Git Rebase"}, {"ssh-config", "SSH Config"}, {"codeowners", "CODEOWNERS"}, {"diff", "Diff"},
}

// aliases are the Shiki ids the picker knows under another
// (LANGUAGE_ALIASES).
var aliases = map[string]string{
	"ts": "typescript", "js": "javascript", "mjs": "javascript", "cjs": "javascript", "py": "python", "rs": "rust",
	"rb": "ruby", "md": "markdown", "yml": "yaml", "sh": "bash", "shell": "bash", "kt": "kotlin", "kts": "kotlin",
	"cs": "csharp", "pl": "perl", "ex": "elixir", "exs": "elixir", "clj": "clojure", "ps1": "powershell",
	"tf": "hcl", "protobuf": "proto",
}

// shebangs are the interpreters of a "#!" line and their languages
// (SHEBANG_LANGS).
var shebangs = map[string]string{
	"sh": "bash", "bash": "bash", "dash": "bash", "ash": "bash", "ksh": "bash", "zsh": "zsh", "fish": "fish",
	"python": "python", "pypy": "python", "node": "javascript", "nodejs": "javascript", "deno": "javascript",
	"bun": "javascript", "ts-node": "typescript", "tsx": "typescript", "ruby": "ruby", "perl": "perl",
	"php": "php", "lua": "lua", "luajit": "lua", "pwsh": "powershell", "powershell": "powershell",
	"rscript": "r", "awk": "awk", "gawk": "awk", "mawk": "awk", "elixir": "elixir", "groovy": "groovy",
}

// The language a file's name suggests (lib/fileIcon.ts langOf): files known
// by their whole name, by their directory and name, and extensions Shiki
// knows under another name.
var (
	named = map[string]string{
		"makefile": "makefile", "gnumakefile": "makefile", "cmakelists.txt": "cmake", "dockerfile": "dockerfile",
		"containerfile": "dockerfile", "justfile": "just", "jenkinsfile": "groovy", "gemfile": "ruby",
		"rakefile": "ruby", "vagrantfile": "ruby", "codeowners": "codeowners", ".bashrc": "bash",
		".bash_profile": "bash", ".profile": "bash", ".zshrc": "zsh", ".zprofile": "zsh", ".vimrc": "viml",
		".env": "dotenv", ".gitconfig": "ini", ".gitmodules": "ini", ".gitattributes": "ini", ".gitignore": "ini",
		".dockerignore": "ini", ".editorconfig": "ini", ".npmrc": "ini", ".babelrc": "json", ".prettierrc": "json",
		"commit_editmsg": "git-commit", "merge_msg": "git-commit", "tag_editmsg": "git-commit",
		"git-rebase-todo": "git-rebase", "nginx.conf": "nginx",
	}
	namedInDir = map[string]string{".git/config": "ini", ".ssh/config": "ssh-config"}
	extAliases = map[string]string{
		"h": "c", "hh": "cpp", "hpp": "cpp", "cc": "cpp", "cxx": "cpp", "mts": "typescript", "cts": "typescript",
		"htm": "html", "conf": "ini", "cfg": "ini", "service": "systemd", "timer": "systemd", "gql": "graphql",
		"svg": "xml", "star": "python", "code-snippets": "jsonc",
	}
)

// langOf is the Shiki language a path's name suggests, "" for none.
func langOf(p string) string {
	name := strings.ToLower(path.Base(p))
	if l, ok := named[name]; ok {
		return l
	}
	parts := strings.Split(strings.ToLower(p), "/")
	if l, ok := namedInDir[strings.Join(parts[max(0, len(parts)-2):], "/")]; ok {
		return l
	}
	if strings.HasPrefix(name, ".env.") {
		return "dotenv"
	}
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 {
		return ""
	}
	ext := name[dot+1:]
	if l, ok := extAliases[ext]; ok {
		return l
	}
	return ext
}

// langFromShebang is the language of a "#!" line, "" for none.
func langFromShebang(line string) string {
	line, ok := strings.CutPrefix(strings.TrimPrefix(line, "\ufeff"), "#!")
	if !ok {
		return ""
	}
	tokens := strings.Fields(line)
	if len(tokens) == 0 {
		return ""
	}
	base := func(tok string) string { return strings.ToLower(path.Base(tok)) }
	interp := base(tokens[0])
	if interp == "env" {
		interp = ""
		for _, t := range tokens[1:] {
			if !strings.HasPrefix(t, "-") && !strings.Contains(t, "=") {
				interp = base(t)
				break
			}
		}
		if interp == "" {
			return ""
		}
	}
	if l, ok := shebangs[interp]; ok {
		return l
	}
	// A versioned interpreter, as python3.12.
	return shebangs[strings.TrimRight(interp, "0123456789.")]
}

// Detect is the language of a file: by its path, else by its first line's
// shebang; "" for none.
func Detect(path, first string) string {
	if l := langOf(path); l != "" {
		return l
	}
	return langFromShebang(first)
}

// canonical is the picker's id of a Shiki id.
func canonical(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if a, ok := aliases[id]; ok {
		return a
	}
	return id
}

// LanguageLabel is the status bar's name of a language.
func LanguageLabel(id string) string {
	id = canonical(id)
	for _, l := range Languages {
		if l.ID == id {
			return l.Label
		}
	}
	return id
}

// own are the languages MyGo has none of and this package tokenizes, by the
// picker's id; each is made when first used.
var own = map[string]func() *editor.Language{
	"astro":      sync.OnceValue(astroLanguage),
	"cmake":      sync.OnceValue(cmakeLanguage),
	"dotenv":     sync.OnceValue(dotenvLanguage),
	"systemd":    sync.OnceValue(systemdLanguage),
	"ssh-config": sync.OnceValue(sshConfigLanguage),
	"codeowners": sync.OnceValue(codeownersLanguage),
	"git-commit": sync.OnceValue(gitCommitLanguage),
	"git-rebase": sync.OnceValue(gitRebaseLanguage),
	"just":       sync.OnceValue(justLanguage),
	"nginx":      sync.OnceValue(nginxLanguage),
	"bat":        sync.OnceValue(batLanguage),
}

// syntaxOf is the highlighting of a language, nil for plain text: of this
// package's, else MyGo's by its name or by the extension it is known by, as
// tsx's or ini's; with its brackets colored by depth.
func syntaxOf(id string) *editor.Language {
	if id == "" || id == "plaintext" {
		return nil
	}
	if l, ok := own[canonical(id)]; ok {
		return withBrackets(l())
	}
	if l := editor.LanguageNamed(id); l != nil {
		return withBrackets(l)
	}
	return nil
}

// Highlighted reports whether MyGo highlights a language.
func Highlighted(id string) bool { return syntaxOf(id) != nil }
