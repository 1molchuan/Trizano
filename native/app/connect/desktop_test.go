//go:build !js

package connect_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/overlay"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
)

// The desktop app's connect screen, with the fixture's shell in its place:
//
//  1. It opens on the mode the app is in: the local endpoint's tab, or the hub's.
//  2. The local button starts the endpoint on the port and the network choice
//     typed, and signs the window in; it says "进入本机端点" for one that runs.
//  3. A port out of range is said at once and nothing starts.
//  4. An endpoint that does not start shows why on the screen, which stays.
//  5. Connecting to an address saves the hub under its name and signs in to it.
//  6. A hub that does not know the device keeps the screen, with the notice.
//  7. A saved hub is entered by a click, forgotten through a question, and the
//     last one cannot be forgotten.
//  8. Pairing shows its code until cancelled; a denial is said in words.
//  9. What the window was left for shows when the screen opens.
// 10. An endpoint the app does not carry cannot be started.
// 11. Signing in by the device key is offered for the hub in use, once paired,
//     at the address typed.

type screen struct {
	t       *testing.T
	tt      *ui.Tester
	sh      *fixture.Shell
	entered []*client.Hub
}

func open(t *testing.T, mode appshell.Mode, setup func(*fixture.Shell)) *screen {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	sc := &screen{t: t, sh: fixture.NewShell(mode)}
	if setup != nil {
		setup(sc.sh)
	}
	appshell.Current = sc.sh
	t.Cleanup(func() { appshell.Current = nil })
	sc.tt = ui.NewTester(func() {
		theme.Use()
		connect.View(func(h *client.Hub) { sc.entered = append(sc.entered, h) })
		overlay.Root()
	}, 800, 900)
	sc.tt.SetLocale(theme.Locale)
	t.Cleanup(sc.tt.Close)
	sc.tt.Advance(300 * time.Millisecond)
	return sc
}

// until runs frames until cond holds: the shell's calls go off the main thread.
func (sc *screen) until(what string, cond func() bool) {
	sc.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			sc.t.Fatalf("%s: texts %q, calls %q", what, sc.tt.Texts(), sc.sh.Calls)
		}
		time.Sleep(5 * time.Millisecond)
		sc.tt.Frame()
	}
}

func (sc *screen) click(name string) {
	sc.t.Helper()
	if err := sc.tt.Click(name); err != nil {
		sc.t.Fatalf("click %q: %v in %q", name, err, sc.tt.Texts())
	}
	sc.tt.Advance(100 * time.Millisecond)
}

func (sc *screen) typeIn(name, text string) {
	sc.t.Helper()
	sc.click(name)
	sc.tt.Command("selectAll")
	sc.tt.Key(0, ui.KeyBackspace)
	sc.tt.Type(text)
	sc.tt.Advance(100 * time.Millisecond)
}

func (sc *screen) has(texts ...string) {
	sc.t.Helper()
	for _, s := range texts {
		if !sc.tt.HasExactText(s) {
			sc.t.Errorf("no %q in %q", s, sc.tt.Texts())
		}
	}
}

func (sc *screen) lacks(texts ...string) {
	sc.t.Helper()
	for _, s := range texts {
		if sc.tt.HasExactText(s) {
			sc.t.Errorf("%q shows", s)
		}
	}
}

func (sc *screen) called(prefix string) bool {
	return slices.ContainsFunc(sc.sh.Calls, func(c string) bool { return strings.HasPrefix(c, prefix) })
}

func TestScreenOpensOnTheMode(t *testing.T) {
	local := open(t, appshell.Standalone, nil)
	local.has("选择桌面端工作模式", "本地 Web / API 端口", "http://localhost:47910")
	local.lacks("目标 Hub / 网站链接")
	remote := open(t, appshell.Remote, nil)
	remote.has("目标 Hub / 网站链接", "已保存端点", "Mac mini", "线上站点")
	remote.lacks("本地 Web / API 端口")
}

func TestLocalButtonStartsTheEndpoint(t *testing.T) {
	sc := open(t, appshell.Standalone, func(sh *fixture.Shell) {
		sh.SetState(func(st *appshell.State) { st.Endpoint.Running = false })
	})
	sc.has("启动本机端点并进入")
	sc.typeIn("本地 Web / API 端口", "48000")
	sc.click("允许局域网设备访问本机端点")
	sc.click("启动本机端点并进入")
	sc.until("signed in", func() bool { return len(sc.entered) == 1 })
	if !sc.called("EnterLocal 48000 true MacBook Pro · 桌面端") {
		t.Errorf("calls %q", sc.sh.Calls)
	}
	running := open(t, appshell.Standalone, nil)
	running.has("进入本机端点")
}

func TestPortOutOfRangeIsSaidAtOnce(t *testing.T) {
	sc := open(t, appshell.Standalone, nil)
	sc.typeIn("本地 Web / API 端口", "80")
	sc.click("进入本机端点")
	sc.has("端口号需为 1024 - 65535 之间的整数")
	if len(sc.sh.Calls) != 0 {
		t.Errorf("calls %q", sc.sh.Calls)
	}
}

func TestEndpointThatDoesNotStartSaysWhy(t *testing.T) {
	sc := open(t, appshell.Standalone, func(sh *fixture.Shell) { sh.LocalErr = errors.New("端口 47910 已被占用") })
	sc.click("进入本机端点")
	sc.until("the reason", func() bool { return sc.tt.HasExactText("端口 47910 已被占用") })
	if len(sc.entered) != 0 {
		t.Error("signed in")
	}
	sc.has("选择桌面端工作模式", "进入本机端点")
}

func TestConnectSavesTheHubAndEntersIt(t *testing.T) {
	sc := open(t, appshell.Remote, nil)
	sc.typeIn("目标 Hub / 网站链接", "https://new.example.com")
	sc.typeIn("备注名称", "新站点")
	sc.click("连接")
	sc.until("signed in", func() bool { return len(sc.entered) == 1 })
	if want := []string{"Save 新站点 https://new.example.com", "Enter hub3"}; !slices.Equal(sc.sh.Calls, want) {
		t.Errorf("calls %q, want %q", sc.sh.Calls, want)
	}
}

func TestHubThatDoesNotKnowTheDeviceKeepsTheScreen(t *testing.T) {
	sc := open(t, appshell.Remote, func(sh *fixture.Shell) { sh.NotPaired = true })
	sc.click("连接")
	sc.until("the notice", func() bool { return sc.tt.HasExactText(appshell.ErrNotPaired.Error()) })
	if len(sc.entered) != 0 {
		t.Error("signed in")
	}
	sc.has("将当前设备配对到此 Hub")
}

func TestSavedHubs(t *testing.T) {
	sc := open(t, appshell.Remote, nil)
	sc.click("线上站点")
	sc.until("entered", func() bool { return len(sc.entered) == 1 })
	if !sc.called("Enter vps") {
		t.Errorf("calls %q", sc.sh.Calls)
	}
	sc.click("删除 线上站点")
	sc.has("删除已保存的「线上站点」？", "https://code.example.com")
	sc.click("删除")
	sc.until("forgotten", func() bool { return sc.called("Remove vps") })
	sc.until("one left", func() bool { return !sc.tt.HasExactText("线上站点") })
	if _, ok := sc.tt.Find("删除 Mac mini"); ok {
		t.Error("the last hub can be forgotten")
	}
}

func TestPairingShowsItsCodeUntilCancelled(t *testing.T) {
	sc := open(t, appshell.Remote, func(sh *fixture.Shell) { sh.Code = "482913" })
	sc.click("将当前设备配对到此 Hub")
	sc.until("the code", func() bool { return sc.tt.HasExactText("482913") })
	sc.has("等待批准当前设备", "取消配对", "trizano-carbon approve 482913", "正在将「MacBook Pro · 桌面端」接入 https://mac-mini.example.ts.net")
	sc.lacks("连接已有 Hub")
	sc.click("取消配对")
	sc.has("连接已有 Hub", "目标 Hub / 网站链接")
	sc.lacks("482913")
	if len(sc.entered) != 0 {
		t.Error("signed in")
	}

	denied := open(t, appshell.Remote, func(sh *fixture.Shell) { sh.PairErr = errors.New("这次配对被拒绝了") })
	denied.click("将当前设备配对到此 Hub")
	denied.until("denied", func() bool { return denied.tt.HasExactText("这次配对被拒绝了。") })
}

func TestScreenShowsWhyTheWindowWasLeft(t *testing.T) {
	sc := open(t, appshell.Remote, func(sh *fixture.Shell) { sh.Failure = "unavailable: connection refused" })
	sc.has("unavailable: connection refused", "重试连接")
	sc = open(t, appshell.Remote, func(sh *fixture.Shell) { sh.Notice = appshell.ErrNotPaired.Error() })
	sc.has(appshell.ErrNotPaired.Error())
	sc.lacks("重试连接")
}

func TestEndpointNotCarriedCannotStart(t *testing.T) {
	sc := open(t, appshell.Standalone, func(sh *fixture.Shell) {
		sh.SetState(func(st *appshell.State) { st.Endpoint.Bundled = false })
	})
	sc.has("未检测到内嵌的本机服务端二进制，请重新安装完整桌面包或切换到「连接已有 Hub」。")
	if a, _ := sc.tt.AccessNamed("进入本机端点"); !a.Disabled {
		t.Error("the endpoint can be started")
	}
}

func TestDeviceKeyLoginIsForThePairedHubAtItsAddress(t *testing.T) {
	sc := open(t, appshell.Remote, nil)
	sc.has("使用当前设备密钥登录")
	sc.typeIn("目标 Hub / 网站链接", "https://other.example.com")
	sc.lacks("使用当前设备密钥登录")
	sc.typeIn("目标 Hub / 网站链接", "https://mac-mini.example.ts.net/")
	sc.click("使用当前设备密钥登录")
	sc.until("entered", func() bool { return len(sc.entered) == 1 })
	if !sc.called("Enter mac-mini") {
		t.Errorf("calls %q", sc.sh.Calls)
	}
	unpaired := open(t, appshell.Remote, func(sh *fixture.Shell) {
		sh.SetState(func(st *appshell.State) { st.Active = "vps" })
	})
	unpaired.lacks("使用当前设备密钥登录")
}
