package settingsui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/theme"
)

func terminal(p *page) {
	set := p.set
	p.section("", "终端", nil, func() {
		p.numberRow("terminal-font-size", "字号", "改动立即作用到所有打开的终端。", set.TerminalFontSize)
		p.inputRow("terminal-font-family", "字体", "这台设备上装了的等宽字体名，留空同代码字体。", set.TerminalFontFamily, "默认（同代码字体）")
		segmentedRow(p, "terminal-cursor-style", "光标样式", "", set.TerminalCursorStyle, "块", "竖线", "下划线")
		p.switchRow("terminal-cursor-blink", "光标闪烁", "", set.TerminalCursorBlink)
		selectRow(p, "terminal-scrollback", "回滚行数", "每个终端保留的历史行数。", set.TerminalScrollback, "1,000", "5,000", "10,000", "50,000")
	})
}

func diffs(p *page) {
	set := p.set
	p.section("", "差异", nil, func() {
		segmentedRow(p, "diff-layout", "布局", "Git 窗格的显示方式；窗格窄于 768px 时总是统一。", set.DiffLayout, "统一", "并排")
		p.switchRow("diff-word-diff", "词级差异", "在改动行内高亮具体增删的词元。", set.DiffWordDiff)
		p.switchRow("diff-ignore-whitespace", "忽略空白改动", "只改了空格、缩进或换行的行不算改动。", set.DiffIgnoreWhitespace)
		p.switchRow("diff-collapsed", "文件默认折叠", "Git 窗格里每个文件一开始折叠，只显示文件名和增删行数。", set.DiffCollapsed)
	})
}

func ide(p *page) {
	set := p.set
	p.section("", "工作台布局", func() {
		ui.Button("").Label("打开 settings.json").Style(theme.Outline, p.xs()).OnClick(p.hooks.OpenSettingsJSON).Children(func() {
			ui.Text("打开 settings.json")
			icon.Of(icon.ArrowUpRight, 14)
		})
	}, func() {
		selectRow(p, "ide-activity-bar-location", "活动栏位置", "资源管理器、搜索、源代码管理等视图图标的摆放位置。", set.IDEActivityBarLocation, "顶部横排", "左侧竖栏", "隐藏")
		segmentedRow(p, "ide-side-bar-location", "主侧栏位置", "主侧栏与智能体对话栏的左右排布。", set.IDESideBarLocation, "左侧", "右侧")
		p.switchRow("ide-status-bar-visible", "显示状态栏", "在 IDE 窗口底部显示机器状态、分支与编辑器信息。", set.IDEStatusBarVisible)
		selectRow(p, "ide-menu-bar-visibility", "菜单栏显示", "顶栏文件、编辑、查看等菜单的显示方式。", set.IDEMenuBarVisibility, "常规", "紧凑", "隐藏")
		p.switchRow("ide-aux-default-visible", "默认显示对话栏", "打开 IDE 窗口时默认展开智能体对话栏。", set.IDEAuxDefaultVisible)
		p.switchRow("ide-panel-default-visible", "默认显示终端面板", "打开 IDE 窗口时默认展开底部终端面板。", set.IDEPanelDefaultVisible)
	})
	p.fileOps()
	p.section("", "内置编辑器", nil, func() {
		selectRow(p, "editor-tab-size", "缩进宽度", "每个制表位对应的空格数。文件已有缩进时按文件自己的来，这里只在看不出来时生效。", set.EditorTabSize, "2 格", "4 格", "8 格")
		p.switchRow("editor-insert-spaces", "使用空格缩进", "按 Tab 键时插入空格，关闭则插入制表符。同样只在看不出文件用哪种缩进时生效。", set.EditorInsertSpaces)
		p.switchRow("editor-minimap", "小地图", "在编辑器右侧显示代码缩略图。", set.EditorMinimap)
		p.switchRow("editor-sticky-scroll", "粘性滚动", "滚动时在顶部固定当前所在的作用域标题。", set.EditorStickyScroll)
		p.switchRow("editor-blame", "行内 Git blame", "在光标所在行的末尾显示最后改动这一行的人、时间和提交说明。", set.EditorBlame)
		p.switchRow("editor-change-marks", "行号旁的改动标记", "在行号旁用色条标出相对暂存区新增、修改和删除的行。", set.EditorChangeMarks)
		selectRow(p, "ide-close-unsaved", "关闭未保存的标签时", "关闭有未保存修改的标签时先询问，或直接保存、直接放弃；退出应用和关闭网页时始终询问。", set.IDECloseUnsaved, "询问", "直接保存", "直接放弃")
		selectRow(p, "ide-preview-image-side", "图片预览的最大边长", "放大查看时，长边超过它的图缩小后显示，并标出原图尺寸；不限制则按原图解码，大图占内存很多。对之后打开的图生效。", set.IDEPreviewImageSide, "2048 像素", "4096 像素", "8192 像素", "不限制")
	})
	p.discardBackup()
	p.languageServices()
}

// The shortcuts' groups in order, and where each works.
var (
	bindingGroups = []string{"通用", "会话", "窗格", "输入框", "终端"}
	whenText      = map[keys.When]string{keys.Always: "任何时候", keys.NotTerminal: "终端外", keys.InTerminal: "终端内"}
)

var (
	// The note atop the shortcuts: px-3 (px-4 from sm), text-xs muted; a
	// group's title mb-3.
	note       = s.Of(theme.TextXS, muted)
	groupTitle = s.Of(sectionTitle, s.Margin(0, 0, 12, 0))
	// A shortcut: py-2.5 gap-4, text-sm; its keys in a column of 9rem and
	// where it works in one of 6rem from sm, hidden under it.
	bindingRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(16), s.PaddingY(10), theme.TextSM)
	bindingKeys = s.Of(s.Direction(s.Horizontal), s.NoShrink(true))
	bindingWhen = s.Of(s.Width(96), s.NoShrink(true), theme.TextXS, muted)
)

// keybindings is the table of the shortcuts, read only (KeybindingSettings).
func keybindings(p *page) {
	pad := pick(p.sm, padWide, padNarrow)
	p.rows["keybindings"] = ui.Column().Style(s.Gap(32), s.When(p.flashes("keybindings"), flash)).Children(func() {
		ui.Text("浏览器自己占用 Ctrl+N、Ctrl+T、Ctrl+W 和 Mac 上的 ⌘⇧[、⌘⇧] 等，所以这里不用它们。").Style(note, pad)
		for _, g := range bindingGroups {
			ui.Column().Children(func() {
				ui.Text(g).Style(groupTitle, pad)
				p.group(func() {
					for _, b := range keys.Bindings {
						if b.Group != g {
							continue
						}
						ui.Row().Style(bindingRow, pad).Children(func() {
							ui.Text(b.Title).Style(navTitle)
							ui.Row().Style(bindingKeys, pick(p.sm, s.Width(144), s.Width(s.Auto))).Children(func() { palette.Kbd(b.Keys) })
							ui.Text(whenText[b.When]).Style(bindingWhen).Hidden(func() bool { return !p.sm() })
						})
					}
				})
			})
		}
	})
}
