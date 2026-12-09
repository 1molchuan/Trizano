package gitpane

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/discard"
	"github.com/1molchuan/trizano/native/state"
)

// discardEnv is where the view's discards happen: its work tree and its
// queue of writes.
func (ch *changes) discardEnv() discard.Env {
	return discard.Env{C: ch.c, M: ch.p.M, Act: ch.p.Act, G: ch.g, Key: ch.key, Run: func(write func(state.Scope)) { ch.w.run(write) }}
}

// restoreItem is the menu's entry that opens the dialog to restore files
// discarded.
func (ch *changes) restoreItem(m *ui.Menu) {
	m.Item("恢复已丢弃的文件…").OnClick(func() { ch.restoring.Set(true) })
}

// restoreDialog is the dialog of the backups, while it is open.
func (ch *changes) restoreDialog() {
	ui.Show(ch.restoring.Get, func() { discard.Dialog(ch.discardEnv(), func() { ch.restoring.Set(false) }) })
}
