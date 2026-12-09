package ide

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/gitpane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// newSync makes the project's remote operations: a login that only a
// terminal can ask for is typed into the panel's.
func (b *bench) newSync() *gitpane.Sync {
	return gitpane.NewSync(b.c, git.For(b.m, b.act), git.Key{Node: b.node, Workspace: b.wsName}, b.tree, func(command string) {
		b.lay.Panel.Set(true)
		b.ps.RunTerminalCommand(b.at.Peek(), b.wsKey, command, layout.CommandInsert)
	})
}

// afterPull is a pull that went through: files changed under the explorer and
// the open tabs.
func (b *bench) afterPull(git.Result) { b.files.Refresh(b.wsKey) }

// syncItems are the remote operations in a menu, each only while it can be
// done. run gives an operation the scope it runs in; with push, the push is
// in the menu too.
func (b *bench) syncItems(m *ui.MenuParts, push bool, run func(func(state.Scope))) {
	menu.Item(m, icon.RefreshCw, "获取").Disabled(!ui.Untrack(b.sync.CanFetch)).OnClick(func() { run(b.sync.Fetch) })
	menu.Item(m, icon.ArrowDown, "拉取（只快进）").Disabled(!ui.Untrack(b.sync.CanPull)).
		OnClick(func() { run(func(sc state.Scope) { b.sync.Pull(sc, b.afterPull) }) })
	if push {
		menu.Item(m, icon.ArrowUp, "推送").Disabled(!ui.Untrack(b.sync.CanPush)).OnClick(func() { run(func(sc state.Scope) { b.sync.Push(sc, nil) }) })
	}
}

// running says a fetch or a pull is under way, which the buttons show by
// turning.
func (b *bench) running() bool {
	op := b.tree.Remote.Get()
	return op == git.Fetching || op == git.Pulling
}

// divergence is how far the branch is from its upstream, as the status bar
// shows it: ↑2 ↓3, either alone when the other is none, "" when even.
func divergence(st *nodev1.GitStatus) string {
	var parts []string
	if st.GetUpstream() != "" && st.GetAhead() > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", st.GetAhead()))
	}
	if st.GetUpstream() != "" && st.GetBehind() > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", st.GetBehind()))
	}
	return strings.Join(parts, " ")
}

// branchStatus is the status bar's branch and how far it is from its upstream;
// a click drops down the remote operations, and the switch of branch the
// source control view has.
func (b *bench) branchStatus() {
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("分支").Tooltip(func() string {
		st := b.tree.Status.Get()
		if st.GetUpstream() == "" {
			return "分支 " + st.GetBranch() + "，没有上游"
		}
		return fmt.Sprintf("分支 %s，领先 %s %d 个提交，落后 %d 个提交", st.GetBranch(), st.GetUpstream(), st.GetAhead(), st.GetBehind())
	}).Style(statusButton, s.When(open, lit)).Children(func() {
		ui.Show(func() bool { return b.tree.Remote.Get() != "" }, func() { icon.Spinner(12, "进行中") }, func() { icon.Of(icon.GitBranch, 12) })
		ui.Text(func() string { return b.tree.Status.Get().GetBranch() })
		ui.Show(func() bool { return divergence(b.tree.Status.Get()) != "" }, func() {
			ui.Text(func() string { return divergence(b.tree.Status.Get()) })
		})
	})
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, 192)
		b.syncItems(mb, true, func(op func(state.Scope)) { op(b.rpc) })
		menu.Separator(mb)
		menu.Item(mb, icon.GitBranch, "切换分支…").OnClick(func() {
			b.lay.Open(layout.IDEGit)
			// The list drops down from the source control view, once it is shown.
			b.c.Post(func() { b.branchOpen.Set(true) })
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start})
}
