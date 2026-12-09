package gitpane

// What a discard leaves behind, over the fixture's node, which keeps a backup
// of what it discards unless its settings say how long it does not (a node
// too old to know leaves them unset):
//
//  1. The question of a discard ends with how the files come back when the
//     node keeps a backup, and with that they cannot when it does not or is
//     too old (TestDiscardQuestionFollowsTheBackup).
//  2. A discard says how many files it discarded, and its "撤销" puts them
//     all back; a file left out of the backup is told of; a node too old
//     leaves the message without it (TestDiscardUndoRestores).
//  3. The menu's "恢复已丢弃的文件…" lists the backups, newest first, with
//     the files of the one shown; "恢复所选" restores the checked ones, and
//     a file that changed since is left and listed with why
//     (TestRestoreDialogRestoresTheChecked).
//  4. On a node too old, the menu's entry says so and opens nothing
//     (TestRestoreOnAnOldNode).

import (
	"context"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// keeping sets how the fixture's node answers backups: days nil for an
// older node, 0 for one that keeps none.
func (r *rig) keeping(days *int32) {
	r.m.Nodes.Peek()[0].Settings.Set(&nodev1.NodeSettings{DiscardBackupDays: days})
}

func days(n int32) *int32 { return &n }

// anyText says whether a text shown has sub in it.
func (r *rig) anyText(sub string) bool {
	for _, t := range r.tt.Texts() {
		if strings.Contains(t, sub) {
			return true
		}
	}
	return false
}

// discarded discards paths of the work tree through the node's client,
// as another window would.
func (r *rig) discarded(paths ...string) {
	r.t.Helper()
	_, err := r.act.Node("mac-mini").Git.DiscardFiles(context.Background(), &nodev1.DiscardFilesRequest{Workspace: "workspaces/trizano", Paths: paths})
	if err != nil {
		r.t.Fatal(err)
	}
}

func TestDiscardQuestionFollowsTheBackup(t *testing.T) {
	for _, c := range []struct {
		name string
		days *int32
		want string
	}{
		{"keeping", days(7), "该未跟踪文件将被删除，会先备份，7 天内可在“恢复已丢弃的文件”里找回。"},
		{"off", days(0), "该未跟踪文件将被永久删除，无法恢复。"},
		{"old node", nil, "该未跟踪文件将被永久删除，无法恢复。"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, 1600, 2400)
			r.keeping(c.days)
			r.open(s1, true)
			r.clickAt(r.in("notes.txt", "放弃此文件改动"))
			r.has(c.want, true)
		})
	}
}

func TestDiscardUndoRestores(t *testing.T) {
	r := newRig(t, 1600, 2400)
	r.open(s1, true)
	r.clickAt(r.in("notes.txt", "放弃此文件改动"))
	r.click("放弃改动")
	r.has("已丢弃 1 个文件的更改", true)
	if r.file("notes.txt") != nil {
		t.Fatal("notes.txt not discarded")
	}
	r.click("撤销")
	r.has("已恢复 1 个文件", true)
	if r.file("notes.txt") == nil {
		t.Fatal("undo did not bring notes.txt back")
	}

	// A file the node left out of the backup is told of, and nothing of it
	// comes back.
	r.clickAt(r.in("assets/logo.png", "放弃此文件改动"))
	r.click("放弃改动")
	r.has("其中 1 个太大，未备份", true)
	r.has("撤销", false)
}

func TestDiscardOnAnOldNodeHasNoUndo(t *testing.T) {
	r := newRig(t, 1600, 2400)
	r.keeping(nil)
	r.open(s1, true)
	r.clickAt(r.in("notes.txt", "放弃此文件改动"))
	r.click("放弃改动")
	r.has("已丢弃 1 个文件的更改", true)
	r.has("撤销", false)
}

func TestRestoreDialogRestoresTheChecked(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.discarded("native/app/app.go", "native/state/state.go", "notes.txt")
	r.click("更多差异选项")
	r.click("恢复已丢弃的文件…")
	r.has("恢复已丢弃的文件", true)
	if !r.anyText(" · 3 个文件") || !r.anyText("今天 ") {
		t.Fatalf("the backup is not listed; texts %q", r.tt.Texts())
	}
	for _, path := range []string{"native/app/app.go", "native/state/state.go", "notes.txt"} {
		if !r.element("恢复 "+path, nil).Checked {
			t.Fatalf("%s starts unchecked", path)
		}
	}
	r.click("恢复 native/state/state.go")
	r.click("恢复所选")
	r.has("已恢复 2 个文件", true)
	if r.file("native/app/app.go") == nil || r.file("notes.txt") == nil {
		t.Fatalf("the checked files are not back: %v", r.status("").GetFiles())
	}
	if f := r.file("native/state/state.go"); f.GetUnstaged() != 0 {
		t.Fatalf("the unchecked file is back: %v", f)
	}

	// The checked files have changes again now, which a second restore leaves.
	r.click("恢复所选")
	r.has("已恢复 0 个文件", true)
	r.has("有 2 个文件没有恢复，它们和丢弃之后不一样了：", true)
	if !r.anyText("native/app/app.go：丢弃之后又被改动过，没有覆盖") {
		t.Fatalf("the reason is not told; texts %q", r.tt.Texts())
	}
}

func TestRestoreOnAnOldNode(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.keeping(nil)
	r.open(s1, true)
	r.click("更多差异选项")
	r.click("恢复已丢弃的文件…")
	r.has("这台机器的节点版本过旧，升级节点后可用", true)
	r.has("恢复所选", false)
}
