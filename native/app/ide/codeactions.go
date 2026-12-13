package ide

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The code actions of the open file's server: its keys, and the commands
// under 编辑 › 代码操作.

// codeActions handles the keys of the code actions of the editor shown.
func (b *bench) codeActions() {
	acts := editor.CodeActions()
	keys.Handle(keys.EditorQuickFix, acts.QuickFix)
	keys.Handle(keys.EditorOrganizeImports, func() { acts.Run("source.organizeImports", "没有需要整理的 import") })
	keys.Handle(keys.EditorFixAll, func() { acts.Run("source.fixAll", "没有可自动修复的问题") })
	keys.Handle(keys.EditorRename, acts.Rename)
	keys.Handle(keys.GoReferences, acts.References)
	keys.Handle(keys.GoImplementations, acts.Implementations)
	keys.Handle(keys.GoTypeDefinition, acts.TypeDefinitions)
	keys.Handle(keys.EditorParameterHints, acts.ParameterHints)
	keys.Handle(keys.FormatSelection, acts.FormatSelection)
}

// codeActionCommands are the commands of the code actions, in a submenu of
// the edit menu.
func codeActionCommands(noEditor bool) []IdeCommand {
	acts := editor.CodeActions()
	offers := func(kind string) bool { return !noEditor && ui.Untrack(func() bool { return acts.Offers(kind) }) }
	answers := func(has func(*nodev1.LanguageServerStatus) bool) bool {
		return !noEditor && ui.Untrack(func() bool { return acts.Answers(has) })
	}
	return []IdeCommand{
		{ID: "edit.quickFix", Menu: "edit", Group: 4, Sub: "代码操作", Part: 1, Title: "快速修复…", Keys: keys.KeysOf(keys.EditorQuickFix),
			Keywords: []string{"quick fix", "code action", "快速修复", "代码操作", "灯泡"}, Disabled: !offers(""), Run: func() { keys.Run(keys.EditorQuickFix) }},
		{ID: "edit.organizeImports", Menu: "edit", Group: 4, Sub: "代码操作", Part: 2, Title: "整理 import", Keys: keys.KeysOf(keys.EditorOrganizeImports),
			Keywords: []string{"organize imports", "import", "导入", "整理"}, Disabled: !offers("source.organizeImports"), Run: func() { keys.Run(keys.EditorOrganizeImports) }},
		{ID: "edit.fixAll", Menu: "edit", Group: 4, Sub: "代码操作", Part: 2, Title: "修复全部可自动修复的问题", Keys: keys.KeysOf(keys.EditorFixAll),
			Keywords: []string{"fix all", "修复全部", "自动修复"}, Disabled: !offers("source.fixAll"), Run: func() { keys.Run(keys.EditorFixAll) }},
		{ID: "edit.rename", Menu: "edit", Group: 4, Sub: "代码操作", Part: 3, Title: "重命名符号", Keys: keys.KeysOf(keys.EditorRename),
			Keywords: []string{"rename", "symbol", "重命名", "改名"}, Disabled: !answers((*nodev1.LanguageServerStatus).GetRename), Run: func() { keys.Run(keys.EditorRename) }},
	}
}

// placeCommands are the commands of the places of the symbol at the caret,
// in the go menu after 转到定义, and the parameter hints and formatting the
// selection, in the edit menu.
func placeCommands(noEditor bool) []IdeCommand {
	acts := editor.CodeActions()
	answers := func(has func(*nodev1.LanguageServerStatus) bool) bool {
		return !noEditor && ui.Untrack(func() bool { return acts.Answers(has) })
	}
	return []IdeCommand{
		{ID: "go.typeDefinition", Menu: "go", Group: 4, Title: "转到类型定义", Keys: keys.KeysOf(keys.GoTypeDefinition), Keywords: []string{"type definition", "类型定义", "跳转"},
			Disabled: !answers((*nodev1.LanguageServerStatus).GetTypeDefinition), Run: func() { keys.Run(keys.GoTypeDefinition) }},
		{ID: "go.implementations", Menu: "go", Group: 4, Title: "转到实现", Keys: keys.KeysOf(keys.GoImplementations), Keywords: []string{"implementation", "实现", "跳转"},
			Disabled: !answers((*nodev1.LanguageServerStatus).GetImplementation), Run: func() { keys.Run(keys.GoImplementations) }},
		{ID: "go.references", Menu: "go", Group: 4, Title: "转到引用", Keys: keys.KeysOf(keys.GoReferences), Keywords: []string{"references", "usages", "引用", "查找引用"},
			Disabled: !answers((*nodev1.LanguageServerStatus).GetReferences), Run: func() { keys.Run(keys.GoReferences) }},
		{ID: "edit.parameterHints", Menu: "edit", Group: 4, Title: "触发参数提示", Keys: keys.KeysOf(keys.EditorParameterHints), Keywords: []string{"parameter hints", "signature", "参数提示", "签名"},
			Disabled: !answers((*nodev1.LanguageServerStatus).GetSignatureHelp), Run: func() { keys.Run(keys.EditorParameterHints) }},
		{ID: "edit.formatSelection", Menu: "edit", Group: 4, Title: "格式化选区", Keys: keys.KeysOf(keys.FormatSelection), Keywords: []string{"format selection", "格式化", "选区"},
			Disabled: !answers((*nodev1.LanguageServerStatus).GetRangeFormatting) || !ui.Untrack(acts.Selected), Run: func() { keys.Run(keys.FormatSelection) }},
	}
}
