package settingsui

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/settings"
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
		p.switchRow("terminal-follow-title", "终端标签跟随程序标题", "没改过名的终端，标签上显示里面的程序设的标题。有的 shell 每出一次提示符就改一次标题，打开后标签名会跟着跳。", set.TerminalFollowTitle)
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

// ide is the IDE's settings, a head to open settings.json and the sections
// each folded in a line of their own. A section that is added later is made
// with p.foldSection and its rows are named in it.
func ide(p *page) {
	p.group(func() {
		p.row(row{id: "ide-settings-json", title: "settings.json", desc: "按 Ctrl+空格查看可用键。支持注释，用 [java]、[go] 等分组单独设置缩进、换行和配色。", control: func() {
			ui.Button("").Label("打开 settings.json").Style(theme.Outline, p.xs()).OnClick(p.hooks.OpenSettingsJSON).Children(func() {
				ui.Text("打开 settings.json")
				icon.Of(icon.ArrowUpRight, 14)
			})
		}})
	})
	p.cardsOf("", "", nil, func() {
		p.workbench()
		p.builtinEditor()
		p.editorDisplay()
		p.codeColors()
		p.fileOps()
		p.discardBackup()
		p.languageServices()
		p.snippets()
		p.formatting()
	})
}

func (p *page) workbench() {
	set := p.set
	p.foldSection(foldSection{
		id: "ide-workbench", title: "工作台布局", desc: "活动栏、侧栏、状态栏、菜单栏和默认面板",
		rows: []string{"ide-activity-bar-location", "ide-side-bar-location", "ide-status-bar-visible", "ide-menu-bar-visibility", "ide-aux-default-visible", "ide-panel-default-visible"},
		body: func() {
			selectRow(p, "ide-activity-bar-location", "活动栏位置", "资源管理器、搜索、源代码管理等视图图标的摆放位置。", set.IDEActivityBarLocation, "顶部横排", "左侧竖栏", "隐藏")
			segmentedRow(p, "ide-side-bar-location", "主侧栏位置", "主侧栏与智能体对话栏的左右排布。", set.IDESideBarLocation, "左侧", "右侧")
			p.switchRow("ide-status-bar-visible", "显示状态栏", "在 IDE 窗口底部显示机器状态、分支与编辑器信息。", set.IDEStatusBarVisible)
			selectRow(p, "ide-menu-bar-visibility", "菜单栏显示", "顶栏文件、编辑、查看等菜单的显示方式。", set.IDEMenuBarVisibility, "常规", "紧凑", "隐藏")
			p.switchRow("ide-aux-default-visible", "默认显示对话栏", "打开 IDE 窗口时默认展开智能体对话栏。", set.IDEAuxDefaultVisible)
			p.switchRow("ide-panel-default-visible", "默认显示终端面板", "打开 IDE 窗口时默认展开底部终端面板。", set.IDEPanelDefaultVisible)
		}})
}

func (p *page) builtinEditor() {
	set := p.set
	p.foldSection(foldSection{
		id: "ide-editor", title: "内置编辑器", desc: "缩进、小地图、粘性滚动、Vim 模式、关闭未保存的标签和图片预览",
		rows: []string{"editor-tab-size", "editor-insert-spaces", "editor-detect-indent", "editor-new-file-eol", "editor-minimap", "editor-sticky-scroll", "editor-blame", "editor-vim", "editor-change-marks", "ide-close-unsaved", "ide-preview-image-side", "ide-markdown-width"},
		body: func() {
			p.numberRow("editor-tab-size", "缩进宽度", "每个制表位对应的空格数，1 到 16。文件已有缩进时按文件自己的来，这里只在看不出来时生效。", set.EditorTabSize)
			p.switchRow("editor-insert-spaces", "使用空格缩进", "按 Tab 键时插入空格，关闭则插入制表符。同样只在看不出文件用哪种缩进时生效。", set.EditorInsertSpaces)
			p.switchRow("editor-detect-indent", "按文件内容检测缩进", "打开文件时看它自己用空格还是制表符、缩进几格，并照着来；关闭后一律用上面两项。", set.EditorDetectIndent)
			selectRow(p, "editor-new-file-eol", "新文件默认换行符", "新建的空文件用哪种换行符；已有内容的文件保持它自己的。", set.EditorNewFileEOL, "LF", "CRLF")
			p.switchRow("editor-minimap", "小地图", "在编辑器右侧显示代码缩略图。", set.EditorMinimap)
			p.switchRow("editor-sticky-scroll", "粘性滚动", "滚动时在顶部固定当前所在的作用域标题。", set.EditorStickyScroll)
			p.switchRow("editor-blame", "行内 Git blame", "在光标所在行的末尾显示最后改动这一行的人、时间和提交说明。", set.EditorBlame)
			p.switchRow("editor-vim", "Vim 模式", "用 Vim 的普通、插入、可视模式处理按键，复制和粘贴走系统剪贴板。带 Ctrl 或 ⌘ 的窗口快捷键照常使用。", set.EditorVim)
			p.switchRow("editor-change-marks", "行号旁的改动标记", "在行号旁用色条标出相对暂存区新增、修改和删除的行。", set.EditorChangeMarks)
			selectRow(p, "ide-close-unsaved", "关闭未保存的标签时", "关闭有未保存修改的标签时先询问，或直接保存、直接放弃；退出应用和关闭网页时始终询问。", set.IDECloseUnsaved, "询问", "直接保存", "直接放弃")
			selectRow(p, "ide-preview-image-side", "图片预览的最大边长", "放大查看时，长边超过它的图缩小后显示，并标出原图尺寸；不限制则按原图解码，大图占内存很多。对之后打开的图生效。", set.IDEPreviewImageSide, "2048 像素", "4096 像素", "8192 像素", "不限制")
			p.markdownWidthRow()
		}})
}

// markdownModerate is the width of a Markdown preview that is neither the
// pane's nor one asked for: what it has always been.
const markdownModerate = 720

// markdownCustom is the width a custom one starts from, wider than a
// moderate one by a fifth.
const markdownCustom = 880

// previewMode is how wide a Markdown preview is, by what its width says.
type previewMode string

const (
	previewModerate previewMode = "moderate"
	previewFull     previewMode = "full"
	previewCustom   previewMode = "custom"
)

// markdownWidthRow is the row of how wide a file's Markdown preview is: its
// readable width, the pane's, or a number of pixels, which is asked for
// beside the choice only while it is the one made.
func (p *page) markdownWidthRow() {
	st := p.set.IDEMarkdownWidth
	custom := ui.NewSignal(false)
	p.row(row{id: "ide-markdown-width", title: "Markdown 预览宽度", desc: "文件的 Markdown 预览有多宽，对话里的消息不受影响。适中是 720 像素；窗格比设定的窄时按窗格的宽度。", setting: dev(p, st), control: func() {
		mode := bridge(func() previewMode {
			switch w := st.Get(); {
			case custom.Get() && w != 0:
				return previewCustom
			case w == 0:
				return previewFull
			case w == markdownModerate:
				return previewModerate
			}
			return previewCustom
		}, func(m previewMode) {
			custom.Set(m == previewCustom)
			switch {
			case m == previewFull:
				st.Set(0)
			case m == previewModerate:
				st.Set(markdownModerate)
			case st.Peek() == 0 || st.Peek() == markdownModerate:
				st.Set(markdownCustom)
			}
		})
		ui.Show(func() bool { return mode.Get() == previewCustom }, func() { number(st, 240, st.Max, "预览宽度（像素）") })
		selectOf(p.shell, mode, choices([]previewMode{previewModerate, previewFull, previewCustom}, "适中", "全宽", "自定义"), "Markdown 预览宽度")
	}})
}

// editorDisplay is the section of how the editor shows its text: all device
// settings, which an editor already open follows at once.
func (p *page) editorDisplay() {
	set := p.set
	p.foldSection(foldSection{
		id: "ide-editor-display", title: "编辑器显示", desc: "行号、空白字符、光标、标尺和缩进线",
		rows: []string{"editor-line-height", "editor-bracket-colors", "editor-line-numbers", "editor-whitespace", "editor-cursor-shape", "editor-ruler", "editor-wrap-column", "editor-scroll-past-end", "editor-indent-guides"},
		body: func() {
			p.numberRow("editor-line-height", "代码行高", "单位为像素，0 跟随字号自动调整。", set.EditorLineHeight)
			p.switchRow("editor-bracket-colors", "彩色括号", "按嵌套深度区分括号颜色。", set.EditorBracketColors)
			selectRow(p, "editor-line-numbers", "行号", "编辑器左侧行号的样式；相对行号按离光标所在行的距离编号。", set.EditorLineNumbers, "显示", "相对行号", "隐藏")
			selectRow(p, "editor-whitespace", "显示空白字符", "空格和制表符显示为点和箭头的范围。", set.EditorWhitespace, "只在选区里", "不显示", "全部", "仅行尾", "除单词间的单个空格")
			selectRow(p, "editor-cursor-shape", "光标形状", "开着 Vim 模式时，普通模式的块和待输入命令的下划线由 Vim 决定，这里只管插入模式和没开 Vim 的时候。", set.EditorCursorShape, "竖线", "块", "下划线")
			p.numberRow("editor-ruler", "标尺列", "在这一列画一条竖线，比如 80；0 是不画。", set.EditorRuler)
			p.wrapRow()
			p.switchRow("editor-scroll-past-end", "可以滚过最后一行", "最后一行可以滚到窗口顶部，下面留白。", set.EditorScrollPastEnd)
			p.switchRow("editor-indent-guides", "缩进参考线", "在缩进的每一级画一条竖线。", set.EditorIndentGuides)
		}})
}

// wrapMode is how the editor wraps its long lines.
type wrapMode string

const (
	wrapOff    wrapMode = "off"
	wrapWindow wrapMode = "window"
	wrapColumn wrapMode = "column"
)

// wrapDevice is the setting of wrapping to its row: the code's wrapping and
// the column it wraps at.
type wrapDevice struct{ set *settings.Settings }

func (d wrapDevice) changed() bool {
	d.set.CodeWrap.Get()
	d.set.EditorWrapColumn.Get()
	return !d.set.CodeWrap.IsDefault() || !d.set.EditorWrapColumn.IsDefault()
}
func (d wrapDevice) reset() {
	d.set.CodeWrap.Set(d.set.CodeWrap.Default())
	d.set.EditorWrapColumn.Set(d.set.EditorWrapColumn.Default())
}

// defaultWrapColumn is the column a wrap at one starts from, as VS Code's.
const defaultWrapColumn = 80

// wrapRow is the row of wrapping: off, at the window's width, or at a column
// (when narrower than the window), which is asked for beside the choice only
// while it is the one made. It sets the code's wrapping, which the page of
// appearance sets too.
func (p *page) wrapRow() {
	set := p.set
	p.row(row{id: "editor-wrap-column", title: "自动换行", desc: "编辑器里的长行折到下一行。按指定列时，窗口比这一列窄就按窗口的宽度折。", setting: wrapDevice{set}, control: func() {
		mode := bridge(func() wrapMode {
			switch {
			case !set.CodeWrap.Get():
				return wrapOff
			case set.EditorWrapColumn.Get() > 0:
				return wrapColumn
			}
			return wrapWindow
		}, func(m wrapMode) {
			set.CodeWrap.Set(m != wrapOff)
			switch {
			case m == wrapWindow:
				set.EditorWrapColumn.Set(0)
			case m == wrapColumn && set.EditorWrapColumn.Peek() == 0:
				set.EditorWrapColumn.Set(defaultWrapColumn)
			}
		})
		ui.Show(func() bool { return mode.Get() == wrapColumn }, func() {
			number(set.EditorWrapColumn, 1, set.EditorWrapColumn.Max, "换行列")
		})
		selectOf(p.shell, mode, choices([]wrapMode{wrapOff, wrapWindow, wrapColumn}, "关", "按窗口宽度", "按指定列"), "自动换行")
	}})
}
