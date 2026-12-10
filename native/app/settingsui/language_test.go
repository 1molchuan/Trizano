package settingsui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// IDE → 语言服务 has three rows: the device's switch, and the machines'
// servers at once and memory, unified, which a machine with its own keeps
// as 个性化 tells.
func TestLanguageServiceRows(t *testing.T) {
	e := fleetWindow(t, "/?row=language-server-memory&settings=ide")
	e.has("语言服务", "启用语言服务", "同时运行的语言服务器数", "单个语言服务器的内存上限", "4 个", "4 GB")

	editSettings(e.m, "vps", func(ns *nodev1.NodeSettings) { ns.MaxLanguageServers = 2 })
	e.has("个性化 · 1")
	e.press(ui.RolePopUpButton, "同时运行的语言服务器数")
	e.click("8 个")
	e.settle()
	for id, want := range map[string]int32{"mac-mini": 8, "vps": 2, "win": 8, "ubuntu": 8} {
		if got := node(e.m, id).Settings.Peek().GetMaxLanguageServers(); got != want {
			t.Errorf("%s runs %d servers at once, want %d", id, got, want)
		}
	}
	e.press(ui.RolePopUpButton, "单个语言服务器的内存上限")
	e.click("8 GB")
	e.settle()
	if got := node(e.m, "mac-mini").Settings.Peek().GetLanguageServerMemoryLimit(); got != 8<<30 {
		t.Errorf("limit %d, want 8 GiB", got)
	}

	e.press(ui.RoleSwitch, "启用语言服务")
	if e.set.EditorLanguageServices.Peek() {
		t.Error("the switch left the language services on")
	}
}

// TestInlayHintsRowIsFound: the search finds the row of the inlay hints,
// which opens its section and lights it; it starts off.
func TestInlayHintsRowIsFound(t *testing.T) {
	e := window(t, 1200, 900, "/?settings=general")
	e.typeIn("搜索设置", "内联提示")
	e.click("显示内联提示")
	e.at("/?row=editor-inlay-hints&settings=ide")
	e.has("收起 语言服务", "显示内联提示")
	if _, ok := e.tt.NextTimer(); !ok {
		t.Error("the row is not lit")
	}
	if e.set.EditorInlayHints.Peek() {
		t.Error("the hints start on")
	}
	e.press(ui.RoleSwitch, "显示内联提示")
	if !e.set.EditorInlayHints.Peek() {
		t.Error("the switch left the hints off")
	}
}
