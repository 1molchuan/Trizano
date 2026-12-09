package ide

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/fixture"
)

// enabled says a menu item is there and can be clicked.
func (r *rig) enabled(name string) bool { return !r.element(name).Disabled }

// The status bar's branch says how far the branch is from its upstream; its
// menu fetches, pulls and pushes, each only while it can be done, and has the
// branch switch of the source control view (TestStatusBarBranchMenu).
func TestStatusBarBranchMenu(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()
	r.has("↑2", true)
	r.has("↓", false)

	r.click("分支")
	for _, item := range []string{"获取", "拉取（只快进）", "推送"} {
		if !r.enabled(item) {
			t.Errorf("%q is off on a branch with an upstream", item)
		}
	}
	r.click("获取")
	r.has("↑2 ↓3", true)
	r.has("已获取", true)

	r.click("分支")
	r.click("拉取（只快进）")
	r.has("已快进 3 个提交", true)
	r.has("↑2", true)
	r.has("↓", false)

	// A branch with no upstream has nothing to pull.
	r.click("源代码管理")
	r.click("切换分支")
	r.type_("review")
	r.key(ui.KeyEnter)
	r.click("分支")
	if r.enabled("拉取（只快进）") || !r.enabled("获取") || !r.enabled("推送") {
		t.Error("on a branch without an upstream, pull is on or fetch and push are off")
	}
	r.click("切换分支…")
	r.has("新建分支…", true)
}

// A login the node cannot ask for gets a toast whose button types the command
// in the panel's terminal, which opens, and leaves it unrun; an earlier node is
// told to upgrade (TestRemoteFailuresInTheIDE).
func TestRemoteFailuresInTheIDE(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()

	fixture.SetGitRemote(r.act, fixture.RemoteNeedsLogin, 0)
	r.click("分支")
	r.click("推送")
	r.has("推送失败", true)
	r.tt.Click("在终端执行")
	cmd, ok := r.ps.PendingCommand(trizanoWs)
	if !ok || cmd.Mode != layout.CommandInsert || cmd.Command != "git -C /Users/me/trizano push" || !r.lay.Panel.Peek() {
		t.Fatalf("the terminal was asked for %+v, %v; panel open %v", cmd, ok, r.lay.Panel.Peek())
	}

	fixture.SetGitRemote(r.act, fixture.RemoteOldNode, 0)
	r.click("分支")
	r.click("拉取（只快进）")
	r.has("这台机器的节点版本过旧，升级节点后可用", true)
}
