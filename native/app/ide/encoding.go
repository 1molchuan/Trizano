package ide

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/toast"
)

// encodingMenu is the file's encoding in the status bar, which a click opens
// as a menu of two groups: read the file again as an encoding, and save it as
// one. It is also what the editor's warning about unreadable bytes opens.
// Nothing shows for a file that has no encoding, such as the settings
// document.
func (w *window) encodingMenu(st func() *editor.Status) {
	open := ui.NewSignal(false)
	editor.Active().ServeEncodingMenu(func() { open.Set(true) })
	ui.Show(func() bool { return st().Encoding != "" }, func() {
		mb := ui.MenuBase(open)
		mb.Trigger.Label("选择编码").Tooltip("文件编码").Style(statusButton, s.When(open, lit)).Children(func() {
			ui.Text(func() string { return editor.EncodingLabel(st().Encoding) })
		})
		mb.Popup(func(p ui.Element) {
			menu.Panel(p, 176)
			for _, g := range []struct {
				title string
				pick  func(editor.Encoding)
			}{{"用编码重新打开", func(e editor.Encoding) { w.reopenAs(st(), e) }}, {"用编码保存", func(e editor.Encoding) { w.saveAs(st(), e) }}} {
				menu.Sub(mb, g.title, 176, func(sub *ui.MenuParts) {
					for _, e := range editor.Encodings {
						menu.Radio(sub, e.Label, func() bool { return st().Encoding == e.ID }, func() { g.pick(e) }, true)
					}
				})
			}
		}, ui.Placement{Side: ui.SideTop, Align: s.End})
	})
}

// reopenAs reads the file again as an encoding, after the person agrees to
// lose the edits it has not saved.
func (w *window) reopenAs(f *editor.Status, enc editor.Encoding) {
	pool := editor.For(w.m)
	reopen := func() {
		pool.Reopen(f.WsKey, f.Path, enc.ID, func(err error) {
			if err != nil {
				toast.Show(w.c, toast.Toast{Title: "重新打开失败", Description: toast.Message(err), Tone: toast.Error})
			}
		})
	}
	if !pool.Dirty(f.WsKey, f.Path) {
		reopen()
		return
	}
	toast.Confirm(w.c, toast.Request{Title: "重新打开会丢弃未保存的修改", Description: "确定要用 " + enc.Label + " 重新打开吗？", Action: "确定", Destructive: true}, func(yes bool) {
		if yes {
			reopen()
		}
	})
}

// saveAs writes the file in an encoding. What the node says of a character it
// cannot hold is shown as it is, and the file stays unsaved.
func (w *window) saveAs(f *editor.Status, enc editor.Encoding) {
	editor.For(w.m).SaveAs(f.WsKey, f.Path, enc.ID, func(err error) {
		if err != nil {
			toast.Show(w.c, toast.Toast{Title: "保存失败", Description: toast.Message(err), Tone: toast.Error})
		}
	})
}
