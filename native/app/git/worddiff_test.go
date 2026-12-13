package git

import (
	"strings"
	"testing"
)

func slice(text string, ranges []CharRange) []string {
	out := make([]string, len(ranges))
	for i, r := range ranges {
		out[i] = text[r.Start:r.End]
	}
	return out
}

func TestDiffLineWords(t *testing.T) {
	t.Run("highlights only the changed identifier on a line", func(t *testing.T) {
		oldText, newText := "const totalCount = computeTotal(items);", "const itemCount = computeTotal(items);"
		o, n := DiffLineWords(oldText, newText)
		same(t, slice(oldText, o), []string{"totalCount"})
		same(t, slice(newText, n), []string{"itemCount"})
	})

	t.Run("handles mixed CJK and English text per character and identifier", func(t *testing.T) {
		oldText, newText := `return "显示旧的 worktree 变更，共 3 项";`, `return "显示新的 worktree 差异，共 12 项";`
		o, n := DiffLineWords(oldText, newText)
		same(t, slice(oldText, o), []string{"旧", "变更", "3"})
		same(t, slice(newText, n), []string{"新", "差异", "12"})
	})

	t.Run("suppresses word diff when two paired lines have low similarity", func(t *testing.T) {
		o, n := DiffLineWords("    const user = await fetchAccount(id);", `    return renderError("not found", 404);`)
		if len(o) != 0 || len(n) != 0 {
			t.Fatalf("marked %v and %v", o, n)
		}
	})
}

func TestHunkWordDiffsAndTokenOverlay(t *testing.T) {
	t.Run("splits tokens across changed ranges while keeping syntax styles", func(t *testing.T) {
		// The tokens are as a highlighter cuts the line; the page's test has Shiki cut it.
		oldText, newText := `const label = "打开旧视图";`, `const label = "打开新视图";`
		_, ranges := DiffLineWords(oldText, newText)
		style := "--shiki-light:#032f62;--shiki-dark:#9ecbff"
		tokens := []Token{{"const", "--shiki-light:#d73a49"}, {" label = ", "--shiki-light:#24292e"}, {`"打开新视图"`, style}, {";", "--shiki-light:#24292e"}}
		spans := OverlayRanges(tokens, ranges)

		var joined strings.Builder
		var changed []DiffSpan
		for _, s := range spans {
			joined.WriteString(s.Text)
			if s.Changed {
				changed = append(changed, s)
			}
		}
		same(t, joined.String(), newText)
		same(t, changed, []DiffSpan{{"新", style, true}})
	})

	t.Run("splits ranges spanning multiple tokens and pairs runs in hunks", func(t *testing.T) {
		tokens := []Token{{"foo", "--shiki-light:#111"}, {".", "--shiki-light:#222"}, {"bar", "--shiki-light:#333"}}
		same(t, OverlayRanges(tokens, []CharRange{{1, 5}}), []DiffSpan{
			{"f", "--shiki-light:#111", false},
			{"oo", "--shiki-light:#111", true},
			{".", "--shiki-light:#222", true},
			{"b", "--shiki-light:#333", true},
			{"ar", "--shiki-light:#333", false},
		})

		f := ParsePatch(text(
			"diff --git a/a.ts b/a.ts",
			"--- a/a.ts",
			"+++ b/a.ts",
			"@@ -1,3 +1,4 @@",
			" keep",
			"-const a = oldName;",
			"+const a = newName;",
			"+const extra = 1;",
		))[0]
		diffs := HunkWordDiffs(f.Hunks)
		lines := f.Hunks[0].Lines
		ctx, del, add, extra := lines[0], lines[1], lines[2], lines[3]
		if _, ok := diffs[ctx]; ok {
			t.Fatal("a context line has a word diff")
		}
		if _, ok := diffs[extra]; ok {
			t.Fatal("an unpaired addition has a word diff")
		}
		same(t, slice(del.Text, diffs[del]), []string{"oldName"})
		same(t, slice(add.Text, diffs[add]), []string{"newName"})
	})
}
