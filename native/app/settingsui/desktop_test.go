//go:build !js

package settingsui

// The desktop app's own sections of the settings, a test each:
//
//  1. Atop the devices page: the local endpoint with its state and address,
//     the hubs kept with the one in use marked; the roster's entries show only
//     while the app syncs with a hub.
//  2. "切换到本机端点" starts the endpoint on the port and network choice typed
//     and signs the window in; a port out of range is refused.
//  3. "停止" shows for an endpoint running beside a hub, and stops it.
//  4. Switching from the endpoint to a hub signs the window in to it and
//     stops the endpoint; a hub that does not answer leaves both as they were.
//  5. A hub that does not know the device takes the window to the connect
//     screen once the endpoint is stopped.
//  6. A kept hub is switched to, added (saved, then entered), and forgotten
//     after a question, unless it is the one in use or the only one.
//  7. The about page has the app, its version and the hub's it is connected to.
//  8. The update row says each state of the update and offers what it takes.
//  9. The automatic checks and downloads are switches the shell keeps.
// 10. Restarting with tasks running asks: wait for them, restart, or not.
// 11. A hub older than the app has the settings' dot.
// 12. A browser has none of these.
// 14. Only the section of the mode shows its form; the other is a line.
// 13. The drawing row tells how the app draws now, marks the system's way,
//     has the shell keep the way chosen, which a restart takes, and says when
//     MYGO_GPU decides instead.

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/hubupdate"
	"github.com/1molchuan/trizano/native/app/nav"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/fixture"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

func app(t *testing.T, mode appshell.Mode, route string) (*env, *fixture.Shell) {
	sh := fixture.NewShell(mode)
	appshell.Current = sh
	t.Cleanup(func() { appshell.Current = nil })
	return window(t, 1200, 900, route), sh
}

func called(sh *fixture.Shell, want string) bool {
	for _, c := range sh.Calls {
		if c == want {
			return true
		}
	}
	return false
}

func TestDevicesPageTellsTheEndpointAndTheHubs(t *testing.T) {
	e, _ := app(t, appshell.Standalone, "/?settings=devices")
	e.expand("连接已有 Hub（与现有 Web 同步）")
	e.has("本机独立端点（T3code 模式 · 衍生本地 Web）", "本机独立端点", "当前模式", "运行中", "连接已有 Hub（与现有 Web 同步）", "Mac mini", "https://mac-mini.example.ts.net", "线上站点")
	if !e.tt.HasText("本地 Web 端：http://localhost:47910") {
		t.Errorf("the endpoint's address is not told in %q", e.tt.Texts())
	}
	e.lacks("入口", "当前连接")
	e2, _ := app(t, appshell.Remote, "/?settings=devices")
	e2.expand("本机独立端点（T3code 模式 · 衍生本地 Web）")
	e2.has("入口", "当前连接")
	e2.lacks("当前模式", "运行中", "http://localhost:47910")
}

func TestDesktopOpensTheSectionOfItsMode(t *testing.T) {
	const endpoint, hubs = "本机独立端点（T3code 模式 · 衍生本地 Web）", "连接已有 Hub（与现有 Web 同步）"
	e, _ := app(t, appshell.Standalone, "/?settings=devices")
	e.has("收起 "+endpoint, "展开 "+hubs, "端口")
	e.lacks("线上站点", "添加 Hub 地址")
	e2, _ := app(t, appshell.Remote, "/?settings=devices")
	e2.has("展开 "+endpoint, "收起 "+hubs, "线上站点", "添加 Hub 地址")
	e2.lacks("端口", "允许局域网设备访问")
}

func TestSwitchingToTheEndpointStartsIt(t *testing.T) {
	e, sh := app(t, appshell.Remote, "/?settings=devices")
	e.expand("本机独立端点（T3code 模式 · 衍生本地 Web）")
	e.typeIn("端口", "80")
	e.click("切换到本机端点")
	e.has("端口无效", "请输入 1024 - 65535 之间的端口")
	if len(sh.Calls) != 0 {
		t.Errorf("calls %q", sh.Calls)
	}
	e.typeIn("端口", "48000")
	e.press(ui.RoleSwitch, "允许局域网设备访问")
	e.click("切换到本机端点")
	if !called(sh, "EnterLocal 48000 true MacBook Pro · 桌面端") || len(sh.Entered) != 1 || sh.Entered[0] == nil {
		t.Errorf("calls %q, entered %v", sh.Calls, sh.Entered)
	}
	e.has("已切换到本机独立端点")
}

func TestStopShowsForAnEndpointBesideAHub(t *testing.T) {
	e, sh := app(t, appshell.Remote, "/?settings=devices")
	e.lacks("停止")
	sh.SetState(func(st *appshell.State) { st.Endpoint.Running = true })
	e.settle()
	e.expand("本机独立端点（T3code 模式 · 衍生本地 Web）")
	e.click("停止")
	if !called(sh, "StopLocal") {
		t.Errorf("calls %q", sh.Calls)
	}
	e.has("本机独立端点已停止")
	e2, _ := app(t, appshell.Standalone, "/?settings=devices")
	e2.lacks("停止")
}

func TestSwitchingFromTheEndpointToAHub(t *testing.T) {
	e, sh := app(t, appshell.Standalone, "/?settings=devices")
	e.click("切换到网址…")
	e.click("线上站点")
	e.click("切换并停止本机端点")
	if !called(sh, "Enter vps") || !called(sh, "StopLocal") || len(sh.Entered) != 1 || sh.Entered[0] == nil {
		t.Errorf("calls %q, entered %v", sh.Calls, sh.Entered)
	}
	if sh.State().Endpoint.Running {
		t.Error("the endpoint runs on")
	}

	e, sh = app(t, appshell.Standalone, "/?settings=devices")
	sh.EnterErr = errors.New("dial tcp: connection refused")
	e.click("切换到网址…")
	e.click("切换并停止本机端点")
	e.has("连不上这个 Hub，仍在使用本机端点", "dial tcp: connection refused")
	if called(sh, "StopLocal") || len(sh.Entered) != 0 || sh.State().Mode != appshell.Standalone || !sh.State().Endpoint.Running {
		t.Errorf("calls %q, entered %v, state %+v", sh.Calls, sh.Entered, sh.State())
	}
}

func TestHubThatDoesNotKnowTheDeviceLeavesForTheConnectScreen(t *testing.T) {
	e, sh := app(t, appshell.Standalone, "/?settings=devices")
	sh.NotPaired = true
	e.click("切换到网址…")
	e.click("切换并停止本机端点")
	if len(sh.Left) != 1 || !errors.Is(sh.Left[0], appshell.ErrNotPaired) || !called(sh, "StopLocal") {
		t.Errorf("left %v, calls %q", sh.Left, sh.Calls)
	}
}

func TestSavedHubsAreSwitchedAddedAndForgotten(t *testing.T) {
	e, sh := app(t, appshell.Remote, "/?settings=devices")
	e.lacks("移除 Mac mini")
	e.click("切换同步")
	if !called(sh, "Enter vps") || len(sh.Entered) != 1 {
		t.Errorf("calls %q, entered %v", sh.Calls, sh.Entered)
	}
	e.click("添加 Hub 地址")
	e.typeIn("Hub 名称", "新站点")
	e.typeIn("Hub 网址", "https://new.example.com")
	e.click("保存并切换")
	if !called(sh, "Save 新站点 https://new.example.com") || !called(sh, "Enter hub3") {
		t.Errorf("calls %q", sh.Calls)
	}
	e.click("移除 线上站点")
	e.has("移除已保存的 Hub「线上站点」？")
	e.click("移除")
	if !called(sh, "Remove vps") {
		t.Errorf("calls %q", sh.Calls)
	}
}

func TestAboutPageTellsTheAppAndItsHub(t *testing.T) {
	e, _ := app(t, appshell.Remote, "/?settings=about")
	e.m.HubUpdate.Set(&hubv1.HubUpdate{CurrentVersion: "0.14.0"})
	e.settle()
	e.has("桌面应用", "Trizano 桌面端", "macOS", "桌面端 0.14.0 · 已连接 Hub 0.14.0（Mac mini）")
	e2, _ := app(t, appshell.Standalone, "/?settings=about")
	e2.m.HubUpdate.Set(&hubv1.HubUpdate{CurrentVersion: "0.14.0"})
	e2.settle()
	e2.has("桌面端 0.14.0 · 已连接 Hub 0.14.0（独立模式 · Mac mini）")
}

func TestUpdateRowTellsTheUpdateAndOffersWhatItTakes(t *testing.T) {
	e, sh := app(t, appshell.Remote, "/?settings=about")
	e.has("软件更新", "已是最新", "检查更新")
	e.click("检查更新")
	if !called(sh, "CheckUpdate") {
		t.Errorf("calls %q", sh.Calls)
	}
	sh.SetState(func(st *appshell.State) { st.Update.Status, st.Update.Version = appshell.Available, "0.15.0" })
	e.settle()
	e.has("0.15.0 可用", "当前 0.14.0 → 新版本 0.15.0，点击打开更新说明并安装", "安装更新")
	sh.SetState(func(st *appshell.State) { st.Update.Status = appshell.Ready })
	e.settle()
	e.has("待重启", "Trizano 0.15.0 已下载并校验通过，重启后生效", "立即重新启动")
	sh.SetState(func(st *appshell.State) { st.Update.PendingRestart, st.Update.Waiting = true, 2 })
	e.settle()
	e.has("等待任务结束", "本机还有 2 个任务在运行，全部完成后自动重启更新到 0.15.0", "取消等待", "仍要重启")
	e.click("取消等待")
	if !called(sh, "Restart 2") {
		t.Errorf("calls %q", sh.Calls)
	}
	sh.SetState(func(st *appshell.State) { st.Update.Status = appshell.Unsupported })
	e.settle()
	e.has("由系统包管理器更新", "当前安装位置不支持应用内自更新，请通过系统包管理器或安装包更新。")
	if a, _ := e.tt.AccessNamed("检查更新"); !a.Disabled {
		t.Error("an update the app cannot make can be asked for")
	}
}

func TestAutomaticUpdatesAreSwitchesTheShellKeeps(t *testing.T) {
	e, sh := app(t, appshell.Remote, "/?settings=about")
	checked := func(name string) bool { a, _ := e.tt.AccessByRole(ui.RoleSwitch, name); return a.Checked }
	if !checked("自动检查更新") || checked("自动下载并安装更新") {
		t.Fatal("the switches do not show the shell's")
	}
	e.press(ui.RoleSwitch, "自动下载并安装更新")
	if !sh.State().Update.AutoDownload || !sh.State().Update.AutoCheck {
		t.Errorf("the shell keeps %+v", sh.State().Update)
	}
	e.press(ui.RoleSwitch, "自动检查更新")
	if sh.State().Update.AutoCheck {
		t.Error("the automatic checks stay on")
	}
}

func TestRestartAsksAboutTheTasksOfTheEndpoint(t *testing.T) {
	e, sh := app(t, appshell.Standalone, "/?settings=about")
	sh.Tasks = 3
	sh.SetState(func(st *appshell.State) { st.Update.Status, st.Update.Version = appshell.Ready, "0.15.0" })
	e.settle()
	e.click("立即重新启动")
	e.has("重新启动以完成更新", "本机还有 3 个任务在运行，它们会在后台继续，界面会短暂重连", "等任务结束后重启", "仍要重启")
	e.click("等任务结束后重启")
	if !called(sh, "Restart 1") {
		t.Errorf("calls %q", sh.Calls)
	}
	sh.Tasks = 0
	e2, sh2 := app(t, appshell.Standalone, "/?settings=about")
	sh2.SetState(func(st *appshell.State) { st.Update.Status = appshell.Ready })
	e2.settle()
	e2.click("立即重新启动")
	if !called(sh2, "Restart 0") {
		t.Errorf("with no task it asked: calls %q", sh2.Calls)
	}
}

func TestHubOlderThanTheAppHasTheSettingsDot(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.m.HubUpdate.Set(&hubv1.HubUpdate{CurrentVersion: "0.13.0"})
	hooks := Hooks{DesktopVersion: func() (string, hubupdate.Mode) { return "0.14.0", hubupdate.Remote }}
	if !upgradeDue(e.m, hooks) {
		t.Error("no dot for a hub older than the app")
	}
	hooks.DesktopVersion = func() (string, hubupdate.Mode) { return "0.14.0", hubupdate.Standalone }
	if upgradeDue(e.m, hooks) {
		t.Error("a dot for the app's own endpoint")
	}
	if upgradeDue(e.m, Hooks{}) {
		t.Error("a dot in a browser")
	}
}

func TestBrowserHasNoDesktopSections(t *testing.T) {
	e := window(t, 1200, 900, "/?settings=devices")
	e.lacks("本机独立端点（T3code 模式 · 衍生本地 Web）", "连接已有 Hub（与现有 Web 同步）")
	e.has("入口")
	e.n.Go(nav.Parse("/?settings=about"))
	e.settle()
	e.lacks("桌面应用")
}

func TestDrawingRowKeepsTheChoiceForTheNextStart(t *testing.T) {
	// Windows': the CPU by default.
	sh := fixture.NewShell(appshell.Remote)
	sh.SetState(func(st *appshell.State) {
		st.Render = appshell.Render{Chosen: appshell.DrawCPU, Default: appshell.DrawCPU, Using: appshell.DrawCPU}
	})
	appshell.Current = sh
	t.Cleanup(func() { appshell.Current = nil })
	e := window(t, 1200, 900, "/?settings=about")
	e.has("绘制方式", "当前：省内存", "省内存（默认）")
	e.lacks("重启后生效")
	e.press(ui.RolePopUpButton, "绘制方式")
	e.click("显卡加速")
	if !called(sh, "SetDrawing gpu") {
		t.Fatalf("calls %q", sh.Calls)
	}
	e.has("当前：省内存", "重启后生效", "显卡加速")
	e.press(ui.RolePopUpButton, "绘制方式")
	e.click("省内存（默认）")
	if !called(sh, "SetDrawing cpu") {
		t.Fatalf("calls %q", sh.Calls)
	}
	e.lacks("重启后生效")
	sh.SetState(func(st *appshell.State) { st.Render.Forced, st.Render.Using = true, appshell.DrawGPU })
	e.settle()
	e.has("当前：显卡加速")
	e.lacks("重启后生效")
	if !e.tt.HasText("现在由环境变量 MYGO_GPU 决定怎么画") {
		t.Errorf("the row does not say MYGO_GPU decides: %q", e.tt.Texts())
	}
}
