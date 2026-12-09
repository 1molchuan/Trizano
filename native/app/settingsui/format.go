package settingsui

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

// formatting is the section of formatting files: whether saving does it (this
// device's), and where the formatter of a kind of file is chosen. The
// formatters themselves, their commands, are in the node's settings, which
// have no form yet.
func (p *page) formatting() {
	p.foldSection(foldSection{id: "ide-format", title: "格式化", desc: "保存时格式化和默认格式化器",
		rows: []string{"format-on-save", "format-default"}, body: func() {
			p.switchRow("format-on-save", "保存时格式化", "保存前先让机器上的格式化器整理文件，最多等 3 秒；格式化不了就照常保存，并提示一次原因。", p.set.FormatOnSave)
			p.row(row{id: "format-default", title: "默认格式化器", desc: "一类文件有多个格式化器可用时，按文件类型在“用…格式化”里选择，并设为这类文件的默认。",
				control: func() { ui.Text("编辑 → 用…格式化").Style(muted, theme.TextXS) }})
		}})
}
