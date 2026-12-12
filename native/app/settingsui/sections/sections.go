// Package sections is the pages of the settings and every row on them, for
// the settings' navigation, its search and the command palette
// (web/src/components/settings/settingsIndex.ts), and how settings open over
// the page (navigation.ts).
package sections

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
)

// Section is a page of the settings.
type Section struct {
	ID, Title string
	Icon      *ui.SVG
}

// Group is a group of the navigation's pages; the first and the last show
// no title.
type Group struct {
	Title    string
	Sections []Section
}

// Groups are the navigation's groups in order (SECTION_GROUPS).
var Groups = []Group{
	{Sections: []Section{
		{"general", "通用", icon.Settings2}, {"appearance", "外观", icon.Palette}, {"chat", "聊天", icon.MessageSquareText},
		{"terminal", "终端", icon.SquareTerminal}, {"diffs", "差异", icon.FileDiff}, {"keybindings", "快捷键", icon.Keyboard},
	}},
	{Title: "代码", Sections: []Section{{"ide", "IDE", icon.AppWindow}, {"workspaces", "工作区", icon.FolderTree}, {"editor", "编辑器", icon.CodeXml}}},
	{Title: "连接", Sections: []Section{{"machines", "机器与智能体", icon.Server}, {"devices", "设备与登录", icon.ShieldCheck}, {"notify", "通知渠道", icon.Bell}}},
	{Sections: []Section{{"archived", "归档", icon.Archive}, {"about", "关于", icon.Info}}},
}

// All are the pages in the navigation's order.
var All = func() []Section {
	var out []Section
	for _, g := range Groups {
		out = append(out, g.Sections...)
	}
	return out
}()

// Renamed are the ids of pages that are part of another now: the agents' and
// the new session's pages are the machines', whose cards hold each machine's
// agents and what a new session starts with.
var Renamed = map[string]string{"agents": "machines", "new-session": "machines"}

// Of returns the page of an id, or of the page it became, false for none.
func Of(id string) (Section, bool) {
	if to, ok := Renamed[id]; ok {
		id = to
	}
	i := slices.IndexFunc(All, func(s Section) bool { return s.ID == id })
	if i < 0 {
		return Section{}, false
	}
	return All[i], true
}

// Entry is a row of a settings page. ID is the row's, which the page
// carries; a page without fixed rows carries its own.
type Entry struct {
	ID, Title, Section string
	Keywords           []string
}

// Search returns the entries whose title, page or keywords hold query,
// ignoring case (searchSettings).
func Search(query string) []Entry {
	needle := strings.ToLower(strings.TrimSpace(query))
	var out []Entry
	for _, e := range Entries {
		sec, _ := Of(e.Section)
		if slices.ContainsFunc(append([]string{e.Title, sec.Title}, e.Keywords...), func(s string) bool { return strings.Contains(strings.ToLower(s), needle) }) {
			out = append(out, e)
		}
	}
	return out
}

// Open shows settings over the page, at a page and, unless row is empty, at
// one of its rows (useOpenSettings): in an entry of the history of their
// own, or in place of the settings shown.
func Open(n *nav.Nav, section, row string) {
	r := n.Current()
	shown := r.Settings != ""
	r.Settings, r.Row = section, row
	if shown {
		n.Replace(r)
		return
	}
	n.Go(r)
}

// Entries are the rows of the settings pages (SETTINGS_INDEX).
var Entries = []Entry{
	{"notifications", "会话通知", "general", []string{"通知", "系统通知", "提示音", "声音"}},
	{"in-app-notifications", "应用内通知", "general", []string{"通知", "提示", "toast"}},
	{"sidebar-group", "侧栏分组", "general", []string{"侧栏", "分组", "机器", "工作区", "时间", "状态"}},
	{"session-sort", "会话排序", "general", []string{"侧栏", "排序", "最近活动", "创建时间"}},
	{"hide-child-sessions", "隐藏子会话", "general", []string{"侧栏", "子会话", "委派"}},
	{"sidebar-show-children", "展开的父会话先显示几个子会话", "general", []string{"侧栏", "显示", "子会话", "委派"}},
	{"sidebar-show-time", "显示时间", "general", []string{"侧栏", "显示", "时间"}},
	{"sidebar-show-workspace", "显示工作区", "general", []string{"侧栏", "显示", "工作区"}},
	{"sidebar-show-machine", "显示机器", "general", []string{"侧栏", "显示", "机器"}},
	{"sidebar-show-branch", "显示分支", "general", []string{"侧栏", "显示", "分支", "git"}},
	{"confirm-archive", "归档前确认", "general", []string{"确认", "归档"}},
	{"confirm-delete", "删除前确认", "general", []string{"确认", "删除", "移除"}},
	{"confirm-terminal-close", "关闭终端前确认", "general", []string{"确认", "终端", "关闭"}},
	{"time-format", "时间格式", "general", []string{"时间", "12 小时", "24 小时", "时钟"}},
	{"color-scheme", "配色方案", "appearance", []string{"主题", "浅色", "深色", "暗色", "亮色", "跟随系统"}},
	{"theme", "主题预设", "appearance", []string{"配色", "星曜", "极夜", "纯黑", "暖色", "中性", "深海", "森影", "鸢尾", "claude", "codex", "t3code"}},
	{"system-accent-color", "系统强调色", "appearance", []string{"系统颜色", "强调色", "自定义颜色", "主题色", "accent", "t3code"}},
	{"system-background-color", "背景底色", "appearance", []string{"背景颜色", "纯黑", "黑色背景", "白色字体", "background", "oled", "自定义背景"}},
	{"chat-width", "对话宽度", "appearance", []string{"宽度", "舒适", "全宽"}},
	{"ui-font-size", "界面字号", "appearance", []string{"字号", "字体大小", "缩放"}},
	{"code-font-size", "代码字号", "appearance", []string{"字号", "代码", "字体大小"}},
	{"code-font-family", "代码字体", "appearance", []string{"字体", "等宽", "代码"}},
	{"code-wrap", "代码自动换行", "appearance", []string{"换行", "代码"}},
	{"send-shortcut", "发送方式", "chat", []string{"发送", "回车", "Enter", "换行"}},
	{"show-reasoning", "显示思考过程", "chat", []string{"思考", "推理", "reasoning"}},
	{"expand-work-groups", "工作过程默认展开", "chat", []string{"展开", "工作过程", "工具调用"}},
	{"auto-title", "会话自动命名", "chat", []string{"自动重命名", "自动标题", "标题", "命名", "t3code"}},
	{"auto-title-instructions", "标题生成补充指令", "chat", []string{"自动标题", "标题提示词", "重命名", "instructions", "t3code"}},
	{"terminal-font-size", "字号", "terminal", []string{"终端", "字号", "字体大小"}},
	{"terminal-font-family", "字体", "terminal", []string{"终端", "字体"}},
	{"terminal-cursor-style", "光标样式", "terminal", []string{"终端", "光标", "块", "竖线", "下划线"}},
	{"terminal-cursor-blink", "光标闪烁", "terminal", []string{"终端", "光标", "闪烁"}},
	{"terminal-scrollback", "回滚行数", "terminal", []string{"终端", "回滚", "历史", "scrollback"}},
	{"terminal-follow-title", "终端标签跟随程序标题", "terminal", []string{"终端", "标签", "标题", "名称", "OSC", "跟随"}},
	{"diff-layout", "布局", "diffs", []string{"差异", "统一", "并排", "diff"}},
	{"diff-word-diff", "词级差异", "diffs", []string{"差异", "词级", "高亮", "word"}},
	{"diff-ignore-whitespace", "忽略空白改动", "diffs", []string{"差异", "空白", "空格"}},
	{"diff-collapsed", "文件默认折叠", "diffs", []string{"差异", "折叠"}},
	{"keybindings", "快捷键", "keybindings", []string{"快捷键", "键盘", "按键"}},
	{"agents", "智能体", "machines", []string{"机器", "启用", "停用", "可执行文件", "路径", "重新探测", "自定义", "进程合用", "acp", "claude", "codex"}},
	{"new-session", "默认智能体与模型", "machines", []string{"机器", "新会话", "模型", "模式", "计划"}},
	{"workspaces", "工作区", "workspaces", []string{"工作区", "项目", "脚本", "重命名", "删除"}},
	{"editor-color-scheme", "代码配色", "ide", []string{"语法高亮", "代码颜色", "柔和", "素色", "colorScheme", "tokenColorCustomizations", "colorCustomizations"}},
	{"ide-activity-bar-location", "活动栏位置", "ide", []string{"ide", "活动栏", "侧栏", "左侧", "顶部", "隐藏", "settings.json"}},
	{"ide-side-bar-location", "主侧栏位置", "ide", []string{"ide", "主侧栏", "左侧", "右侧", "布局", "settings.json"}},
	{"ide-status-bar-visible", "显示状态栏", "ide", []string{"ide", "状态栏", "底部", "settings.json"}},
	{"ide-menu-bar-visibility", "菜单栏显示", "ide", []string{"ide", "菜单栏", "紧凑", "隐藏", "settings.json"}},
	{"ide-aux-default-visible", "默认显示对话栏", "ide", []string{"ide", "对话栏", "智能体", "侧栏", "settings.json"}},
	{"ide-panel-default-visible", "默认显示终端面板", "ide", []string{"ide", "终端面板", "底部面板", "settings.json"}},
	{"editor-tab-size", "缩进宽度", "ide", []string{"内置编辑器", "缩进", "tab", "空格"}},
	{"editor-insert-spaces", "使用空格缩进", "ide", []string{"内置编辑器", "缩进", "tab", "空格", "制表符"}},
	{"editor-detect-indent", "按文件内容检测缩进", "ide", []string{"内置编辑器", "缩进", "检测", "tab", "空格", "制表符"}},
	{"editor-new-file-eol", "新文件默认换行符", "ide", []string{"内置编辑器", "换行符", "lf", "crlf", "新建文件", "行尾"}},
	{"editor-minimap", "小地图", "ide", []string{"内置编辑器", "小地图", "minimap", "缩略图"}},
	{"editor-sticky-scroll", "粘性滚动", "ide", []string{"内置编辑器", "粘性滚动", "sticky", "大纲"}},
	{"editor-blame", "行内 Git blame", "ide", []string{"内置编辑器", "blame", "git", "作者", "提交"}},
	{"editor-vim", "Vim 模式", "ide", []string{"内置编辑器", "vim", "键位", "普通模式", "插入模式", "modal"}},
	{"editor-change-marks", "行号旁的改动标记", "ide", []string{"内置编辑器", "改动标记", "git", "色条", "gutter"}},
	{"editor-line-height", "代码行高", "ide", []string{"编辑器显示", "lineHeight", "行距"}},
	{"editor-bracket-colors", "彩色括号", "ide", []string{"编辑器显示", "bracketPairColorization", "括号配色"}},
	{"editor-line-numbers", "行号", "ide", []string{"编辑器显示", "相对行号", "隐藏行号", "gutter"}},
	{"editor-whitespace", "显示空白字符", "ide", []string{"编辑器显示", "空白", "空格", "制表符", "whitespace"}},
	{"editor-cursor-shape", "光标形状", "ide", []string{"编辑器显示", "光标", "竖线", "块", "下划线", "插入符"}},
	{"editor-ruler", "标尺列", "ide", []string{"编辑器显示", "标尺", "参考线", "竖线", "80 列", "ruler"}},
	{"editor-wrap-column", "自动换行", "ide", []string{"编辑器显示", "换行", "换行列", "按窗口宽度", "指定列", "word wrap"}},
	{"editor-scroll-past-end", "可以滚过最后一行", "ide", []string{"编辑器显示", "滚动", "最后一行", "留白"}},
	{"editor-indent-guides", "缩进参考线", "ide", []string{"编辑器显示", "缩进", "参考线", "竖线", "guides"}},
	{"ide-discard-backup", "丢弃改动前备份", "ide", []string{"git", "源代码管理", "放弃改动", "丢弃", "备份", "恢复", "保留天数"}},
	{"ide-close-unsaved", "关闭未保存的标签时", "ide", []string{"内置编辑器", "未保存", "关闭标签", "保存", "放弃", "settings.json"}},
	{"ide-preview-image-side", "图片预览的最大边长", "ide", []string{"图片", "预览", "灯箱", "放大", "大图", "分辨率", "内存", "文件面板"}},
	{"ide-markdown-width", "Markdown 预览宽度", "ide", []string{"Markdown", "预览", "宽度", "全宽", "适中", "自定义", "md"}},
	{"editor-language-services", "启用语言服务", "ide", []string{"语言服务", "lsp", "诊断", "补全", "跳转定义", "悬停"}},
	{"editor-parameter-hints", "输入时显示参数提示", "ide", []string{"参数提示", "签名", "parameter hints", "signature help"}},
	{"editor-inlay-hints", "显示内联提示", "ide", []string{"内联提示", "参数名", "类型提示", "inlay hints"}},
	{"language-server-count", "同时运行的语言服务器数", "ide", []string{"语言服务", "lsp", "语言服务器", "机器", "个性化"}},
	{"language-server-memory", "单个语言服务器的内存上限", "ide", []string{"语言服务", "lsp", "语言服务器", "内存", "机器", "个性化"}},
	{"editor-snippets", "在补全里显示片段", "ide", []string{"代码片段", "snippet", "补全", "前缀"}},
	{"user-snippets", "用户片段", "ide", []string{"代码片段", "snippet", "用户", "编辑", "vscode", ".code-snippets"}},
	{"trim-on-save", "保存时去掉行尾空白", "ide", []string{"格式化", "保存", "行尾", "空格", "空白", "trim"}},
	{"final-newline-on-save", "保存时补上末尾换行", "ide", []string{"格式化", "保存", "末尾", "换行", "最后一行", "final newline"}},
	{"format-on-save", "保存时格式化", "ide", []string{"格式化", "保存", "prettier", "gofmt", "代码风格"}},
	{"format-default", "默认格式化器", "ide", []string{"格式化", "格式化器", "prettier", "gofmt", "用…格式化", "节点设置"}},
	{"ide-confirm-file-delete", "删除前确认", "ide", []string{"文件", "文件树", "删除", "确认", "回收区"}},
	{"ide-trash-days", "回收区保留天数", "ide", []string{"文件", "文件树", "删除", "回收区", "保留天数", "恢复"}},
	{"editor", "首选编辑器", "editor", []string{"编辑器", "VS Code", "Cursor", "Windsurf", "Zed", "打开"}},
	{"editor-hosts", "SSH 主机", "machines", []string{"机器", "编辑器", "ssh", "主机", "Remote-SSH"}},
	{"machines", "机器", "machines", []string{"机器", "智能体", "节点", "添加机器", "移除", "ssh"}},
	{"entries", "入口", "devices", []string{"入口", "多入口", "容灾", "备用", "entry"}},
	{"devices", "设备与登录", "devices", []string{"设备", "登录", "passkey", "配对", "退出登录"}},
	{"notify", "通知渠道", "notify", []string{"通知", "渠道", "插件", "Telegram", "飞书", "微信", "Webhook", "机器人", "Server酱", "钉钉", "企业微信", "ntfy"}},
	{"archived", "归档的会话", "archived", []string{"归档", "取回"}},
	{"about-hub", "关于", "about", []string{"版本", "构建", "关于", "t3code", "Hub", "升级", "更新"}},
}
