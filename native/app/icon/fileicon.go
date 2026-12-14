package icon

import "strings"

// A file's kind, read from its name as web/src/lib/fileIcon.ts reads it: the
// extension after a dot that is not the name's first character, in lower
// case.

var (
	images   = setOf("png", "jpg", "jpeg", "gif", "webp", "avif", "svg", "ico", "bmp", "tif", "tiff", "heic", "heif")
	markdown = setOf("md", "markdown", "mdx")
)

func setOf(items ...string) map[string]bool {
	m := map[string]bool{}
	for _, i := range items {
		m[i] = true
	}
	return m
}

// named are the files known by their whole name, to the language that
// highlights them. Ignore lists have no grammar; ini colors their comments.
var named = map[string]string{
	"makefile": "makefile", "gnumakefile": "makefile", "cmakelists.txt": "cmake", "dockerfile": "dockerfile", "containerfile": "dockerfile",
	"justfile": "just", "jenkinsfile": "groovy", "gemfile": "ruby", "rakefile": "ruby", "vagrantfile": "ruby", "codeowners": "codeowners",
	".bashrc": "bash", ".bash_profile": "bash", ".profile": "bash", ".zshrc": "zsh", ".zprofile": "zsh", ".vimrc": "viml", ".env": "dotenv",
	".gitconfig": "ini", ".gitmodules": "ini", ".gitattributes": "ini", ".gitignore": "ini", ".dockerignore": "ini", ".editorconfig": "ini",
	".npmrc": "ini", ".babelrc": "json", ".prettierrc": "json", "commit_editmsg": "git-commit", "merge_msg": "git-commit",
	"tag_editmsg": "git-commit", "git-rebase-todo": "git-rebase", "nginx.conf": "nginx",
}

// namedInDir are the files known by their parent directory and name.
var namedInDir = map[string]string{".git/config": "ini", ".ssh/config": "ssh-config"}

// aliases are the extensions a highlighter knows under another name.
var aliases = map[string]string{
	"h": "c", "hh": "cpp", "hpp": "cpp", "cc": "cpp", "cxx": "cpp", "mts": "typescript", "cts": "typescript", "htm": "html", "conf": "ini",
	"cfg": "ini", "service": "systemd", "timer": "systemd", "gql": "graphql", "svg": "xml", "star": "python",
}

func nameOf(path string) string { return strings.ToLower(path[strings.LastIndex(path, "/")+1:]) }

func extOf(path string) string {
	name := nameOf(path)
	if dot := strings.LastIndex(name, "."); dot > 0 {
		return name[dot+1:]
	}
	return ""
}

// IsMarkdown, IsPdf and IsDocx tell a file's kind by its extension.
func IsMarkdown(path string) bool { return markdown[extOf(path)] }
func IsPdf(path string) bool      { return extOf(path) == "pdf" }
func IsDocx(path string) bool     { return extOf(path) == "docx" }

// IsImagePath is IsImage of a path that may carry a query or a fragment, and
// backslashes.
func IsImagePath(path string) bool {
	clean, _, _ := strings.Cut(strings.ReplaceAll(path, `\`, "/"), "?")
	clean, _, _ = strings.Cut(clean, "#")
	return images[extOf(clean)]
}

// LangOf is the highlighting language the name suggests, "" for none.
func LangOf(path string) string {
	name := nameOf(path)
	if lang, ok := named[name]; ok {
		return lang
	}
	parts := strings.Split(strings.ToLower(path), "/")
	if lang, ok := namedInDir[strings.Join(parts[max(0, len(parts)-2):], "/")]; ok {
		return lang
	}
	if strings.HasPrefix(name, ".env.") {
		return "dotenv"
	}
	ext := extOf(path)
	if ext == "" {
		return ""
	}
	if alias, ok := aliases[ext]; ok {
		return alias
	}
	return ext
}

// IsXlsx reports Excel workbooks supported by the spreadsheet preview.
func IsXlsx(path string) bool {
	ext := extOf(path)
	return ext == "xlsx" || ext == "xlsm"
}
