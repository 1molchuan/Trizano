package servicespane

// The services pane, as a user sees it (each test is one line of it):
//
//  1. Opening shows a spinner until the node's first snapshot arrives, then
//     the servers (TestSpinnerThenServers).
//  2. A stream that fails shows its message in place of the list
//     (TestFailureReplacesList).
//  3. A node with no server says so (TestNoServers).
//  4. The session's workspace's servers come first, marked "当前工作区", the
//     rest by port number (TestOrderAndBadge).
//  5. A row names the server and its port, but a server named after its port
//     has the port once; it tells the process, or its PID without one, and
//     the workspace's title or the last directory of its cwd
//     (TestRowTexts).
//  6. "打开" hands the server's address, name and workspace to the browser
//     pane, and waits, spinning, until that is done (TestOpenWaits); a
//     server of no workspace opens in the session's (TestOpenInSessionsWorkspace).
//  7. "停止" asks first; cancelling stops nothing, confirming stops the process
//     and the server leaves the list (TestStopAsksThenKills).
//  8. A stopping that fails says so (TestStopFailureToasts).
//  9. A snapshot remakes only the rows that changed (TestSnapshotKeepsRows).
// 10. Closing the pane ends its stream (TestClosingEndsStream).
// 11. On a phone the pane shows alone in a sheet, with the same rows
//     (TestPhoneSheet).

import (
	"os"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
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
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "servicespane-test")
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

// opened is what the browser pane was asked to show.
type opened struct{ workspace, url, title string }

type rig struct {
	t      *testing.T
	tt     *ui.Tester
	act    state.Actions
	ps     *layout.Panes
	opens  []opened
	finish []func()
}

// newRig is the stage over the sample data with the pane installed; the
// fixture's nodes answer off the main thread, as a hub does.
func newRig(t *testing.T, w, h float32, ports ...*nodev1.ListeningPort) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey} {
			st.Local.Remove(k)
		}
		m, n := state.New(), nav.Use()
		r.act = fixture.Async(fixture.NewInstant(m))
		fixture.SetPorts(r.act, "mac-mini", ports...)
		r.ps = panes.Use()
		stage.Keep(m, r.act)
		Install(Hooks{OpenInBrowser: func(_ panes.Props, workspace, url, title string, done func()) {
			r.opens = append(r.opens, opened{workspace, url, title})
			r.finish = append(r.finish, done)
		}})
		hooks := stage.Hooks{
			Hooks: panes.Hooks{
				Sidebar: panes.Sidebar{Away: func() bool { return true }, Open: func() bool { return false }, Fold: func(bool) {}, Drawer: func(bool) {}, Trigger: func() {}},
				Pill:    func(*state.Session) {},
				OpenURL: func(panes.Props, string) {},
			},
			Header:     func(state.SessionKey, *stage.Pane, func()) { ui.Text("头部") },
			Timeline:   func(state.SessionKey) { ui.Text("时间线").Style(s.Grow(1)) },
			Composer:   func(state.SessionKey) {},
			NewSession: func(layout.Hints, *stage.Pane, func(state.SessionKey)) {},
		}
		n.View(func() { stage.View(m, r.act, hooks) })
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

// until runs frames, as the node's answers come, until cond holds.
func (r *rig) until(what string, cond func() bool) {
	r.t.Helper()
	for range 400 {
		r.tt.Frame()
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	r.t.Fatalf("%s never; texts %q", what, r.tt.Texts())
}

func (r *rig) has(text string) bool { return r.tt.HasText(text) }

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

func port(port, pid uint32, process, workspace, cwd, name string) *nodev1.ListeningPort {
	return &nodev1.ListeningPort{Port: port, Pid: pid, Process: process, Workspace: workspace, Cwd: cwd, Name: name}
}

var (
	vite   = port(5733, 4821, "node", "workspaces/trizano", "/Users/me/trizano/web", "Trizano · Vite")
	bare   = port(47900, 4790, "", "workspaces/trizano", "", ":47900")
	alpha  = port(80, 5110, "python3", "", "/Users/me/projects/alpha/", "alpha")
	notes  = port(3000, 6001, "bun", "workspaces/notes", "", "笔记预览")
	sample = []*nodev1.ListeningPort{vite, bare, alpha, notes}
)

// show opens the services pane of s1.
func (r *rig) show() {
	r.ps.Open(scope1, layout.Services)
	r.tt.Frame()
}

func TestSpinnerThenServers(t *testing.T) {
	r := newRig(t, 1400, 800, sample...)
	r.show()
	r.until("the servers", func() bool { return r.has("Trizano · Vite") })
	if _, ok := r.tt.AccessNamed("加载中"); ok {
		t.Error("the spinner stays")
	}
}

func TestFailureReplacesList(t *testing.T) {
	r := newRig(t, 1400, 800, sample...)
	fixture.FailPorts(r.act, "mac-mini", connect.NewError(connect.CodeUnavailable, "节点无法读取端口"))
	r.show()
	r.until("the message", func() bool { return r.has("节点无法读取端口") })
	if r.has("Trizano · Vite") {
		t.Error("the list shows beside the failure")
	}
}

func TestNoServers(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.until("the empty pane", func() bool { return r.has("当前节点没有正在监听的开发服务器") })
}

func TestOrderAndBadge(t *testing.T) {
	r := newRig(t, 1400, 800, sample...)
	r.show()
	r.until("the servers", func() bool { return r.has("笔记预览") })
	y := func(label string) float32 {
		b, ok := r.tt.Find(label)
		if !ok {
			t.Fatalf("no %q in %q", label, r.tt.Texts())
		}
		return b.Y
	}
	// The workspace's two (5733, 47900), then 80, then 3000.
	if !(y("Trizano · Vite") < y(":47900") && y(":47900") < y("alpha") && y("alpha") < y("笔记预览")) {
		t.Errorf("order: vite %v, bare %v, alpha %v, notes %v", y("Trizano · Vite"), y(":47900"), y("alpha"), y("笔记预览"))
	}
	if !(y("alpha") < y("笔记预览")) {
		t.Error("80 comes after 3000")
	}
	n := 0
	for _, text := range r.tt.Texts() {
		if text == "当前工作区" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d badges, want 2", n)
	}
}

func TestRowTexts(t *testing.T) {
	r := newRig(t, 1400, 800, sample...)
	r.show()
	r.until("the servers", func() bool { return r.has("笔记预览") })
	for _, text := range []string{":5733", "node", "trizano", "PID 4790", "python3", "alpha", "bun", "notes"} {
		if !r.has(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
	// A server named after its port shows the port once, and "alpha" has no
	// workspace to name: the last directory of its cwd.
	count := 0
	for _, text := range r.tt.Texts() {
		if text == ":47900" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("%d ports of the bare server, want 1", count)
	}
}

func TestOpenWaits(t *testing.T) {
	r := newRig(t, 1400, 800, vite, alpha)
	r.show()
	r.until("the servers", func() bool { return r.has("alpha") })
	r.click("打开")
	if len(r.opens) != 1 || r.opens[0] != (opened{"workspaces/trizano", "http://127.0.0.1:5733/", "Trizano · Vite"}) {
		t.Fatalf("opened %+v", r.opens)
	}
	if !r.has("正在打开") {
		t.Error("no spinner while opening")
	}
	r.finish[0]()
	r.tt.Frame()
	if r.has("正在打开") {
		t.Error("the spinner stays after opening")
	}
}

func TestOpenInSessionsWorkspace(t *testing.T) {
	r := newRig(t, 1400, 800, alpha)
	r.show()
	r.until("the server", func() bool { return r.has("alpha") })
	r.click("打开")
	if len(r.opens) != 1 || r.opens[0].workspace != "workspaces/trizano" {
		t.Errorf("opened %+v, a server of no workspace opens in the session's", r.opens)
	}
}

func TestStopAsksThenKills(t *testing.T) {
	r := newRig(t, 1400, 800, vite, alpha)
	r.show()
	r.until("the servers", func() bool { return r.has("alpha") })
	r.click("停止")
	if !r.has("停止 Trizano · Vite (:5733)？") || !r.has("将向进程 node（PID 4821）发送停止信号。") {
		t.Fatalf("no question; texts %q", r.tt.Texts())
	}
	r.tt.Key(0, ui.KeyEscape)
	r.tt.Frame()
	if len(fixture.Killed(r.act, "mac-mini")) != 0 || !r.has("Trizano · Vite") {
		t.Fatal("cancelling stopped it")
	}
	r.click("停止")
	r.tt.Key(0, ui.KeyEnter)
	r.until("the server gone", func() bool { return !r.has("Trizano · Vite") })
	if k := fixture.Killed(r.act, "mac-mini"); len(k) != 1 || k[0] != 4821 {
		t.Errorf("killed %v", k)
	}
}

func TestStopFailureToasts(t *testing.T) {
	r := newRig(t, 1400, 800, vite)
	r.show()
	r.until("the server", func() bool { return r.has("Trizano · Vite") })
	fixture.FailKill(r.act, "mac-mini", connect.NewError(connect.CodePermissionDenied, "没有权限"))
	r.click("停止")
	r.tt.Key(0, ui.KeyEnter)
	r.until("the toast", func() bool { return r.has("无法停止服务") && r.has("没有权限") })
	if !r.has("Trizano · Vite") {
		t.Error("the server left though it was not stopped")
	}
}

func TestSnapshotKeepsRows(t *testing.T) {
	r := newRig(t, 1400, 800, vite, alpha)
	r.show()
	r.until("the servers", func() bool { return r.has("alpha") })
	// A server leaving makes nothing: the one that stays keeps its row.
	before := r.tt.Stats()
	fixture.SetPorts(r.act, "mac-mini", vite)
	r.until("the server gone", func() bool { return !r.has("alpha") })
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a server left and %d nodes were made", made)
	}
}

func TestClosingEndsStream(t *testing.T) {
	r := newRig(t, 1400, 800, vite)
	r.show()
	r.until("the stream", func() bool { return fixture.PortStreams(r.act, "mac-mini") == 1 })
	r.ps.Close(scope1, layout.Services)
	r.until("the stream's end", func() bool { return fixture.PortStreams(r.act, "mac-mini") == 0 })
}

func TestPhoneSheet(t *testing.T) {
	r := newRig(t, 390, 800, vite, alpha)
	r.show()
	r.until("the servers", func() bool { return r.has("alpha") })
	if !r.has("返回") {
		t.Errorf("no way back from the sheet: %q", r.tt.Texts())
	}
	if _, ok := r.tt.AccessNamed("开发服务器列表"); !ok {
		t.Error("no list in the sheet")
	}
}
