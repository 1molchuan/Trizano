package machines_test

// The behaviors of the machines page, as the web's MachinesView,
// MachinesMap and NodeTelemetryDetail have them, each one a test (21 to 23
// are the telemetry's, in native/app/health):
//
//  1. The bar says how many machines are online of all, and follows them.   TestCountsTheMachinesOnline
//  2. 管理机器 opens the machines' settings over the page, in place of the
//     settings shown.                                                       TestManageOpensTheSettings
//  3. The IDE button goes to the IDE, and hides under 768.                  TestIDEButton
//  4. The first machine online is chosen and its telemetry shows; a
//     machine chosen that goes leaves the choice to the first online.       TestChoosesTheFirstOnline
//  5. Before the nodes are known the map says it is syncing.                TestSyncing
//  6. Wide, the canvas shows the columns, this device, the machines and the
//     labels of their wires, and the legend.                                TestCanvas
//  7. Clicking a machine's card chooses it, and its telemetry shows.        TestClickChooses
//  8. 放大 and 缩小 zoom within their bounds, 适应宽度 fits again.            TestZoom
//  9. A canvas wider than the section is dragged with the mouse.            TestDragScrolls
// 10. A card tells its machine's state: its uptime and meters online, what
//     connecting does, why it is offline and how it is reached.             TestCardStates
// 11. A machine renamed updates its card and its telemetry, making nothing. TestRenameMakesNothing
// 12. A machine waiting for another build is badged 待更新, told in full.    TestPendingUpdate
// 13. Narrow, the map is a list indented by depth, how this device
//     reaches the hub atop it, and a row chooses its machine.               TestNarrowList
// 14. Narrowing the window turns the canvas into the list, keeping the
//     choice.                                                               TestNarrowingKeepsTheChoice
// 15. The telemetry of a machine online: what it is, its overview, its
//     processor, memory, network, disks and top programs, in the web's
//     figures and units.                                                    TestTelemetry
// 16. A Windows machine shows no load, and its main disk where the node
//     tells no disks.                                                       TestWindows
// 17. A machine offline says since when, in the time format of the device's
//     setting as it changes, and how it is reached.                         TestOfflineFollowsTheTimeFormat
// 18. A machine connecting says what it is doing.                          TestConnecting
// 19. A stream that fails is told, with the update the node waits for.     TestStreamFailure
// 20. A machine online with no sample yet says its telemetry is gathered.  TestGathering
//
// The page reads one device setting, the time format (17), and keeps
// nothing on the device: the web's keeps the zoom and the choice in state.

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/machines"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "machines-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type rig struct {
	t   *testing.T
	tt  *ui.Tester
	m   *state.App
	act state.Actions
	n   *nav.Nav
	set *settings.Settings
}

// newRig shows the page over the sample data in a window w wide; before
// changes the sample data first.
func newRig(t *testing.T, w float32, before ...func(r *rig)) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		r.m, r.n, r.set = state.New(), nav.Use(), settings.Use()
		r.act = fixture.NewInstant(r.m)
		for _, b := range before {
			b(r)
		}
		r.n.View(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				machines.View(r.m, r.act, machines.Hooks{Trigger: func() {}})
			})
		})
	}, w, 2400)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(r.tt.Close)
	r.tt.Advance(time.Second)
	return r
}

func (r *rig) node(id string) *state.Node {
	return r.m.Nodes.Peek()[slices.IndexFunc(r.m.Nodes.Peek(), func(n *state.Node) bool { return n.ID == id })]
}

// change changes a node's information as an event of the hub would.
func (r *rig) change(id string, fn func(n *hubv1.Node)) {
	n := r.node(id)
	info := proto.Clone(n.Info.Peek()).(*hubv1.Node)
	fn(info)
	n.Info.Set(info)
	r.tt.Frame()
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) shows(texts ...string) {
	r.t.Helper()
	for _, text := range texts {
		if !r.tt.HasExactText(text) {
			r.t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
}

func (r *rig) hides(texts ...string) {
	r.t.Helper()
	for _, text := range texts {
		if r.tt.HasExactText(text) {
			r.t.Errorf("%q shows", text)
		}
	}
}

func (r *rig) clean() {
	r.t.Helper()
	if u, w, e := r.tt.Untracked(), r.tt.OwnedWrites(), r.tt.StaticEffects(); len(u)+len(w)+len(e) > 0 {
		r.t.Errorf("untracked reads %v, owned writes %v, static effects %v", u, w, e)
	}
}

func (r *rig) box(label string) ui.Rect {
	r.t.Helper()
	b, ok := r.tt.Find(label)
	if !ok {
		r.t.Fatalf("no %q in %q", label, r.tt.Texts())
	}
	return b
}

func same[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestCountsTheMachinesOnline(t *testing.T) {
	r := newRig(t, 1200)
	r.shows("机器节点", "2/5 在线")
	r.change("home", func(n *hubv1.Node) { n.State = hubv1.NodeState_NODE_STATE_ONLINE })
	r.shows("3/5 在线")
	r.clean()
}

func TestManageOpensTheSettings(t *testing.T) {
	r := newRig(t, 1200)
	r.n.Go(nav.Route{Page: nav.Machines})
	r.tt.Frame()
	r.click("管理机器")
	same(t, "route", r.n.Current(), nav.Route{Page: nav.Machines, Settings: "machines"})
	r.n.Replace(nav.Route{Page: nav.Machines, Settings: "general"})
	r.tt.Frame()
	r.click("管理机器")
	same(t, "route", r.n.Current(), nav.Route{Page: nav.Machines, Settings: "machines"})
	r.n.Back()
	r.tt.Frame()
	same(t, "back", r.n.Current(), nav.Route{Page: nav.Machines})
}

func TestIDEButton(t *testing.T) {
	r := newRig(t, 1200)
	r.click("IDE")
	same(t, "route", r.n.Current(), nav.Route{Page: nav.IDE})
	r.tt.Resize(700, 2400)
	r.hides("IDE")
}

func TestChoosesTheFirstOnline(t *testing.T) {
	r := newRig(t, 1200)
	r.shows("mac-mini.local")
	r.m.Nodes.Set(r.m.Nodes.Peek()[1:])
	r.tt.Frame()
	r.shows("vps-hk")
	r.hides("mac-mini.local")
	r.clean()
}

// bare is a hub that told nothing yet.
type bare struct{ state.Actions }

func (bare) Hub() *state.HubClients { return &state.HubClients{URL: fixture.HubURL} }

func TestSyncing(t *testing.T) {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		r.m = state.New()
		machines.View(r.m, bare{}, machines.Hooks{Trigger: func() {}})
	}, 1200, 800)
	t.Cleanup(r.tt.Close)
	r.tt.Frame()
	r.shows("机器节点", "正在同步节点拓扑…")
	r.hides("拓扑画布", "0/0 在线")
	r.clean()
}

func TestCanvas(t *testing.T) {
	r := newRig(t, 1200)
	r.box("拓扑画布")
	r.shows("此设备", "Hub", "机器", "子环境", "Trizano Native", "桌面端 ", "Mac mini", "本机", "VPS", "家里电脑", "Windows 台式机", "Ubuntu (WSL)",
		"Tailscale", "SSH", "← 主动接入", "WSL", "在线", "连接中", "离线")
	// The hub's column is left of the machines', the WSL distribution's
	// right of its Windows machine.
	if mac, vps, win, wsl := r.box("Mac mini"), r.box("VPS"), r.box("Windows 台式机"), r.box("Ubuntu (WSL)"); !(mac.X < vps.X && vps.X == win.X && win.X < wsl.X && win.Y == wsl.Y) {
		t.Errorf("cards at %v %v %v %v", mac, vps, win, wsl)
	}
	r.clean()
}

func TestClickChooses(t *testing.T) {
	r := newRig(t, 1200)
	r.click("VPS")
	r.shows("vps-hk", "AMD EPYC 9B45 128-Core Processor")
	r.hides("mac-mini.local")
	if a, ok := r.tt.AccessByRole(ui.RoleButton, "VPS"); !ok || !a.Checked {
		t.Errorf("VPS %+v", a)
	}
	r.clean()
}

func TestZoom(t *testing.T) {
	r := newRig(t, 1200)
	disabled := func(name string) bool {
		a, _ := r.tt.AccessByRole(ui.RoleButton, name)
		return a.Disabled
	}
	same(t, "fit disabled", disabled("适应宽度"), true)
	fit := r.box("VPS").W
	r.click("放大")
	if w := r.box("VPS").W; w <= fit {
		t.Errorf("zoomed in to %v from %v", w, fit)
	}
	same(t, "fit disabled after zoom", disabled("适应宽度"), false)
	for range 10 {
		r.click("放大")
	}
	same(t, "zoom in disabled", disabled("放大"), true)
	same(t, "most", math.Round(float64(r.box("VPS").W)), math.Round(236*1.8))
	r.click("适应宽度")
	same(t, "fit again", r.box("VPS").W, fit)
	for range 10 {
		r.click("缩小")
	}
	same(t, "zoom out disabled", disabled("缩小"), true)
	same(t, "least", math.Round(float64(r.box("VPS").W)), math.Round(236*0.45))
}

func TestDragScrolls(t *testing.T) {
	r := newRig(t, 1200)
	r.click("放大")
	r.click("放大")
	before, canvas := r.box("VPS"), r.box("拓扑画布")
	// Above the cards, clear of the scroll bar at the bottom.
	from := ui.Point{X: canvas.X + canvas.W - 60, Y: canvas.Y + 50}
	r.tt.Drag(from, ui.Point{X: from.X - 100, Y: from.Y})
	same(t, "moved", r.box("VPS").X, before.X-100)
}

func TestCardStates(t *testing.T) {
	r := newRig(t, 1200)
	r.shows("运行 21d 22h 39m", "运行 3d 5h 0m", "23%", "92%", "78%", "65%",
		"正在探测 Windows…", "ssh win-pc", "正在安装节点程序…", "reverse")
	r.change("home", func(n *hubv1.Node) { n.Error = "ssh: connect to host home port 22: Connection refused" })
	r.shows("ssh: connect to host home port 22: Connection refused")
	r.clean()
}

func TestRenameMakesNothing(t *testing.T) {
	r := newRig(t, 1200)
	before := r.tt.Stats()
	r.change("mac-mini", func(n *hubv1.Node) { n.Title = "Mac Studio" })
	r.shows("Mac Studio")
	r.hides("Mac mini")
	same(t, "made", r.tt.Stats().Made-before.Made, 0)
}

func TestPendingUpdate(t *testing.T) {
	r := newRig(t, 1200)
	r.shows("待更新")
	r.click("VPS")
	r.shows("节点有新版本（3f2a9c1d0e4b），当前对话结束后自动更新")
	r.change("vps", func(n *hubv1.Node) { n.PendingBuild = "" })
	r.hides("待更新", "节点有新版本（3f2a9c1d0e4b），当前对话结束后自动更新")
}

func TestNarrowList(t *testing.T) {
	r := newRig(t, 390)
	r.shows("此设备通过 Tailscale 连接 Hub", "Hub", "SSH", "← 主动接入", "WSL", "21d 22h 39m", "1.4 MiB/s", "512 KiB/s", "离线", "正在安装节点程序…")
	r.hides("拓扑画布", "此设备")
	if mac, vps, wsl := r.box("Mac mini"), r.box("VPS"), r.box("Ubuntu (WSL)"); !(vps.X == mac.X+18 && wsl.X == mac.X+36) {
		t.Errorf("rows at %v %v %v", mac, vps, wsl)
	}
	r.click("VPS")
	r.shows("vps-hk")
	r.clean()
}

func TestNarrowingKeepsTheChoice(t *testing.T) {
	r := newRig(t, 1200)
	r.click("VPS")
	r.tt.Resize(390, 2400)
	r.tt.Advance(time.Second)
	r.shows("此设备通过 Tailscale 连接 Hub", "vps-hk")
	r.hides("拓扑画布")
	if a, ok := r.tt.AccessByRole(ui.RoleButton, "VPS"); !ok || !a.Checked {
		t.Errorf("VPS %+v", a)
	}
}

func TestTelemetry(t *testing.T) {
	r := newRig(t, 1200)
	r.shows("mac-mini.local", "Mac mini", "实时", "Darwin 25.1.0 · 运行 21d 22h 39m", "macOS 26.1",
		"处理器", "23%", "10 核", "内存", "61%", "9.8 GiB", "交换", "38%", "1.5 GiB",
		"负载 ", "2.31 / 2.08 / 1.97", "进程 ", "612", "me · 节点 0.13.0",
		"Apple M4", "23.4%", "41", "0", "9.8 GiB / 16 GiB", "61.2%", "可用", "6.2 GiB", "缓存", "3.5 GiB", "1.5 GiB / 4 GiB",
		"下行", "88.2 KiB/s", "上行", "14.4 KiB/s", "en0", "86.4 KiB/s", "14 KiB/s", "utun4", "410 B/s",
		"/", "可用 234 GiB / 460 GiB", "49%", "/Volumes/Backup", "可用 162 GiB / 1.8 TiB", "91%",
		"占用最高的程序", "claude", "×3", "12.4%", "812 MiB", "Safari", "×7", "1.5 GiB")
	r.hides("缓冲")
	r.box("处理器占用折线图")
	r.box("内存占用面积图")
	r.clean()
}

func TestWindows(t *testing.T) {
	r := newRig(t, 1200)
	fixture.SystemOf(r.act, "vps").Detail = &nodev1.NodeHealthDetail{}
	r.change("vps", func(n *hubv1.Node) { n.Info.Os = "windows" })
	r.click("VPS")
	r.hides("负载 ", "占用最高的程序")
	r.shows("主磁盘", "可用 28 GiB / 80 GiB", "65%")
}

func TestOfflineFollowsTheTimeFormat(t *testing.T) {
	r := newRig(t, 1200)
	r.set.TimeFormat.Set(settings.Time24h)
	// The tester's clock starts at a time of its own.
	y, m, d := time.Unix(1_000_000, 0).Date()
	r.change("home", func(n *hubv1.Node) { n.LastSeenTime = timestamppb.New(time.Date(y, m, d, 15, 4, 0, 0, time.Local)) })
	r.click("家里电脑")
	r.shows("家里电脑", "离线 · 上次在线于 15:04", "reverse · sha256:9f2c41d07ab3")
	r.set.TimeFormat.Set(settings.Time12h)
	r.tt.Frame()
	r.shows("离线 · 上次在线于 下午3:04")
	yesterday := time.Date(y, m, d-1, 9, 30, 0, 0, time.Local)
	r.change("home", func(n *hubv1.Node) { n.LastSeenTime = timestamppb.New(yesterday) })
	r.shows(fmt.Sprintf("离线 · 上次在线于 %d月%d日 上午9:30", yesterday.Month(), yesterday.Day()))
	r.change("home", func(n *hubv1.Node) { n.LastSeenTime = nil })
	r.shows("节点当前离线")
	r.change("home", func(n *hubv1.Node) { n.Error = "节点主动断开" })
	r.shows("节点主动断开")
	r.clean()
}

func TestConnecting(t *testing.T) {
	r := newRig(t, 1200)
	r.click("Windows 台式机")
	r.shows("Windows 台式机", "正在探测 Windows…", "ssh win-pc")
	r.change("win", func(n *hubv1.Node) { n.Phase = "" })
	r.shows("正在连接…")
}

func TestStreamFailure(t *testing.T) {
	r := newRig(t, 1200)
	fixture.SystemOf(r.act, "vps").Fail = connect.NewError(connect.CodeUnimplemented, "节点 VPS（0.12.0）太旧，不支持这个功能")
	r.click("VPS")
	r.shows("VPS · 无法订阅实时探针", "节点 VPS（0.12.0）太旧，不支持这个功能", "节点有新版本（3f2a9c1d0e4b），当前对话结束后自动更新")
	r.hides("vps-hk")
}

func TestGathering(t *testing.T) {
	r := newRig(t, 1200, func(r *rig) {
		fixture.SystemOf(r.act, "vps").Health = nil
		fixture.SystemOf(r.act, "vps").History = nil
		info := proto.Clone(r.node("vps").Info.Peek()).(*hubv1.Node)
		info.Info.Health = nil
		r.node("vps").Info.Set(info)
	})
	r.shows("正在采集遥测…")
	r.click("VPS")
	r.shows("正在采集 VPS 的系统遥测…")
}

// The desktop app's own endpoint is on this machine: the line from this device
// to the hub says "本机" where a hub at a Tailscale address says "Tailscale",
// and this device's card names the app and its release.
func TestDesktopCard(t *testing.T) {
	sh := fixture.NewShell(shell.Standalone)
	shell.Current = sh
	t.Cleanup(func() { shell.Current = nil })
	r := newRig(t, 1200)
	r.shows("此设备", "桌面端 0.14.0", "Mac mini")
	r.hides("Tailscale")
	sh.SetState(func(st *shell.State) { st.Mode = shell.Remote })
	shell.Current = sh
	r = newRig(t, 1200)
	r.shows("Tailscale")
}
