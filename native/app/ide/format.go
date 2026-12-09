package ide

import (
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
)

// formatCommands are the commands that format the file in the editor: with the
// formatter its node has for it, and with one picked from those it has.
func (b *bench) formatCommands(noEditor bool) []IdeCommand {
	run := func(pick bool) func() {
		return func() {
			st := editor.Active().Status.Peek()
			if pick {
				editor.For(b.m).FormatWith(st.WsKey, st.Path)
			} else {
				editor.For(b.m).Format(st.WsKey, st.Path, "")
			}
		}
	}
	return []IdeCommand{
		{ID: "edit.format", Menu: "edit", Group: 4, Title: "格式化文档", Keys: keys.KeysOf(keys.FormatDocument), Keywords: []string{"format", "prettier", "gofmt", "格式化", "整理"},
			Disabled: noEditor, Run: run(false)},
		{ID: "edit.formatWith", Menu: "edit", Group: 4, Title: "用…格式化", Keywords: []string{"format with", "formatter", "格式化器", "默认格式化器"},
			Disabled: noEditor, Run: run(true)},
	}
}
