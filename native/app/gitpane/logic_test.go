package gitpane

// The pure logic's cases, one for each of the web's (diffTree.test.ts,
// worktrees.test.ts, ChangesDock.test.ts's of sessionChangedFiles and
// summarizeSessionChanges).

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func entries(paths ...string) []TreeEntry {
	out := make([]TreeEntry, len(paths))
	for i, p := range paths {
		out[i] = TreeEntry{ID: p, Path: p}
	}
	return out
}

// outline is the tree as indented lines, folders ending in a slash.
func outline(nodes []*TreeNode, depth int) []string {
	var out []string
	for _, n := range nodes {
		if n.Dir {
			out = append(append(out, strings.Repeat("  ", depth)+n.Name+"/"), outline(n.Children, depth+1)...)
		} else {
			out = append(out, strings.Repeat("  ", depth)+n.Name)
		}
	}
	return out
}

func same[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestBuildDiffTreeMergesFoldersOfOneFolder(t *testing.T) {
	tree := BuildDiffTree(entries("web/src/components/panes/a.ts", "web/src/components/panes/b.ts"))
	same(t, outline(tree, 0), []string{"web/src/components/panes/", "  a.ts", "  b.ts"})
	same(t, tree[0].Path, "web/src/components/panes")
}

func TestBuildDiffTreeStopsMergingAtAFileOrTwoFolders(t *testing.T) {
	tree := BuildDiffTree(entries("src/lib/x.ts", "src/lib/y/z.ts", "src/main.ts"))
	same(t, outline(tree, 0), []string{"src/", "  lib/", "    y/", "      z.ts", "    x.ts", "  main.ts"})
}

func TestBuildDiffTreeFoldersFirstByName(t *testing.T) {
	tree := BuildDiffTree(entries("b/index.ts", "a/index.ts", "README.md", "a/c/index.ts"))
	same(t, outline(tree, 0), []string{"a/", "  c/", "    index.ts", "  index.ts", "b/", "  index.ts", "README.md"})
	var paths func(nodes []*TreeNode) []string
	paths = func(nodes []*TreeNode) []string {
		var out []string
		for _, n := range nodes {
			if n.Dir {
				out = append(out, paths(n.Children)...)
			} else {
				out = append(out, n.Path)
			}
		}
		return out
	}
	same(t, paths(tree), []string{"a/c/index.ts", "a/index.ts", "b/index.ts", "README.md"})
}

func TestBuildDiffTreeKeepsIDsAndFullFolderPaths(t *testing.T) {
	tree := BuildDiffTree([]TreeEntry{{ID: "sub/pkg/a.go", Path: "pkg/a.go"}, {ID: "sub/pkg/util/b.go", Path: "pkg/util/b.go"}})
	same(t, []string{tree[0].Path, tree[0].Children[0].Path}, []string{"pkg", "pkg/util"})
	last := tree[0].Children[len(tree[0].Children)-1]
	same(t, [3]any{last.Dir, last.ID, last.Name}, [3]any{false, "sub/pkg/a.go", "a.go"})
}

func TestBuildDiffTreePlacesAnAbsolutePath(t *testing.T) {
	same(t, outline(BuildDiffTree(entries("/tmp/plan.md")), 0), []string{"tmp/", "  plan.md"})
}

var jumpFiles = []TreeEntry{{ID: "web/index.ts", Path: "index.ts"}, {ID: "web/src/index.ts", Path: "src/index.ts"}}

func TestJumpTargetByShownOrOwnPath(t *testing.T) {
	same(t, JumpTarget(jumpFiles, "src/index.ts"), "web/src/index.ts")
	same(t, JumpTarget(jumpFiles, "web/index.ts"), "web/index.ts")
}

func TestJumpTargetByTheLongestEnding(t *testing.T) {
	same(t, JumpTarget(jumpFiles, "/home/me/repo/web/src/index.ts"), "web/src/index.ts")
	same(t, JumpTarget(jumpFiles, "/home/me/repo/web/index.ts"), "web/index.ts")
}

func TestJumpTargetFindsNothingElse(t *testing.T) {
	same(t, JumpTarget(jumpFiles, "/elsewhere/main.go"), "")
	same(t, JumpTarget(jumpFiles, "/x/myindex.ts"), "")
}

func TestSingleFileStepsInTreeOrder(t *testing.T) {
	order := OrderedFileIDs([][]TreeEntry{entries("src/b.ts", "src/a/x.ts", "README.md"), entries("src/b.ts", "docs/guide.md")})
	same(t, order, []string{"src/a/x.ts", "src/b.ts", "README.md", "docs/guide.md"})
	var walked, back []string
	for cur := order[0]; cur != ""; cur = AdjacentFile(order, cur, 1) {
		walked = append(walked, cur)
	}
	same(t, walked, order)
	for cur := order[len(order)-1]; cur != ""; cur = AdjacentFile(order, cur, -1) {
		back = append([]string{cur}, back...)
	}
	same(t, back, order)
}

func TestLargeDiffThresholds(t *testing.T) {
	same(t, IsLargeDiff(LargeDiffFiles, LargeDiffLines), false)
	same(t, IsLargeDiff(LargeDiffFiles+1, 0), true)
	same(t, IsLargeDiff(1, LargeDiffLines+1), true)
}

func session(name string, st nodev1.SessionState, worktree string, updated int64) *nodev1.Session {
	return &nodev1.Session{Name: name, Workspace: "workspaces/w1", State: st, WorktreePath: worktree, UpdateTime: timestamppb.New(time.UnixMilli(updated))}
}

func TestWorktreeSessionsGroupsBusyFirst(t *testing.T) {
	main := &nodev1.Worktree{Path: "/repo", Main: true, Workspaces: []string{"workspaces/w1"}}
	linked := &nodev1.Worktree{Path: "/repo/.wt/feat"}
	idleNew := session("sessions/idle-new", nodev1.SessionState_SESSION_STATE_IDLE, "", 300)
	runningOld := session("sessions/run-old", nodev1.SessionState_SESSION_STATE_RUNNING, "", 100)
	archived := session("sessions/arch", nodev1.SessionState_SESSION_STATE_IDLE, "/repo/.wt/feat", 0)
	archived.ArchiveTime = timestamppb.New(time.UnixMilli(500))
	onLinked := session("sessions/linked", nodev1.SessionState_SESSION_STATE_IDLE, "/repo/.wt/feat", 200)
	grouped := worktreeSessions([]*nodev1.Worktree{main, linked}, []*nodev1.Session{idleNew, runningOld, archived, onLinked})
	names := func(list []*nodev1.Session) []string {
		var out []string
		for _, s := range list {
			out = append(out, s.GetName())
		}
		return out
	}
	same(t, names(grouped["/repo"]), []string{"sessions/run-old", "sessions/idle-new"})
	same(t, names(grouped["/repo/.wt/feat"]), []string{"sessions/linked"})
}

func TestRemoveBlockedForMainLockedAndRunning(t *testing.T) {
	same(t, removeBlocked(&nodev1.Worktree{Path: "/repo", Main: true}, nil), "主工作区不能移除")
	same(t, removeBlocked(&nodev1.Worktree{Path: "/repo/.wt/a", Locked: true}, nil), "已锁定，请先解锁")
	same(t, removeBlocked(&nodev1.Worktree{Path: "/repo/.wt/a", Locked: true, LockReason: "发版中"}, nil), "已锁定（发版中），请先解锁")
	same(t, removeBlocked(&nodev1.Worktree{Path: "/repo/.wt/a"}, []*nodev1.Session{session("sessions/1", nodev1.SessionState_SESSION_STATE_RUNNING, "", 0)}), "有运行中的会话，请先停止")
}

func TestRemoveAllowedForIdleFailedArchivedOrMissing(t *testing.T) {
	run := session("sessions/arch-run", nodev1.SessionState_SESSION_STATE_RUNNING, "", 0)
	run.ArchiveTime = timestamppb.New(time.UnixMilli(100))
	same(t, removeBlocked(&nodev1.Worktree{Path: "/repo/.wt/a", Prunable: true}, []*nodev1.Session{
		session("sessions/idle", nodev1.SessionState_SESSION_STATE_IDLE, "", 0), session("sessions/failed", nodev1.SessionState_SESSION_STATE_FAILED, "", 0), run,
	}), "")
}

// edit is an item whose tool changed a file by a patch.
func edit(path, diff string) *nodev1.Item {
	return &nodev1.Item{Id: path, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{
		Changes: []*nodev1.FileChange{{Path: path, UnifiedDiff: diff}},
	}}}}}
}

func TestSessionChangedFilesLatestFirst(t *testing.T) {
	items := []*nodev1.Item{edit("a.go", "+x\n+y\n"), edit("src/b.ts", "-z\n"), edit("a.go", "-w\n")}
	same(t, sessionChangedFiles(items, nil), []changedFile{{"a.go", 2, 1, "a.go"}, {"src/b.ts", 0, 1, "src/b.ts"}})
}

func TestSessionChangedFilesEarlierLast(t *testing.T) {
	earlier := &nodev1.FileChangeTotals{Paths: []string{"old.go", "a.go", "older.md"}, Additions: 9, Deletions: 9}
	same(t, sessionChangedFiles([]*nodev1.Item{edit("a.go", "+x\n")}, earlier), []changedFile{{"a.go", 1, 0, "a.go"}, {path: "older.md"}, {path: "old.go"}})
	same(t, sessionChangedFiles(nil, nil), []changedFile(nil))
}

func TestSummarizeSessionChangesAddsTheEarlierOnes(t *testing.T) {
	earlier := &nodev1.FileChangeTotals{Paths: []string{"a.go", "b.go"}, Additions: 3, Deletions: 1}
	same(t, summarizeSessionChanges([]*nodev1.Item{edit("a.go", "+x\n"), edit("c.go", "-y\n")}, earlier), changeSummary{3, 4, 2, "c.go"})
	same(t, summarizeSessionChanges(nil, earlier), changeSummary{2, 3, 1, "b.go"})
}
