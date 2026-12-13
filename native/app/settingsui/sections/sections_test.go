package sections

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/1molchuan/trizano/native/app/settings"
)

// kebab is the row id of a device setting's field: IDEActivityBarLocation
// is ide-activity-bar-location, as the web's kebab of ideActivityBarLocation.
func kebab(field string) string {
	words := regexp.MustCompile(`[A-Z]+[a-z]*`).FindAllString(regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`).ReplaceAllString(field, "$1 $2"), -1)
	var out []string
	for _, w := range words {
		out = append(out, strings.ToLower(strings.TrimSpace(w)))
	}
	return strings.Join(out, "-")
}

func TestEveryDeviceSettingHasARow(t *testing.T) {
	ids := map[string]bool{}
	for _, e := range Entries {
		ids[e.ID] = true
	}
	ty := reflect.TypeFor[settings.Settings]()
	n := 0
	for i := range ty.NumField() {
		f := ty.Field(i)
		if !f.IsExported() || !strings.HasPrefix(f.Type.String(), "*settings.Setting[") {
			continue
		}
		n++
		if !ids[kebab(f.Name)] {
			t.Errorf("no row %q for %s", kebab(f.Name), f.Name)
		}
	}
	// The web's 43, and the editor's blame and change marks, what closing
	// an unsaved tab does, the language services, whether saving formats
	// the file, whether deleting a file asks, the longest side of an image
	// looked at large, the user's shortcuts, whether the completions offer
	// snippets, the parameter and the inlay hints and the Vim mode, the nine of how the
	// editor shows its text and takes a new file, and the two of what saving
	// does to the file, which it has not, whether a terminal's tab shows the
	// title its program sets, how wide a Markdown preview is, line height and
	// bracket colors.
	if n != 70 {
		t.Errorf("%d device settings, want 70", n)
	}
}

func TestEntriesHaveUniqueIDsOnKnownPagesAndEveryPageHasOne(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range Entries {
		if seen[e.ID] {
			t.Errorf("id %q twice", e.ID)
		}
		seen[e.ID] = true
		if _, ok := Of(e.Section); !ok {
			t.Errorf("%q on unknown page %q", e.ID, e.Section)
		}
	}
	for _, s := range All {
		if !slices.ContainsFunc(Entries, func(e Entry) bool { return e.Section == s.ID }) {
			t.Errorf("page %q has no entry", s.ID)
		}
	}
}

func TestSearchMatchesTitlesPagesAndKeywordsIgnoringCase(t *testing.T) {
	ids := func(q string) (out []string) {
		for _, e := range Search(q) {
			out = append(out, e.ID)
		}
		return out
	}
	if got := ids("字号"); !slices.Equal(got, []string{"ui-font-size", "code-font-size", "terminal-font-size"}) {
		t.Errorf("字号: %q", got)
	}
	if !slices.ContainsFunc(Search("终端"), func(e Entry) bool { return e.Section == "terminal" }) {
		t.Error("终端 finds no row of the terminal page")
	}
	if got := ids("VS CODE"); !slices.Equal(got, []string{"editor"}) {
		t.Errorf("VS CODE: %q", got)
	}
	if got := ids("没有这一项"); got != nil {
		t.Errorf("没有这一项: %q", got)
	}
}

func TestOldAgentsAndNewSessionPagesAreTheMachinesPage(t *testing.T) {
	for _, id := range []string{"agents", "new-session"} {
		if sec, ok := Of(id); !ok || sec.ID != "machines" || sec.Title != "机器与智能体" {
			t.Errorf("%s is %+v", id, sec)
		}
		if slices.ContainsFunc(All, func(s Section) bool { return s.ID == id }) {
			t.Errorf("the navigation lists the %s page", id)
		}
	}
	if slices.ContainsFunc(Groups, func(g Group) bool { return g.Title == "智能体" }) {
		t.Error("the navigation has a group of the agents, which holds nothing")
	}
	// The row of a new session's defaults is on the machines' page.
	if i := slices.IndexFunc(Entries, func(e Entry) bool { return e.ID == "new-session" }); i < 0 || Entries[i].Section != "machines" {
		t.Error("the new session's defaults are not a row of the machines' page")
	}
}
