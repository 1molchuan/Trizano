package settingsui

// The backup of what a discard throws away, one row on the IDE page, unified
// as the naming of sessions is: a switch and, while it is on, how many days.
// Only machines whose settings tell the days (a node that knows the backup)
// count.
//
//  1. The row shows the value most such machines hold, the days beside the
//     switch while on; 个性化 counts the machines that differ, an older
//     machine not among them (TestDiscardBackupRowIsUnified).
//  2. Changing the unified days saves to the machines holding the old value
//     and not to the personal one nor to an older machine
//     (TestDiscardBackupUnifiedWritesFollowersOnly).
//  3. 个性化 lists the machines with their own controls; one's "跟随统一设置"
//     gives it the unified value (TestDiscardBackupPersonalizes).

import (
	"testing"

	"github.com/egoist/mygo/ui"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	backupSwitch = "启用 丢弃改动前备份"
	backupDaysOf = "丢弃备份保留天数"
)

func daysOf(e *env, id string) *int32 { return node(e.m, id).Settings.Peek().DiscardBackupDays }

func TestDiscardBackupRowIsUnified(t *testing.T) {
	e := fleetWindow(t, "/?settings=ide")
	e.expand("源代码管理")
	e.has("丢弃改动前备份", "源代码管理")
	if !e.tt.Checked(backupSwitch) {
		t.Fatal("the backup shows off, three of four keep it")
	}
	e.has("7 天", "个性化 · 1")
	// An older machine, whose settings do not tell, is not counted.
	editSettings(e.m, "win", func(ns *nodev1.NodeSettings) { ns.DiscardBackupDays = nil })
	e.settle()
	e.has("个性化 · 1")
	editSettings(e.m, "ubuntu", func(ns *nodev1.NodeSettings) { ns.DiscardBackupDays = nil })
	editSettings(e.m, "vps", func(ns *nodev1.NodeSettings) { ns.DiscardBackupDays = nil })
	e.settle()
	// The sections beside it keep their buttons; this one has none.
	if _, ok := e.tt.AccessByRole(ui.RoleButton, "个性化：源代码管理"); ok {
		t.Fatal("个性化 shows with one machine left to back up")
	}
}

func TestDiscardBackupUnifiedWritesFollowersOnly(t *testing.T) {
	e := fleetWindow(t, "/?settings=ide")
	e.expand("源代码管理")
	editSettings(e.m, "win", func(ns *nodev1.NodeSettings) { ns.DiscardBackupDays = nil })
	e.settle()
	e.scroll(2000)
	e.click(backupDaysOf)
	e.click("14 天")
	for id, want := range map[string]int32{"mac-mini": 14, "vps": 14, "ubuntu": 0} {
		if got := daysOf(e, id); got == nil || *got != want {
			t.Errorf("%s keeps for %v, want %d", id, got, want)
		}
	}
	if daysOf(e, "win") != nil {
		t.Error("an older machine was written")
	}
	// Turned off, the machines that held the unified value keep none.
	e.press(ui.RoleSwitch, backupSwitch)
	for id, want := range map[string]int32{"mac-mini": 0, "vps": 0, "ubuntu": 0} {
		if got := daysOf(e, id); got == nil || *got != want {
			t.Errorf("%s keeps for %v, want %d", id, got, want)
		}
	}
	if e.tt.Checked(backupSwitch) {
		t.Error("the switch is still on")
	}
}

func TestDiscardBackupPersonalizes(t *testing.T) {
	e := fleetWindow(t, "/?settings=ide")
	e.expand("源代码管理")
	e.scroll(2000)
	e.press(ui.RoleButton, "个性化：源代码管理")
	for _, name := range []string{"Mac mini", "VPS", "Windows 台式机", "Ubuntu (WSL)"} {
		if _, ok := e.tt.AccessByRole(ui.RoleSwitch, "启用 "+name+" 丢弃改动前备份"); !ok {
			t.Errorf("no switch of %s", name)
		}
	}
	if e.tt.Checked("启用 Ubuntu (WSL) 丢弃改动前备份") || !e.tt.Checked("启用 Windows 台式机 丢弃改动前备份") {
		t.Error("a machine's switch is not its own")
	}
	if n := e.count("跟随统一设置"); n != 1 {
		t.Fatalf("%d follow buttons, want the Ubuntu one's", n)
	}
	e.scroll(4000)
	e.press(ui.RoleButton, "跟随统一设置")
	if got := daysOf(e, "ubuntu"); got == nil || *got != 7 {
		t.Errorf("Ubuntu keeps for %v after following", got)
	}
	e.has("个性化")
	e.lacks("个性化 · 1")
}
