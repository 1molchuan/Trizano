package git

import (
	"slices"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// diffFiles lists the files a patch changes.
func diffFiles(patch string) []string {
	var files []string
	for line := range strings.Lines(patch) {
		if rest, ok := strings.CutPrefix(line, "diff --git a/"); ok {
			files = append(files, strings.Fields(rest)[0])
		}
	}
	return files
}

func diff(t *testing.T, dir string, req *nodev1.GetGitDiffRequest) *nodev1.GetGitDiffResponse {
	t.Helper()
	res, err := Diff(ctx, dir, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestDiff(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"staged.txt": "a\n", "unstaged.txt": "a\n", "space.txt": "a b\n", "sub/x.txt": "x\n"})
	write(t, dir, "staged.txt", "a\nb\n")
	gitT(t, dir, "add", "staged.txt")
	write(t, dir, "unstaged.txt", "a\nc\n")
	write(t, dir, "space.txt", "a  b\n")
	write(t, dir, "new.txt", "new\n")
	sub := dir + "/sub"

	for _, tc := range []struct {
		name string
		req  *nodev1.GetGitDiffRequest
		want []string
	}{
		{"against HEAD", &nodev1.GetGitDiffRequest{}, []string{"space.txt", "staged.txt", "unstaged.txt", "new.txt"}},
		{"staged", &nodev1.GetGitDiffRequest{Scope: nodev1.GitDiffScope_GIT_DIFF_SCOPE_STAGED}, []string{"staged.txt"}},
		{"unstaged", &nodev1.GetGitDiffRequest{Scope: nodev1.GitDiffScope_GIT_DIFF_SCOPE_UNSTAGED}, []string{"space.txt", "unstaged.txt", "new.txt"}},
		{"one file", &nodev1.GetGitDiffRequest{Path: "unstaged.txt"}, []string{"unstaged.txt"}},
		{"one untracked file", &nodev1.GetGitDiffRequest{Path: "new.txt"}, []string{"new.txt"}},
		{"without whitespace", &nodev1.GetGitDiffRequest{IgnoreWhitespace: true}, []string{"staged.txt", "unstaged.txt", "new.txt"}},
		{"a commit", &nodev1.GetGitDiffRequest{Commit: "HEAD", Path: "sub/x.txt"}, []string{"sub/x.txt"}},
	} {
		// Paths are the work tree's, wherever the workspace lies in it.
		res := diff(t, sub, tc.req)
		if got := diffFiles(res.UnifiedDiff); !slices.Equal(got, tc.want) || res.Truncated {
			t.Errorf("%s: files %v, truncated %v; want %v", tc.name, got, res.Truncated, tc.want)
		}
	}
	if res := diff(t, dir, &nodev1.GetGitDiffRequest{Path: "new.txt"}); !strings.Contains(res.UnifiedDiff, "--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1 @@\n+new\n") {
		t.Errorf("untracked file's patch:\n%s", res.UnifiedDiff)
	}
	if _, err := Diff(ctx, dir, &nodev1.GetGitDiffRequest{Commit: "--output=/tmp/x"}); err == nil {
		t.Error("a commit that looks like an option")
	}
}

func TestDiffBeforeFirstCommit(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "a\n")
	gitT(t, dir, "add", "a.txt")
	write(t, dir, "b.txt", "b\n")
	if got := diffFiles(diff(t, dir, &nodev1.GetGitDiffRequest{}).UnifiedDiff); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Errorf("files %v", got)
	}
	if got := diffFiles(diff(t, dir, &nodev1.GetGitDiffRequest{Scope: nodev1.GitDiffScope_GIT_DIFF_SCOPE_STAGED}).UnifiedDiff); !slices.Equal(got, []string{"a.txt"}) {
		t.Errorf("staged files %v", got)
	}
}

func TestDiffTruncates(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"keep": "x\n"})
	big := strings.Repeat("a line of text to fill the patch\n", maxDiff/3/33)
	write(t, dir, "a.txt", big)
	write(t, dir, "b.txt", big)
	write(t, dir, "c.txt", big)
	write(t, dir, "keep", "y\n")
	res := diff(t, dir, &nodev1.GetGitDiffRequest{})
	if got := diffFiles(res.UnifiedDiff); !slices.Equal(got, []string{"keep", "a.txt", "b.txt"}) || !res.Truncated || len(res.UnifiedDiff) > maxDiff {
		t.Errorf("files %v, truncated %v, %d bytes", got, res.Truncated, len(res.UnifiedDiff))
	}
	if !strings.HasSuffix(res.UnifiedDiff, "+a line of text to fill the patch\n") {
		t.Error("the patch ends inside a file")
	}
}

func TestDiffNotRepository(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	if _, err := Diff(ctx, t.TempDir(), &nodev1.GetGitDiffRequest{}); err == nil {
		t.Error("a diff outside a work tree")
	}
}

// The user's git settings change nothing in the patch: its prefixes are a/
// and b/ and it shows the files' bytes.
func TestDiffIgnoresUserSettings(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"f.txt": "a\n", ".gitattributes": "*.txt diff=upper\n"})
	write(t, dir, "f.txt", "b\n")
	write(t, dir, "n.txt", "n\n")
	for _, setting := range []string{"diff.mnemonicPrefix", "diff.noprefix"} {
		t.Setenv("GIT_CONFIG_COUNT", "2")
		t.Setenv("GIT_CONFIG_KEY_0", setting)
		t.Setenv("GIT_CONFIG_VALUE_0", "true")
		t.Setenv("GIT_CONFIG_KEY_1", "diff.upper.textconv")
		t.Setenv("GIT_CONFIG_VALUE_1", "tr a-z A-Z <")
		res := diff(t, dir, &nodev1.GetGitDiffRequest{})
		if got := diffFiles(res.UnifiedDiff); !slices.Equal(got, []string{"f.txt", "n.txt"}) ||
			!strings.Contains(res.UnifiedDiff, "--- a/f.txt\n+++ b/f.txt\n") || !strings.Contains(res.UnifiedDiff, "+b\n") {
			t.Errorf("with %s:\n%s", setting, res.UnifiedDiff)
		}
	}
}

// Git is stopped once a file's patch outgrows the limit.
func TestDiffStopsLongPatch(t *testing.T) {
	dir := repo(t)
	commit(t, dir, "first", map[string]string{"keep": "x\n"})
	write(t, dir, "keep", "y\n")
	write(t, dir, "huge.log", strings.Repeat("a line of a long log\n", 2*maxDiff/21))
	res := diff(t, dir, &nodev1.GetGitDiffRequest{})
	if got := diffFiles(res.UnifiedDiff); !slices.Equal(got, []string{"keep"}) || !res.Truncated {
		t.Errorf("files %v, truncated %v", got, res.Truncated)
	}
}
