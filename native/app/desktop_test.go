//go:build !js

package app

// The desktop app's title bar in the window, a test each:
//
//  1. The sidebar's head and the headers of the pages (usage, machines, the
//     page not found, a terminal gone), the IDE window's title bar, the new session page and a session's
//     drag the window by a press on their empty top; a browser's do not.
//  2. With the sidebar open the sidebar's head keeps clear of the traffic
//     lights; with it away the header of the page does, and the sidebar's
//     toggle with it.
//  3. With the three buttons of Windows at the right, the header at the
//     top-right corner keeps clear of them.
//  4. A double click on the header of a pane's column along the top edge
//     maximizes the window, not the pane; a browser's maximizes the pane.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/nav"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

var (
	trafficLights = ui.TitleBar{Height: 28, Left: 78, Bottom: 28}
	windowButtons = ui.TitleBar{Height: 36, Right: 138, Bottom: 36}
)

// desktopWin is the window of a desktop app, whose system buttons take bar.
func desktopWin(t *testing.T, bar ui.TitleBar, route string) (*ui.Tester, *nav.Nav) {
	appshell.Current = fixture.NewShell(appshell.Standalone)
	t.Cleanup(func() { appshell.Current = nil })
	tt, _, n := win(t, 1200, 800, func() {})
	tt.SetTitleBar(bar)
	n.Go(nav.Parse(route))
	tt.Advance(time.Second)
	return tt, n
}

// Connecting replaces the connection screen and its confirmation host in
// the same window. The first close must still ask before killing the shell.
func TestCloseTerminalAfterConnecting(t *testing.T) {
	appshell.Current = fixture.NewShell(appshell.Remote)
	t.Cleanup(func() { appshell.Current = nil })
	var n *nav.Nav
	connected := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		theme.Use()
		n = nav.Use()
		m := state.New()
		act := fixture.NewInstant(m)
		ui.DynamicOn(connected.Get, func(on bool) {
			if !on {
				connect.View(func(*client.Hub) {})
				return
			}
			Window(m, act, func() {})
		})
	}, 1200, 800)
	t.Cleanup(tt.Close)
	tt.SetTitleBar(windowButtons)
	connected.Set(true)
	tt.Frame()
	n.Go(nav.Parse("/t/mac-mini/t1"))
	tt.Frame()
	click(t, tt, "关闭终端")
	click(t, tt, "取消")
	at(t, n, "/t/mac-mini/t1")
	click(t, tt, "关闭终端")
	click(t, tt, "关闭")
	tt.Frame()
	at(t, n, "/")
	if !tt.HasText("新建会话") {
		t.Fatal("main window lost after closing the terminal")
	}
}

// drags says a press on the top of the window at x starts moving the window.
func drags(tt *ui.Tester, x float32) bool {
	before := tt.WindowDrags()
	tt.ClickAt(ui.Point{X: x, Y: 3})
	return tt.WindowDrags() > before
}

func TestHeadersDragTheWindow(t *testing.T) {
	for _, route := range []string{"/usage", "/machines", "/nope", "/t/mac-mini/gone", "/", "/s/mac-mini/s1", "/ide", "/ide/mac-mini/trizano?session=s1"} {
		tt, _ := desktopWin(t, trafficLights, route)
		if !drags(tt, 700) {
			t.Errorf("the header of %s does not drag the window", route)
		}
	}
	tt, _ := desktopWin(t, trafficLights, "/")
	if !drags(tt, 120) {
		t.Error("the sidebar's head does not drag the window")
	}
	appshell.Current = nil
	tt, _, n := win(t, 1200, 800, func() {})
	n.Go(nav.Parse("/usage"))
	tt.Advance(time.Second)
	if drags(tt, 700) {
		t.Error("a browser's header drags the window")
	}
}

func TestHeadersKeepClearOfTheTrafficLights(t *testing.T) {
	tt, _ := desktopWin(t, trafficLights, "/s/mac-mini/s1")
	brand, _ := tt.Find("Trizano")
	if brand.X < 78 {
		t.Errorf("the brand is at %v, under the traffic lights", brand.X)
	}
	click(t, tt, "收起侧边栏")
	tt.Advance(time.Second)
	trigger, ok := tt.Find("显示侧栏")
	if !ok || trigger.X < 78 {
		t.Errorf("the sidebar's toggle is at %v (%v)", trigger.X, ok)
	}
	// The sidebar's state is kept for the tests after this one.
	click(t, tt, "显示侧栏")
	tt, _ = desktopWin(t, trafficLights, "/usage")
	click(t, tt, "收起侧边栏")
	tt.Advance(time.Second)
	if trigger, _ := tt.Find("显示侧栏"); trigger.X < 78 {
		t.Errorf("the usage page's toggle is at %v", trigger.X)
	}
	click(t, tt, "显示侧栏")
}

func TestHeaderAtTheTopRightKeepsClearOfTheButtons(t *testing.T) {
	tt, _ := desktopWin(t, windowButtons, "/s/mac-mini/s1")
	toggle, ok := tt.Find("打开右侧面板")
	if !ok || toggle.X+toggle.W > 1200-138 {
		t.Errorf("the panes' toggle ends at %v (%v), under the window buttons", toggle.X+toggle.W, ok)
	}
	tt, _ = desktopWin(t, windowButtons, "/usage")
	if r, _ := tt.Find("多智能体用量统计"); r.X > 400 {
		t.Errorf("the usage page's title is at %v", r.X)
	}
}

func TestNewSessionToolsBelowWindowButtons(t *testing.T) {
	tt, _ := desktopWin(t, windowButtons, "/")
	if !drags(tt, 700) {
		t.Error("workspace title no longer drags the window")
	}
	var last ui.Rect
	for _, label := range []string{"IDE", "导入会话", "分屏与面板", "打开右侧面板"} {
		box, ok := tt.Find(label)
		if !ok || box.Y < windowButtons.Bottom || box.X < last.X+last.W || last.W > 0 && box.Center().Y != last.Center().Y {
			t.Errorf("tool %q at %v after %v", label, box, last)
		}
		last = box
	}
	if last.X < 1200-windowButtons.Right {
		t.Errorf("tools still reserve the window buttons' width: %v", last)
	}
	tt.SetTitleBar(ui.TitleBar{})
	tt.Frame()
	if box, ok := tt.Find("打开右侧面板"); !ok || box.Y >= windowButtons.Bottom {
		t.Errorf("unexpected second row in fullscreen: %v", box)
	}
}

func TestDoubleClickOnAColumnHeaderMaximizesTheWindowNotThePane(t *testing.T) {
	tt, _ := desktopWin(t, trafficLights, "/s/mac-mini/s1")
	click(t, tt, "打开右侧面板")
	tt.Advance(time.Second)
	click(t, tt, "文件")
	tt.Advance(time.Second)
	head, ok := tt.Find("窗格栏")
	if !ok {
		t.Fatalf("no pane header in %q", tt.Texts())
	}
	doubleClick(tt, ui.Point{X: head.X + head.W*0.55, Y: head.Y + 3})
	tt.Advance(time.Second)
	if tt.TitleBarDoubleClicks() != 1 || !tt.HasExactText("最大化") && !tt.HasExactText("最大化窗格") {
		t.Errorf("window double clicks %d; texts %q", tt.TitleBarDoubleClicks(), tt.Texts())
	}
}

func TestDoubleClickOnAColumnHeaderMaximizesTheBrowsersPane(t *testing.T) {
	tt, _, n := win(t, 1200, 800, func() {})
	n.Go(nav.Parse("/s/mac-mini/s1"))
	tt.Advance(time.Second)
	click(t, tt, "打开右侧面板")
	tt.Advance(time.Second)
	click(t, tt, "文件")
	tt.Advance(time.Second)
	head, _ := tt.Find("窗格栏")
	doubleClick(tt, ui.Point{X: head.X + head.W*0.55, Y: head.Y + 3})
	tt.Advance(time.Second)
	if !tt.HasExactText("还原") {
		t.Errorf("the pane is not maximized: %q", tt.Texts())
	}
}

// doubleClick clicks at p, and presses again as the second press of a double
// click: the engine counts a second press only on what the first pressed.
func doubleClick(tt *ui.Tester, p ui.Point) {
	tt.ClickAt(p)
	tt.PressButton(p, 0, 2)
	tt.Release(p)
	tt.Frame()
}
