package settingsui

import "testing"

func TestTheTerminalTitleRowIsFound(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	e.typeIn("搜索设置", "跟随")
	e.has("终端标签跟随程序标题")
	e.click("终端标签跟随程序标题")
	e.at("/?row=terminal-follow-title&settings=terminal")
}
