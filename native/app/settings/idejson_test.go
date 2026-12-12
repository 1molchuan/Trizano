package settings

// The IDE's settings.json (web/src/lib/ideSettings.ts): the document lists the
// settings under VS Code's names, applying it sets them, and what is not
// valid changes nothing.

import (
	"strconv"
	"strings"
	"testing"

	"github.com/1molchuan/trizano/native/app/store"
)

func TestIDEJSON(t *testing.T) {
	tt, set := open(store.NewMemory())
	defer tt.Close()
	doc := set.IDEJSON()
	if want := "{\n  \"workbench.activityBar.location\": \"top\",\n  \"workbench.sideBar.location\": \"left\","; !strings.HasPrefix(doc, want) {
		t.Fatalf("the document lists the keys in order, two spaces to a level:\n%s", doc)
	}
	if err := set.ApplyIDEJSON(`{"editor.tabSize": 4, "editor.wordWrap": "on", "my.key": {"a": [1, 2]}}`); err != nil {
		t.Fatal(err)
	}
	if set.EditorTabSize.Peek() != 4 || !set.CodeWrap.Peek() || !set.IDEStatusBarVisible.Peek() {
		t.Fatal("the keys given apply, the others are their defaults")
	}
	if got := set.IDEJSON(); !strings.Contains(got, `"my.key": {`) {
		t.Fatalf("an unknown key stays:\n%s", got)
	}
	for text, want := range map[string]string{
		`{"editor.tabSize": 17}`:            "editor.tabSize 必须为 1 到 16 之间的整数（第 1 行，第 2 列）",
		`{"editor.fontSize": 20}`:           "editor.fontSize 必须为 11 到 16 之间的整数（第 1 行，第 2 列）",
		`{"workbench.sideBar.location": 1}`: `workbench.sideBar.location 必须为 "left" / "right"（第 1 行，第 2 列）`,
		`{"ide.auxDefaultVisible": "yes"}`:  "ide.auxDefaultVisible 必须为布尔值（第 1 行，第 2 列）",
		`{"editor.wordWrap": "maybe"}`:      `editor.wordWrap 必须为 "off" / "on" / "bounded"（第 1 行，第 2 列）`,
		`[1]`:                               "settings.json 根节点必须是一个 JSON 对象（第 1 行，第 1 列）",
	} {
		if err := set.ApplyIDEJSON(text); err == nil || err.Error() != want {
			t.Fatalf("%s: %v, want %q", text, err, want)
		}
	}
	if set.EditorTabSize.Peek() != 4 {
		t.Fatal("a document that is not valid changes nothing")
	}
	if err := set.ApplyIDEJSON(`{"editor.tabSize": `); err == nil || !strings.Contains(err.Error(), "JSON 语法错误") {
		t.Fatalf("a syntax error: %v", err)
	}
}

// settings.json is read as VS Code's are: with comments, and a comma after the
// last member; a // in a string is no comment.
func TestIDEJSONIsJSONC(t *testing.T) {
	tt, set := open(store.NewMemory())
	defer tt.Close()
	doc := "{\n  // the width\n  \"editor.tabSize\": 4, /* and the font */\n  \"editor.fontFamily\": \"a // b /* c */\",\n  \"my.url\": \"http://x/\", // kept\n  \"my.list\": [1, 2,],\n}\n"
	if err := set.ApplyIDEJSON(doc); err != nil {
		t.Fatal(err)
	}
	if set.EditorTabSize.Peek() != 4 || set.CodeFontFamily.Peek() != "a // b /* c */" {
		t.Fatalf("applied %d %q", set.EditorTabSize.Peek(), set.CodeFontFamily.Peek())
	}
	// What is saved is shown as written, comments and all, until a setting changes.
	if got := set.IDEJSON(); got != doc {
		t.Fatalf("the document is\n%s", got)
	}
	set.EditorMinimap.Set(true)
	if got := set.IDEJSON(); strings.Contains(got, "the width") || !strings.Contains(got, `"editor.minimap.enabled": true`) || !strings.Contains(got, `"my.url": "http://x/"`) {
		t.Fatalf("after a setting changed:\n%s", got)
	}
}

func TestIDEJSONKeepsItsCommentsAcrossRestarts(t *testing.T) {
	st := store.NewMemory()
	tt, set := open(st)
	doc := "{ \"editor.tabSize\": 3 // three\n}"
	if err := set.ApplyIDEJSON(doc); err != nil {
		t.Fatal(err)
	}
	tt.Close()
	tt, set = open(st)
	defer tt.Close()
	if set.EditorTabSize.Peek() != 3 || set.IDEJSON() != doc {
		t.Fatalf("after reopening: %d\n%s", set.EditorTabSize.Peek(), set.IDEJSON())
	}
}

func TestIDEJSONErrorsSayWhereTheyAre(t *testing.T) {
	tt, set := open(store.NewMemory())
	defer tt.Close()
	for text, want := range map[string]string{
		"{\n  \"editor.tabSize\": 4,\n  \"editor.fontSize\" 13\n}": "JSON 语法错误（第 3 行，第 21 列）：invalid character '1' after object key",
		"{\n  // comment\n  \"editor.tabSize\": 17\n}":             "editor.tabSize 必须为 1 到 16 之间的整数（第 3 行，第 3 列）",
		"{\n  /* comment */ \"ide.auxDefaultVisible\": 1\n}":       "ide.auxDefaultVisible 必须为布尔值（第 2 行，第 17 列）",
		"{\n  \"中文\": 1, \"editor.tabSize\": 0\n}":                 "editor.tabSize 必须为 1 到 16 之间的整数（第 2 行，第 12 列）",
		"{\n  \"editor.tabSize\": 4\n  /* never closed\n}":         "JSON 语法错误（第 3 行，第 3 列）：块注释没有结束",
		"// only a comment\n[1]":                                   "settings.json 根节点必须是一个 JSON 对象（第 2 行，第 1 列）",
		"{\n  \"editor.tabSize\": 4\n}\n  ]":                       "JSON 语法错误（第 4 行，第 3 列）：invalid character ']' looking for beginning of value",
	} {
		if err := set.ApplyIDEJSON(text); err == nil || err.Error() != want {
			t.Errorf("%q: %v\nwant %s", text, err, want)
		}
	}
}

// The indentation width is a number from 1 to 16: the 2, 4 and 8 the web
// offered are read as they were.
func TestEditorTabSizeIsOneToSixteen(t *testing.T) {
	for _, w := range []int{2, 4, 8} {
		st := store.NewMemory()
		st.Local.Set(storageKey, `{"editorTabSize":`+strconv.Itoa(w)+`}`)
		tt, set := open(st)
		if set.EditorTabSize.Peek() != w {
			t.Errorf("a stored %d reads %d", w, set.EditorTabSize.Peek())
		}
		tt.Close()
	}
	tt, set := open(store.NewMemory())
	defer tt.Close()
	for _, w := range []int{1, 16} {
		if err := set.ApplyIDEJSON(`{"editor.tabSize": ` + strconv.Itoa(w) + `}`); err != nil || set.EditorTabSize.Peek() != w {
			t.Errorf("%d: %v, %d", w, err, set.EditorTabSize.Peek())
		}
	}
	for _, w := range []int{0, 17} {
		if err := set.ApplyIDEJSON(`{"editor.tabSize": ` + strconv.Itoa(w) + `}`); err == nil || set.EditorTabSize.Peek() != 16 {
			t.Errorf("%d: %v, %d", w, err, set.EditorTabSize.Peek())
		}
	}
}

func TestIDEJSONCodeColors(t *testing.T) {
	tt, set := open(store.NewMemory())
	defer tt.Close()
	if err := set.ApplyIDEJSON(`{
   "editor.tabSize": 4,
   "editor.tokenColorCustomizations": {
     "comments":"#abc", "[soft]":{"comments":{"foreground":"#123456","fontStyle":"bold italic"}},
     "textMateRules":[]
   },
   "workbench.colorCustomizations":{"editor.background":"#112233"},
   "other":9007199254740993
 }`); err != nil {
		t.Fatal(err)
	}
	set.SetColor(SchemeKey, "soft")
	set.SetColor("comments", "#abcdef")
	c := set.CodeColors()
	if got := c.Rules["comments"]; got.Foreground != "#abcdef" || !got.Bold || !got.Italic || !strings.Contains(c.Notice, "textMateRules") {
		t.Fatal(c)
	}
	set.SetColor("comments", "")
	if set.CodeColors().Rules["comments"].Foreground != "#abc" || !strings.Contains(set.IDEJSON(), "9007199254740993") {
		t.Fatal(set.IDEJSON())
	}
	if err := set.ApplyIDEJSON(`{"editor.tabSize":2,"workbench.colorCustomizations":{"editor.background":"oops"}}`); err == nil || set.EditorTabSize.Peek() != 4 {
		t.Fatal("invalid color applied a partial document")
	}
}
