package keys

import (
	"fmt"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The IDE's commands, which its menu bar and its command palette list:
// web/src/lib/commands.ts, its table without the IDE's state. Only commands
// that work are in it. A command's Keys are those of its action in the table
// in use (KeysOf): a command with keys is an action of the table too, a row of
// Bindings or of editorCommands.

// IdeMenu is a menu of the IDE's menu bar.
type IdeMenu string

// IdeMenus are the menus in the bar's order.
var IdeMenus = []struct {
	ID    IdeMenu
	Label string
}{{"file", "文件"}, {"edit", "编辑"}, {"selection", "选择"}, {"view", "查看"}, {"go", "转到"}, {"run", "运行"}, {"terminal", "终端"}, {"help", "帮助"}}

// IdeView is a view of the IDE's side bar.
type IdeView string

const (
	ViewFiles      IdeView = "files"
	ViewSearch     IdeView = "search"
	ViewReview     IdeView = "review"
	ViewGit        IdeView = "git"
	ViewExtensions IdeView = "extensions"
)

// IdeCommand is a command of the IDE's menus.
type IdeCommand struct {
	ID   string
	Menu IdeMenu
	// Group is the command's group in its menu: a separator shows where it
	// changes. A command with a Sub is in that submenu of the menu, which
	// stands in the group of its first command; Part is the command's group
	// in the submenu.
	Group              int
	Sub                string
	Part               int
	Title, Hint, Badge string
	Keywords           []string
	Keys               string
	Checked, Disabled  bool
	NoPalette          bool // left out of the command palette
	Run                func()
}

// IdeContext is what the IDE's commands depend on.
type IdeContext struct {
	HasWorkspace, HasActiveTab, HasEditor, IsMarkdown bool
	// HasOutline says the open file has headings to go to, or symbols:
	// OutlineSymbols.
	HasOutline, OutlineSymbols             bool
	TabCount                               int
	CanBack, CanForward                    bool
	Sidebar, Panel, Aux, CodeWrap, Minimap bool
	FileScripts, WorkspaceScripts          []*nodev1.ProjectScript
	// CanFetch, CanPull and CanPush say the work tree can do what each one
	// names now: there is a repository, an upstream, a branch, and no other
	// remote operation under way.
	CanFetch, CanPull, CanPush bool
	Actions                    IdeActions
}

// IdeActions are what the IDE's commands do.
type IdeActions struct {
	NewFile, OpenProject, OpenFolder, SaveFile, SaveAllFiles, CloseTab, CloseAllTabs func()
	// EditorAction runs an action of the editor, by its Monaco id or by the
	// name of a command of MyGo's editor.
	EditorAction                                               func(id string)
	OpenPalette                                                func()
	ShowView                                                   func(IdeView)
	ToggleSidebar, TogglePanel, ToggleAux                      func()
	ToggleCodeWrap, ToggleMinimap, ToggleMarkdownPreview       func()
	NavBack, NavForward, OpenFilePicker                        func()
	RunFileScript, RunWorkspaceScript                          func(*nodev1.ProjectScript)
	NewTerminal, OpenShortcuts, OpenSettings, OpenSettingsJSON func()
	// FocusOutline puts the keyboard in the outline, GoToHeading lists the
	// open file's headings to go to.
	FocusOutline, GoToHeading func()
	// GitFetch, GitPull and GitPush fetch, fast-forward and push the project's
	// work tree.
	GitFetch, GitPull, GitPush func()
	// RestoreDiscarded opens the dialog to restore files discarded.
	RestoreDiscarded func()
	// OpenTrash shows what was deleted from the project's files.
	OpenTrash func()
}

// ScriptSourceLabels name where a script comes from, as its badge.
var ScriptSourceLabels = map[nodev1.ScriptSource]string{
	nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY: "仓库",
	nodev1.ScriptSource_SCRIPT_SOURCE_NODE:       "本机",
}

// IdeCommands is the IDE's commands in ctx, as the web's buildIdeCommands.
func IdeCommands(ctx IdeContext) []IdeCommand {
	a := ctx.Actions
	editor := func(id string) func() { return func() { a.EditorAction(id) } }
	view := func(v IdeView) func() { return func() { a.ShowView(v) } }
	noWorkspace, noEditor := !ctx.HasWorkspace, !ctx.HasEditor
	runFile := "运行当前文件"
	if len(ctx.FileScripts) == 1 {
		runFile = fmt.Sprintf("运行当前文件（%s）", ctx.FileScripts[0].GetName())
	}
	cmds := []IdeCommand{
		{ID: "file.new", Menu: "file", Group: 1, Title: "新建文件", Keywords: []string{"new", "创建"}, Disabled: noWorkspace, Run: a.NewFile},
		{ID: "file.openProject", Menu: "file", Group: 1, Title: "打开项目…", Keywords: []string{"切换项目", "工作区", "open"}, Run: a.OpenProject},
		{ID: "file.openFolder", Menu: "file", Group: 1, Title: "打开文件夹…", Keywords: []string{"添加工作区", "新建工作区", "folder", "workspace"}, Run: a.OpenFolder},
		{ID: "file.save", Menu: "file", Group: 2, Title: "保存", Keys: KeysOf(FileSave), Keywords: []string{"save"}, Disabled: noEditor, Run: a.SaveFile},
		{ID: "file.saveAll", Menu: "file", Group: 2, Title: "全部保存", Keys: KeysOf(FileSaveAll), Keywords: []string{"save all", "保存全部"}, Disabled: noWorkspace, Run: a.SaveAllFiles},
		{ID: "file.closeTab", Menu: "file", Group: 3, Title: "关闭当前标签", Keywords: []string{"close", "tab"}, Disabled: !ctx.HasActiveTab, Run: a.CloseTab},
		{ID: "file.closeAllTabs", Menu: "file", Group: 3, Title: "关闭全部标签", Keywords: []string{"close all"}, Disabled: ctx.TabCount == 0, Run: a.CloseAllTabs},

		{ID: "edit.undo", Menu: "edit", Group: 1, Title: "撤销", Keys: KeysOf("editor.undo"), Disabled: noEditor, Run: editor("undo")},
		{ID: "edit.redo", Menu: "edit", Group: 1, Title: "重做", Keys: KeysOf("editor.redo"), Disabled: noEditor, Run: editor("redo")},
		{ID: "edit.find", Menu: "edit", Group: 2, Title: "查找", Keys: KeysOf("editor.find"), Keywords: []string{"find", "搜索"}, Disabled: noEditor, Run: editor("actions.find")},
		{ID: "edit.replace", Menu: "edit", Group: 2, Title: "替换", Keys: KeysOf("editor.findReplace"), Keywords: []string{"replace"}, Disabled: noEditor, Run: editor("editor.action.startFindReplaceAction")},

		{ID: "edit.convertIndentToSpaces", Menu: "edit", Group: 6, Title: "将缩进转换为空格", Keys: KeysOf(ConvertIndentToSpaces), Keywords: []string{"convert indentation", "indent", "tab", "制表符", "缩进"}, Disabled: noEditor, Run: func() { Run(ConvertIndentToSpaces) }},
		{ID: "edit.convertIndentToTabs", Menu: "edit", Group: 6, Title: "将缩进转换为制表符", Keys: KeysOf(ConvertIndentToTabs), Keywords: []string{"convert indentation", "indent", "space", "空格", "缩进"}, Disabled: noEditor, Run: func() { Run(ConvertIndentToTabs) }},
		{ID: "edit.restoreDiscarded", Menu: "edit", Group: 3, Title: "恢复已丢弃的文件…", Keywords: []string{"discard", "restore", "git", "撤销丢弃", "找回", "备份"}, Disabled: noWorkspace, Run: a.RestoreDiscarded},

		{ID: "selection.selectAll", Menu: "selection", Group: 1, Title: "全选", Keys: KeysOf("editor.selectAll"), Disabled: noEditor, Run: editor("editor.action.selectAll")},
		{ID: "selection.nextMatch", Menu: "selection", Group: 2, Title: "选择下一个相同词", Keys: KeysOf("editor.selectNext"), Disabled: noEditor, Run: editor("editor.action.addSelectionToNextFindMatch")},
		{ID: "selection.cursorBelow", Menu: "selection", Group: 3, Title: "向下添加光标", Keys: KeysOf("editor.addCursorBelow"), Disabled: noEditor, Run: editor("editor.action.insertCursorBelow")},

		{ID: "view.palette", Menu: "view", Group: 1, Title: "命令面板", Keys: KeysOf(PaletteToggle), NoPalette: true, Run: a.OpenPalette},
		{ID: "view.files", Menu: "view", Group: 2, Title: "资源管理器", Keys: KeysOf(PaneFiles), Keywords: []string{"文件树", "explorer"}, Disabled: noWorkspace, Run: view(ViewFiles)},
		{ID: "view.search", Menu: "view", Group: 2, Title: "搜索", Keywords: []string{"search"}, Disabled: noWorkspace, Run: view(ViewSearch)},
		{ID: "view.review", Menu: "view", Group: 2, Title: "待审阅", Keywords: []string{"review", "改动"}, Disabled: noWorkspace, Run: view(ViewReview)},
		{ID: "view.git", Menu: "view", Group: 2, Title: "源代码管理", Keys: KeysOf(PaneDiff), Keywords: []string{"git", "scm", "更改"}, Disabled: noWorkspace, Run: view(ViewGit)},
		{ID: "view.extensions", Menu: "view", Group: 2, Title: "扩展", Keywords: []string{"extensions", "插件", "脚本"}, Disabled: noWorkspace, Run: view(ViewExtensions)},
		{ID: "view.outline", Menu: "view", Group: 2, Title: "聚焦大纲", Keywords: []string{"outline", "标题", "结构"}, Disabled: noWorkspace, Run: a.FocusOutline},
		{ID: "view.sidebar", Menu: "view", Group: 3, Title: "主侧栏", Keys: KeysOf(SidebarToggle), Checked: ctx.Sidebar, Disabled: noWorkspace, Run: a.ToggleSidebar},
		{ID: "view.panel", Menu: "view", Group: 3, Title: "底部面板", Keys: KeysOf(PaneTerminal), Checked: ctx.Panel, Disabled: noWorkspace, Run: a.TogglePanel},
		{ID: "view.aux", Menu: "view", Group: 3, Title: "对话面板", Keys: KeysOf(PaneToggleArea), Checked: ctx.Aux, Disabled: noWorkspace, Run: a.ToggleAux},
		{ID: "view.wordWrap", Menu: "view", Group: 4, Title: "自动换行", Keywords: []string{"wrap"}, Checked: ctx.CodeWrap, Run: a.ToggleCodeWrap},
		{ID: "view.minimap", Menu: "view", Group: 4, Title: "小地图", Keywords: []string{"minimap"}, Checked: ctx.Minimap, Run: a.ToggleMinimap},
		{ID: "view.zoomIn", Menu: "view", Group: 5, Title: "放大界面", Keys: KeysOf(ZoomIn), Keywords: []string{"zoom in", "缩放", "字号"}, Run: func() { Run(ZoomIn) }},
		{ID: "view.zoomOut", Menu: "view", Group: 5, Title: "缩小界面", Keys: KeysOf(ZoomOut), Keywords: []string{"zoom out", "缩放", "字号"}, Run: func() { Run(ZoomOut) }},
		{ID: "view.zoomReset", Menu: "view", Group: 5, Title: "重置界面缩放", Keys: KeysOf(ZoomReset), Keywords: []string{"zoom reset", "缩放", "字号"}, Run: func() { Run(ZoomReset) }},
		{ID: "view.markdownPreview", Menu: "view", Group: 4, Title: "切换 Markdown 预览", Keywords: []string{"markdown", "preview", "渲染", "源码"}, Disabled: !ctx.IsMarkdown, Run: a.ToggleMarkdownPreview},

		{ID: "go.back", Menu: "go", Group: 1, Title: "返回", Keys: KeysOf(NavBack), Keywords: []string{"后退", "back"}, Disabled: noWorkspace || !ctx.CanBack, Run: a.NavBack},
		{ID: "go.forward", Menu: "go", Group: 1, Title: "前进", Keys: KeysOf(NavForward), Keywords: []string{"forward"}, Disabled: noWorkspace || !ctx.CanForward, Run: a.NavForward},
		{ID: "go.file", Menu: "go", Group: 2, Title: "转到文件", Keys: KeysOf(FilePicker), Keywords: []string{"跳转", "文件"}, Disabled: noWorkspace, Run: a.OpenFilePicker},
		{ID: "go.heading", Menu: "go", Group: 2, Title: map[bool]string{false: "转到文件中的标题…", true: "转到文件中的符号…"}[ctx.OutlineSymbols], Keywords: []string{"heading", "outline", "symbol", "标题", "大纲", "符号"}, Disabled: !ctx.HasOutline, Run: a.GoToHeading},
		{ID: "go.line", Menu: "go", Group: 2, Title: "转到行", Keys: KeysOf("editor.goToLine"), Keywords: []string{"跳转行", "goto line"}, Disabled: noEditor, Run: editor("editor.action.gotoLine")},

		{ID: "run.file", Menu: "run", Group: 1, Title: runFile, Keys: KeysOf(FileRun), Keywords: []string{"脚本", "run"}, Disabled: noWorkspace || len(ctx.FileScripts) == 0, Run: func() {
			if len(ctx.FileScripts) > 0 {
				a.RunFileScript(ctx.FileScripts[0])
			}
		}},
	}
	cmds = append(cmds, editorIdeCommands(noEditor, a.EditorAction)...)
	for _, sc := range ctx.WorkspaceScripts {
		keywords := []string{"任务", "脚本"}
		badge, ok := ScriptSourceLabels[sc.GetSource()]
		if ok {
			keywords = append(keywords, badge)
		}
		cmds = append(cmds, IdeCommand{ID: "run.script:" + sc.GetId(), Menu: "run", Group: 2, Title: "运行 " + sc.GetName(), Hint: sc.GetCommand(), Badge: badge,
			Keywords: keywords, Run: func() { a.RunWorkspaceScript(sc) }})
	}
	if len(ctx.WorkspaceScripts) == 0 {
		cmds = append(cmds, IdeCommand{ID: "run.task", Menu: "run", Group: 2, Title: "运行任务", Disabled: true, NoPalette: true, Run: func() {}})
	}
	git := []string{"git", "同步", "远程"}
	return append(cmds,
		IdeCommand{ID: "file.trash", Title: "回收区…", Keywords: []string{"trash", "删除", "恢复", "回收站", "文件"}, Disabled: noWorkspace, Run: a.OpenTrash},
		IdeCommand{ID: "git.fetch", Title: "Git：获取", Keywords: append([]string{"fetch"}, git...), Disabled: !ctx.CanFetch, Run: a.GitFetch},
		IdeCommand{ID: "git.pull", Title: "Git：拉取", Hint: "只快进", Keywords: append([]string{"pull", "更新"}, git...), Disabled: !ctx.CanPull, Run: a.GitPull},
		IdeCommand{ID: "git.push", Title: "Git：推送", Keywords: append([]string{"push", "发布"}, git...), Disabled: !ctx.CanPush, Run: a.GitPush},
		IdeCommand{ID: "terminal.new", Menu: "terminal", Group: 1, Title: "新建终端", Keys: KeysOf(TerminalNew), Disabled: noWorkspace, Run: a.NewTerminal},
		IdeCommand{ID: "terminal.toggle", Menu: "terminal", Group: 1, Title: "切换终端面板", Keys: KeysOf(PaneTerminal), Disabled: noWorkspace, Run: a.TogglePanel},
		IdeCommand{ID: "help.shortcuts", Menu: "help", Group: 1, Title: "快捷键", Keys: KeysOf(ShortcutsShow), Run: a.OpenShortcuts},
		IdeCommand{ID: "help.settings", Menu: "help", Group: 1, Title: "设置", Keys: KeysOf(SettingsOpen), Keywords: []string{"偏好", "选项"}, Run: a.OpenSettings},
		IdeCommand{ID: "help.settingsJson", Menu: "help", Group: 1, Title: "打开 settings.json", Keywords: []string{"settings.json", "json", "偏好", "配置"}, Disabled: noWorkspace, Run: a.OpenSettingsJSON},
	)
}
