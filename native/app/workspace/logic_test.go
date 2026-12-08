package workspace

// The cases of web/src/lib/paths.test.ts, fuzzy.test.ts and
// components/workspaceBrowser.test.ts, one test each.

import (
	"slices"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestIsWithinTakesTheDirectoryAndWhatLiesInsideIt(t *testing.T) {
	for _, c := range [][2]string{{"/home/me", "/home/me"}, {"/home/me/app", "/home/me"}, {"/home/me/app", "/"}, {"C:/Users", "C:/"}} {
		if !isWithin(c[0], c[1]) {
			t.Errorf("isWithin(%q, %q) = false", c[0], c[1])
		}
	}
}

func TestIsWithinDoesNotTakeASiblingWithTheSameLetters(t *testing.T) {
	for _, c := range [][2]string{{"/home/meadow", "/home/me"}, {"/home", "/home/me"}, {"D:/Users", "C:/"}} {
		if isWithin(c[0], c[1]) {
			t.Errorf("isWithin(%q, %q) = true", c[0], c[1])
		}
	}
}

func TestPathCrumbs(t *testing.T) {
	for _, c := range []struct {
		path    string
		windows bool
		want    []Crumb
	}{
		{"/", false, []Crumb{{"/", "/"}}},
		{"/home/me", false, []Crumb{{"/", "/"}, {"home", "/home"}, {"me", "/home/me"}}},
		{"/", true, []Crumb{{"此电脑", "/"}}},
		{"C:/", true, []Crumb{{"此电脑", "/"}, {"C:", "C:/"}}},
		{"C:/Users/me", true, []Crumb{{"此电脑", "/"}, {"C:", "C:/"}, {"Users", "C:/Users"}, {"me", "C:/Users/me"}}},
		// A network share is taken as a drive.
		{"//nas/projects/app", true, []Crumb{{"此电脑", "/"}, {"//nas/projects", "//nas/projects/"}, {"app", "//nas/projects/app"}}},
	} {
		if got := pathCrumbs(c.path, c.windows); !slices.Equal(got, c.want) {
			t.Errorf("pathCrumbs(%q, %v) = %v, want %v", c.path, c.windows, got, c.want)
		}
	}
}

func TestFuzzyMatchesASubsequenceIgnoringCaseAndSpaces(t *testing.T) {
	for _, c := range []struct {
		query, text string
		want        []int
	}{{"ABC", "a-b-c", []int{0, 2, 4}}, {"终端 字号", "终端 · 字号", []int{0, 1, 5, 6}}} {
		if m, ok := fuzzyMatch(c.query, c.text); !ok || !slices.Equal(m.positions, c.want) {
			t.Errorf("fuzzyMatch(%q, %q) = %v %v, want %v", c.query, c.text, m, ok, c.want)
		}
	}
	if _, ok := fuzzyMatch("acb", "abc"); ok {
		t.Error("acb matched abc")
	}
}

func TestFuzzyMatchesEverythingWithAnEmptyQuery(t *testing.T) {
	if m, ok := fuzzyMatch("", "x"); !ok || m.score != 0 || len(m.positions) != 0 {
		t.Errorf("fuzzyMatch(\"\", x) = %v %v", m, ok)
	}
}

func TestFuzzyPrefersRunsWordStartsAndTheFileName(t *testing.T) {
	score := func(q, text string) int { m, _ := fuzzyMatch(q, text); return m.score }
	if score("main", "src/main.go") <= score("main", "m/a/i/n.go") {
		t.Error("a run does not beat scattered letters")
	}
	if score("fb", "fooBar") <= score("fb", "fobar") {
		t.Error("a word start does not beat the middle of a word")
	}
	if m, _ := fuzzyMatch("main", "main/src/main.go"); !slices.Equal(m.positions, []int{9, 10, 11, 12}) {
		t.Errorf("positions %v", m.positions)
	}
}

func dir(path string) *nodev1.DirectoryEntry {
	name := path
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' && i < len(path)-1 {
			name = path[i+1:]
			break
		}
	}
	if len(name) > 1 && name[len(name)-1] == '/' {
		name = name[:len(name)-1]
	}
	return &nodev1.DirectoryEntry{Name: name, Directory: true, Path: path}
}

func TestVisitAddsEachNewPathAndDropsTheOnesAhead(t *testing.T) {
	h := visit(visit(visit(noHistory, "/home/me"), "/home/me/a"), "/home/me/a/b")
	if !slices.Equal(h.paths, []string{"/home/me", "/home/me/a", "/home/me/a/b"}) || h.at != 2 {
		t.Fatalf("history %v", h)
	}
	// Back twice, then somewhere else: the paths ahead are gone.
	h.at = 0
	if h = visit(h, "/srv"); !slices.Equal(h.paths, []string{"/home/me", "/srv"}) || h.at != 1 {
		t.Errorf("history %v", h)
	}
}

func TestVisitDoesNotAddThePathItIsAtAgain(t *testing.T) {
	h := visit(noHistory, "/home/me")
	if got := visit(h, "/home/me"); !slices.Equal(got.paths, h.paths) || got.at != h.at {
		t.Errorf("history %v", got)
	}
}

func TestEntryTowardFindsTheEntryLeadingToTheDirectoryBrowsedBefore(t *testing.T) {
	notes := dir("/home/me/notes.txt")
	notes.Directory = false
	entries := []*nodev1.DirectoryEntry{dir("/home/me/a"), dir("/home/me/apps"), notes}
	if got := entryToward(entries, "/home/me/apps"); got.GetPath() != "/home/me/apps" {
		t.Errorf("got %v", got)
	}
	if got := entryToward(entries, "/home/me/apps/web/src"); got.GetPath() != "/home/me/apps" {
		t.Errorf("got %v", got)
	}
}

func TestEntryTowardFindsNoneAfterGoingDownOrSideways(t *testing.T) {
	entries := []*nodev1.DirectoryEntry{dir("/home/me/a"), dir("/home/me/apps")}
	for _, from := range []string{"/home/me", "/home/you/apps"} {
		if got := entryToward(entries, from); got != nil {
			t.Errorf("from %s: got %v", from, got)
		}
	}
}

func TestEntryTowardFindsTheDriveAboveTheDrivesRootOnWindows(t *testing.T) {
	drives := []*nodev1.DirectoryEntry{dir("C:/"), dir("D:/")}
	if got := entryToward(drives, "C:/"); got.GetPath() != "C:/" {
		t.Errorf("got %v", got)
	}
	if got := entryToward(drives, "D:/work"); got.GetPath() != "D:/" {
		t.Errorf("got %v", got)
	}
}

func names(r []ranked) []string {
	var out []string
	for _, x := range r {
		out = append(out, x.entry.GetName())
	}
	return out
}

func sample(names ...string) []*nodev1.DirectoryEntry {
	var out []*nodev1.DirectoryEntry
	for _, n := range names {
		out = append(out, dir("/p/"+n))
	}
	return out
}

func TestRankListsOnlyDirectoriesByNameIgnoringCaseWithNumbersInOrder(t *testing.T) {
	file := dir("/p/a.txt")
	file.Directory = false
	entries := append(sample("beta", "Alpha", "file10", "file2", "my-alpha", ".agents", "zap-a"), file)
	want := []string{".agents", "Alpha", "beta", "file2", "file10", "my-alpha", "zap-a"}
	if got := names(rankDirectories(entries, "")); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestRankPutsNamesThatStartWithTheQueryFirstThenThoseWithAWordThatDoes(t *testing.T) {
	entries := sample("beta", "Alpha", "file10", "file2", "my-alpha", ".agents", "zap-a")
	if got, want := names(rankDirectories(entries, "a")), []string{".agents", "Alpha", "my-alpha", "zap-a", "beta"}; !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if got := names(rankDirectories(entries, ".a")); got[0] != ".agents" {
		t.Errorf("got %v", got)
	}
	if got, want := names(rankDirectories(sample("ideas", "myIdeas", "id"), "id")), []string{"id", "ideas", "myIdeas"}; !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestRankMarksWherePrefixMatchedNotWhereFuzzyWould(t *testing.T) {
	for _, c := range []struct {
		name, query string
		want        []int
	}{{"alpha-beta", "a", []int{0}}, {".agents", "ag", []int{1, 2}}, {"my-alpha", "a", []int{3}}} {
		if got := rankDirectories(sample(c.name), c.query)[0].positions; !slices.Equal(got, c.want) {
			t.Errorf("%s by %s: %v, want %v", c.name, c.query, got, c.want)
		}
	}
}

func TestRankOrdersTheRestByFuzzyScoreAndLeavesOutWhatDoesNotMatch(t *testing.T) {
	// "web-ui" matches at the starts of its words, "swung" in the middle; "server" has no "w".
	if got, want := names(rankDirectories(sample("swung", "web-ui", "server"), "wu")), []string{"web-ui", "swung"}; !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestTypeAheadFindsWhatIsTypedInQuickSuccession(t *testing.T) {
	list := []string{"alpha", "apps", "beta", "build", "Bin"}
	i, st := typeAhead(list, 0, nil, "b", 0)
	if i != 2 {
		t.Fatalf("index %d", i)
	}
	if i, _ = typeAhead(list, i, &st, "u", 300*time.Millisecond); i != 3 {
		t.Errorf("index %d", i)
	}
}

func TestTypeAheadGoesFromNameToNameOnTheSameLetterAgainAndAgain(t *testing.T) {
	list := []string{"alpha", "apps", "beta", "build", "Bin"}
	i, st := -1, (*typedNames)(nil)
	for n, want := range []int{2, 3, 4, 2} {
		key := "b"
		if n == 2 {
			key = "B"
		}
		var moveDown typedNames
		i, moveDown = typeAhead(list, i, st, key, time.Duration(n)*100*time.Millisecond)
		st = &moveDown
		if i != want {
			t.Errorf("step %d: index %d, want %d", n, i, want)
		}
	}
}

func TestTypeAheadStartsAfreshAfterAPause(t *testing.T) {
	list := []string{"alpha", "apps", "beta", "build", "Bin"}
	i, st := typeAhead(list, 0, nil, "b", 0)
	i, st = typeAhead(list, i, &st, "a", 5*time.Second)
	if st.typed != "a" || i != 0 {
		t.Errorf("typed %q, index %d", st.typed, i)
	}
}

func TestTypeAheadKeepsTheHighlightWhenNothingMatches(t *testing.T) {
	if i, _ := typeAhead([]string{"alpha", "apps", "beta", "build", "Bin"}, 3, nil, "z", 0); i != 3 {
		t.Errorf("index %d", i)
	}
}

func TestBrowserKey(t *testing.T) {
	act := func(key string, place keyPlace, query string, mods ...string) action {
		e := keyPress{key: key}
		for _, m := range mods {
			switch m {
			case "mod":
				e.mod, e.ctrl = true, true
			case "ctrl":
				e.ctrl = true
			case "meta":
				e.meta = true
			case "alt":
				e.alt = true
			}
		}
		return browserKey(e, place, query)
	}
	// Goes goUp and down from the list.
	for _, k := range []string{`\`, "ArrowLeft", "Backspace"} {
		if got := act(k, inList, ""); got != goUp {
			t.Errorf("%s in the list: %v", k, got)
		}
	}
	for _, k := range []string{"/", "ArrowRight", "Enter"} {
		if got := act(k, inList, ""); got != goIn {
			t.Errorf("%s in the list: %v", k, got)
		}
	}
	for k, want := range map[string]action{"ArrowDown": moveDown, "Home": moveFirst, "g": typeName, "é": typeName, " ": noAction, "Escape": noAction} {
		if got := act(k, inList, ""); got != want {
			t.Errorf("%s in the list: %v, want %v", k, got, want)
		}
	}
	// Leaves Enter to a focused button.
	if act("Enter", onButton, "") != noAction || act(`\`, onButton, "") != goUp {
		t.Error("button keys")
	}
	// Keeps the filter's editing keys while it has text.
	for _, c := range []struct {
		key, query string
		want       action
	}{
		{`\`, "ab", goUp}, {"/", "ab", goIn}, {"Enter", "ab", goIn}, {"ArrowUp", "ab", moveUp}, {"ArrowLeft", "ab", noAction},
		{"ArrowLeft", "", goUp}, {"ArrowRight", "", goIn}, {"Backspace", "", noAction}, {"g", "", noAction}, {"Escape", "ab", clearFilter}, {"Escape", "", noAction},
	} {
		if got := act(c.key, inFilter, c.query); got != c.want {
			t.Errorf("%s in the filter with %q: %v, want %v", c.key, c.query, got, c.want)
		}
	}
	// Other text boxes keep their keys but for mod+Enter and mod+L.
	if act("Enter", inText, "") != noAction || act("ArrowLeft", inText, "") != noAction || act("Enter", inText, "", "mod") != useDir || act("l", inText, "", "mod") != editPath {
		t.Error("text box keys")
	}
	// Other shortcuts are not ours, but AltGr's backslash is.
	if act("ArrowDown", inList, "", "meta") != noAction || act("ArrowDown", inList, "", "ctrl") != noAction || act(`\`, inList, "", "ctrl", "alt") != goUp {
		t.Error("modified keys")
	}
	if act("Enter", inList, "", "mod") != useDir {
		t.Error("mod+Enter does not useDir the directory")
	}
}
