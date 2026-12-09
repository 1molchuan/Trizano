package editor

// One sample per language this package tokenizes: the big classes (comment,
// string, key, value, keyword) land in the right kinds. A case is a line, the
// text of a token in it, and the kind that text must have; lines go on from
// each other's state.

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/fixture"
)

type mark struct {
	text string
	kind editor.TokenKind
}

// checkLines tokenizes the lines of a sample in order and checks that the
// first occurrence of each mark's text in its line has the mark's kind.
func checkLines(t *testing.T, id string, lines []string, marks [][]mark) {
	t.Helper()
	l := syntaxOf(id)
	if l == nil {
		t.Fatalf("%s: no highlighting", id)
	}
	var state uint64
	for i, line := range lines {
		var toks []editor.Token
		toks, state = l.Tokenizer.Tokenize(line, state, toks)
		for _, m := range marks[i] {
			at := strings.Index(line, m.text)
			if at < 0 {
				t.Fatalf("%s line %d: no %q in %q", id, i, m.text, line)
			}
			for _, tk := range toks {
				if at < tk.End {
					if tk.Kind != m.kind {
						t.Errorf("%s line %d: %q in %q is kind %d, want %d", id, i, m.text, line, tk.Kind, m.kind)
					}
					break
				}
			}
		}
	}
}

func TestAstroHighlighting(t *testing.T) {
	checkLines(t, "astro", []string{
		"---",
		"const title = \"Hi\";",
		"---",
		"<h1 class=\"big\">{title}</h1>",
		"---",
	}, [][]mark{
		{{"---", editor.TokenMeta}},
		{{"const", editor.TokenKeyword}, {"\"Hi\"", editor.TokenString}},
		{{"---", editor.TokenMeta}},
		{{"h1", editor.TokenTag}, {"class", editor.TokenAttribute}},
		{{"---", editor.TokenText}},
	})
}

func TestCMakeHighlighting(t *testing.T) {
	checkLines(t, "cmake", []string{
		"# a comment",
		"if(WIN32)",
		"add_executable(app \"main.cpp\" ${SRC})",
		"endif()",
	}, [][]mark{
		{{"a comment", editor.TokenComment}},
		{{"if", editor.TokenKeyword}},
		{{"add_executable", editor.TokenFunction}, {"\"main.cpp\"", editor.TokenString}, {"${SRC}", editor.TokenVariable}},
		{{"endif", editor.TokenKeyword}},
	})
}

func TestDotenvHighlighting(t *testing.T) {
	checkLines(t, "dotenv", []string{
		"# settings",
		"export PORT=8080",
		`URL="a ${HOST} b\n"`,
		"NAME=plain # note",
	}, [][]mark{
		{{"settings", editor.TokenComment}},
		{{"export", editor.TokenKeyword}, {"PORT", editor.TokenVariable}, {"=", editor.TokenOperator}, {"8080", editor.TokenNumber}},
		{{`"a `, editor.TokenString}, {"HOST", editor.TokenVariable}, {`\n`, editor.TokenEscape}},
		{{"plain", editor.TokenText}, {"note", editor.TokenComment}},
	})
}

func TestSystemdHighlighting(t *testing.T) {
	checkLines(t, "systemd", []string{
		"[Service]",
		"Type=simple",
		"ExecStart=-/bin/app --port 8080 \\",
		"  --verbose",
		"Restart=on-failure",
		"; comment",
		"RestartSec=5s",
	}, [][]mark{
		{{"[Service]", editor.TokenType}},
		{{"Type", editor.TokenTag}, {"=", editor.TokenOperator}, {"simple", editor.TokenConstant}},
		{{"ExecStart", editor.TokenTag}, {"-", editor.TokenOperator}, {"/bin/app", editor.TokenText}},
		{{"--verbose", editor.TokenText}},
		{{"on-failure", editor.TokenConstant}},
		{{"comment", editor.TokenComment}},
		{{"5s", editor.TokenNumber}},
	})
}

func TestSSHConfigHighlighting(t *testing.T) {
	checkLines(t, "ssh-config", []string{
		"# hosts",
		"Host box",
		"  HostName 10.0.0.1",
		"  ForwardAgent yes",
	}, [][]mark{
		{{"hosts", editor.TokenComment}},
		{{"Host", editor.TokenKeyword}, {"box", editor.TokenType}},
		{{"HostName", editor.TokenKeyword}, {"10.0.0.1", editor.TokenNumber}},
		{{"yes", editor.TokenConstant}},
	})
}

func TestCodeownersHighlighting(t *testing.T) {
	checkLines(t, "codeowners", []string{"# owners", "/docs/ @team me@example.com"}, [][]mark{
		{{"owners", editor.TokenComment}},
		{{"/docs/", editor.TokenText}, {"@team", editor.TokenKeyword}, {"me@example.com", editor.TokenKeyword}},
	})
}

func TestGitCommitHighlighting(t *testing.T) {
	checkLines(t, "git-commit", []string{
		"fix: a subject that is a good deal longer than fifty characters",
		"",
		"A body line that is long enough to pass fifty characters, as bodies do.",
		"# comment",
		"#\tnew file:   a.go",
		"#\tdeleted:    b.go",
		"diff --git a/x b/x",
		"+added line",
	}, [][]mark{
		{{"fix: a subject", editor.TokenText}, {"characters", editor.TokenInvalid}},
		nil,
		{{"characters, as bodies", editor.TokenText}},
		{{"comment", editor.TokenComment}},
		{{"new file", editor.TokenInserted}},
		{{"deleted", editor.TokenDeleted}},
		nil,
		{{"+added line", editor.TokenInserted}},
	})
}

func TestGitRebaseHighlighting(t *testing.T) {
	checkLines(t, "git-rebase", []string{"pick 1a2b3c4 add things", "exec go test ./...", "# comment"}, [][]mark{
		{{"pick", editor.TokenConstant}, {"1a2b3c4", editor.TokenConstant}, {"add things", editor.TokenText}},
		{{"exec", editor.TokenConstant}, {"go", editor.TokenFunction}},
		{{"comment", editor.TokenComment}},
	})
}

func TestJustHighlighting(t *testing.T) {
	checkLines(t, "just", []string{
		"# recipes",
		"version := \"1.2\"",
		"build target=\"x\": clean",
		"    cargo build {{target}}",
		"    #!/bin/sh",
		"clean:",
	}, [][]mark{
		{{"recipes", editor.TokenComment}},
		{{":=", editor.TokenOperator}, {`"1.2"`, editor.TokenString}},
		{{"build", editor.TokenFunction}, {"=", editor.TokenOperator}, {`"x"`, editor.TokenString}, {"clean", editor.TokenFunction}},
		{{"{{target}}", editor.TokenString}},
		{{"#!/bin/sh", editor.TokenComment}},
		{{"clean", editor.TokenFunction}},
	})
}

func TestNginxHighlighting(t *testing.T) {
	checkLines(t, "nginx", []string{
		"# proxy",
		"server {",
		"  listen 80;",
		`  add_header X "a";`,
		"  location ~ ^/api/ {",
		"    proxy_pass http://app/$host;",
	}, [][]mark{
		{{"proxy", editor.TokenComment}},
		{{"server", editor.TokenKeyword}},
		{{"listen", editor.TokenKeyword}, {"80", editor.TokenNumber}},
		{{"add_header", editor.TokenKeyword}, {`"a"`, editor.TokenString}},
		{{"location", editor.TokenKeyword}, {"~", editor.TokenOperator}, {"^/api/", editor.TokenRegexp}},
		{{"proxy_pass", editor.TokenKeyword}, {"$host", editor.TokenVariable}},
	})
}

func TestBatHighlighting(t *testing.T) {
	checkLines(t, "bat", []string{"@echo off", "REM remark", ":: note", "set N=1", `echo "%N%" %1`, "goto :end", ":end"}, [][]mark{
		{{"@echo", editor.TokenKeyword}},
		{{"REM", editor.TokenKeyword}, {"remark", editor.TokenComment}},
		{{"note", editor.TokenComment}},
		{{"set", editor.TokenKeyword}, {"=", editor.TokenOperator}, {"1", editor.TokenNumber}},
		{{`"%N%"`, editor.TokenString}, {"%1", editor.TokenVariable}},
		{{"goto", editor.TokenKeyword}, {":end", editor.TokenKeyword}},
		{{":end", editor.TokenKeyword}},
	})
}

// TestSamplesAreHighlighted: each sample file of the fixture is found by its
// path as the language its name says, which the picker lists as highlighted,
// and the highlighting colors something in it.
func TestSamplesAreHighlighted(t *testing.T) {
	for path, text := range fixture.LanguageSamples() {
		id := Detect(path, "")
		l := syntaxOf(id)
		if l == nil || !Highlighted(id) {
			t.Errorf("%s: language %q has no highlighting", path, id)
			continue
		}
		var state uint64
		colored := false
		for _, line := range strings.Split(text, "\n") {
			var toks []editor.Token
			toks, state = l.Tokenizer.Tokenize(line, state, toks)
			for _, tk := range toks {
				colored = colored || tk.Kind != editor.TokenText
			}
		}
		if !colored {
			t.Errorf("%s: nothing colored", path)
		}
	}
}
