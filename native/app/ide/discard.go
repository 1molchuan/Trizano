package ide

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/discard"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/hosting"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/state"
)

// discardEnv is where the project's discards happen, in the queue of writes
// run gives them.
func (b *bench) discardEnv(run func(func(state.Scope))) discard.Env {
	return discard.Env{
		C: b.c, M: b.m, Act: b.act, G: git.For(b.m, b.act), Key: git.Key{Node: b.node, Workspace: b.wsName}, Run: run,
		Changed: func() { b.files.Refresh(b.wsKey) },
	}
}

// restoreDialog is the dialog to restore files discarded, while it is open;
// its restores need no queue of the git writes, which they do not touch.
func (b *bench) restoreDialog() {
	ui.Show(b.restoring.Get, func() {
		env := b.discardEnv(func(write func(state.Scope)) { write(b.rpc) })
		discard.Dialog(env, func() { b.restoring.Set(false) })
	})
}

// scmMore is the source control view's one menu of more actions: fetch, pull
// and push, which run runs, a pull request of the branch on its platform, and
// the files discarded; its dots turn while a fetch or a pull runs.
func (b *bench) scmMore(run func(func(state.Scope))) {
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("更多操作").Tooltip("更多操作").Style(viewBtn).Children(func() {
		ui.Show(b.running, func() { icon.Spinner(16, "进行中") }, func() { icon.Of(icon.Ellipsis, 16) })
	})
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, 208)
		b.syncItems(mb, true, run)
		// The page that opens a pull request of the branch, while it has one.
		if link, ok := b.tree.PullRequestLink(); ok {
			menu.Item(mb, icon.ExternalLink, hosting.PullRequestWords(link)).OnClick(func() { hosting.Open(b.c, link) })
		}
		menu.Separator(mb)
		menu.Item(mb, nil, "恢复已丢弃的文件…").OnClick(func() { b.restoring.Set(true) })
	}, ui.Placement{Align: s.End})
}
