//go:build !js

package sidebar

// The desktop app's mode bar and hub notices atop the footer, a test each:
//
//  1. With its own endpoint the bar says "本机端点 :port", leads to the
//     settings' devices page, and offers the local web client while it runs.
//  2. With a hub it says "同步 · name"; with several entries of the roster, the
//     entry in use, which the connection's words name too.
//  3. It follows the shell without a poll, and a browser has none.
//  4. The hub's upgrade notice is not the desktop app's own endpoint's, and a
//     hub older than the app asks for an upgrade.

import (
	"testing"

	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/fixture"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

func desktopBench(t *testing.T, mode appshell.Mode) (*bench, *fixture.Shell) {
	sh := fixture.NewShell(mode)
	appshell.Current = sh
	t.Cleanup(func() { appshell.Current = nil })
	return open(t, false, nil), sh
}

func TestModeBarOfTheLocalEndpoint(t *testing.T) {
	b, sh := desktopBench(t, appshell.Standalone)
	b.want("本机端点 :47910", "打开本地 Web 端")
	b.click("本机端点 :47910")
	if got := b.nav.Current().Settings; got != "devices" {
		t.Errorf("the bar led to settings %q", got)
	}
	sh.SetState(func(st *appshell.State) { st.Endpoint.Running = false })
	b.tt.Frame()
	b.wantNo("打开本地 Web 端")
}

func TestModeBarOfAHub(t *testing.T) {
	b, sh := desktopBench(t, appshell.Remote)
	b.want("同步 · Mac mini")
	b.wantNo("打开本地 Web 端")
	b.m.Entries.Set([]*hubv1.Entry{{Title: "Mac mini"}, {Title: "VPS"}})
	sh.SetState(func(st *appshell.State) { st.Hubs[0].OriginTitle = "VPS" })
	b.tt.Frame()
	b.want("同步 · VPS")
}

func TestModeBarFollowsTheShell(t *testing.T) {
	b, sh := desktopBench(t, appshell.Standalone)
	sh.SetState(func(st *appshell.State) { st.Endpoint.Port = 48000 })
	b.tt.Frame()
	b.want("本机端点 :48000")
	appshell.Current = nil
	browser := open(t, false, nil)
	browser.wantNo("桌面模式")
}

func TestHubUpgradeNoticeOfTheDesktopApp(t *testing.T) {
	old := &hubv1.HubUpdate{CurrentVersion: "0.13.0"}
	b, _ := desktopBench(t, appshell.Standalone)
	b.m.HubUpdate.Set(&hubv1.HubUpdate{CurrentVersion: "0.13.0", AvailableVersion: "0.14.0"})
	b.tt.Frame()
	b.wantNo("Hub 可升级到 0.14.0")
	b, _ = desktopBench(t, appshell.Remote)
	b.m.HubUpdate.Set(old)
	b.tt.Frame()
	b.want("Hub 版本过旧，需要升级")
}
