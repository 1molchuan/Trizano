package settings

// The IDE's settings.json (web/src/lib/ideSettings.ts): the document lists the
// settings under VS Code's names, applying it sets them, and what is not
// valid changes nothing.

import (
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
		`{"editor.tabSize": 3}`:             "editor.tabSize 必须为 2 / 4 / 8",
		`{"editor.fontSize": 20}`:           "editor.fontSize 必须为 11 到 16 之间的整数",
		`{"workbench.sideBar.location": 1}`: `workbench.sideBar.location 必须为 "left" / "right"`,
		`{"ide.auxDefaultVisible": "yes"}`:  "ide.auxDefaultVisible 必须为布尔值",
		`{"editor.wordWrap": "maybe"}`:      `editor.wordWrap 必须为 "off" / "on"`,
		`[1]`:                               "settings.json 根节点必须是一个 JSON 对象",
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
