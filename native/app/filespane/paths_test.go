package filespane

import (
	"slices"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The cases of web/src/components/panes/files/files.test.ts.

var workspace = &nodev1.Workspace{Name: "workspaces/w1", Path: "/home/me/proj"}

func TestExternalPathsAreAbsoluteOrUnderHome(t *testing.T) {
	for path, want := range map[string]bool{"/tmp/report.md": true, "~/.gemini/antigravity-cli/brain/b1/plan.md": true, "docs/a.md": false, "~notes.md": false, "C:/Users/me/a.go": true, "src/a.go": false} {
		if IsExternal(path) != want {
			t.Errorf("IsExternal(%q) is %v", path, !want)
		}
	}
	if _, ok := relativePath(workspace, "~/.claude/plans/p.md"); ok {
		t.Error("a path under home is relative to the workspace")
	}
}

func TestTargetsOpenFromWorkspaceWorktreeOrReadOnlyOutside(t *testing.T) {
	worktree := "/home/me/proj.worktrees/fix"
	for _, c := range []struct {
		worktree, path string
		want           Target
	}{
		{"", "web/x.ts", Target{false, "web/x.ts"}},
		{"", "/home/me/proj/web/x.ts", Target{false, "web/x.ts"}},
		{"", "/tmp/out.md", Target{true, "/tmp/out.md"}},
		{"", "~/.claude/plans/p.md", Target{true, "~/.claude/plans/p.md"}},
		{worktree, "./web/x.ts", Target{true, worktree + "/web/x.ts"}},
		{worktree, worktree + "/web/x.ts", Target{true, worktree + "/web/x.ts"}},
		{worktree, "/home/me/proj/README.md", Target{false, "README.md"}},
		{"", "../other/x.ts", Target{true, "/home/me/other/x.ts"}},
		{"/home/me/proj.worktrees/fix", "../y.ts", Target{true, "/home/me/proj.worktrees/y.ts"}},
	} {
		if got := TargetOf(workspace, c.worktree, c.path); got != c.want {
			t.Errorf("TargetOf(%q, %q) is %+v, want %+v", c.worktree, c.path, got, c.want)
		}
	}
}

func TestImagesResolveRelativeToTheMarkdownFileNamingThem(t *testing.T) {
	for _, c := range [][3]string{
		{"docs", "./shot.png", "docs/shot.png"}, {"docs/guide", "../img/a.png", "docs/img/a.png"}, {"", "a.png", "a.png"},
		{"/home/me/.gemini/brain/b1", "media/x.png", "/home/me/.gemini/brain/b1/media/x.png"}, {"~/.claude/plans", "../shots/a.png", "~/.claude/shots/a.png"},
	} {
		if got := joinPath(c[0], c[1]); got != c[2] {
			t.Errorf("joinPath(%q, %q) is %q, want %q", c[0], c[1], got, c[2])
		}
	}
	for ref, want := range map[string]bool{"./a.png": true, "https://x/a.png": false, "data:image/png;base64,AA": false, "/tmp/a.png": false} {
		if isRelativeRef(ref) != want {
			t.Errorf("isRelativeRef(%q) is %v", ref, !want)
		}
	}
}

func TestPathsSplit(t *testing.T) {
	if baseName("docs/images/a.png") != "a.png" || dirName("docs/images/a.png") != "docs/images" || dirName("a.png") != "" {
		t.Error("baseName and dirName")
	}
	if got := ancestors("docs/images/a.png"); !slices.Equal(got, []string{"docs", "docs/images"}) || len(ancestors("a.png")) != 0 {
		t.Errorf("ancestors is %v", got)
	}
}

func TestAnAgentsPathBecomesRelativeToTheWorkspace(t *testing.T) {
	for path, want := range map[string]*string{
		"/home/me/proj/web/x.ts": ptr("web/x.ts"), "./web/x.ts": ptr("web/x.ts"), "web/x.ts": ptr("web/x.ts"), "/home/me/proj": ptr(""),
		"/home/me/project/x.ts": nil, "/etc/passwd": nil,
		// No path climbing out of the workspace is taken for one inside it.
		"../other/x.ts": nil, "web/../../x.ts": nil, "/home/me/proj/../secret.txt": nil, "web/../docs/./a.md": ptr("docs/a.md"), "/home/me/proj/web/../a.md": ptr("a.md"),
	} {
		got, ok := relativePath(workspace, path)
		if (want == nil) == ok || ok && got != *want {
			t.Errorf("relativePath(%q) is %q, %v", path, got, ok)
		}
	}
}

func ptr(s string) *string { return &s }

func TestRawURLs(t *testing.T) {
	if got := rawURL("n1", "workspaces/w1", "docs/a b.png", false); got != "/nodes/n1/raw?workspace=workspaces%2Fw1&path=docs%2Fa%20b.png" {
		t.Error(got)
	}
	if got := rawURL("n1", "workspaces/w1", "a", true); got != "/nodes/n1/raw?workspace=workspaces%2Fw1&path=a&download=1" {
		t.Error(got)
	}
}

func TestByteOffsetsBecomeCharacterIndexes(t *testing.T) {
	if got := charPositions("src/main.go", []int32{4, 5}); !slices.Equal(got, []int{4, 5}) {
		t.Error(got)
	}
	// "文" is 3 bytes, "😀" 4 bytes and one character.
	if got := charPositions("文档/😀a.md", []int32{0, 3, 7, 11}); !slices.Equal(got, []int{0, 1, 3, 4}) {
		t.Error(got)
	}
}

func TestWindowsPaths(t *testing.T) {
	ws := &nodev1.Workspace{Name: "workspaces/w", Path: "C:/Users/me/app"}
	for in, want := range map[string]string{`c:\Users\me\a.go`: "C:/Users/me/a.go", "C:/Users/me/a.go": "C:/Users/me/a.go", `/home/me/a\b`: `/home/me/a\b`} {
		if got := slashPath(in); got != want {
			t.Errorf("slashPath(%q) is %q", in, got)
		}
	}
	if got := TargetOf(ws, "", `C:\Users\me\app\src\a.go`); got != (Target{false, "src/a.go"}) {
		t.Error(got)
	}
	if got := TargetOf(ws, "", `D:\notes.md`); got != (Target{true, "D:/notes.md"}) {
		t.Error(got)
	}
}

func TestNextReviewFilePicksTheNextAndWraps(t *testing.T) {
	abc := []string{"a.ts", "b.ts", "c.ts"}
	for _, c := range []struct {
		paths   []string
		current string
		want    string
	}{
		{nil, "a.ts", ""}, {[]string{"a.ts"}, "a.ts", ""}, {abc, "a.ts", "b.ts"}, {abc, "b.ts", "c.ts"}, {abc, "c.ts", "a.ts"}, {abc[:2], "other.ts", "a.ts"},
	} {
		if got := nextReviewFile(c.paths, c.current); got != c.want {
			t.Errorf("nextReviewFile(%v, %q) is %q, want %q", c.paths, c.current, got, c.want)
		}
	}
}
