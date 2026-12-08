package app

import (
	"os"
	"testing"

	connectrpc "connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "app-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// win runs the window over the sample data at the given size, with extra
// made after it.
func win(t *testing.T, w, h float32, extra func()) (*ui.Tester, *state.App, *nav.Nav) {
	var m *state.App
	var n *nav.Nav
	tt := ui.NewTester(func() {
		theme.Use()
		m, n = state.New(), nav.Use()
		Window(m, fixture.NewInstant(m), func() { connect.View(func(*client.Hub) {}) })
		extra()
	}, w, h)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	return tt, m, n
}

func click(t *testing.T, tt *ui.Tester, label string) {
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func at(t *testing.T, n *nav.Nav, want string) {
	t.Helper()
	if got := n.Current().String(); got != want {
		t.Fatalf("at %q, want %q", got, want)
	}
}

func TestSidebarGoesToSessionsAndBack(t *testing.T) {
	tt, _, n := win(t, 1200, 800, func() {})
	for _, text := range []string{"Mac mini", "VPS", "trizano", "notes", "site", "原生界面原型", "部署脚本", "新会话", "选择一个会话"} {
		if !tt.HasText(text) {
			t.Errorf("no %q in %q", text, tt.Texts())
		}
	}
	click(t, tt, "原生界面原型")
	tt.Frame()
	at(t, n, "/s/mac-mini/s1")
	if !tt.HasText("允许一次") {
		t.Fatalf("s1's timeline: %q", tt.Texts())
	}
	click(t, tt, "修复时间线滚动")
	tt.Frame()
	at(t, n, "/s/mac-mini/s2")
	if tt.HasText("允许一次") || !tt.HasText("工作中") {
		t.Fatalf("s2's timeline: %q", tt.Texts())
	}
	n.Back()
	tt.Frame()
	at(t, n, "/s/mac-mini/s1")
	if !tt.HasText("允许一次") {
		t.Errorf("back at s1: %q", tt.Texts())
	}
}

func TestInfoChangeUpdatesOneRow(t *testing.T) {
	tt, m, _ := win(t, 1200, 800, func() {})
	se := m.Nodes.Peek()[0].Sessions.Peek()[2]
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	// Running is no notice; a failure would toast, which is new nodes.
	info.Title, info.State = "整理月报", nodev1.SessionState_SESSION_STATE_RUNNING
	before := tt.Stats()
	se.Info.Set(info)
	tt.Frame()
	if made := tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
	if !tt.HasText("整理月报") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestPagesToComeShowAPlaceholderAndGoBack(t *testing.T) {
	tt, _, n := win(t, 1200, 800, func() {})
	for route, title := range map[string]string{
		"/t/mac-mini/t1": "终端", "/ide": "IDE", "/ide/mac-mini/trizano?session=s1": "IDE", "/machines": "机器",
		"/s/mac-mini/s2?settings=general": "设置", "/?node=vps&workspace=workspaces%2Fsite": "新建会话",
	} {
		n.Go(nav.SessionOf(state.SessionKey{Node: "mac-mini", Session: "s1"}))
		n.Go(nav.Parse(route))
		tt.Frame()
		if !tt.HasText("这个页面还在迁移中") || !tt.HasExactText(title) {
			t.Fatalf("%s: %q", route, tt.Texts())
		}
		click(t, tt, "返回")
		tt.Frame()
		at(t, n, "/s/mac-mini/s1")
	}
	n.Go(nav.Parse("/nope"))
	tt.Frame()
	click(t, tt, "返回首页")
	tt.Frame()
	at(t, n, "/")
}

func TestUsageRouteShowsTheUsagePage(t *testing.T) {
	tt, _, n := win(t, 1200, 800, func() {})
	n.Go(nav.Parse("/usage"))
	tt.Frame()
	if !tt.HasExactText("多智能体用量统计") || tt.HasText("这个页面还在迁移中") {
		t.Fatalf("%q", tt.Texts())
	}
}

func TestNarrowWindowTakesTurns(t *testing.T) {
	tt, _, n := win(t, 390, 800, func() {})
	if !tt.HasText("整理周报") || tt.HasText("返回") {
		t.Fatalf("list first: %q", tt.Texts())
	}
	click(t, tt, "原生界面原型")
	tt.Frame()
	if tt.HasText("整理周报") || !tt.HasText("返回") {
		t.Fatalf("session shown: %q", tt.Texts())
	}
	click(t, tt, "返回")
	tt.Frame()
	if !tt.HasText("整理周报") {
		t.Errorf("back to the list: %q", tt.Texts())
	}
	at(t, n, "/")
}

func TestSidebarShortcutWorksInTheComposerButNotInATerminal(t *testing.T) {
	tt, _, n := win(t, 1200, 800, func() {
		keys.Terminal(ui.Box().Style(s.Position(s.Absolute), s.Width(40), s.Height(20)).Focusable().Label("终端"))
	})
	n.Go(nav.SessionOf(state.SessionKey{Node: "mac-mini", Session: "s1"}))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyB)
	if tt.HasText("整理周报") {
		t.Fatal("the sidebar stays")
	}
	if err := tt.Focus("消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyB)
	if !tt.HasText("整理周报") {
		t.Fatal("the sidebar stays away from the composer")
	}
	if err := tt.Focus("终端"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyB)
	if !tt.HasText("整理周报") {
		t.Error("the sidebar went from a terminal")
	}
}

func TestPreviousAndNextSessionFollowTheSidebar(t *testing.T) {
	tt, _, n := win(t, 1200, 800, func() {})
	key := func(by ui.Key) {
		tt.Key(ui.Cmd|ui.Alt, by)
		tt.Frame()
	}
	key(ui.KeyBracketRight)
	at(t, n, "/s/mac-mini/s1")
	for _, want := range []string{"/s/mac-mini/s2", "/s/mac-mini/s3", "/s/mac-mini/s4", "/s/vps/s5"} {
		key(ui.KeyBracketRight)
		at(t, n, want)
	}
	key(ui.KeyBracketLeft)
	at(t, n, "/s/mac-mini/s4")
}

func TestFailureShowsTheErrorsMessage(t *testing.T) {
	tt, m, _ := win(t, 1200, 800, func() {})
	m.Report(connectrpc.NewError(connectrpc.CodeUnavailable, "hub 不可达"))
	tt.Frame()
	if !tt.HasExactText("hub 不可达") || tt.HasText("unavailable") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestSignedOutShowsSignIn(t *testing.T) {
	tt, m, _ := win(t, 1200, 800, func() {})
	m.SignedIn.Set(false)
	tt.Frame()
	if !tt.HasText("连接 hub") || tt.HasText("原生界面原型") {
		t.Errorf("texts %q", tt.Texts())
	}
}
