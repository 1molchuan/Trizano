package ide

// The content search beyond what TestSearch covers (window_test.go):
//
//  1. Matches show as the node sends them, with a mark in the box that stops
//     the search, which keeps what was found; a search that hit its limit says
//     so under the results (TestSearchStreamsAndStops).
//  2. A result selects the text matched, also in a line the node cut
//     (TestSearchResultSelectsTheMatch).
//  3. Files with unsaved edits are searched in the buffer, in place of what
//     the node found in them (TestSearchFindsUnsavedText, TestLocalMatches).
//  4. The query and its options are kept for the workspace and come back
//     without searching (TestSearchIsRemembered).
//  5. A node without the stream answers the search the old way, quietly
//     (TestSearchOnAnOldNode).

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// forgetSearch clears what the workspace's search remembers, for the test and
// those after it.
func forgetSearch(t *testing.T, r *rig) {
	t.Helper()
	r.st.Local.Remove(searchStorageKey(trizanoWs))
	t.Cleanup(func() { r.st.Local.Remove(searchStorageKey(trizanoWs)) })
}

// search types the query and waits for the debounce to pass.
func (r *rig) search(query string) {
	r.click("搜索")
	r.click("搜索内容")
	r.type_(query)
	time.Sleep(searchDebounce + 100*time.Millisecond)
	r.settle()
}

func TestSearchStreamsAndStops(t *testing.T) {
	var pace *fixture.SearchPace
	r := newRig(t, 1200, 800, func(act state.Actions) state.Actions {
		act = fixture.Async(act)
		pace = fixture.PaceSearch(act)
		return act
	})
	forgetSearch(t, r)
	pace.Truncated = true
	r.openProject()
	r.search("package")
	r.until("the first file", func() bool { return r.tt.HasText("1 个文件中找到") })
	if !r.exists("停止搜索") {
		t.Fatal("no mark of the search going on")
	}
	r.has("结果太多", false)
	pace.Next()
	r.until("the second file", func() bool { return r.tt.HasText("2 个文件中找到") })
	// Giving up keeps what came and tells the node.
	r.click("停止搜索")
	r.until("the node told", func() bool { return pace.Stopped() == 1 })
	r.has("2 个文件中找到", true)
	r.has("（已停止）", true)
	if r.exists("停止搜索") {
		t.Fatal("the mark stays after the stop")
	}

	// A search left to end says it hit its limit.
	r.click("搜索内容")
	r.key(ui.KeyEnter)
	r.until("the first file again", func() bool { return r.tt.HasText("1 个文件中找到") })
	for range 5 {
		pace.Next()
	}
	r.until("the limit's notice", func() bool { return r.tt.HasText("结果太多，只显示前 20000 条，缩小范围再试") })
	if r.exists("停止搜索") {
		t.Fatal("the mark stays after the search ended")
	}
	if got := pace.Asked()[0]; got.GetMaxMatches() != 20_000 || got.GetQuery() != "package" || got.GetWorkspace() != "workspaces/trizano" {
		t.Fatalf("asked %v", got)
	}
}

func TestSearchResultSelectsTheMatch(t *testing.T) {
	r := newRig(t, 1200, 800)
	forgetSearch(t, r)
	r.openProject()
	r.showFile("src/main.go")
	text, _ := r.pool().Text(trizanoWs, "src/main.go")
	// The first line with the word, after multibyte characters on it.
	lineNo, col, line := 0, 0, ""
	for i, l := range strings.Split(text, "\n") {
		if c := strings.Index(l, "Trizano"); c >= 0 {
			lineNo, col, line = i+1, c, l
			break
		}
	}
	if lineNo == 0 || len(line[:col]) == len([]rune(line[:col])) {
		t.Fatalf("no line to look for in %q", text)
	}
	r.search("Trizano")
	r.click("src/main.go:" + strconv.Itoa(lineNo))
	f := r.ps.Files(trizanoWs)
	if f.Active != "src/main.go" || f.Line != lineNo || f.Col != col || f.EndCol != col+len("Trizano") {
		t.Fatalf("shown %+v, want line %d, bytes %d to %d", f, lineNo, col, col+len("Trizano"))
	}
	r.until("the caret at the end of the match", func() bool {
		st := r.active.Status.Get()
		return st != nil && st.Line == lineNo && st.Column == len(utf16.Encode([]rune(line[:col+len("Trizano")])))+1
	})
	if !r.exists("添加到对话") {
		t.Fatal("nothing is selected")
	}
}

func TestSearchFindsUnsavedText(t *testing.T) {
	r := newRig(t, 1200, 800)
	forgetSearch(t, r)
	r.openProject()
	r.showFile("src/main.go")
	r.focusEditor("src/main.go")
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_("zzz unsavedword zzz")
	if !r.pool().Dirty(trizanoWs, "src/main.go") {
		t.Fatal("the edit is not unsaved")
	}
	// What the buffer holds is found though the disk has none of it.
	r.search("unsavedword")
	r.has("1 个文件中找到 1 个结果", true)
	r.has("main.go", true)
	// What only the disk has is not found in that file.
	r.click("搜索内容")
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_("greeting")
	time.Sleep(searchDebounce + 100*time.Millisecond)
	r.settle()
	r.has("没有找到匹配结果", true)
}

func TestLocalMatches(t *testing.T) {
	texts := map[string]string{
		"a/one.go":   "Feature\nfeatures\nFeature_x\nxFeature y\r\nFeature",
		"a/two.txt":  "Feature",
		"b/three.go": "FEATURE",
	}
	paths := func(a searchAsk) (out []string) {
		groups, err := localMatches(texts, a)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range groups {
			out = append(out, g.GetPath()+":"+string(rune('0'+hits(g))))
		}
		return out
	}
	for _, c := range []struct {
		name string
		ask  searchAsk
		want string
	}{
		{"literal, any case", searchAsk{query: "feature"}, "a/one.go:5 a/two.txt:1 b/three.go:1"},
		{"case", searchAsk{query: "Feature", caseOn: true}, "a/one.go:4 a/two.txt:1"},
		{"whole word", searchAsk{query: "Feature", caseOn: true, wordOn: true}, "a/one.go:2 a/two.txt:1"},
		{"regex", searchAsk{query: `^F\w+$`, regexOn: true, caseOn: true}, "a/one.go:3 a/two.txt:1 b/three.go:1"},
		{"included", searchAsk{query: "feature", include: "*.go"}, "a/one.go:5 b/three.go:1"},
		{"excluded", searchAsk{query: "feature", exclude: "a/**, *.txt"}, "b/three.go:1"},
	} {
		if got := strings.Join(paths(c.ask), " "); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if _, err := localMatches(texts, searchAsk{query: "(", regexOn: true}); err == nil {
		t.Error("a bad pattern is searched")
	}
}

// field is what the text field of a name holds.
func (r *rig) field(name string) string {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Role == ui.RoleTextField && a.Name == name && a.Bounds.W > 0 {
			return a.Value
		}
	}
	r.t.Fatalf("no field %q; texts %q", name, r.tt.Texts())
	return ""
}

func TestSearchIsRemembered(t *testing.T) {
	r := newRig(t, 1200, 800)
	forgetSearch(t, r)
	r.openProject()
	r.search("feature")
	r.click("区分大小写")
	r.click("包含和排除的文件")
	r.clickRole(ui.RoleTextField, "包含的文件")
	r.type_("*.go")
	r.has("个文件中找到", true)

	// The window opened again has them, and has not searched.
	again := newRig(t, 1200, 800)
	again.openProject()
	again.click("搜索")
	if got := again.field("搜索内容"); got != "feature" {
		t.Fatalf("the query %q", got)
	}
	if got := again.field("包含的文件"); got != "*.go" || !again.element("区分大小写").Checked || again.element("全字匹配").Checked {
		t.Fatalf("the options: include %q, case %v", got, again.element("区分大小写").Checked)
	}
	again.has("个文件中找到", false)
	again.has("正在搜索…", false)
	again.has("没有找到匹配结果", false)
	// Enter searches.
	again.click("搜索内容")
	again.key(ui.KeyEnter)
	again.has("个文件中找到", true)
	// Cleared, the query is not kept, the options are.
	again.click("清除搜索结果")
	if raw, _ := again.st.Local.Get(searchStorageKey(trizanoWs)); strings.Contains(raw, "feature") || !strings.Contains(raw, "case") {
		t.Fatalf("kept %s", raw)
	}
}

func TestSearchOnAnOldNode(t *testing.T) {
	r := newRig(t, 1200, 800, func(act state.Actions) state.Actions { return fixture.OldSearch(act) })
	forgetSearch(t, r)
	r.openProject()
	r.search("Feature")
	r.has("个文件中找到", true)
	r.has("feature.go", true)
	// Not a word of it to the person searching.
	for _, text := range []string{"版本过旧", "Unimplemented", "unknown method", "结果太多"} {
		r.has(text, false)
	}
}
