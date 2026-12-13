package settingsui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// IDE → 格式化 has the device's switch of formatting on saving, off as it is
// first, and a line that says where the default formatter of a kind of file is
// chosen.
func TestFormatRows(t *testing.T) {
	e := window(t, 900, 700, "/?row=format-on-save&settings=ide")
	e.has("格式化", "保存时格式化", "默认格式化器", "编辑 → 用…格式化")
	if e.set.FormatOnSave.Peek() {
		t.Fatal("formatting on saving is on by default")
	}
	e.press(ui.RoleSwitch, "保存时格式化")
	if !e.set.FormatOnSave.Peek() {
		t.Error("the switch left it off")
	}
	e.press(ui.RoleSwitch, "保存时格式化")
	if e.set.FormatOnSave.Peek() {
		t.Error("the switch left it on")
	}
}
