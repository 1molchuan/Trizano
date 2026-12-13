package discussion

import (
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
)

// menu opens the ⋯ of the nth mode of the title (from 0).
func (r *rig) menu(mode string, nth ...int) {
	r.t.Helper()
	var at []ui.Rect
	for _, a := range r.tt.AccessAll() {
		if a.Name == mode+" 更多操作" {
			at = append(at, a.Bounds)
		}
	}
	i := 0
	if len(nth) > 0 {
		i = nth[0]
	}
	if i >= len(at) {
		r.t.Fatalf("no menu %d of %q among %d", i, mode, len(at))
	}
	r.tt.ClickAt(ui.Point{X: at[i].X + at[i].W/2, Y: at[i].Y + at[i].H/2})
	r.tt.Frame()
}

func TestModeMenus(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	all := []string{"自定义此模式", "基于此新建模式", "在 IDE 中编辑", "删除模式", "恢复默认", "复制到当前仓库以编辑", "用户级配置位于工作区外"}
	for mode, want := range map[string][]string{
		"圆桌会诊":  {"自定义此模式", "基于此新建模式"},
		"故障分诊":  {"在 IDE 中编辑", "基于此新建模式", "删除模式"},
		"一页纸简报": {"复制到当前仓库以编辑", "用户级配置位于工作区外"},
	} {
		r.menu(mode)
		for _, item := range all {
			if r.labelled(item) != slices.Contains(want, item) {
				t.Errorf("%s: %q offered: %v", mode, item, !slices.Contains(want, item))
			}
		}
		r.tt.Key(0, ui.KeyEscape)
		r.tt.Frame()
	}
	// A copy of a built-in mode is put back, not deleted.
	r.menu("圆桌会诊")
	r.click("自定义此模式")
	r.click("创建并编辑")
	r.menu("圆桌会诊", 1)
	if !r.labelled("恢复默认") || r.labelled("删除模式") || !r.labelled("在 IDE 中编辑") {
		t.Errorf("texts %q", r.tt.Texts())
	}
}

func TestOverrideMode(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.menu("圆桌会诊")
	r.click("自定义此模式")
	r.has("将在当前仓库 .trizano/ 创建「圆桌会诊」的覆盖副本。后续内置模式更新不会自动合并，随时可「恢复默认」；已有讨论室不受影响。", true)
	r.click("取消")
	if len(r.asked.creates) != 0 {
		t.Fatalf("created before the answer: %v", r.asked.creates)
	}
	r.menu("圆桌会诊")
	r.click("自定义此模式")
	r.click("创建并编辑")
	if len(r.asked.creates) != 1 || r.asked.creates[0].GetFrom() != "committee" || !r.asked.creates[0].GetOverride() || r.asked.creates[0].GetWorkspace() != "workspaces/trizano" {
		t.Fatalf("creates %v", r.asked.creates)
	}
	// What it made does not await review as a change of the person's.
	if len(r.asked.accepted) != 1 || !slices.Equal(r.asked.accepted[0], []string{".trizano/discussion-modes.json", ".trizano/modes/committee.star"}) {
		t.Errorf("accepted %v", r.asked.accepted)
	}
	if len(r.hooks) != 1 || r.hooks[0] != "edit mac-mini workspaces/trizano .trizano/modes/committee.star 0 committee" {
		t.Errorf("hooks %q", r.hooks)
	}
	r.has("已自定义", true)
	// A user's mode is copied under its own words.
	r.menu("一页纸简报")
	r.click("复制到当前仓库以编辑")
	r.has("将在当前仓库 .trizano/ 创建用户级模式「一页纸简报」的副本，在这个仓库里替代用户级版本。之后对用户级版本的修改不会同步到这个副本，删除副本即可恢复使用用户级版本；已有讨论室不受影响。", true)
}

func TestDeleteAndRestore(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	wsKey := layout.WsKey("mac-mini", "workspaces/trizano")
	open := func(paths ...string) {
		r.room.panes.SetFiles(wsKey, func(f *layout.FilesState) { f.Tabs = slices.Clone(paths) })
	}
	tabs := func() []string { return ui.Untrack(func() []string { return r.room.panes.Files(wsKey).Tabs }) }
	open(".trizano/modes/triage.star", ".trizano/discussion-modes.json", "README.md")
	r.menu("故障分诊")
	r.click("删除模式")
	r.has("将从 .trizano/discussion-modes.json 删除「故障分诊」及其未被引用的脚本文件；已有讨论室不受影响。", true)
	r.click("删除")
	if len(r.asked.deletes) != 1 || r.asked.deletes[0].GetId() != "triage" {
		t.Fatalf("deletes %v", r.asked.deletes)
	}
	r.has("故障分诊", false)
	// The script's tab closes; the manifest stays while another workspace mode is left.
	if !slices.Equal(tabs(), []string{".trizano/discussion-modes.json", "README.md"}) {
		t.Errorf("tabs %v", tabs())
	}
	// A copy of a built-in mode is put back, which asks in other words.
	r.menu("圆桌会诊")
	r.click("自定义此模式")
	r.click("创建并编辑")
	r.has("已自定义", true)
	r.menu("圆桌会诊", 1)
	r.click("恢复默认")
	r.has("将从 .trizano/discussion-modes.json 移除「圆桌会诊」的覆盖并恢复内置版本；已有讨论室不受影响。", true)
	r.click("恢复默认")
	if len(r.asked.deletes) != 2 || r.asked.deletes[1].GetId() != "committee" {
		t.Fatalf("deletes %v", r.asked.deletes)
	}
	r.has("已自定义", false)
}

func TestRepairBrokenMode(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.click("在 IDE 中修复")
	if len(r.hooks) != 1 || r.hooks[0] != "edit mac-mini workspaces/trizano .trizano/modes/broken.star 12 broken" {
		t.Errorf("hooks %q", r.hooks)
	}
}

func TestCreateModeWithAgent(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.click("新建自定义模式")
	r.has("新建讨论模式", true)
	r.has("讨论流程描述", true)
	if !r.disabled("打开 IDE 开始编写") {
		t.Error("it opens the IDE with nothing to write")
	}
	r.type_("讨论流程描述输入", "  安全红蓝对抗 ")
	if r.disabled("打开 IDE 开始编写") {
		t.Fatal("it waits still")
	}
	r.click("打开 IDE 开始编写")
	want := "author mac-mini workspaces/trizano " + ManifestPath + " " + AuthorPrompt("安全红蓝对抗")
	if len(r.hooks) != 1 || r.hooks[0] != want {
		t.Errorf("hooks %q, want %q", r.hooks, want)
	}
	r.has("新建讨论模式", false)
}

func TestCreateModeManually(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.menu("圆桌会诊")
	r.click("基于此新建模式")
	r.has("模板", true)
	idOf := func() string { return textOf(t, r, "模式 ID 输入") }
	if idOf() != "committee-custom" || !r.disabled("创建并在 IDE 中打开") {
		t.Fatalf("id %q; texts %q", idOf(), r.tt.Texts())
	}
	r.pickOf("模板选择", "正反辩论")
	if idOf() != "oxford-custom" {
		t.Errorf("id %q", idOf())
	}
	r.type_("模式名称输入", "安全红蓝")
	r.type_("模式 ID 输入", "x")
	r.pickOf("模板选择", "空白骨架")
	if idOf() != "oxford-customx" {
		t.Errorf("a typed id was replaced: %q", idOf())
	}
	// A refusal stays in the dialog, whose button is back.
	r.asked.failCreate = errors.New("磁盘已满")
	r.click("创建并在 IDE 中打开")
	r.has("磁盘已满", true)
	if r.disabled("创建并在 IDE 中打开") || len(r.hooks) != 0 {
		t.Errorf("hooks %q", r.hooks)
	}
	r.asked.failCreate = nil
	// The node refuses an id a mode has already.
	if err := r.tt.Focus("模式 ID 输入"); err != nil {
		t.Fatal(err)
	}
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.tt.Type("triage")
	r.click("创建并在 IDE 中打开")
	r.has("模式 triage 已存在", true)
	r.type_("模式 ID 输入", "2")
	r.click("创建并在 IDE 中打开")
	last := r.asked.creates[len(r.asked.creates)-1]
	if last.GetFrom() != "" || last.GetOverride() || last.GetId() != "triage2" || last.GetTitle() != "安全红蓝" {
		t.Errorf("created %v", last)
	}
	if len(r.hooks) != 1 || r.hooks[0] != "edit mac-mini workspaces/trizano .trizano/modes/triage2.star 0 triage2" {
		t.Errorf("hooks %q", r.hooks)
	}
	r.has("模式名称", false)
	r.has("安全红蓝", true)
}

// textOf is what a field holds.
func textOf(t *testing.T, r *rig, label string) string {
	t.Helper()
	a, ok := r.tt.AccessNamed(label)
	if !ok {
		t.Fatalf("no %q in %q", label, r.tt.Texts())
	}
	return a.Value
}

func TestNoWorkspace(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	ui.Untrack(func() int { r.workspace.Set(""); return 0 })
	r.tt.Frame()
	r.has("圆桌会诊", false)
	r.has("请先选择工作区", true)
	if !r.disabled("新建自定义模式") || r.room.Hint() != "没有可用的讨论模式" || r.room.Ready() {
		t.Errorf("hint %q", r.room.Hint())
	}
}

func TestModesLoading(t *testing.T) {
	r := newRig(t, 1200, 1400, func(r *rig) { r.active = ui.NewSignal(false) })
	if r.asked.lists != 0 {
		t.Fatalf("listed for a single agent: %d", r.asked.lists)
	}
	ui.Untrack(func() int { r.active.Set(true); return 0 })
	r.tt.Frame()
	if r.asked.lists != 1 {
		t.Fatalf("lists %d", r.asked.lists)
	}
	r.has("圆桌会诊", true)
	// Another workspace is listed on its own, and has no draft of the other's.
	ui.Untrack(func() int { r.workspace.Set("workspaces/notes"); return 0 })
	r.tt.Frame()
	if r.asked.lists != 2 {
		t.Errorf("lists %d", r.asked.lists)
	}
	// The window back from the IDE lists again, as the scripts may have changed.
	r.tt.SetWindowActive(false)
	r.tt.SetWindowActive(true)
	if r.asked.lists != 3 {
		t.Errorf("lists %d after the window came back", r.asked.lists)
	}
}
