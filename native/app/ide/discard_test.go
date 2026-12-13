package ide

// The source control view's discards and the way back to what was discarded,
// over the fixture's node (which keeps a backup of a discard unless it is an
// older one):
//
//  1. "放弃全部更改" asks with how the files come back; once confirmed its
//     "撤销" puts all of them back (TestDiscardAllCanBeUndone).
//  2. The view's "更多操作" menu and the command "恢复已丢弃的文件…" open the
//     dialog of the backups; on a node too old they say so
//     (TestRestoreFromTheMenuAndTheCommand).

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// clickLast presses the last element of the name, which a question's button
// is, over the view's own of the same name.
func (r *rig) clickLast(name string) {
	r.t.Helper()
	var last *ui.AccessInfo
	for _, a := range r.tt.AccessAll() {
		if a.Name == name && a.Bounds.W > 0 {
			last = &a
		}
	}
	if last == nil {
		r.t.Fatalf("no %q; texts %q", name, r.tt.Texts())
	}
	r.tt.ClickAt(ui.Point{X: last.Bounds.X + last.Bounds.W/2, Y: last.Bounds.Y + last.Bounds.H/2})
	r.settle()
}

func (r *rig) unstagedFiles() int {
	n := 0
	for _, f := range git.For(r.m, r.act).Cached(git.Key{Node: "mac-mini", Workspace: "workspaces/trizano"}).Status.Peek().GetFiles() {
		if f.GetUnstaged() != 0 {
			n++
		}
	}
	return n
}

func TestDiscardAllCanBeUndone(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("源代码管理")
	was := r.unstagedFiles()
	r.click("放弃全部更改")
	r.has("所有未暂存的修改将被还原为索引内容", false)
	r.has("将还原已跟踪文件并删除 1 个未跟踪文件，会先备份，7 天内可在“恢复已丢弃的文件”里找回。", true)
	r.clickLast("放弃全部更改")
	if r.unstagedFiles() != 0 {
		t.Fatal("not discarded")
	}
	r.click("撤销")
	// All come back but the logo, which the node leaves out of a backup.
	if got := r.unstagedFiles(); got != was-1 {
		t.Fatalf("%d files unstaged, were %d", got, was)
	}
}

func TestRestoreFromTheMenuAndTheCommand(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("源代码管理")
	r.click("更多操作")
	r.click("恢复已丢弃的文件…")
	r.has("这个工作区没有可恢复的备份。", true)
	r.click("关闭")
	r.has("这个工作区没有可恢复的备份。", false)
	r.click("编辑")
	r.click("恢复已丢弃的文件…")
	r.has("这个工作区没有可恢复的备份。", true)
	r.click("关闭")

	r.m.Nodes.Peek()[0].Settings.Set(&nodev1.NodeSettings{})
	r.click("更多操作")
	r.click("恢复已丢弃的文件…")
	r.has("这台机器的节点版本过旧，升级节点后可用", true)
	r.has("这个工作区没有可恢复的备份。", false)
}
