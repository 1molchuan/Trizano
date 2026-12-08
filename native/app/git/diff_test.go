package git

import (
	"reflect"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// text joins lines the way a patch is written, ending in a newline.
func text(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

const (
	kAdd = KindAdd
	kDel = KindDel
	kCtx = KindCtx
)

func ln(kind LineKind, old, new int, text string) DiffLine {
	return DiffLine{Kind: kind, Old: old, New: new, Text: text}
}

func values(lines []*DiffLine) []DiffLine {
	out := make([]DiffLine, len(lines))
	for i, l := range lines {
		out[i] = *l
	}
	return out
}

func headers(hunks []*DiffHunk) []string {
	out := make([]string, len(hunks))
	for i, h := range hunks {
		out[i] = h.Header
	}
	return out
}

type fileSummary struct {
	Path, FromPath string
	Change         Change
	Binary         bool
	Adds, Dels     int
}

func summary(f *DiffFile) fileSummary {
	return fileSummary{f.Path, f.FromPath, f.Change, f.Binary, f.Adds, f.Dels}
}

func same[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

var modified = text(
	"diff --git a/src/main.go b/src/main.go",
	"index 3b18e51..a2f9c3d 100644",
	"--- a/src/main.go",
	"+++ b/src/main.go",
	"@@ -1,4 +1,5 @@ package main",
	" package main",
	"",
	`-import "fmt"`,
	"+import (",
	"+\t\"fmt\"",
	"+)",
	"",
	"@@ -10,3 +11,2 @@ func main() {",
	" \ta()",
	"--- x",
	" \tb()",
)

func TestParsePatch(t *testing.T) {
	t.Run("reads a modified file's hunks with line numbers", func(t *testing.T) {
		f := ParsePatch(modified)[0]
		same(t, summary(f), fileSummary{Path: "src/main.go", Change: ChangeModified, Adds: 3, Dels: 2})
		same(t, headers(f.Hunks), []string{"@@ -1,4 +1,5 @@ package main", "@@ -10,3 +11,2 @@ func main() {"})
		same(t, values(f.Hunks[0].Lines[1:4]), []DiffLine{
			ln(kCtx, 2, 2, ""),
			ln(kDel, 3, 0, `import "fmt"`),
			ln(kAdd, 0, 3, "import ("),
		})
	})

	t.Run("counts lines off the header, so a deleted '-- x' line stays a line", func(t *testing.T) {
		files := ParsePatch(modified)
		same(t, len(files), 1)
		same(t, values(files[0].Hunks[1].Lines), []DiffLine{
			ln(kCtx, 10, 11, "\ta()"),
			ln(kDel, 11, 0, "-- x"),
			ln(kCtx, 12, 12, "\tb()"),
		})
	})

	t.Run("reads added, deleted, renamed and binary files", func(t *testing.T) {
		patch := text(
			"diff --git a/new file.txt b/new file.txt",
			"new file mode 100644",
			"index 0000000..e69de29",
			"--- /dev/null",
			"+++ b/new file.txt\t",
			"@@ -0,0 +1 @@",
			"+hello",
			`\ No newline at end of file`,
			"diff --git a/old.txt b/old.txt",
			"deleted file mode 100644",
			"--- a/old.txt",
			"+++ /dev/null",
			"@@ -1,2 +0,0 @@",
			"-a",
			"-b",
			"diff --git a/docs/a.md b/notes/b.md",
			"similarity index 90%",
			"rename from docs/a.md",
			"rename to notes/b.md",
			"--- a/docs/a.md",
			"+++ b/notes/b.md",
			"@@ -1 +1 @@",
			"-x",
			"+y",
			"diff --git a/shot.png b/shot.png",
			"new file mode 100644",
			"Binary files /dev/null and b/shot.png differ",
			`diff --git "a/\344\270\255\"q.txt" "b/\344\270\255\"q.txt"`,
			"new file mode 100644",
			"--- /dev/null",
			`+++ "b/\344\270\255\"q.txt"`,
			"@@ -0,0 +1 @@",
			"+z",
		)
		files := ParsePatch(patch)
		got := make([]fileSummary, len(files))
		for i, f := range files {
			got[i] = summary(f)
		}
		same(t, got, []fileSummary{
			{Path: "new file.txt", Change: ChangeAdded, Adds: 1},
			{Path: "old.txt", Change: ChangeDeleted, Dels: 2},
			{Path: "notes/b.md", FromPath: "docs/a.md", Change: ChangeRenamed, Adds: 1, Dels: 1},
			{Path: "shot.png", Change: ChangeAdded, Binary: true},
			{Path: `中"q.txt`, Change: ChangeAdded, Adds: 1},
		})
		same(t, values(files[0].Hunks[0].Lines), []DiffLine{{Kind: kAdd, New: 1, Text: "hello", NoNewline: true}})
		sections := PatchSections(patch)
		same(t, strings.Join(sections, ""), patch)
		for i, s := range sections {
			parsed := ParsePatch(s)
			same(t, len(parsed), 1)
			same(t, summary(parsed[0]), summary(files[i]))
			same(t, parsed[0].Hunks, files[i].Hunks)
		}
	})

	t.Run("reads bare sections, one after another", func(t *testing.T) {
		files := ParsePatch(text(
			"--- a/notes.md", "+++ b/notes.md", "@@ -1,1 +1,1 @@", "-old", "+new",
			"--- a/notes.md", "+++ b/notes.md", "@@ -3,1 +3,2 @@", " keep", "+more",
		))
		got := make([][3]any, len(files))
		for i, f := range files {
			got[i] = [3]any{f.Path, f.Adds, f.Dels}
		}
		same(t, got, [][3]any{{"notes.md", 1, 1}, {"notes.md", 1, 0}})
	})

	t.Run("reads a merge's combined diff", func(t *testing.T) {
		files := ParsePatch(text(
			"diff --cc a.txt",
			"index 1,2..3",
			"--- a/a.txt",
			"+++ b/a.txt",
			"@@@ -1,2 -1,2 +1,3 @@@",
			"  same",
			" +ours",
			"+ theirs",
			"- gone",
		))
		f := files[0]
		same(t, summary(f), fileSummary{Path: "a.txt", Change: ChangeModified, Adds: 2, Dels: 1})
		var kinds []LineKind
		for _, l := range f.Hunks[0].Lines {
			kinds = append(kinds, l.Kind)
		}
		same(t, kinds, []LineKind{kCtx, kAdd, kAdd, kDel})
	})
}

func TestParsePatchOddInput(t *testing.T) {
	t.Run("opens no hunk for a header without both spans, and keeps reading", func(t *testing.T) {
		files := ParsePatch(text(
			"diff --git a/a.txt b/a.txt",
			"--- a/a.txt",
			"+++ b/a.txt",
			"@@ garbage @@",
			"+not counted",
			"@@ -1 +1,x @@",
			"diff --git a/b.txt b/b.txt",
			"--- a/b.txt",
			"+++ b/b.txt",
			"@@ -1 +1 @@",
			"-b",
			"+B",
		))
		got := make([][4]any, len(files))
		for i, f := range files {
			got[i] = [4]any{f.Path, len(f.Hunks), f.Adds, f.Dels}
		}
		same(t, got, [][4]any{{"a.txt", 0, 0, 0}, {"b.txt", 1, 1, 1}})
	})

	t.Run("marks the line a patch says ends without a newline", func(t *testing.T) {
		f := ParsePatch("--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-a\n\\ No newline at end of file\n+b\n")[0]
		same(t, values(f.Hunks[0].Lines), []DiffLine{
			{Kind: kDel, Old: 1, Text: "a", NoNewline: true},
			{Kind: kAdd, New: 1, Text: "b"},
		})
	})
}

func TestSplitRows(t *testing.T) {
	texts := func(rows []Row) [][2]string {
		out := make([][2]string, len(rows))
		for i, r := range rows {
			// The web's undefined, which the text of no line equals.
			out[i] = [2]string{"<none>", "<none>"}
			if r.Left != nil {
				out[i][0] = r.Left.Text
			}
			if r.Right != nil {
				out[i][1] = r.Right.Text
			}
		}
		return out
	}

	t.Run("pairs each run of deletions with the additions after it", func(t *testing.T) {
		f := ParsePatch(modified)[0]
		same(t, texts(SplitRows(f.Hunks[0])), [][2]string{
			{"package main", "package main"},
			{"", ""},
			{`import "fmt"`, "import ("},
			{"<none>", "\t\"fmt\""},
			{"<none>", ")"},
			{"", ""},
		})
	})

	t.Run("starts a new pair after additions when deletions follow", func(t *testing.T) {
		f := ParsePatch("--- a/x\n+++ b/x\n@@ -1,2 +1,1 @@\n+a\n-b\n-c\n")[0]
		same(t, texts(SplitRows(f.Hunks[0])), [][2]string{{"<none>", "a"}, {"b", "<none>"}, {"c", "<none>"}})
	})
}

// edit is an item of a tool call that changed files.
func edit(status nodev1.ToolStatus, changes ...*nodev1.FileChange) *nodev1.Item {
	return &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Status: status,
		Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{Changes: changes}},
	}}}
}

func change(path string, kind nodev1.FileChangeKind, diff string) *nodev1.FileChange {
	return &nodev1.FileChange{Path: path, Kind: kind, UnifiedDiff: diff}
}

const (
	kindAdd    = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
	kindUpdate = nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE
	kindDelete = nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE
)

func TestSessionPatch(t *testing.T) {
	done := nodev1.ToolStatus_TOOL_STATUS_COMPLETED

	t.Run("merges the changes by path, in order", func(t *testing.T) {
		items := []*nodev1.Item{
			edit(done, change("/w/a.go", kindAdd, "--- /dev/null\n+++ b/a.go\n@@ -0,0 +1,2 @@\n+x\n+y\n")),
			edit(done, change("/w/b.go", kindUpdate, "--- a/b.go\n+++ b/b.go\n@@ -1 +1 @@\n-p\n+q\n")),
			edit(done, change("/w/a.go", kindUpdate, "--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n x\n-y\n+z\n--- a/a.go\n+++ b/a.go\n@@ -2 +2 @@\n-z\n+w\n")),
		}
		files := ParsePatch(SessionPatch(items))
		got := make([]fileSummary, len(files))
		for i, f := range files {
			got[i] = summary(f)
		}
		same(t, got, []fileSummary{
			{Path: "/w/a.go", Change: ChangeAdded, Adds: 4, Dels: 2},
			{Path: "/w/b.go", Change: ChangeModified, Adds: 1, Dels: 1},
		})
		same(t, len(files[0].Hunks), 3)
	})

	t.Run("leaves out edits that failed or were canceled", func(t *testing.T) {
		diff := "@@ -1 +1 @@\n-a\n+b"
		items := []*nodev1.Item{
			edit(nodev1.ToolStatus_TOOL_STATUS_FAILED, change("x.ts", kindUpdate, diff)),
			edit(nodev1.ToolStatus_TOOL_STATUS_CANCELED, change("y.ts", kindUpdate, diff)),
			edit(done, change("z.ts", kindUpdate, diff)),
		}
		var paths []string
		for _, f := range ParsePatch(SessionPatch(items)) {
			paths = append(paths, f.Path)
		}
		same(t, paths, []string{"z.ts"})
	})

	t.Run("keeps that a line ends without a newline", func(t *testing.T) {
		items := []*nodev1.Item{edit(done, change("a.txt", kindUpdate, "--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-a\n+b\n\\ No newline at end of file\n"))}
		if got := SessionPatch(items); !strings.Contains(got, "+b\n\\ No newline at end of file\n") {
			t.Fatalf("patch %q", got)
		}
	})

	t.Run("takes hunks without headers, an added file's content and a deletion", func(t *testing.T) {
		items := []*nodev1.Item{
			edit(done, change("c.ts", kindUpdate, "@@ -1 +1 @@\n-a\n+b")),
			edit(done, change("d.ts", kindAdd, "one\ntwo\n")),
			edit(done, change("e.ts", kindDelete, "--- a/e.ts\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n")),
		}
		files := ParsePatch(SessionPatch(items))
		got := make([]fileSummary, len(files))
		for i, f := range files {
			got[i] = summary(f)
		}
		same(t, got, []fileSummary{
			{Path: "c.ts", Change: ChangeModified, Adds: 1, Dels: 1},
			{Path: "d.ts", Change: ChangeAdded, Adds: 2},
			{Path: "e.ts", Change: ChangeDeleted, Dels: 1},
		})
	})
}

func TestPatchOf(t *testing.T) {
	notes := func(diff string) *nodev1.FileChange { return change("notes.md", kindAdd, diff) }

	t.Run("tells a diff from a file's content by how it starts", func(t *testing.T) {
		if got := PatchOf(notes("--- a/notes.md\n+++ b/notes.md\n@@ -1 +1 @@\n-a\n+b\n")); !strings.HasPrefix(got, "--- a/notes.md") {
			t.Fatalf("patch %q", got)
		}
		same(t, PatchOf(notes("@@ -1 +1 @@\n-a\n+b\n")), "--- a/notes.md\n+++ b/notes.md\n@@ -1 +1 @@\n-a\n+b\n")
	})

	t.Run("takes content holding lines like headers for content", func(t *testing.T) {
		f := ParsePatch(PatchOf(notes("# Title\n--- note\n@@ not a hunk @@\ndiff --git x\n")))[0]
		same(t, summary(f), fileSummary{Path: "notes.md", Change: ChangeAdded, Adds: 4})
		var texts []string
		for _, l := range f.Hunks[0].Lines {
			texts = append(texts, l.Text)
		}
		same(t, texts, []string{"# Title", "--- note", "@@ not a hunk @@", "diff --git x"})
	})
}

func TestPatchSections(t *testing.T) {
	// From the merge a6ebdf8: files only one side added show without hunks.
	merge := text(
		"diff --cc web/components.json",
		"index 0000000,6d93c11..6d93c11",
		"mode 000000,100644..100644",
		"--- a/web/components.json",
		"+++ b/web/components.json",
		"diff --cc web/index.html",
		"index 0000000,88e1c8b..88e1c8b",
		"mode 000000,100644..100644",
		"--- a/web/index.html",
		"+++ b/web/index.html",
		"diff --cc web/package.json",
		"index 0000000,0000000..dac78ec",
		"new file mode 100644",
		"--- /dev/null",
		"+++ b/web/package.json",
		"@@@ -1,0 -1,0 +1,2 @@@",
		"++{",
		`++  "name": "@t3tools/web",`,
		"diff --combined web/vite.config.ts",
		"index 1111111,2222222..3333333",
		"--- a/web/vite.config.ts",
		"+++ b/web/vite.config.ts",
		"@@@ -1,1 -1,1 +1,1 @@@",
		"- a",
		" -b",
		"++c",
	)

	t.Run("keeps every file of a merge, with or without hunks", func(t *testing.T) {
		sections := PatchSections(merge)
		same(t, strings.Join(sections, ""), merge)
		var got [][4]any
		var paths []string
		for _, s := range sections {
			f := ParsePatch(s)[0]
			got = append(got, [4]any{f.Path, f.Change, f.Adds, f.Dels})
			paths = append(paths, f.Path)
		}
		same(t, got, [][4]any{
			{"web/components.json", ChangeModified, 0, 0},
			{"web/index.html", ChangeModified, 0, 0},
			{"web/package.json", ChangeAdded, 2, 0},
			{"web/vite.config.ts", ChangeModified, 1, 2},
		})
		var all []string
		for _, f := range ParsePatch(merge) {
			all = append(all, f.Path)
		}
		same(t, all, paths)
	})

	t.Run("takes each conflicted file of a merge for a section", func(t *testing.T) {
		conflicted := func(name string) string {
			return "diff --cc " + name + "\nindex 1111111,2222222..0000000\n--- a/" + name + "\n+++ b/" + name +
				"\n@@@ -1,1 -1,1 +1,5 @@@\n++<<<<<<< HEAD\n +ours\n++=======\n+ theirs\n++>>>>>>> other\n"
		}
		patch := conflicted("a.txt") + conflicted("b.txt") + "diff --git a/c.txt b/c.txt\n--- a/c.txt\n+++ b/c.txt\n@@ -1 +1 @@\n-c\n+C\n"
		sections := PatchSections(patch)
		same(t, strings.Join(sections, ""), patch)
		var paths []string
		for _, s := range sections {
			paths = append(paths, ParsePatch(s)[0].Path)
		}
		same(t, paths, []string{"a.txt", "b.txt", "c.txt"})
	})
}

func TestHunkPatch(t *testing.T) {
	// Without "new file mode", git takes "--- /dev/null" for a file named dev/null.
	t.Run("keeps the header git wrote for an added file", func(t *testing.T) {
		added := text(
			"diff --git a/new.txt b/new.txt",
			"new file mode 100644",
			"index 0000000..814f4a4",
			"--- /dev/null",
			"+++ b/new.txt",
			"@@ -0,0 +1,2 @@",
			"+one",
			"+two",
		)
		f := ParsePatch(added)[0]
		same(t, HunkPatch(f, f.Hunks[0]), added)
	})

	t.Run("keeps that a file ends without a newline", func(t *testing.T) {
		noEol := text(
			"diff --git a/a.txt b/a.txt",
			"index 1e2a6a5..3b1b3f4 100644",
			"--- a/a.txt",
			"+++ b/a.txt",
			"@@ -1,2 +1,2 @@",
			" a",
			"-b",
			`\ No newline at end of file`,
			"+B",
			`\ No newline at end of file`,
		)
		f := ParsePatch(noEol)[0]
		var kinds []LineKind
		for _, l := range f.Hunks[0].Lines {
			kinds = append(kinds, l.Kind)
		}
		same(t, kinds, []LineKind{kCtx, kDel, kAdd})
		same(t, HunkPatch(f, f.Hunks[0]), noEol)
	})

	t.Run("builds a valid single-hunk unified patch for git apply --cached", func(t *testing.T) {
		f := ParsePatch(modified)[0]
		patch := HunkPatch(f, f.Hunks[1])
		for _, want := range []string{"diff --git a/src/main.go b/src/main.go", "--- a/src/main.go\n+++ b/src/main.go\n@@ -10,3 +11,2 @@ func main() {"} {
			if !strings.Contains(patch, want) {
				t.Fatalf("patch lacks %q:\n%s", want, patch)
			}
		}
		reparsed := ParsePatch(patch)
		same(t, len(reparsed), 1)
		same(t, len(reparsed[0].Hunks), 1)
		same(t, reparsed[0].Dels, 1)
	})
}

func TestDiffAnnotations(t *testing.T) {
	// name the path and line they were added on, colons in the path too.
	for _, c := range []struct {
		path string
		line int
	}{{"web/src/a.ts", 12}, {"C:/x:y.md", 3}} {
		path, line, ok := DiffAnnotationLine(DiffAnnotationID(c.path, c.line))
		if !ok || path != c.path || line != c.line {
			t.Fatalf("%q:%d came back as %q:%d (%v)", c.path, c.line, path, line, ok)
		}
	}
	if _, _, ok := DiffAnnotationLine("item-42"); ok {
		t.Fatal("an annotation of the timeline names a line of the diff pane")
	}
}

func TestReviewDiffFile(t *testing.T) {
	file := func(path string, kind nodev1.FileChangeKind, added, removed int32, binary bool) *nodev1.ReviewFile {
		return &nodev1.ReviewFile{Path: path, Kind: kind, Added: added, Removed: removed, Binary: binary}
	}

	t.Run("diffs a modified file into context-grouped hunks with line numbers", func(t *testing.T) {
		var base []string
		for _, n := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"} {
			base = append(base, "L"+n)
		}
		cur := []string{"L1", "L2-mod", "L3", "L4", "L5", "L6", "L7", "L8", "L9", "L10", "L11", "L12-mod", "L13-add"}
		diff := ReviewDiffFile(file("src/a.ts", kindUpdate, 0, 0, false), &nodev1.GetReviewFileResponse{
			BaseText: strings.Join(base, "\n") + "\n", BaseExists: true, Text: strings.Join(cur, "\n") + "\n", Exists: true,
		})
		same(t, summary(diff), fileSummary{Path: "src/a.ts", Change: ChangeModified, Adds: 3, Dels: 2})
		same(t, headers(diff.Hunks), []string{"@@ -1,5 +1,5 @@", "@@ -9,4 +9,5 @@"})
		same(t, values(diff.Hunks[0].Lines[:3]), []DiffLine{
			ln(kCtx, 1, 1, "L1"),
			ln(kDel, 2, 0, "L2"),
			ln(kAdd, 0, 2, "L2-mod"),
		})
	})

	t.Run("handles added, deleted, binary, truncated and trailing-newline changes", func(t *testing.T) {
		added := ReviewDiffFile(file("new.ts", kindAdd, 0, 0, false), &nodev1.GetReviewFileResponse{Text: "one\ntwo\n", Exists: true})
		same(t, summary(added), fileSummary{Path: "new.ts", Change: ChangeAdded, Adds: 2})
		same(t, added.Hunks[0].Header, "@@ -0,0 +1,2 @@")

		deleted := ReviewDiffFile(file("old.ts", kindDelete, 0, 0, false), &nodev1.GetReviewFileResponse{BaseText: "gone", BaseExists: true})
		same(t, summary(deleted), fileSummary{Path: "old.ts", Change: ChangeDeleted, Dels: 1})
		same(t, values(deleted.Hunks[0].Lines), []DiffLine{{Kind: kDel, Old: 1, Text: "gone", NoNewline: true}})

		bin := ReviewDiffFile(file("pic.png", kindAdd, 0, 0, true), &nodev1.GetReviewFileResponse{Binary: true, Exists: true})
		same(t, summary(bin), fileSummary{Path: "pic.png", Change: ChangeAdded, Binary: true})
		same(t, len(bin.Hunks), 0)

		trunc := ReviewDiffFile(file("big.log", kindUpdate, 500, 10, false), &nodev1.GetReviewFileResponse{BaseExists: true, Exists: true, Truncated: true})
		same(t, summary(trunc), fileSummary{Path: "big.log", Change: ChangeModified, Adds: 500, Dels: 10})
		same(t, trunc.Truncated, true)
		same(t, len(trunc.Hunks), 0)

		eol := ReviewDiffFile(file("eol.txt", kindUpdate, 0, 0, false), &nodev1.GetReviewFileResponse{BaseText: "a\nb\n", BaseExists: true, Text: "a\nb", Exists: true})
		same(t, values(eol.Hunks[0].Lines), []DiffLine{
			ln(kCtx, 1, 1, "a"),
			ln(kDel, 2, 0, "b"),
			{Kind: kAdd, New: 2, Text: "b", NoNewline: true},
		})
	})
}
