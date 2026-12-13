package settingsui

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

// IDE → 代码片段: whether the completions offer snippets, and the way to the
// user's own, a document in VS Code's snippet format that opens in the IDE's
// editor.
func (p *page) snippets() {
	p.foldSection(foldSection{id: "ide-snippets", title: "代码片段", desc: "补全里的片段和用户自己的片段",
		rows: []string{"editor-snippets", "user-snippets"}, body: func() {
			p.switchRow("editor-snippets", "在补全里显示片段", "输入片段的前缀时，片段和语言服务、单词补全出现在同一个菜单里。关掉后补全里不再有片段，片段命令仍可用。", p.set.EditorSnippets)
			p.row(row{id: "user-snippets", title: "用户片段", desc: "这台设备上的代码片段，格式和 VS Code 的片段文件相同。项目里的片段放在 .vscode/*.code-snippets，打开项目时自动读取。",
				control: func() {
					ui.Button("").Label("编辑").Style(theme.Outline, p.xs()).OnClick(p.hooks.OpenUserSnippets).Children(func() {
						ui.Text("编辑")
						icon.Of(icon.ArrowUpRight, 14)
					})
				}})
		}})
}
