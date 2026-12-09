package ide

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
)

// The code actions of the open file's server: its keys, and the commands
// under 编辑 › 代码操作.

// codeActions handles the keys of the code actions of the editor shown.
func (b *bench) codeActions() {
	acts := editor.CodeActions()
	keys.Handle(keys.EditorQuickFix, acts.QuickFix)
	keys.Handle(keys.EditorOrganizeImports, func() { acts.Run("source.organizeImports", "没有需要整理的 import") })
	keys.Handle(keys.EditorFixAll, func() { acts.Run("source.fixAll", "没有可自动修复的问题") })
}

// codeActionCommands are the commands of the code actions, in a submenu of
// the edit menu.
func codeActionCommands(noEditor bool) []IdeCommand {
	acts := editor.CodeActions()
	offers := func(kind string) bool { return !noEditor && ui.Untrack(func() bool { return acts.Offers(kind) }) }
	return []IdeCommand{
		{ID: "edit.quickFix", Menu: "edit", Group: 4, Sub: "代码操作", Part: 1, Title: "快速修复…", Keys: keys.KeysOf(keys.EditorQuickFix),
			Keywords: []string{"quick fix", "code action", "快速修复", "代码操作", "灯泡"}, Disabled: !offers(""), Run: func() { keys.Run(keys.EditorQuickFix) }},
		{ID: "edit.organizeImports", Menu: "edit", Group: 4, Sub: "代码操作", Part: 2, Title: "整理 import", Keys: keys.KeysOf(keys.EditorOrganizeImports),
			Keywords: []string{"organize imports", "import", "导入", "整理"}, Disabled: !offers("source.organizeImports"), Run: func() { keys.Run(keys.EditorOrganizeImports) }},
		{ID: "edit.fixAll", Menu: "edit", Group: 4, Sub: "代码操作", Part: 2, Title: "修复全部可自动修复的问题", Keys: keys.KeysOf(keys.EditorFixAll),
			Keywords: []string{"fix all", "修复全部", "自动修复"}, Disabled: !offers("source.fixAll"), Run: func() { keys.Run(keys.EditorFixAll) }},
	}
}
