package snippets_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/snippets"
	"github.com/1molchuan/trizano/native/app/store"
)

// File as VS Code writes it: comments, trailing commas, a prefix that is a
// string or an array, a body that is a string or an array, a scope of several
// languages.
const vscodeFile = `{
	// A comment, and a trailing comma below.
	"Log": {
		"scope": "javascript, typescript",
		"prefix": ["log", "cl"],
		"body": ["console.log($1);", "$0"],
		"description": "Print", /* inline */
	},
	"One line": {"prefix": "one", "body": "x = $1"},
}`

func TestVSCodeFormat(t *testing.T) {
	got, problems := snippets.ParseFile(vscodeFile, "a.code-snippets", snippets.User)
	if len(problems) > 0 || len(got) != 2 {
		t.Fatalf("got %d snippets, problems %v", len(got), problems)
	}
	log, one := got[0], got[1]
	if log.Name != "Log" || strings.Join(log.Prefixes, ",") != "log,cl" || log.Body != "console.log($1);\n$0" || log.Description != "Print" {
		t.Fatalf("log: %+v", log)
	}
	if strings.Join(log.Languages, "|") != "javascript|typescript" {
		t.Fatalf("scope %q", log.Languages)
	}
	if one.Prefixes[0] != "one" || one.Body != "x = $1" || len(one.Languages) != 0 || !one.AppliesTo("go") {
		t.Fatalf("one: %+v", one)
	}
}

func TestABadMemberLeavesTheOthers(t *testing.T) {
	got, problems := snippets.ParseFile(`{"Bad": {"prefix": 5, "body": "x"}, "Worse": {"prefix": "w", "body": [1]}, "Good": {"prefix": "g", "body": "y"}}`, "a.code-snippets", snippets.User)
	if len(got) != 1 || got[0].Name != "Good" || len(problems) != 2 {
		t.Fatalf("got %+v, problems %v", got, problems)
	}
	if problems[0].Name != "Bad" || !strings.Contains(problems[0].Error(), "prefix") {
		t.Fatalf("problem %v", problems[0])
	}
	// A file that is no JSON has none, and says where.
	got, problems = snippets.ParseFile(`{"a": {"prefix": "a", `, "a.code-snippets", snippets.User)
	if len(got) != 0 || len(problems) != 1 || !strings.Contains(problems[0].Error(), "JSON 语法错误") {
		t.Fatalf("got %+v, problems %v", got, problems)
	}
	if text := snippets.Problems(`{"Bad": {"prefix": 5, "body": "x"}, "Worse": 3}`, "a.code-snippets"); !strings.Contains(text, "共 2 处") {
		t.Fatalf("the bar says %q", text)
	}
}

func TestVariables(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	v := snippets.Vars{
		FilePath: "/work/app/src/main.go", WorkspaceRoot: "/work/app", SelectedText: "sel", Clipboard: "clip", Now: now,
		LineIndex: 4, Rand: bytes.NewReader(make([]byte, 64)),
	}
	for body, want := range map[string]string{
		"$TM_FILENAME":                 "main.go",
		"${TM_FILENAME_BASE}":          "main",
		"$TM_DIRECTORY":                "/work/app/src",
		"$RELATIVE_FILEPATH":           "src/main.go",
		"$WORKSPACE_NAME":              "app",
		"$TM_SELECTED_TEXT|$CLIPBOARD": "sel|clip",
		"$CURRENT_YEAR-$CURRENT_MONTH-$CURRENT_DATE ${CURRENT_HOUR}:$CURRENT_MINUTE": "2026-12-09 15:04",
		"$TM_LINE_NUMBER": "5",
		// A default stands in for a variable with nothing, a transform changes one.
		"${TM_CURRENT_WORD:fallback}":                 "fallback",
		"${TM_FILENAME/(.*)\\.go/${1:/upcase}.test/}": "MAIN.test",
		"$UUID": "00000000-0000-4000-8000-000000000000",
	} {
		src := snippets.Snippet{Body: body}.Source(v, snippets.Layout{})
		snip, err := editor.ParseSnippet(src)
		if err != nil {
			t.Fatalf("%q: MyGo cannot read %q: %v", body, src, err)
		}
		if got := snip.Text(); got != want {
			t.Errorf("%q gives %q, want %q", body, got, want)
		}
	}
	// A name that is no variable is a placeholder of that name.
	snip, err := editor.ParseSnippet(snippets.Snippet{Body: "$NOT_A_VARIABLE"}.Source(v, snippets.Layout{}))
	if err != nil || snip.Text() != "NOT_A_VARIABLE" {
		t.Fatalf("unknown variable: %v %v", snip, err)
	}
}

func TestWhatMyGoCannotDo(t *testing.T) {
	for body, want := range map[string]string{
		"${1|a,b,c|} $1":      "a a",         // a choice is its first option
		"${1:x${2:y}z}":       "xyz",         // nested placeholders are flat
		"${1:$TM_FILENAME}":   "main.go",     // a variable is a default's text
		"$1 and $1":           " and ",       // mirrors are kept
		"cost \\$5 \\} \\\\":  `cost $5 } \`, // escapes
		"line\nsecond\n\tend": "line\nsecond\n\tend",
	} {
		src := snippets.Snippet{Body: body}.Source(snippets.Vars{FilePath: "main.go", Now: time.Now()}, snippets.Layout{Tabs: true})
		snip, err := editor.ParseSnippet(src)
		if err != nil || snip.Text() != want {
			t.Errorf("%q gives %q (%v), want %q", body, snip.Text(), err, want)
		}
	}
}

func TestSnippetsAreIndentedWhereTheyGo(t *testing.T) {
	sn := snippets.Snippet{Body: "if x {\n\t$0\n}"}
	for _, c := range []struct {
		layout snippets.Layout
		want   string
	}{
		{snippets.Layout{LineIndent: "    ", TabSize: 2}, "if x {\n      \n    }"},
		{snippets.Layout{LineIndent: "\t", Tabs: true}, "if x {\n\t\t\n\t}"},
	} {
		snip, err := editor.ParseSnippet(sn.Source(snippets.Vars{}, c.layout))
		if err != nil || snip.Text() != c.want {
			t.Errorf("%+v gives %q (%v), want %q", c.layout, snip.Text(), err, c.want)
		}
	}
}

func TestLanguageIDs(t *testing.T) {
	for _, c := range []struct {
		scope, language string
		applies         bool
	}{
		{"typescriptreact", "tsx", true}, {"typescript", "tsx", false}, {"javascriptreact", "jsx", true},
		{"shellscript", "bash", true}, {"shellscript", "zsh", true}, {"sh", "bash", true}, {"shell", "zsh", true},
		{"terraform", "hcl", true}, {"properties", "ini", true}, {"markdown", "markdown", true}, {"plaintext", "plaintext", true},
		{"go", "go", true}, {"go", "rust", false}, {"tsx", "tsx", true}, {"proto3", "proto", true}, {"", "anything", true},
	} {
		sn := snippets.Snippet{}
		if c.scope != "" {
			sn.Languages = []string{c.scope}
		}
		if got := sn.AppliesTo(c.language); got != c.applies {
			t.Errorf("scope %q for %q: %v, want %v", c.scope, c.language, got, c.applies)
		}
	}
}

func TestTheTwoLevelsAreMerged(t *testing.T) {
	var got []string
	ui.NewTester(func() {
		st := store.Use()
		st.Local.Remove("trizano:snippets:v1")
		set := settings.Use()
		set.SetUserSnippets(`{"U": {"prefix": "same", "body": "user"}, "Other": {"prefix": "py", "scope": "python", "body": "x"}}`)
		sn := snippets.NewStoreFor(set, "ws", []snippets.Snippet{{Name: "W", Prefixes: []string{"same"}, Body: "workspace", Level: snippets.Workspace}})
		for _, s := range sn.For("ws", "go") {
			got = append(got, s.Name+":"+s.Body)
		}
		got = append(got, "|")
		for _, s := range sn.For("ws", "python") {
			got = append(got, s.Name)
		}
		got = append(got, "|")
		for _, s := range sn.For("elsewhere", "go") {
			got = append(got, s.Name)
		}
		// A saved change is there at once.
		set.SetUserSnippets("")
		for _, s := range sn.For("ws", "go") {
			got = append(got, s.Name)
		}
		st.Local.Remove("trizano:snippets:v1")
	}, 100, 100).Close()
	if want := "W:workspace U:user | W U Other | U W"; strings.Join(got, " ") != want {
		t.Fatalf("got %q, want %q", strings.Join(got, " "), want)
	}
}
