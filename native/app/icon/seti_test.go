package icon

import "testing"

// The cases of web/src/lib/fileIcon.test.ts.

func TestSetiResolvesIconsByNameExtensionAndTheme(t *testing.T) {
	for path, id := range map[string]string{
		"Makefile": "_makefile", "Dockerfile": "_docker", "LICENSE": "_license", ".gitignore": "_git", ".gitconfig": "_git", "unknown": "_default",
		"docs/v2-picker.PNG": "_image", "README.md": "_info", "notes.md": "_markdown", "buf.gen.yaml": "_yml", "server/node/node.go": "_go2",
		"web/src/app.test.ts": "_typescript_1", "web/src/app.tsx": "_react", "providers.json": "_json",
	} {
		if got := SetiOf(path, false).ID; got != id {
			t.Errorf("%s is %s, want %s", path, got, id)
		}
	}
	dark, light := SetiOf("review.ts", false), SetiOf("review.ts", true)
	if dark.ID != "_typescript" || light.ID != "_typescript_light" || dark.Glyph != light.Glyph || dark.Color == light.Color {
		t.Errorf("dark %+v, light %+v", dark, light)
	}
	if got := SetiOf("unknown", true).ID; got != "_default_light" {
		t.Errorf("light unknown is %s", got)
	}
}

func TestMarkdownIsByExtension(t *testing.T) {
	if !IsMarkdown("docs/a.markdown") || IsMarkdown("docs/md") {
		t.Error("markdown is by extension after a dot that is not the first character")
	}
}

func TestLangOfReadsTheExtensionOrTheWholeName(t *testing.T) {
	for path, lang := range map[string]string{
		"web/src/main.tsx": "tsx", "include/x.h": "c", "Dockerfile": "dockerfile", "a/Makefile": "makefile", "LICENSE": "", ".gitignore": "ini",
		"repo/.git/config": "ini", "/home/u/.ssh/config": "ssh-config", "config": "", ".git/COMMIT_EDITMSG": "git-commit", "web/.env.local": "dotenv",
	} {
		if got := LangOf(path); got != lang {
			t.Errorf("%s is %q, want %q", path, got, lang)
		}
	}
}
