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
	p.foldSection(foldSection{id: "ide-format", title: "格式化", desc: "保存时格式化和整理空白，以及默认格式化器",
		rows: []string{"trim-on-save", "format-on-save", "final-newline-on-save", "format-default"}, body: func() {
			p.switchRow("trim-on-save", "保存时去掉行尾空白", "保存前去掉每行末尾的空格和制表符；Markdown 文件除外，行尾两个空格在那里是换行。", p.set.TrimOnSave)
			p.switchRow("format-on-save", "保存时格式化", "保存前先让机器上的格式化器整理文件，最多等 3 秒；格式化不了就照常保存，并提示一次原因。", p.set.FormatOnSave)
			p.switchRow("final-newline-on-save", "保存时补上末尾换行", "保存前让非空文件以一个换行结尾，用这个文件自己的换行符。顺序是去行尾空白、格式化、补末尾换行，撤销一步回到保存前。", p.set.FinalNewlineOnSave)
			p.row(row{id: "format-default", title: "默认格式化器", desc: "一类文件有多个格式化器可用时，按文件类型在“用…格式化”里选择，并设为这类文件的默认。",
				control: func() { ui.Text("编辑 → 用…格式化").Style(muted, theme.TextXS) }})
		}})
}
