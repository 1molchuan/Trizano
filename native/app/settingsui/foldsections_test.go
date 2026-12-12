package settingsui

// The pages that fold the rest: the IDE's sections, the sidebar's and the
// appearance's switches, the lists cut at five, and the desktop's modes.
//
//  1. The IDE page starts as nine shut heads in order, each saying what is
//     in it, with settings.json to open above them; a press opens one, and the
//     others stay shut.                 TestIDESectionsStartShutAndOpenOnPress
//  2. Which sections are open is kept.  TestIDESectionsOpenStateIsKept
//  3. The search, the palette and any link to a row open the section that
//     holds it.                         TestLinkToAnIDERowOpensItsSection
//  4. "更多显示项" of the sidebar and "自定义颜色" of the appearance start shut,
//     open on a press, and shut on another; a customized color is told.
//                                       TestSidebarAndColorsFoldTheirSwitches
//  5. Up to five devices are all listed; more are five, this one first, and
//     "其余 N 台", which lists all.      TestDevicesAreCutAtFive
//  6. The desktop's page opens the section of its mode: desktop_test.go.

import (
	"testing"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
)

// ideHeads are the sections of the IDE page in order, each with a row inside.
var ideHeads = []struct{ head, desc, row string }{
	{"工作台布局", "活动栏、侧栏、状态栏、菜单栏和默认面板", "活动栏位置"},
	{"内置编辑器", "缩进、小地图、粘性滚动、Vim 模式、关闭未保存的标签和图片预览", "缩进宽度"},
	{"编辑器显示", "行号、空白字符、光标、标尺和缩进线", "显示空白字符"},
	{"代码配色", "语法高亮、编辑器颜色和实时预览", "配色预设"},
	{"文件", "删除文件前的确认和回收区保留天数", "删除前确认"},
	{"源代码管理", "丢弃改动前的备份", "丢弃改动前备份"},
	{"语言服务", "诊断、补全和跳转定义，以及语言服务器的数量和内存", "启用语言服务"},
	{"代码片段", "补全里的片段和用户自己的片段", "在补全里显示片段"},
	{"格式化", "保存时格式化和整理空白，以及默认格式化器", "保存时格式化"},
}

func TestIDESectionsStartShutAndOpenOnPress(t *testing.T) {
	e := fleetWindow(t, "/?settings=ide")
	e.has("打开 settings.json")
	last := e.y("settings.json")
	for _, h := range ideHeads {
		e.has(h.head, h.desc)
		e.has("展开 " + h.head)
		e.lacks(h.row)
		if y := e.y(h.head); y <= last {
			t.Errorf("%s at %v, not under the one before at %v", h.head, y, last)
		} else {
			last = y
		}
	}
	e.click("打开 settings.json")
	if len(e.log) != 1 || e.log[0] != "settings.json" {
		t.Errorf("log %q", e.log)
	}
	e.click("展开 内置编辑器")
	e.has("收起 内置编辑器", "缩进宽度", "Vim 模式")
	e.lacks("活动栏位置", "删除前确认")
	e.click("收起 内置编辑器")
	e.lacks("缩进宽度")
	e.click("展开 代码配色")
	e.click("柔和")
	e.has("实时预览", "sample.java")
	if e.set.CodeColors().Scheme != "soft" {
		t.Fatal("scheme did not change")
	}
	e.click("示例语言")
	e.click("Diff")
	e.has("sample.diff")
}

func TestIDESectionsOpenStateIsKept(t *testing.T) {
	e := window(t, 1200, 1080, "/?settings=ide")
	e.click("展开 格式化")
	e.click("展开 工作台布局")
	f := windowOf(t, 1200, 1080, "/?settings=ide", nil, false)
	f.has("收起 工作台布局", "收起 格式化", "活动栏位置", "保存时格式化")
	f.has("展开 内置编辑器")
	f.lacks("缩进宽度")
}

func TestLinkToAnIDERowOpensItsSection(t *testing.T) {
	e := window(t, 1200, 900, "/?settings=general")
	e.typeIn("搜索设置", "小地图")
	e.click("小地图")
	e.at("/?row=editor-minimap&settings=ide")
	e.has("收起 内置编辑器", "小地图")
	e.lacks("活动栏位置")
	if _, ok := e.tt.NextTimer(); !ok {
		t.Error("the row is not lit")
	}
	// A row of a machine, as the languages' limits are, comes under its section.
	f := window(t, 1200, 900, "/?settings=ide&row=ide-trash-days")
	f.has("收起 文件", "回收区保留天数")
	f.lacks("缩进宽度")
}

func TestSidebarAndColorsFoldTheirSwitches(t *testing.T) {
	e := window(t, 1200, 900, "/?settings=general")
	e.has("显示项", "更多显示项", "侧栏分组", "会话排序", "隐藏子会话")
	e.lacks("显示时间", "显示工作区", "显示机器", "显示分支")
	e.click("更多显示项")
	e.has("显示时间", "显示工作区", "显示机器", "显示分支")
	e.click("更多显示项")
	e.lacks("显示时间")

	f := window(t, 1200, 900, "/?settings=appearance")
	f.has("配色方案", "主题预设", "自定义颜色", "展开自定义颜色")
	f.lacks("系统强调色", "背景底色", "已自定义")
	f.click("展开自定义颜色")
	f.has("系统强调色", "背景底色", "收起自定义颜色")
	f.lacks("已自定义")
	f.click("系统强调色：翠绿")
	f.has("已自定义")
	f.click("收起自定义颜色")
	f.lacks("系统强调色")
	f.has("已自定义")
	theme.Current().Custom.Set(theme.Custom{})
	f.settle()
	f.lacks("已自定义")
}

func TestDevicesAreCutAtFive(t *testing.T) {
	e := window(t, 1200, 900, "/?settings=devices")
	e.has("Trizano Native", "Safari · MacBook", "Pixel 9", "桌面端 · Windows")
	e.lacks("显示全部设备")
	fixture.Crowd(e.m, e.act)
	e.settle()
	// This device first, then the most lately used; the others behind a line.
	shown := []string{"Trizano Native", "桌面端 · macOS", "Pixel 9", "Chrome · 办公室", "Safari · MacBook"}
	last := float32(-1)
	for _, name := range shown {
		if y := e.y(name); y <= last {
			t.Errorf("%s at %v, not under the one before", name, y)
		} else {
			last = y
		}
	}
	e.lacks("iPad", "Firefox · Ubuntu", "Edge · 笔记本", "Pixel 7", "桌面端 · Windows")
	e.has("其余 5 台", "显示全部设备")
	e.scroll(5000)
	e.click("显示全部设备")
	e.has("iPad", "Firefox · Ubuntu", "Edge · 笔记本", "Pixel 7", "桌面端 · Windows", "收起设备")
	e.scroll(5000)
	e.click("收起设备")
	e.lacks("iPad")
}

func TestSearchFindsTheEditorDisplayRowsAndOpensTheirSection(t *testing.T) {
	e := window(t, 1200, 900, "/?settings=general")
	e.typeIn("搜索设置", "标尺")
	e.click("标尺列")
	e.at("/?row=editor-ruler&settings=ide")
	e.has("收起 编辑器显示", "标尺列", "行号", "显示空白字符", "光标形状", "自动换行", "可以滚过最后一行", "缩进参考线")
	e.lacks("缩进宽度", "活动栏位置")
	// The column of wrapping is asked for only once the line is wrapped at one.
	e.lacks("换行列")
	e.set.CodeWrap.Set(true)
	e.set.EditorWrapColumn.Set(100)
	e.settle()
	e.has("换行列")
	f := window(t, 1200, 900, "/?settings=general")
	f.typeIn("搜索设置", "去掉行尾")
	f.click("保存时去掉行尾空白")
	f.at("/?row=trim-on-save&settings=ide")
	f.has("收起 格式化", "保存时补上末尾换行")
}
