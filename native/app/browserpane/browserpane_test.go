package browserpane

// The browser pane, as a user sees it (each test is one line of it):
//
//  1. With no tab the toolbar is there but for what needs a tab, and the
//     stage tells where to start (TestEmptyPane).
//  2. "新建标签页" in the empty stage opens a blank tab sized to the stage,
//     which is shown and attached (TestNewTabButton).
//  3. An address entered with no tab opens a tab at it, as the bar makes
//     of what was typed (TestAddressOpensTab).
//  4. With a tab, an address goes to it (TestAddressNavigates).
//  5. The tabs are named by title, else address, else "新标签页"; one chosen
//     is shown, attached and the other let go (TestTabsSwitch).
//  6. A tab's cross closes it on the node, and the one before shows
//     (TestCloseTab).
//  7. A frame shows as the page, is acked, and the note of connecting goes
//     (TestFrameShows).
//  8. A broken connection says so and attaches again (TestReconnects).
//  9. A connection the hub ended for good says why, and stays ended
//     (TestClosedForGood).
// 10. The toolbar follows the tab: history buttons by its flags, its
//     address while the bar is not edited (TestToolbarFollowsTab).
// 11. Back, forward and reload go to the page (TestHistoryButtons).
// 12. A preset locks the page to its size, "自动" lets it follow the stage
//     (TestPresets).
// 13. While not locked, the page is sized to the stage as it settles
//     (TestAutoViewport).
// 14. The pointer is forwarded in the page's coordinates: moves, presses
//     with their button and clicks, releases, and the wheel (TestPointer).
// 15. A finger drags to scroll, and taps to click (TestTouch).
// 16. Text typed goes in as typed, keys that are not text go as keys with
//     their modifiers, paste is left to the field (TestKeysAndText).
// 17. "批注" turns annotating on and off, showing what it does, and needs a
//     tab (TestAnnotateToggle).
// 18. While annotating, the element under the pointer is asked for and boxed
//     (TestHoverHighlight).
// 19. A click captures the element, a card asks for a comment, and
//     Ctrl+Enter takes the note, which numbers a pin on the page and shows
//     in the dock (TestClickTakesNote).
// 20. A drag of more than a few pixels captures the region (TestDragCapturesRegion).
// 21. The card's cancel, its cross and Escape let the note go
//     (TestCancelNote).
// 22. A capture that fails says so and opens no card (TestCaptureFailure).
// 23. Holding Space while annotating gives the page the pointer
//     (TestSpacePassesThrough).
// 24. A pin shows only on the page it was taken on (TestPinsPerPage).
// 25. A page opening a tab switches to it, and a note of the node's is
//     shown (TestPageOpensTab).
// 26. On a phone the pane is a sheet with the same toolbar, the preset
//     named by its icon alone (TestPhoneSheet).
// 27. Closing the pane lets the tab go (TestClosingPaneDetaches).
// 28. Open shows an address in a new tab of the session's pane
//     (TestOpenShowsTab).
// 29. The launcher offers the node's servers and opens one in the pane
//     (TestLauncherServers).
// 34. A frame, and a change of the page's state that only the buttons show,
//     make no element (TestUpdatesMakeNothing).

import (
	"connectrpc.com/connect/v2"
	"image/color"
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/webannotations"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "browserpane-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const scope1 = "mac-mini/sessions/s1"

var s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}

type rig struct {
	t    *testing.T
	tt   *ui.Tester
	act  state.Actions
	m    *state.App
	ps   *layout.Panes
	host *Browser
	// opens are the addresses the launcher's servers were opened at; opened
	// says an address was opened.
	opens  []string
	opened bool
}

// newRig is the stage over the sample data with the pane installed.
func newRig(t *testing.T, w, h float32) *rig { return newRigWith(t, w, h, false) }

// newRigWith is newRig, whose node answers off the main thread, as a hub's
// do, when async: for the streams that wait.
func newRigWith(t *testing.T, w, h float32, async bool) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey} {
			st.Local.Remove(k)
		}
		webannotations.Clear(scope1)
		Forwards("mac-mini").Set(nil)
		r.m = state.New()
		n := nav.Use()
		r.act = fixture.NewInstant(r.m)
		if async {
			r.act = fixture.Async(r.act)
		}
		r.ps = panes.Use()
		stage.Keep(r.m, r.act)
		r.host = Host(r.m, r.act)
		hooks := stage.Hooks{
			Hooks: panes.Hooks{
				Sidebar: panes.Sidebar{Away: func() bool { return true }, Open: func() bool { return false }, Fold: func(bool) {}, Drawer: func(bool) {}, Trigger: func() {}},
				Pill:    func(*state.Session) {},
				OpenURL: func(p panes.Props, url string) {
					r.host.Open(p.Scope, p.Key.Node, p.Workspace.Peek().GetName(), url, OpenOptions{Width: 640, Height: 480}, func() { r.opened = true })
				},
				Servers: func(p panes.Props) func() []panes.Server { return Servers(r.m, r.act, p) },
				OpenServer: func(p panes.Props, srv panes.Server) {
					r.opens = append(r.opens, srv.URL)
				},
			},
			Header:   func(state.SessionKey, *stage.Pane, func()) { ui.Text("头部") },
			Timeline: func(state.SessionKey) { ui.Text("时间线").Style(s.Grow(1)) },
			Composer: func(key state.SessionKey) {
				webannotations.Dock(r.m, r.act, ui.Untrack(func() *state.Session { return r.m.Session(key) }))
			},
			NewSession: func(layout.Hints, *stage.Pane, func(state.SessionKey)) {},
		}
		n.View(func() { stage.View(r.m, r.act, hooks) })
		n.Go(nav.SessionOf(s1))
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := r.tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		r.tt.Close()
	})
	r.tt.Frame()
	return r
}

// until runs frames, as the sockets' news comes, until cond holds.
func (r *rig) until(what string, cond func() bool) {
	r.t.Helper()
	for range 800 {
		r.tt.Frame()
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	r.t.Fatalf("%s never; texts %q", what, r.tt.Texts())
}

func (r *rig) has(text string) bool { return r.tt.HasText(text) }

func (r *rig) named(label string) bool {
	_, ok := r.tt.AccessNamed(label)
	return ok
}

// value is what the address bar holds.
func (r *rig) value() string {
	a, _ := r.tt.AccessNamed("浏览器地址栏")
	return a.Value
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

// show opens the browser pane of s1.
func (r *rig) show() {
	r.ps.Open(scope1, layout.Browser)
	r.tt.Frame()
}

// browsers are the far end of the tabs.
func (r *rig) browsers() *fixture.Browsers { return fixture.BrowsersOf(r.act) }

// tab makes a tab of the node, shown and attached.
func (r *rig) tab(name, title, url string) {
	fixture.AddTab(r.act, "mac-mini", &nodev1.BrowserTab{Name: name, Workspace: "workspaces/trizano", Title: title, Url: url, Width: 800, Height: 500})
	r.ps.SetBrowserTab("mac-mini", name)
	r.tt.Frame()
}

// attached waits for the tab to be attached.
func (r *rig) attached(name string) {
	r.t.Helper()
	r.until("the tab attached", func() bool { return r.browsers().Attached(name) == 1 && !r.has("正在连接浏览器…") })
}

// typeAddress types a text in the address bar and enters it.
func (r *rig) typeAddress(text string) {
	r.t.Helper()
	if err := r.tt.Focus("浏览器地址栏"); err != nil {
		r.t.Fatal(err)
	}
	r.tt.Key(ui.Ctrl, ui.KeyA)
	r.tt.Type(text)
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Frame()
}

func (r *rig) requests(name string) []*nodev1.AttachTabRequest { return r.browsers().Requests(name) }

// last is the last request of a kind, which pick says by returning it.
func last[T any](reqs []*nodev1.AttachTabRequest, pick func(*nodev1.AttachTabRequest) *T) *T {
	for i := len(reqs) - 1; i >= 0; i-- {
		if v := pick(reqs[i]); v != nil {
			return v
		}
	}
	return nil
}

func navOf(req *nodev1.AttachTabRequest) *nodev1.BrowserNavAction { return req.GetNav() }

func viewportOf_(req *nodev1.AttachTabRequest) *nodev1.BrowserViewport { return req.GetViewport() }

func mouseOf(req *nodev1.AttachTabRequest) *nodev1.BrowserMouseInput { return req.GetMouse() }

func (r *rig) mice(name string) []*nodev1.BrowserMouseInput {
	var out []*nodev1.BrowserMouseInput
	for _, q := range r.requests(name) {
		if m := q.GetMouse(); m != nil {
			out = append(out, m)
		}
	}
	return out
}

var blue = color.RGBA{R: 0x33, G: 0x66, B: 0xcc, A: 0xff}

func TestEmptyPane(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.until("the stage", func() bool { return r.named("新建标签页") })
	if !r.has("在上方地址栏输入 URL，或从「服务」窗格打开开发服务器") || !r.named("新建标签页") {
		t.Errorf("the stage does not start: %q", r.tt.Texts())
	}
	for _, label := range []string{"后退", "前进", "刷新", "切换视口尺寸", "批注"} {
		if r.tt.Focused(label) {
			t.Errorf("%s has the focus", label)
		}
	}
	if !r.named("浏览器地址栏") || r.named("浏览器标签") {
		t.Error("the address bar is missing, or tabs show with none")
	}
}

func TestNewTabButton(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.until("the stage", func() bool { return r.named("新建标签页") })
	stageRect, _ := r.tt.Find("浏览器画面区")
	r.click("新建标签页")
	created := r.browsers().Created()
	if len(created) != 1 || created[0].Url != "about:blank" || created[0].Workspace != "workspaces/trizano" || created[0].Width == 0 || created[0].Height == 0 {
		t.Fatalf("created %+v", created)
	}
	if float32(created[0].Width) != float32(int(stageRect.W)) || float32(created[0].Height) != float32(int(stageRect.H)) {
		t.Errorf("the tab is %d×%d in a stage %v×%v", created[0].Width, created[0].Height, stageRect.W, stageRect.H)
	}
	r.attached("tabs/t1")
	if !r.has("新标签页") || r.has("在上方地址栏输入 URL，或从「服务」窗格打开开发服务器") {
		t.Errorf("texts %q", r.tt.Texts())
	}
}

func TestAddressOpensTab(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.typeAddress("example.com")
	created := r.browsers().Created()
	if len(created) != 1 || created[0].Url != "https://example.com" {
		t.Fatalf("created %+v", created)
	}
	r.attached("tabs/t1")
}

func TestAddressNavigates(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	r.typeAddress("example.org/a")
	r.until("the navigation", func() bool { return last(r.requests("tabs/t1"), navOf) != nil })
	if n := last(r.requests("tabs/t1"), navOf); n.Kind != nodev1.BrowserNavKind_BROWSER_NAV_KIND_GOTO || n.Url != "https://example.org/a" {
		t.Errorf("nav %+v", n)
	}
	if len(r.browsers().Created()) != 0 {
		t.Error("a tab was made")
	}
}

func TestTabsSwitch(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.tab("tabs/t2", "", "https://example.com/docs/a")
	r.tab("tabs/t3", "", "about:blank")
	for _, label := range []string{"首页", "example.com/docs/a", "新标签页"} {
		if !r.has(label) {
			t.Errorf("no tab %q in %q", label, r.tt.Texts())
		}
	}
	r.attached("tabs/t3")
	r.click("首页")
	r.attached("tabs/t1")
	r.until("the old tab let go", func() bool { return r.browsers().Attached("tabs/t3") == 0 })
	if r.ps.BrowserTab("mac-mini") != "tabs/t1" {
		t.Errorf("chosen %q", r.ps.BrowserTab("mac-mini"))
	}
}

func TestCloseTab(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.tab("tabs/t2", "文档", "https://example.com/docs")
	r.attached("tabs/t2")
	r.click("关闭 文档")
	if got := r.browsers().Closed(); len(got) != 1 || got[0] != "tabs/t2" {
		t.Fatalf("closed %v", got)
	}
	r.attached("tabs/t1")
	if r.has("文档") {
		t.Error("the tab stays")
	}
}

func TestFrameShows(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	if !r.has("正在连接浏览器…") && r.browsers().Attached("tabs/t1") == 0 {
		t.Log("attached at once")
	}
	r.attached("tabs/t1")
	r.until("the frame", func() bool {
		box, _ := r.tt.Find("浏览器画面")
		return r.tt.Image().RGBAAt(int(box.X+box.W/2), int(box.Y+box.H/2)) == blue
	})
	r.until("the ack", func() bool { return r.browsers().Acks("tabs/t1") > 0 })
}

func TestReconnects(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	r.browsers().Drop("tabs/t1")
	r.until("the note", func() bool { return r.has("正在重新连接浏览器…") })
	r.until("attached again", func() bool {
		return r.browsers().Attaches("tabs/t1") == 2 && r.browsers().Attached("tabs/t1") == 1 && !r.has("正在重新连接浏览器…")
	})
}

func TestClosedForGood(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	r.browsers().End("tabs/t1", 4404, "没有这个标签")
	r.until("the reason", func() bool { return r.has("没有这个标签") })
	time.Sleep(700 * time.Millisecond)
	r.tt.Frame()
	if r.browsers().Attaches("tabs/t1") != 1 {
		t.Errorf("attached %d times", r.browsers().Attaches("tabs/t1"))
	}
}

func TestToolbarFollowsTab(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "http://localhost:5733/")
	r.attached("tabs/t1")
	if r.value() != "http://localhost:5733/" {
		t.Errorf("the address is %q", r.value())
	}
	// Disabled, a button does nothing.
	r.click("后退")
	if last(r.requests("tabs/t1"), navOf) != nil {
		t.Error("back went with no history")
	}
	// What the socket tells goes before what the node's events do.
	r.browsers().SendState("tabs/t1", &nodev1.BrowserTab{Name: "tabs/t1", Url: "http://localhost:5733/next", Title: "下一页", CanGoBack: true, Width: 800, Height: 500})
	r.until("the address followed", func() bool { return r.value() == "http://localhost:5733/next" })
	r.click("后退")
	r.until("back", func() bool { return last(r.requests("tabs/t1"), navOf) != nil })
	// An address being typed is left alone by the page changing, and let
	// go of as the focus leaves.
	if err := r.tt.Focus("浏览器地址栏"); err != nil {
		t.Fatal(err)
	}
	r.tt.Key(ui.Ctrl, ui.KeyA)
	r.tt.Type("typing")
	r.browsers().SendState("tabs/t1", &nodev1.BrowserTab{Name: "tabs/t1", Url: "http://localhost:5733/third", Width: 800, Height: 500})
	acks := r.browsers().Acks("tabs/t1")
	r.browsers().SendFrame("tabs/t1", blue)
	r.until("the news taken", func() bool { return r.browsers().Acks("tabs/t1") > acks })
	r.tt.Frame()
	if r.value() != "typing" {
		t.Errorf("the typed address was replaced: %q", r.value())
	}
	r.tt.ClickAt(ui.Point{X: 5, Y: 5})
	r.until("the address back", func() bool { return r.value() == "http://localhost:5733/third" })
}

func TestHistoryButtons(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	fixture.AddTab(r.act, "mac-mini", &nodev1.BrowserTab{Name: "tabs/t1", Url: "https://example.com/", CanGoBack: true, CanGoForward: true, Width: 800, Height: 500})
	r.ps.SetBrowserTab("mac-mini", "tabs/t1")
	r.attached("tabs/t1")
	for _, label := range []string{"后退", "前进", "刷新"} {
		r.click(label)
	}
	var kinds []nodev1.BrowserNavKind
	r.until("the three", func() bool {
		kinds = nil
		for _, q := range r.requests("tabs/t1") {
			if q.GetNav() != nil {
				kinds = append(kinds, q.GetNav().Kind)
			}
		}
		return len(kinds) == 3
	})
	if kinds[0] != nodev1.BrowserNavKind_BROWSER_NAV_KIND_BACK || kinds[1] != nodev1.BrowserNavKind_BROWSER_NAV_KIND_FORWARD || kinds[2] != nodev1.BrowserNavKind_BROWSER_NAV_KIND_RELOAD {
		t.Errorf("kinds %v", kinds)
	}
}

func TestPresets(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	r.click("切换视口尺寸")
	r.click("手机 390×844")
	r.until("the viewport", func() bool { return last(r.requests("tabs/t1"), viewportOf_) != nil })
	if v := last(r.requests("tabs/t1"), viewportOf_); v.Width != 390 || v.Height != 844 || v.Dpr != 2 || !v.Locked || !v.Mobile {
		t.Errorf("viewport %+v", v)
	}
	// The node tells the tab locked; the button names the preset.
	r.browsers().SendState("tabs/t1", &nodev1.BrowserTab{Name: "tabs/t1", Url: "https://example.com/", Width: 390, Height: 844, ViewportLocked: true})
	r.until("the name", func() bool { return r.has("手机 390×844") })
	r.click("切换视口尺寸")
	r.click("自动")
	r.until("the auto viewport", func() bool {
		v := last(r.requests("tabs/t1"), viewportOf_)
		return v != nil && !v.Locked
	})
	if v := last(r.requests("tabs/t1"), viewportOf_); v.Width == 0 || v.Height == 0 {
		t.Errorf("viewport %+v", v)
	}
}

func TestAutoViewport(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	box, _ := r.tt.Find("浏览器画面区")
	r.until("the stage's size", func() bool {
		time.Sleep(viewportWait)
		r.tt.Advance(viewportWait)
		v := last(r.requests("tabs/t1"), viewportOf_)
		return v != nil
	})
	if v := last(r.requests("tabs/t1"), viewportOf_); float32(v.Width) != float32(int(box.W)) || float32(v.Height) != float32(int(box.H)) || v.Locked {
		t.Errorf("viewport %+v for a stage %v×%v", v, box.W, box.H)
	}
}

// at is the point of the page's surface a fraction of the way along it.
func (r *rig) at(fx, fy float32) ui.Point {
	box, ok := r.tt.Find("浏览器画面")
	if !ok {
		r.t.Fatal("no surface")
	}
	return ui.Point{X: box.X + box.W*fx, Y: box.Y + box.H*fy}
}

// micro says two coordinates are the same, within a thousandth.
func near(a, b float32) bool { return a-b < 0.01 && b-a < 0.01 }

// shown makes a tab of 800×500, attached and shown.
func (r *rig) openTab() {
	r.show()
	r.tab("tabs/t1", "首页", "http://localhost:5733/settings")
	r.attached("tabs/t1")
	r.until("the surface", func() bool { _, ok := r.tt.Find("浏览器画面"); return ok })
}

// presses are the presses and releases among the mouse's events.
func presses(all []*nodev1.BrowserMouseInput) []*nodev1.BrowserMouseInput {
	var out []*nodev1.BrowserMouseInput
	for _, m := range all {
		if m.Kind == nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_DOWN || m.Kind == nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_UP {
			out = append(out, m)
		}
	}
	return out
}

func (r *rig) waitPresses(n int) []*nodev1.BrowserMouseInput {
	r.t.Helper()
	var got []*nodev1.BrowserMouseInput
	r.until("the presses", func() bool { got = presses(r.mice("tabs/t1")); return len(got) >= n })
	return got
}

func (r *rig) waitMice(n int) []*nodev1.BrowserMouseInput {
	r.t.Helper()
	var got []*nodev1.BrowserMouseInput
	r.until("the mouse", func() bool { got = r.mice("tabs/t1"); return len(got) >= n })
	return got
}

func TestPointer(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	p := r.at(0.25, 0.5)
	r.tt.MoveTo(p)
	got := r.waitMice(1)
	if m := got[len(got)-1]; m.Kind != nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_MOVE || !near(m.X, 200) || !near(m.Y, 250) {
		t.Errorf("move %+v", m)
	}
	r.tt.PressButton(p, 0, 1)
	r.tt.ReleaseButton(p, 0)
	got = r.waitPresses(2)
	if d, u := got[0], got[1]; d.Kind != nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_DOWN || d.Button != 0 || d.Clicks != 1 || u.Kind != nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_UP || !near(d.X, 200) {
		t.Errorf("click %+v %+v", d, u)
	}
	r.tt.PressButton(p, 1, 1)
	r.tt.ReleaseButton(p, 1)
	got = r.waitPresses(4)
	if d := got[2]; d.Kind != nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_DOWN || d.Button != 2 {
		t.Errorf("right press %+v: the secondary button is the page's 2", d)
	}
	n := len(r.mice("tabs/t1"))
	r.tt.Scroll(p, 0, 30)
	got = r.waitMice(n + 1)
	if w := got[len(got)-1]; w.Kind != nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_WHEEL || w.Dy != 30 || !near(w.X, 200) {
		t.Errorf("wheel %+v", w)
	}
}

func TestTouch(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.tt.UsePointer(ui.PointerTouch, 0.5)
	p := r.at(0.5, 0.5)
	r.tt.PressButton(p, 0, 1)
	r.tt.MoveTo(ui.Point{X: p.X, Y: p.Y - 40})
	r.tt.ReleaseButton(ui.Point{X: p.X, Y: p.Y - 40}, 0)
	var w *nodev1.BrowserMouseInput
	r.until("the scroll", func() bool {
		for _, m := range r.mice("tabs/t1") {
			if m.Kind == nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_WHEEL {
				w = m
			}
		}
		return w != nil
	})
	if w.Dy <= 0 {
		t.Fatalf("a finger moving up scrolls the page down: %+v", w)
	}
	r.tt.PressButton(p, 0, 1)
	r.tt.ReleaseButton(p, 0)
	got := r.waitPresses(2)
	if got[0].Kind != nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_DOWN || got[1].Kind != nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_UP {
		t.Errorf("a tap: %+v", got)
	}
}

func TestKeysAndText(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.tt.ClickAt(r.at(0.5, 0.5))
	r.tt.Type("ab")
	r.until("the text", func() bool {
		for _, q := range r.requests("tabs/t1") {
			if q.GetInsertText() == "ab" || q.GetInsertText() == "a" {
				return true
			}
		}
		return false
	})
	var typed string
	r.until("all of it", func() bool {
		typed = ""
		for _, q := range r.requests("tabs/t1") {
			typed += q.GetInsertText()
		}
		return typed == "ab"
	})
	n := len(r.requests("tabs/t1"))
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Key(ui.Ctrl, ui.KeyA)
	r.tt.Key(ui.Cmd, ui.KeyV)
	r.until("the keys", func() bool { return len(r.requests("tabs/t1")) >= n+4 })
	var keys []*nodev1.BrowserKeyInput
	for _, q := range r.requests("tabs/t1")[n:] {
		if k := q.GetKey(); k != nil {
			keys = append(keys, k)
		}
	}
	// Enter and Ctrl+A go down and up; Ctrl+V is left to the field, whose
	// paste has nothing to paste: its release goes, as the web's.
	if len(keys) < 4 || keys[0].Key != "Enter" || keys[0].KeyCode != 13 || keys[0].Kind != nodev1.BrowserKeyKind_BROWSER_KEY_KIND_DOWN ||
		keys[1].Kind != nodev1.BrowserKeyKind_BROWSER_KEY_KIND_UP || keys[2].Key != "a" || keys[2].Code != "KeyA" || keys[2].Modifiers != 2 {
		t.Errorf("keys %+v", keys)
	}
	for _, k := range keys {
		if k.Key == "v" && k.Kind == nodev1.BrowserKeyKind_BROWSER_KEY_KIND_DOWN {
			t.Error("the paste key went down to the page")
		}
	}
}

// annotate turns annotating on.
func (r *rig) annotate() {
	r.t.Helper()
	r.click("批注")
	if !r.named("网页批注覆盖层") {
		r.t.Fatalf("not annotating: %q", r.tt.Texts())
	}
}

// shown counts the elements showing exactly text.
func (r *rig) shown(text string) int {
	n := 0
	for _, s := range r.tt.Texts() {
		if s == text {
			n++
		}
	}
	return n
}

func TestAnnotateToggle(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.until("the stage", func() bool { return r.named("新建标签页") })
	r.click("批注")
	if r.has("点击任意位置即可添加批注") {
		t.Error("annotating with no tab")
	}
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	r.click("批注")
	if !r.has("点击任意位置即可添加批注，也可拖动选取区域。按住空格键时可暂时操作网页") || !r.named("网页批注覆盖层") {
		t.Fatalf("annotating is not on: %q", r.tt.Texts())
	}
	if a, _ := r.tt.AccessNamed("批注"); !a.Checked {
		t.Error("the button does not look pressed")
	}
	r.click("退出批注")
	if r.has("点击任意位置即可添加批注") || r.named("网页批注覆盖层") {
		t.Error("annotating stays")
	}
}

func TestHoverHighlight(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.annotate()
	r.tt.MoveTo(r.at(0.5, 0.5))
	var hit *nodev1.BrowserRect
	r.until("the question", func() bool {
		hit = last(r.requests("tabs/t1"), func(q *nodev1.AttachTabRequest) *nodev1.BrowserRect { return q.GetHitTest() })
		return hit != nil
	})
	if !near(hit.X, 400) || !near(hit.Y, 250) {
		t.Errorf("asked at %v, %v", hit.X, hit.Y)
	}
	r.browsers().SendHit("tabs/t1", &nodev1.BrowserHitResult{Rect: &nodev1.BrowserRect{X: 100, Y: 100, Width: 200, Height: 80}, Label: "<button> (SaveButton)", Tag: "button"})
	r.until("the label", func() bool { return r.has("<button> (SaveButton)") })
	// A page that tells no element takes the box away.
	r.browsers().SendHit("tabs/t1", &nodev1.BrowserHitResult{})
	r.until("no label", func() bool { return !r.has("<button> (SaveButton)") })
}

// note takes a note by a click at the surface's middle, and waits for its card.
func (r *rig) note() {
	r.t.Helper()
	r.tt.ClickAt(r.at(0.5, 0.5))
	r.until("the card", func() bool { return r.named("添加网页批注") })
}

func TestClickTakesNote(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.annotate()
	r.note()
	caps := r.browsers().Captures()
	if len(caps) != 1 || caps[0].Tab != "tabs/t1" || !caps[0].WithScreenshot || caps[0].Rect.Width != 0 || caps[0].Rect.Height != 0 || !near(caps[0].Rect.X, 400) {
		t.Fatalf("captures %+v", caps)
	}
	if !r.has(`<button> "保存设置"`) || !r.has("src/SettingsModal.tsx:142") {
		t.Errorf("the card does not tell the element: %q", r.tt.Texts())
	}
	r.tt.Type("按钮右边距太窄")
	r.tt.Key(ui.Cmd, ui.KeyEnter)
	r.tt.Frame()
	got := webannotations.Of(scope1).Peek()
	if len(got) != 1 || got[0].Comment != "按钮右边距太窄" || !got[0].IncludeScreenshot || got[0].TabName != "tabs/t1" || got[0].Element.Tag != "button" {
		t.Fatalf("notes %+v", got)
	}
	if r.named("添加网页批注") || !r.named("删除网页批注 #1") {
		t.Errorf("the card stays or the dock lacks the note: %q", r.tt.Texts())
	}
	// The pin numbers the note on the page, as the dock does.
	if r.shown("1") != 2 {
		t.Errorf("no pin: %q", r.tt.Texts())
	}
}

func TestDragCapturesRegion(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.annotate()
	from, to := r.at(0.25, 0.25), r.at(0.75, 0.75)
	r.tt.Drag(from, to)
	r.until("the card", func() bool { return r.named("添加网页批注") })
	caps := r.browsers().Captures()
	if len(caps) != 1 || !near(caps[0].Rect.X, 200) || !near(caps[0].Rect.Y, 125) || !near(caps[0].Rect.Width, 400) || !near(caps[0].Rect.Height, 250) {
		t.Fatalf("captures %+v", caps)
	}
	// A press that hardly moves is a click.
	r.tt.Key(0, ui.KeyEscape)
	r.tt.Drag(r.at(0.5, 0.5), ui.Point{X: r.at(0.5, 0.5).X + 2, Y: r.at(0.5, 0.5).Y})
	r.until("the second capture", func() bool { return len(r.browsers().Captures()) == 2 })
	if c := r.browsers().Captures()[1]; c.Rect.Width != 0 {
		t.Errorf("a click captured a region: %+v", c.Rect)
	}
}

func TestCancelNote(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.annotate()
	for _, how := range []func(){
		func() { r.click("取消") },
		func() { r.click("取消批注") },
		func() { r.tt.Key(0, ui.KeyEscape) },
	} {
		r.note()
		how()
		if r.named("添加网页批注") || len(webannotations.Of(scope1).Peek()) != 0 {
			t.Fatalf("the note stays: %q", r.tt.Texts())
		}
	}
}

func TestCaptureFailure(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.annotate()
	fixture.FailCapture(r.act, connect.NewError(connect.CodeUnavailable, "页面没有响应"))
	r.tt.ClickAt(r.at(0.5, 0.5))
	r.until("the toast", func() bool { return r.has("采集页面批注失败") && r.has("页面没有响应") })
	if r.named("添加网页批注") {
		t.Error("a card opened")
	}
}

func TestSpacePassesThrough(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.annotate()
	r.tt.KeyPress(0, ui.KeySpace)
	if !r.has("已按住空格键：当前输入将直接操作网页，松开恢复批注") || r.named("网页批注覆盖层") {
		t.Fatalf("space is not held: %q", r.tt.Texts())
	}
	p := r.at(0.5, 0.5)
	r.tt.PressButton(p, 0, 1)
	r.tt.ReleaseButton(p, 0)
	r.waitPresses(2)
	r.tt.KeyRelease(0, ui.KeySpace)
	if !r.has("点击任意位置即可添加批注") || !r.named("网页批注覆盖层") {
		t.Errorf("annotating did not come back: %q", r.tt.Texts())
	}
}

func TestPinsPerPage(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	mine := webannotations.Annotation{TabName: "tabs/t1", URL: "http://localhost:5733/settings", ViewportW: 800, ViewportH: 500, DPR: 1, Bounds: webannotations.Rect{X: 40, Y: 40, Width: 10, Height: 10}, Comment: "这里"}
	other := mine
	other.URL = "http://localhost:5733/other"
	other.Comment = "那里"
	webannotations.Add(scope1, other)
	webannotations.Add(scope1, mine)
	r.tt.Frame()
	// The note taken here is the dock's second, and its pin says 2 too; the
	// other page's, the first, has no pin.
	if r.shown("2") != 2 || r.shown("1") != 1 {
		t.Errorf("pins: %d of 2, %d of 1 in %q", r.shown("2"), r.shown("1"), r.tt.Texts())
	}
}

func TestPageOpensTab(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.tab("tabs/t2", "文档", "https://example.com/docs")
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	r.browsers().SendOpenURL("tabs/t1", "tabs/t2")
	r.until("the new tab", func() bool { return r.ps.BrowserTab("mac-mini") == "tabs/t2" })
	r.attached("tabs/t2")
	r.browsers().SendNotice("tabs/t2", "请求被拦截")
	r.until("the note", func() bool { return r.has("浏览器提示") && r.has("请求被拦截") })
}

func TestPhoneSheet(t *testing.T) {
	r := newRig(t, 390, 800)
	r.show()
	r.until("the stage", func() bool { return r.named("新建标签页") })
	if !r.named("返回") || !r.named("浏览器地址栏") {
		t.Errorf("no sheet: %q", r.tt.Texts())
	}
	if r.has("自动") {
		t.Error("the preset is named on a phone")
	}
	r.tab("tabs/t1", "首页", "https://example.com/")
	r.attached("tabs/t1")
	if !r.named("浏览器标签") || !r.named("浏览器画面") {
		t.Errorf("the tab does not show: %q", r.tt.Texts())
	}
}

func TestClosingPaneDetaches(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.ps.Close(scope1, layout.Browser)
	r.until("the tab let go", func() bool { return r.browsers().Attached("tabs/t1") == 0 })
}

func TestOpenShowsTab(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.ps.ToggleArea(scope1)
	r.tt.Frame()
	if err := r.tt.Focus("搜索文件或输入 URL"); err != nil {
		t.Fatal(err)
	}
	r.tt.Type("example.com/a")
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Frame()
	created := r.browsers().Created()
	if !r.opened || len(created) != 1 || created[0].Url != "https://example.com/a" || created[0].Width != 640 || created[0].Workspace != "workspaces/trizano" {
		t.Fatalf("opened %v, created %+v", r.opened, created)
	}
	if !layout.IsOpen(r.ps.Layout(scope1), layout.Browser) || r.ps.BrowserTab("mac-mini") != "tabs/t1" {
		t.Error("the pane does not show the tab")
	}
	r.attached("tabs/t1")
}

func TestLauncherServers(t *testing.T) {
	r := newRigWith(t, 1400, 800, true)
	fixture.SetPorts(r.act, "mac-mini",
		&nodev1.ListeningPort{Port: 8080, Pid: 5110, Cwd: "/Users/me/projects/alpha/", Name: "alpha"},
		&nodev1.ListeningPort{Port: 5733, Pid: 4821, Workspace: "workspaces/trizano", Name: "Trizano · Vite"},
		&nodev1.ListeningPort{Port: 47900, Pid: 4790, Workspace: "workspaces/trizano", Name: ":47900"})
	r.ps.ToggleArea(scope1)
	r.until("the launcher's servers", func() bool { return r.has("开发服务器") && r.has("Trizano · Vite") })
	// The session's workspace's first, then by port; a server named after its
	// port tells it once; the badge counts them.
	y := func(label string) float32 {
		b, ok := r.tt.Find(label)
		if !ok {
			t.Fatalf("no %q in %q", label, r.tt.Texts())
		}
		return b.Y
	}
	if !(y("Trizano · Vite") < y(":47900") && y(":47900") < y("alpha")) {
		t.Errorf("order: %v %v %v", y("Trizano · Vite"), y(":47900"), y("alpha"))
	}
	if !r.has("3 个服务") || !r.has("项目") && !r.has("alpha") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.click("Trizano · Vite")
	if len(r.opens) != 1 || r.opens[0] != "http://127.0.0.1:5733/" {
		t.Errorf("opened %v", r.opens)
	}
}

func TestUpdatesMakeNothing(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openTab()
	r.until("the first frame", func() bool {
		box, _ := r.tt.Find("浏览器画面")
		return r.tt.Image().RGBAAt(int(box.X+box.W/2), int(box.Y+box.H/2)) == blue
	})
	before := r.tt.Stats()
	acks := r.browsers().Acks("tabs/t1")
	r.browsers().SendFrame("tabs/t1", color.RGBA{R: 0xcc, G: 0x33, B: 0x33, A: 0xff})
	r.browsers().SendState("tabs/t1", &nodev1.BrowserTab{Name: "tabs/t1", Url: "http://localhost:5733/settings", CanGoBack: true, CanGoForward: true, Width: 800, Height: 500})
	r.until("both taken", func() bool {
		box, _ := r.tt.Find("浏览器画面")
		return r.browsers().Acks("tabs/t1") > acks && r.tt.Image().RGBAAt(int(box.X+box.W/2), int(box.Y+box.H/2)) == color.RGBA{R: 0xcc, G: 0x33, B: 0x33, A: 0xff}
	})
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a frame and a state made %d nodes", made)
	}
}
