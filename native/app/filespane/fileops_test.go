package filespane

// What a person does to the files of the tree, over the fixture's workspace
// trizano of Mac mini:
//
//  1. A row's menu renames it in place: its name takes the keyboard with the
//     name but for the extension selected, Enter renames, Escape keeps the name
//     (TestRenameInPlace).
//  2. A file renamed keeps its tab, and the edits not saved in it
//     (TestRenameKeepsTheTabAndItsEdits).
//  3. Cut and paste, or a row dragged onto a folder, moves a file or a folder;
//     the tabs and the open folders follow, and "创建副本" makes
//     "name copy.ext" (TestMovesFollowOpenFoldersAndTabs).
//  4. Delete asks, saying how long the trash keeps the file and what a folder
//     holds, closes the tab and offers to undo; with the asking off, it
//     deletes at once (TestDeleteAsksUndoesAndNeedNotAsk).
//  5. The trash lists what was deleted, restores what is chosen and empties
//     (TestTrashDialog).
//  6. A node that has none of these calls says it is too old
//     (TestOldNodeSaysSo).

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/fixture"
)

// row is the tree's row of a path.
func (r *rig) row(path string) ui.AccessInfo {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Name == path && a.Role == ui.RoleTreeItem && a.Bounds.W > 0 {
			return a
		}
	}
	r.t.Fatalf("no row %q; texts %q", path, r.tt.Texts())
	return ui.AccessInfo{}
}

func (r *rig) rightClick(path string) {
	r.t.Helper()
	r.tt.RightClickAt(centre(r.row(path)))
	r.settle()
}

// menu runs an item of a row's menu.
func (r *rig) menu(row, item string) {
	r.t.Helper()
	r.rightClick(row)
	r.click(item)
}

func (r *rig) trash() []string { return fixture.Trashed(r.act, "mac-mini", "workspaces/trizano") }

func TestRenameInPlace(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.menu("README.md", "重命名")
	if !r.tt.Focused("重命名") {
		t.Fatal("the name has no keyboard")
	}
	// The name but for its extension is selected, so that typing replaces it.
	r.tt.Type("INTRO")
	r.tt.Key(0, ui.KeyEnter)
	r.settle()
	r.element("INTRO.md")
	if r.exists("README.md") || r.exists("重命名") || r.onDisk("INTRO.md") == "" || r.onDisk("README.md") != "" {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	r.menu("INTRO.md", "重命名")
	r.tt.Type("别的")
	r.tt.Key(0, ui.KeyEscape)
	r.settle()
	r.element("INTRO.md")
	if r.exists("别的.md") || r.exists("重命名") {
		t.Fatal("Escape renamed")
	}
	// F2 does it from the keyboard, and a name taken is refused.
	r.clickAt(r.element("文件树"))
	r.f.setCursor(trizanoWs, "Makefile")
	r.key(ui.KeyF2)
	r.tt.Type("INTRO.md")
	r.tt.Key(0, ui.KeyEnter)
	r.settle()
	r.has("无法重命名", true)
	if r.onDisk("Makefile") == "" {
		t.Fatal("a name taken was overwritten")
	}
}

func TestRenameKeepsTheTabAndItsEdits(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.edited("src/main.go")
	v := r.f.of(trizanoWs)
	r.f.reveal(trizanoWs, "src/main.go", false)
	r.settle()
	r.menu("src/main.go", "重命名")
	r.tt.Type("app")
	r.tt.Key(0, ui.KeyEnter)
	r.settle()
	if f := r.files(); !slices.Equal(f.Tabs, []string{"src/app.go"}) || f.Active != "src/app.go" {
		t.Fatalf("files %+v", f)
	}
	if text, ok := editor.For(r.m).DirtyText(trizanoWs, "src/app.go"); !ok || !strings.Contains(text, "// edited") {
		t.Fatalf("the edits of the file: %q, %v", text, ok)
	}
	if editor.For(r.m).Dirty(trizanoWs, "src/main.go") {
		t.Fatal("the old path keeps a buffer")
	}
	if got := v.cursor.Peek(); got != "src/app.go" {
		t.Fatalf("cursor %q", got)
	}
	// What was not saved saves to the new name.
	r.tab("app.go")
	r.f.ps.SelectFile(trizanoWs, "src/app.go")
	editor.For(r.m).Save(trizanoWs, "src/app.go", func(err error) {
		if err != nil {
			t.Error(err)
		}
	})
	r.settle()
	if !strings.Contains(r.onDisk("src/app.go"), "// edited") || r.onDisk("src/main.go") != "" {
		t.Fatalf("disk %q", r.onDisk("src/app.go"))
	}
}

func TestMovesFollowOpenFoldersAndTabs(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/util/helpers.go")
	r.f.reveal(trizanoWs, "src/util/helpers.go", false)
	r.f.reveal(trizanoWs, "docs", true)
	r.settle()
	r.element("src/util/helpers.go")
	var moved []Move
	stop := r.f.OnMoved(func(_ string, m []Move) { moved = append(moved, m...) })
	defer stop()
	// A folder cut and pasted into another goes with its open state and its tabs.
	r.menu("src/util", "剪切")
	r.menu("docs", "粘贴")
	if f := r.files(); !slices.Equal(f.Tabs, []string{"docs/util/helpers.go"}) || f.Active != "docs/util/helpers.go" {
		t.Fatalf("files %+v", f)
	}
	if open := r.f.of(trizanoWs).expanded.Peek(); !slices.Contains(open, "docs/util") || slices.Contains(open, "src/util") {
		t.Fatalf("open folders %q", open)
	}
	r.element("docs/util/helpers.go")
	if r.exists("src/util") || len(moved) != 1 || moved[0] != (Move{"src/util", "docs/util"}) {
		t.Fatalf("moved %v", moved)
	}
	// Dragged onto a folder, a file moves into it.
	r.tt.Drag(centre(r.row("src/long.go")), centre(r.row("docs")))
	r.settle()
	r.element("docs/long.go")
	if r.exists("src/long.go") || r.onDisk("docs/long.go") == "" {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	// A name taken in the folder refuses the move.
	r.menu("docs/guide.md", "复制")
	r.menu("docs/guide.md", "粘贴")
	r.element("docs/guide copy.md")
	r.menu("docs/guide.md", "创建副本")
	r.element("docs/guide copy 2.md")
	r.menu("docs", "剪切")
	r.menu("docs", "粘贴")
	r.has("无法移动", true)
}

func TestDeleteAsksUndoesAndNeedNotAsk(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/main.go")
	r.menu("docs", "删除")
	r.has("把「docs」移到回收区？", true)
	r.has("包含 10 项，7 天内可恢复。", true)
	r.tt.Key(0, ui.KeyEscape)
	r.settle()
	r.element("docs")
	if len(r.trash()) != 0 {
		t.Fatal("cancelled, it was deleted")
	}
	// A file deleted closes its tab, and can be got back.
	r.menu("src/main.go", "删除")
	r.has("把「main.go」移到回收区？", true)
	r.has("7 天内可恢复。", true)
	r.click("移到回收区")
	if r.exists("src/main.go") || len(r.files().Tabs) != 0 || !slices.Equal(r.trash(), []string{"src/main.go"}) {
		t.Fatalf("files %+v, trash %q", r.files(), r.trash())
	}
	r.has("已移到回收区", true)
	r.click("撤销")
	r.element("src/main.go")
	if len(r.trash()) != 0 || r.onDisk("src/main.go") == "" {
		t.Fatalf("trash %q", r.trash())
	}
	// With the asking off, delete deletes, and its edits ask first.
	r.set.IDEConfirmFileDelete.Set(false)
	r.edited("src/main.go")
	r.menu("src/main.go", "删除")
	r.has("移到回收区？", false)
	r.has("是否保存对「main.go」的修改？", true)
	r.click("放弃")
	if len(r.files().Tabs) != 0 || !slices.Equal(r.trash(), []string{"src/main.go"}) {
		t.Fatalf("files %+v, trash %q", r.files(), r.trash())
	}
	r.rightClick("docs")
	r.click("删除")
	r.has("移到回收区？", false)
	if r.exists("docs/guide.md") || r.onDisk("docs/guide.md") != "" {
		t.Fatal("a folder stays")
	}
}

// entry is the row of a path in the trash dialog.
func (r *rig) entry(path string) ui.AccessInfo {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Name == path && a.Bounds.H >= 40 {
			return a
		}
	}
	r.t.Fatalf("no entry %q", path)
	return ui.AccessInfo{}
}

func TestTrashDialog(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.set.IDEConfirmFileDelete.Set(false)
	r.menu("README.md", "删除")
	r.menu("docs", "删除")
	r.tt.Advance(10 * time.Second)
	r.click("更多文件操作")
	r.click("回收区…")
	for _, want := range []string{"回收区", "README.md", "docs", "占用"} {
		r.has(want, true)
	}
	r.clickAt(r.entry("docs"))
	r.click("恢复所选")
	if !slices.Equal(r.trash(), []string{"README.md"}) || r.onDisk("docs/guide.md") == "" {
		t.Fatalf("trash %q", r.trash())
	}
	r.has("docs", true)
	r.click("清空回收区")
	r.has("清空回收区？", true)
	r.click("清空")
	if len(r.trash()) != 0 {
		t.Fatalf("trash %q", r.trash())
	}
	r.click("更多文件操作")
	r.click("回收区…")
	r.has("回收区是空的", true)
}

func TestOldNodeSaysSo(t *testing.T) {
	r := newRig(t, 1400, 800)
	fixture.OldFileOps(r.act)
	r.open()
	r.menu("README.md", "重命名")
	r.tt.Type("X")
	r.tt.Key(0, ui.KeyEnter)
	r.settle()
	r.has("这台机器的节点版本过旧，升级节点后可用", true)
	r.menu("README.md", "删除")
	r.has("这台机器的节点版本过旧，升级节点后可用", true)
	r.has("移到回收区？", false)
	r.element("README.md")
}
