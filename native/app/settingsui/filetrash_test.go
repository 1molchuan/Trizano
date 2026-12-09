package settingsui

// Deleting files in the explorer, two rows of the IDE page:
//
//  1. "删除前确认" is this device's switch (TestConfirmFileDeleteIsADeviceSetting).
//  2. "回收区保留天数" is the machines', unified: it shows what most of them
//     hold (7 days when a machine says nothing), changing it writes the
//     machines that held the old value, and 个性化 lists the machines, each
//     with its own (TestTrashDaysAreUnified).

import (
	"testing"

	"github.com/egoist/mygo/ui"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func trashDaysOf(e *env, id string) *int32 { return node(e.m, id).Settings.Peek().TrashRetentionDays }

func TestConfirmFileDeleteIsADeviceSetting(t *testing.T) {
	e := fleetWindow(t, "/?settings=ide")
	e.expand("文件")
	e.has("删除前确认")
	on := func() bool { a, _ := e.tt.AccessByRole(ui.RoleSwitch, "删除前确认"); return a.Checked }
	if !on() || !e.set.IDEConfirmFileDelete.Peek() {
		t.Fatal("the asking is off by default")
	}
	e.press(ui.RoleSwitch, "删除前确认")
	if e.set.IDEConfirmFileDelete.Peek() || on() {
		t.Error("the switch did not turn it off")
	}
}

func TestTrashDaysAreUnified(t *testing.T) {
	e := fleetWindow(t, "/?settings=ide")
	e.expand("文件")
	e.has("回收区保留天数", "7 天")
	editSettings(e.m, "mac-mini", func(ns *nodev1.NodeSettings) { d := int32(30); ns.TrashRetentionDays = &d })
	e.settle()
	e.has("个性化 · 1")
	e.click("回收区保留期")
	e.click("14 天")
	// The three that held the unified value take the new one, the Mac mini
	// keeps its own.
	for id, want := range map[string]int32{"mac-mini": 30, "vps": 14, "win": 14, "ubuntu": 14} {
		if got := trashDaysOf(e, id); got == nil || *got != want {
			t.Errorf("%s keeps for %v, want %d", id, got, want)
		}
	}
	e.press(ui.RoleButton, "个性化：文件")
	named := map[string]bool{}
	for _, a := range e.tt.AccessAll() {
		named[a.Name] = true
	}
	for _, name := range []string{"Mac mini", "VPS", "Windows 台式机", "Ubuntu (WSL)"} {
		if !named[name+" 回收区保留期"] {
			t.Errorf("no select of %s", name)
		}
	}
	e.press(ui.RoleButton, "跟随统一设置")
	if got := trashDaysOf(e, "mac-mini"); got == nil || *got != 14 {
		t.Errorf("the Mac mini keeps for %v after following", got)
	}
}
