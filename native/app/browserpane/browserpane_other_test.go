//go:build !js

package browserpane

// What only a desktop has: the node's ports forwarded to it (each test is
// one line of it):
//
// 32. An address of a loopback port opens a tab of this device's, which
//     holds the port while it is open, can open in the system's browser, and
//     lets the port go as it closes (TestLoopbackForwards).
// 33. An address of the port a tab shows goes to that tab, and one of another
//     port opens another (TestForwardAddress).

import (
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/embed"
)

// freePort is a port nothing listens on.
func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// listens says the port can be listened on.
func listens(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

// noWebView is a window that makes none.
func noWebView(t *testing.T) {
	embed.NewWebView = func() (*mygo.WebView, error) { return nil, errors.New("没有网页视图") }
	t.Cleanup(func() { embed.NewWebView = nil })
}

func TestLoopbackForwards(t *testing.T) {
	noWebView(t)
	r := newRig(t, 1400, 800)
	port := freePort(t)
	t.Cleanup(func() { stopForward(port) })
	r.ps.ToggleArea(scope1)
	r.tt.Frame()
	if err := r.tt.Focus("搜索文件或输入 URL"); err != nil {
		t.Fatal(err)
	}
	r.tt.Type(fmt.Sprintf("http://127.0.0.1:%d/app", port))
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Frame()
	tab := fmt.Sprintf("127.0.0.1:%d/app", port)
	if !r.has(tab) || len(r.browsers().Created()) != 0 || r.ps.BrowserTab("mac-mini") != fmt.Sprintf("forward:mac-mini:%d", port) {
		t.Fatalf("no forwarded tab: %q", r.tt.Texts())
	}
	if !r.has("无法显示转发的页面：没有网页视图") || !r.named("在系统浏览器打开") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	if listens(port) {
		t.Error("the port is free while the tab is open")
	}
	r.click("关闭 " + tab)
	if !listens(port) || r.has(tab) {
		t.Errorf("the port is held after closing, or the tab stays: %q", r.tt.Texts())
	}
}

func TestForwardAddress(t *testing.T) {
	noWebView(t)
	r := newRig(t, 1400, 800)
	a, b := freePort(t), freePort(t)
	t.Cleanup(func() { stopForward(a); stopForward(b) })
	open := func(port int, path string) {
		r.typeAddress(fmt.Sprintf("127.0.0.1:%d%s", port, path))
	}
	r.host.Open(scope1, "mac-mini", "workspaces/trizano", fmt.Sprintf("http://127.0.0.1:%d/", a), OpenOptions{}, func() {})
	r.tt.Frame()
	tabs := Forwards("mac-mini")
	open(a, "/next")
	if got := tabs.Peek(); len(got) != 1 || got[0].Info.Peek().URL != fmt.Sprintf("http://127.0.0.1:%d/next", a) || got[0].Info.Peek().Nonce != 2 {
		t.Fatalf("tabs %+v", got)
	}
	open(b, "/")
	if got := tabs.Peek(); len(got) != 2 || got[1].Port != b {
		t.Errorf("tabs %+v", got)
	}
}
