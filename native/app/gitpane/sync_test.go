package gitpane

import (
	"github.com/egoist/mygo/ui"

	"testing"
	"time"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/fixture"
)

// quiet lets the toasts of what went before go, so that the next is the one
// on show.
func (r *rig) quiet() {
	r.tt.MoveTo(ui.Point{X: 10, Y: 600})
	r.tt.Advance(10 * time.Second)
}

// The menu beside "推送" fetches and pulls (TestFetchAndPull): a fetch says how
// many commits the upstream has to pull, and the pull fast-forwards to them.
func TestFetchAndPull(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("获取与拉取")
	r.click("获取")
	r.has("上游有 3 个新提交，可以拉取", true)
	if got := r.status("").GetBehind(); got != 3 {
		t.Fatalf("behind %d after the fetch", got)
	}
	r.quiet()
	r.click("获取与拉取")
	r.click("拉取（只快进）")
	r.has("已快进 3 个提交", true)
	if got := r.status("").GetBehind(); got != 0 {
		t.Fatalf("behind %d after the pull", got)
	}
}

// A login the node cannot ask for gets a toast with the way to a terminal,
// where the command is typed and left for the person to run; a branch that has
// diverged is told what to do; a node of an earlier version is told to upgrade
// (TestFetchAndPullFailures).
func TestFetchAndPullFailures(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)

	fixture.SetGitRemote(r.act, fixture.RemoteNeedsLogin, 0)
	r.click("获取与拉取")
	r.click("拉取（只快进）")
	r.has("拉取失败", true)
	r.tt.Click("在终端执行")
	cmd, ok := r.ps.PendingCommand(trizanoWs)
	if !ok || cmd.Mode != layout.CommandInsert || cmd.Command != "git -C /Users/me/trizano pull --ff-only --no-rebase" {
		t.Fatalf("the terminal was asked for %+v, %v", cmd, ok)
	}
	// The terminal came up in the pane's place.
	r.ps.Open(scopeOf(s1), layout.Diff)
	r.quiet()

	fixture.SetGitRemote(r.act, fixture.RemoteDiverged, 0)
	r.click("获取与拉取")
	r.click("拉取（只快进）")
	r.has("已经分叉", true)
	r.has("在终端执行", false)
	r.quiet()

	fixture.SetGitRemote(r.act, fixture.RemoteOldNode, 0)
	r.click("获取与拉取")
	r.click("获取")
	r.has("这台机器的节点版本过旧，升级节点后可用", true)
}
