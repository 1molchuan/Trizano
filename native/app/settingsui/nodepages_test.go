package settingsui

// What the pages of the machines, the agents, the workspaces and the
// archived sessions do, as the web's MachineSettings, AddNodeForm,
// AgentSettings, WorkspaceSettings and ArchivedSettings:
//
// Machines
//  1. Each machine tells its state (a dot, a spinner while connecting), its
//     title and how it is reached; online, what it runs and the update it
//     waits for in full; connecting, what it does; offline, when it was
//     last seen in the time format set and its key; the entry's own has no
//     移除. A machine on the entry's build loses the update's words.
//                                     TestMachinesTellTheirState
//  2. 移除 asks, in words of its kind (a reverse one loses its key); 取消
//     keeps it, 移除 removes it; with 删除前确认 off it goes at once.
//                                     TestRemoveMachine
//  3. 添加机器 opens on 节点主动接入: the command for Linux and macOS to the
//     entry's address, which typing another changes, and Windows'; Escape
//     closes the dialog and leaves the settings.
//                                     TestAddNodeCommand
//  4. 复制命令 copies the command, says 已复制 for 1.8 s and then waits for
//     the machine; a copy refused says 复制失败.
//                                     TestCopyCommandWaits
//  5. A node asking to join shows in the dialog, and its card elsewhere
//     goes meanwhile; its field takes six digits; a wrong code toasts 无法批准节点
//     and keeps the card; Enter with the right one approves it.
//                                     TestInlineEnrollment
//  6. Approved, the dialog waits for the node, shows what to check after
//     30 s, and 已上线 ✓ as it comes; 继续添加 goes back to the command,
//     完成 closes.                     TestApprovedNodeComesBack
//  7. 通过 SSH 连接 lists the hosts of the ssh config, a host chosen fills
//     the destination; 添加 is off without one, adds the machine, which
//     starts connecting, and closes; a failure toasts 无法添加机器 and keeps
//     the dialog.                     TestAddOverSSH
//  8. Under 640 the dialog is a sheet at the window's bottom, its buttons
//     across it, 44 high.             TestAddNodeSheetOnPhone
// Agents (in the machines' cards; the old agents page id comes to them)
//  9. A machine online lists its agents as probed in its open card: version,
//     models and path, or why it cannot run (不可用) or what to know; its
//     custom agents, none said so; offline, its card has none of them.
//                                     TestAgentsAsProbed
// 10. An agent's switch turns it off and on, keeping the machine's other
//     settings; off, 不可用 goes.      TestAgentSwitch
// 11. 高级 shows the executable, saved trimmed, and the defaults when
//     delegated to, from the probe: an option set, and another model,
//     which drops the options it does not offer.
//                                     TestAgentAdvanced
// 12. 重新探测 asks the machine to probe its agents again.
//                                     TestReprobe
// 13. The pool's choices save the one picked; a failure toasts 无法保存设置
//     and keeps the one saved.        TestPoolScope
// 14. A custom agent is added (the node's refusal of an id toasted, the
//     dialog kept), edited (its id fixed) and removed once confirmed, with
//     its settings.                   TestCustomAgents
// Workspaces
// 15. Each machine online has a card of its workspaces, their paths from ~; 重命名
//     takes Enter, Escape drops what was typed and leaves the settings, an
//     empty title keeps the old one; a workspace changing changes its row
//     alone.                          TestRenameWorkspace
// 16. 脚本（n） opens the workspace's scripts; 在 … 中打开 follows the
//     preferred editor and opens the folder in it, but on a phone.
//                                     TestWorkspaceActions
// 17. Removing asks; the node's refusal of a workspace with sessions
//     toasts 无法删除工作区; an empty one goes.
//                                     TestRemoveWorkspace
// Archived
// 18. The archived sessions of every machine, the last archived first,
//     each with its machine, workspace (or 已移除的工作区) and time in the
//     format set; none says 没有归档的会话. TestArchivedList
// 19. 取回 brings a session back, 删除会话 deletes one once confirmed, and
//     their rows go.                  TestArchivedRestoreAndDelete
// 20. Of 200 only the rows in view are made, all reached by scrolling, and
//     a session changing makes no node.
//                                     TestArchivedIsVirtual
//
// And the web's nodeSettings.test.ts: TestPatchAgentKeepsTheRest,
// TestTitleSettingsKeepPoolScope.

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// testNow is when these tests run, on the tester's clock: 15:00.
var testNow = time.Date(2026, 12, 8, 15, 0, 0, 0, time.Local)

// spy is the fixture's actions with the probes noted, and the machines'
// settings refused while failSettings.
type spy struct {
	state.Actions
	probes       []*nodev1.ListAgentsRequest
	failSettings bool
}

func (sp *spy) Node(id string) *state.NodeClients {
	c := *sp.Actions.Node(id)
	c.Agents = probing{c.Agents, sp}
	c.System = refusing{c.System, sp}
	return &c
}

type probing struct {
	nodev1connect.AgentServiceClient
	sp *spy
}

func (p probing) ListAgents(ctx context.Context, req *nodev1.ListAgentsRequest) (*nodev1.ListAgentsResponse, error) {
	p.sp.probes = append(p.sp.probes, req)
	return p.AgentServiceClient.ListAgents(ctx, req)
}

type refusing struct {
	nodev1connect.SystemServiceClient
	sp *spy
}

func (r refusing) UpdateSettings(ctx context.Context, req *nodev1.UpdateSettingsRequest) (*nodev1.UpdateSettingsResponse, error) {
	if r.sp.failSettings {
		return nil, connect.NewError(connect.CodeUnavailable, "节点不可达")
	}
	return r.SystemServiceClient.UpdateSettings(ctx, req)
}

// openPage opens the samples, which prepare adds to, at the route over the
// window w by h at testNow, with the cards of requests and the session's
// actions; the editor's links go to the log.
func openPage(t *testing.T, w, h float32, route string, prepare func(m *state.App)) (*env, *spy) {
	e, sp := &env{t: t}, &spy{}
	e.tt = ui.NewTesterWith(func() {
		st := store.Use()
		st.Local.Remove("trizano:settings:v1")
		st.Local.Remove(cardsKey)
		theme.Use()
		e.m, e.n, e.set, e.st = state.New(), nav.Use(), settings.Use(), st
		sp.Actions = fixture.NewInstant(e.m)
		View(e.m, sp, Hooks{Pickers: func(n *state.Node, value func() *settings.NewSessionPrefs, _ func(*settings.NewSessionPrefs)) {
			ui.Text(func() string { return n.ID + " " + value().Agent + " " + value().Mode })
		}})
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
		notices.Requests(e.m, sp)
		session.Host(e.m, sp, session.Hooks{OpenURL: func(link string) { e.log = append(e.log, link) }})
	}, w, h, ui.TesterOptions{Now: testNow})
	t.Cleanup(e.tt.Close)
	e.tt.SetLocale(theme.Locale)
	e.tt.Frame()
	if prepare != nil {
		prepare(e.m)
	}
	e.n.Go(nav.Parse(route))
	e.settle()
	return e, sp
}

func node(m *state.App, id string) *state.Node {
	nodes := m.Nodes.Peek()
	return nodes[slices.IndexFunc(nodes, func(n *state.Node) bool { return n.ID == id })]
}

// editInfo changes what the hub tells of a machine.
func editInfo(m *state.App, id string, change func(*hubv1.Node)) {
	n := node(m, id)
	info := proto.CloneOf(n.Info.Peek())
	change(info)
	n.Info.Set(info)
}

// fill replaces what the field labeled name holds with text, as typed.
func (e *env) fill(name, text string) {
	e.t.Helper()
	e.press(ui.RoleTextField, name)
	e.tt.Command("selectAll")
	e.tt.Key(0, ui.KeyBackspace)
	e.tt.Type(text)
	e.settle()
}

func (e *env) value(name string) string {
	e.t.Helper()
	a, ok := e.tt.AccessByRole(ui.RoleTextField, name)
	if !ok {
		e.t.Fatalf("no field %q", name)
	}
	return a.Value
}

func (e *env) disabled(role ui.AccessRole, name string) bool {
	e.t.Helper()
	a, ok := e.tt.AccessByRole(role, name)
	if !ok {
		e.t.Fatalf("no %v %q", role, name)
	}
	return a.Disabled
}

// clickBeside clicks the button named name on the line of text.
func (e *env) clickBeside(text, name string) {
	e.t.Helper()
	r, ok := e.tt.Find(text)
	if !ok {
		e.t.Fatalf("no %q", text)
	}
	for _, a := range e.tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == name && math.Abs(float64(a.Bounds.Y+a.Bounds.H/2-r.Y-r.H/2)) < 24 {
			e.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			e.settle()
			return
		}
	}
	e.t.Fatalf("no %q beside %q", name, text)
}

// lastSeenAtNoon has the home machine last seen at 12:00 today.
func lastSeenAtNoon(m *state.App) {
	editInfo(m, "home", func(i *hubv1.Node) { i.LastSeenTime = timestamppb.New(testNow.Add(-3 * time.Hour)) })
}

// expand opens the cards of machines, the lowest first so that none moves
// the next out of the window.
func (e *env) expand(names ...string) {
	e.t.Helper()
	for i := len(names) - 1; i >= 0; i-- {
		e.click("展开 " + names[i])
	}
}

// scroll scrolls the page of the settings by dy.
func (e *env) scroll(dy float32) {
	e.tt.Wheel(ui.Point{X: 700, Y: 500}, 0, dy, false, 0)
	e.settle()
}

func TestMachinesTellTheirState(t *testing.T) {
	e, _ := openPage(t, 1200, 1600, "/?settings=machines", lastSeenAtNoon)
	e.has("Mac mini", "本机", "darwin/arm64 · 节点 0.13.0 · 3 个智能体可用",
		"VPS", "linux/amd64 · 节点 0.12.0 · 2 个智能体可用", "节点有新版本（3f2a9c1d0e4b），当前对话结束后自动更新",
		"家里电脑", "主动接入", "离线",
		"Windows 台式机", "正在探测 Windows…", "Ubuntu (WSL)", "正在安装节点程序…", "Loading")
	e.lacks("连接信息")
	if n := e.count("移除"); n != 4 {
		t.Errorf("%d to remove, want all but the entry's own", n)
	}
	if n := e.count("SSH"); n != 3 {
		t.Errorf("%d over SSH", n)
	}
	e.expand("Mac mini", "VPS", "家里电脑")
	e.has("me@mac-mini.local · local", "root@vps-hk · ssh vps", "上次在线于 12:00 · sha256:9f2c41d07ab3")
	e.set.TimeFormat.Set(settings.Time12h)
	editInfo(e.m, "vps", func(i *hubv1.Node) { i.PendingBuild = "" })
	editInfo(e.m, "home", func(i *hubv1.Node) { i.Error = "连接被拒绝" })
	e.settle()
	e.has("上次在线于 下午12:00 · sha256:9f2c41d07ab3", "连接被拒绝")
	e.lacks("节点有新版本（3f2a9c1d0e4b），当前对话结束后自动更新", "离线")
}

func TestRemoveMachine(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=machines", nil)
	e.clickBeside("VPS", "移除")
	e.has("移除「VPS」？", "机器上的节点程序和会话会保留，之后可以重新添加。")
	e.click("取消")
	e.has("VPS")
	e.clickBeside("家里电脑", "移除")
	e.has("移除「家里电脑」？", "将吊销该节点的连接密钥并立即断开连接；机器上的节点程序和会话会保留，之后可重新 join 接入。")
	e.click("移除")
	e.lacks("家里电脑")
	e.set.ConfirmDelete.Set(false)
	e.settle()
	e.clickBeside("VPS", "移除")
	e.lacks("VPS", "移除「VPS」？")
}

// setupSHTo is the Linux and macOS command, but the hub's address.
const setupSHTo = "curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh | sh -s -- --role node --hub "

func TestAddNodeCommand(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=machines", nil)
	e.click("添加机器")
	e.has("在目标机器上运行一键命令主动连接 Hub，无需在目标机器开启 SSH 或公网端口。", "节点主动接入", "通过 SSH 连接",
		"入口对外地址（目标机器可访问的 HTTPS 地址）", "1. 在目标机器终端运行以下命令：", setupSHTo+fixture.HubURL,
		"安全提示：批准一个节点，就等于信任它能通过跨节点委派编排其他节点。", "关闭")
	e.fill("入口对外地址", " https://hub.example.net// ")
	e.has(setupSHTo + "https://hub.example.net")
	e.click("Windows")
	e.has(`$env:TRIZANO_HUB="https://hub.example.net"; irm https://github.com/1molchuan/Trizano/releases/latest/download/setup.ps1 | iex`)
	e.key(0, ui.KeyEscape)
	e.lacks("节点主动接入")
	if !e.shown() {
		t.Error("Escape closed the settings")
	}
}

func TestCopyCommandWaits(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=machines", nil)
	e.click("添加机器")
	e.click("复制命令")
	if got := e.tt.Clipboard(); got != setupSHTo+fixture.HubURL {
		t.Errorf("copied %q", got)
	}
	e.has("已复制", "等待目标机器连接…", "收到请求将在此处直接展开审批")
	e.tt.Advance(copiedTime)
	e.has("复制命令", "等待目标机器连接…")
	e.tt.FailClipboard(errors.New("denied"))
	e.click("复制命令")
	e.has("复制失败", "请手动复制下方命令")
}

// cardLabel is the floating card of the sample enrollment.
const cardLabel = "build-box 请求注册为节点"

func TestInlineEnrollment(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=machines", func(m *state.App) { fixture.Requests(m, testNow) })
	e.has(cardLabel)
	e.click("添加机器")
	e.lacks(cardLabel, "入口对外地址（目标机器可访问的 HTTPS 地址）", "1. 在目标机器终端运行以下命令：")
	e.has("「build-box」请求接入", "待批准", "ci@build-box · linux/amd64", "来自 203.0.113.7:51234 · SHA256:3f1c9a", "批准后，该节点可经跨节点委派编排其他节点。")
	if !e.disabled(ui.RoleButton, "允许接入") {
		t.Error("允许接入 on without the code")
	}
	e.fill("节点 6 位验证码", "12ab34567")
	if got := e.value("节点 6 位验证码"); got != "123456" {
		t.Errorf("the code reads %q", got)
	}
	e.click("允许接入")
	e.has("无法批准节点", "验证码不正确", "「build-box」请求接入")
	e.fill("节点 6 位验证码", fixture.EnrollmentCode)
	e.key(0, ui.KeyEnter)
	e.has("1. 运行命令 ✓", "2. 核对并批准 ✓", "3. 等待连回…")
	e.key(0, ui.KeyEscape)
	e.lacks(cardLabel)
}

// approve opens the dialog and approves the sample enrollment.
func approve(t *testing.T) *env {
	e, _ := openPage(t, 1200, 800, "/?settings=machines", func(m *state.App) { fixture.Requests(m, testNow) })
	e.click("添加机器")
	e.fill("节点 6 位验证码", fixture.EnrollmentCode)
	e.click("允许接入")
	return e
}

func TestApprovedNodeComesBack(t *testing.T) {
	e := approve(t)
	e.has("节点已获得批准，正在等待目标机器建立反向连接。", "已批准「build-box」，正在等待目标机器连回 Hub…", "关闭")
	e.lacks("节点主动接入")
	e.tt.Advance(onlineTimeout)
	e.has("3. 等待连回（30s+）", "已批准「build-box」，但 30 秒内尚未上线",
		`检查目标机器上的节点服务是否运行：Linux 执行 systemctl --user status trizano-h3，Windows 查看计划任务 \Trizano\trizano-h3。`,
		"确认目标机器能直连 "+fixture.HubURL+"，没有被代理拦截或 TLS 证书错误。", "查看目标机器最近日志定位原因： trizano-h3 logs。",
		"仍在后台等待「build-box」上线，连回后会自动出现在侧栏机器列表")
	editInfo(e.m, "build-box", func(i *hubv1.Node) {
		i.State, i.Info = hubv1.NodeState_NODE_STATE_ONLINE, &nodev1.NodeInfo{Os: "linux", Arch: "amd64", Version: "0.13.0"}
	})
	e.settle()
	e.has("目标机器已完成注册与常驻服务启动，可以立即在其上新建会话。", "3. 节点连回 ✓", "已上线 ✓", "linux/amd64 · 0.13.0", "在线", "继续添加", "完成")
	e.click("继续添加")
	e.has("节点主动接入", setupSHTo+fixture.HubURL)
	e.lacks("等待目标机器连接…")
	e.click("关闭")
	e.lacks("节点主动接入")
}

func TestAddOverSSH(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=machines", nil)
	e.click("添加机器")
	e.click("通过 SSH 连接")
	e.has("vps-hk", "root@203.0.113.20:2222", "build-box", "build-box.lan", "ssh 目标（配置里的别名，或 user@host）", "WSL 分发（可选）", "取消")
	if !e.disabled(ui.RoleButton, "添加") {
		t.Error("添加 on without a destination")
	}
	e.click("vps-hk")
	if got := e.value("ssh 目标"); got != "vps-hk" {
		t.Errorf("destination %q", got)
	}
	e.fill("WSL 分发（可选）", "Ubuntu-24.04")
	e.click("添加")
	e.lacks("通过 SSH 连接")
	e.has("vps-hk · WSL Ubuntu-24.04", "正在安装节点程序…")
	e.click("添加机器")
	e.click("通过 SSH 连接")
	e.fill("ssh 目标", "fail-host")
	e.click("添加")
	e.has("无法添加机器", "ssh: Could not resolve hostname fail-host", "通过 SSH 连接")
}

func TestAddNodeSheetOnPhone(t *testing.T) {
	e, _ := openPage(t, 390, 844, "/?settings=machines", nil)
	e.click("添加机器")
	a, ok := e.tt.AccessByRole(ui.RoleButton, "关闭")
	if !ok || a.Bounds.H < 44 || a.Bounds.W < 390-48-1 || a.Bounds.Y+a.Bounds.H < 844-24-1 {
		t.Errorf("关闭 at %v", a.Bounds)
	}
}

// probed has the Mac mini's agents as Probed makes them, with settings of
// its custom agent's.
func probed(m *state.App) {
	fixture.Probed(m)
	mac := node(m, "mac-mini")
	ns := proto.CloneOf(mac.Settings.Peek())
	ns.Agents = map[string]*nodev1.AgentSettings{"my-agent": {DelegationMode: "full"}}
	mac.Settings.Set(ns)
}

func TestAgentsAsProbed(t *testing.T) {
	e, _ := openPage(t, 1200, 2400, "/?settings=agents", probed)
	e.lacks("Claude Code", "智能体进程合用")
	e.has("darwin/arm64 · 节点 0.13.0 · 3 个智能体可用")
	e.expand("Mac mini", "VPS", "家里电脑")
	e.has("Claude Code", "4 个模型 · /usr/local/bin/claude", "Codex 未登录", "Antigravity", "未安装 agy", "不可用",
		"我的智能体", "1 个模型 · /usr/local/bin/my-acp", "OpenCode", "智能体进程合用",
		"自定义 ACP 智能体", "my-agent", "my-acp acp --stdio", "· 1 个环境变量", "还没有自定义 ACP 智能体")
	if n := e.count("每个会话一个进程。"); n != 2 {
		t.Errorf("%d pools, want the two machines online's", n)
	}
	if !e.tt.Checked("全部") {
		t.Error("the pool is not the machine's")
	}
	for _, id := range []string{"mac-mini", "vps"} {
		editInfo(e.m, id, func(i *hubv1.Node) { i.State = hubv1.NodeState_NODE_STATE_OFFLINE })
	}
	e.settle()
	e.lacks("智能体进程合用", "Claude Code")
	e.has("连接信息")
}

func TestAgentSwitch(t *testing.T) {
	e, _ := openPage(t, 1200, 1600, "/?settings=agents", probed)
	e.expand("Mac mini")
	mac := node(e.m, "mac-mini")
	e.click("启用 Antigravity")
	ns := mac.Settings.Peek()
	if !ns.GetAgents()["antigravity"].GetDisabled() || ns.GetAgentPoolScope() != nodev1.AgentPoolScope_AGENT_POOL_SCOPE_ALL || len(ns.GetCustomAgents()) != 1 || ns.GetAgents()["my-agent"].GetDelegationMode() != "full" {
		t.Errorf("settings %v", ns)
	}
	e.lacks("不可用")
	e.click("启用 Antigravity")
	if mac.Settings.Peek().GetAgents()["antigravity"].GetDisabled() {
		t.Error("still off")
	}
	e.has("不可用")
}

func TestAgentAdvanced(t *testing.T) {
	e, _ := openPage(t, 1200, 1600, "/?settings=agents", probed)
	e.expand("Mac mini")
	own := func() *nodev1.AgentSettings { return node(e.m, "mac-mini").Settings.Peek().GetAgents()["claude"] }
	e.click("高级")
	e.has("可执行文件", "被委派时默认模型", "被委派时默认权限模式", "思考力度", "Fast", "Ultracode", "扩展思考")
	e.fill("可执行文件", "  /opt/claude  ")
	e.click("保存")
	if own().GetCommand() != "/opt/claude" || !e.disabled(ui.RoleButton, "保存") {
		t.Errorf("command %q", own().GetCommand())
	}
	e.press(ui.RolePopUpButton, "思考力度")
	e.click("高")
	if own().GetDelegationOptions()["effort"] != "high" {
		t.Errorf("options %v", own().GetDelegationOptions())
	}
	e.press(ui.RolePopUpButton, "被委派时默认模型")
	e.click("Claude Haiku 5.5")
	if own().GetDelegationModel() != "haiku" || len(own().GetDelegationOptions()) != 0 {
		t.Errorf("model %q options %v", own().GetDelegationModel(), own().GetDelegationOptions())
	}
	e.lacks("思考力度")
}

func TestReprobe(t *testing.T) {
	e, sp := openPage(t, 1200, 1600, "/?settings=agents", probed)
	e.expand("Mac mini")
	e.click("重新探测")
	if len(sp.probes) != 1 || !sp.probes[0].GetRefresh() {
		t.Errorf("probes %v", sp.probes)
	}
	e.has("重新探测", "Claude Code")
}

func TestPoolScope(t *testing.T) {
	e, sp := openPage(t, 1200, 1600, "/?settings=agents", probed)
	e.expand("Mac mini")
	e.click("不合用")
	if got := node(e.m, "mac-mini").Settings.Peek().GetAgentPoolScope(); got != nodev1.AgentPoolScope_AGENT_POOL_SCOPE_NONE || !e.tt.Checked("不合用") {
		t.Errorf("pool %v", got)
	}
	sp.failSettings = true
	e.click("同一个仓库（默认）")
	e.has("无法保存设置", "节点不可达")
	if !e.tt.Checked("不合用") || e.tt.Checked("同一个仓库（默认）") {
		t.Error("the choice left the machine's")
	}
}

func TestCustomAgents(t *testing.T) {
	e, _ := openPage(t, 1200, 1600, "/?settings=agents", probed)
	e.expand("Mac mini")
	mac := node(e.m, "mac-mini")
	e.scroll(1000)
	e.click("添加")
	e.has("添加自定义 ACP 智能体", "仅支持小写字母、数字和短横线（-），也用于 #委派 标识。")
	e.fill("ID", "Bad_ID")
	e.fill("名称", "Kimi")
	e.fill("命令", "kimi")
	e.fill("参数", "acp\n\n  --stdio ")
	e.fill("环境变量", "A=1\nB=2")
	e.click("保存")
	e.has("无法保存自定义智能体", `自定义智能体 ID "Bad_ID" 格式无效，只能包含小写字母、数字和 -`, "添加自定义 ACP 智能体")
	e.fill("ID", "kimi-acp")
	e.click("保存")
	e.lacks("添加自定义 ACP 智能体")
	got := mac.Settings.Peek().GetCustomAgents()
	if len(got) != 2 || !proto.Equal(got[1], &nodev1.CustomAgent{Id: "kimi-acp", Title: "Kimi", Command: "kimi", Args: []string{"acp", "--stdio"}, Env: []string{"A=1", "B=2"}}) {
		t.Errorf("custom agents %v", got)
	}
	e.has("kimi-acp", "kimi acp --stdio", "· 2 个环境变量")

	e.clickBeside("my-acp acp --stdio", "编辑")
	e.has("编辑自定义 ACP 智能体")
	if !e.disabled(ui.RoleTextField, "ID") {
		t.Error("the id can change")
	}
	e.fill("名称", "新名字")
	e.click("保存")
	e.has("新名字")

	e.click("删除 新名字")
	e.has("删除自定义智能体「新名字」？")
	e.click("删除")
	ns := mac.Settings.Peek()
	if len(ns.GetCustomAgents()) != 1 || ns.GetAgents()["my-agent"] != nil {
		t.Errorf("settings %v", ns)
	}
	e.lacks("新名字")
}

// homes gives the Mac mini its home directory, and an empty workspace.
func homes(m *state.App) {
	editInfo(m, "mac-mini", func(i *hubv1.Node) { i.Info.HomeDir = "/Users/me" })
	mac := node(m, "mac-mini")
	mac.Workspaces.Set(append(slices.Clone(mac.Workspaces.Peek()), &nodev1.Workspace{Name: "workspaces/empty", Title: "empty", Path: "/Users/me/empty"}))
}

func TestRenameWorkspace(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=workspaces", homes)
	e.expand("Mac mini", "VPS")
	e.has("Mac mini", "trizano", "~/trizano", "notes", "~/notes", "VPS", "site", "/srv/site")
	title := func(name string) string {
		for _, ws := range node(e.m, "mac-mini").Workspaces.Peek() {
			if ws.GetName() == name {
				return ws.GetTitle()
			}
		}
		return ""
	}
	e.clickBeside("trizano", "重命名")
	e.tt.Type("app")
	e.key(0, ui.KeyEnter)
	if got := title("workspaces/trizano"); got != "app" {
		t.Errorf("title %q", got)
	}
	e.clickBeside("app", "重命名")
	e.tt.Type("别的")
	e.key(0, ui.KeyEscape)
	if !e.shown() || title("workspaces/trizano") != "app" {
		t.Errorf("Escape: shown %v, title %q", e.shown(), title("workspaces/trizano"))
	}
	e.clickBeside("app", "重命名")
	e.tt.Key(0, ui.KeyBackspace)
	e.key(0, ui.KeyEnter)
	e.has("app")

	mac := node(e.m, "mac-mini")
	list := slices.Clone(mac.Workspaces.Peek())
	i := slices.IndexFunc(list, func(ws *nodev1.Workspace) bool { return ws.GetName() == "workspaces/notes" })
	list[i] = proto.CloneOf(list[i])
	list[i].Title = "笔记"
	e.settle()
	before := e.tt.Stats()
	mac.Workspaces.Set(list)
	e.settle()
	if made := e.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a workspace renamed made %d nodes", made)
	}
	e.has("笔记")
}

func TestWorkspaceActions(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=workspaces", homes)
	e.expand("Mac mini", "VPS")
	e.click("脚本（3）")
	e.has("项目脚本")
	e.key(0, ui.KeyEscape)
	e.clickBeside("notes", "在 VS Code 中打开")
	if len(e.log) != 1 || !strings.HasPrefix(e.log[0], "vscode://") || !strings.Contains(e.log[0], "/Users/me/notes") {
		t.Errorf("opened %q", e.log)
	}
	e.set.Editor.Set(settings.EditorCursor)
	e.settle()
	e.has("在 Cursor 中打开")
	e.lacks("在 VS Code 中打开")
	e.tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse})
	e.tt.Resize(390, 844)
	e.settle()
	e.lacks("在 Cursor 中打开")
}

func TestRemoveWorkspace(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=workspaces", homes)
	e.expand("Mac mini", "VPS")
	e.clickBeside("trizano", "删除工作区")
	e.has("删除工作区「trizano」？", "只是不再列出它，目录和其中的文件不会动。还有会话或终端的工作区不能删除。")
	e.click("删除")
	e.has("无法删除工作区", "工作区里还有会话", "trizano")
	e.clickBeside("empty", "删除工作区")
	e.click("删除")
	e.lacks("empty")
}

// archive has n sessions archived on the Mac mini an hour apart from
// 14:00, and the VPS's 部署脚本 at 14:30.
func archive(n int) func(m *state.App) {
	return func(m *state.App) {
		fixture.Archived(m, testNow, n)
		se := node(m, "vps").Sessions.Peek()[0]
		info := proto.CloneOf(se.Info.Peek())
		info.ArchiveTime = timestamppb.New(testNow.Add(-30 * time.Minute))
		se.Info.Set(info)
	}
}

func TestArchivedList(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=archived", nil)
	e.has("归档的会话", "没有归档的会话")
	e, _ = openPage(t, 1200, 800, "/?settings=archived", archive(3))
	e.lacks("没有归档的会话")
	e.has("VPS / site · 归档于 14:30", "Mac mini / trizano · 归档于 14:00", "Mac mini / trizano · 归档于 13:00", "Mac mini / 已移除的工作区 · 归档于 12:00")
	if a, b, c := e.y("部署脚本"), e.y("归档的会话 1"), e.y("归档的会话 3"); !(a < b && b < c) {
		t.Errorf("rows at %v, %v, %v", a, b, c)
	}
	// Rows are as high as what they hold, in the settings' dialog too.
	row, _ := e.tt.AccessNamed("归档的会话 3 Mac mini / 已移除的工作区 · 归档于 12:00 取回 删除会话")
	if under, _ := e.tt.Find("Mac mini / 已移除的工作区 · 归档于 12:00"); row.Bounds.Y+row.Bounds.H < under.Y+under.H {
		t.Errorf("the last row ends at %v, its second line at %v", row.Bounds.Y+row.Bounds.H, under.Y+under.H)
	}
	e.set.TimeFormat.Set(settings.Time12h)
	e.settle()
	e.has("Mac mini / trizano · 归档于 下午2:00")
}

func TestArchivedRestoreAndDelete(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=archived", archive(3))
	e.clickBeside("部署脚本", "取回")
	if node(e.m, "vps").Sessions.Peek()[0].Info.Peek().GetArchiveTime() != nil {
		t.Error("still archived")
	}
	e.lacks("部署脚本")
	e.clickBeside("归档的会话 1", "删除会话")
	e.has("删除会话「归档的会话 1」？")
	e.click("删除")
	e.lacks("归档的会话 1")
	e.has("归档的会话 2")
}

func TestArchivedIsVirtual(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=archived", archive(200))
	if n := e.count("取回"); n > 30 {
		t.Errorf("%d rows made", n)
	}
	se := node(e.m, "mac-mini").Sessions.Peek()
	first := se[slices.IndexFunc(se, func(s *state.Session) bool { return s.Info.Peek().GetTitle() == "归档的会话 1" })]
	info := proto.CloneOf(first.Info.Peek())
	info.Title = "改过名的会话"
	before := e.tt.Stats()
	first.Info.Set(info)
	e.settle()
	if made := e.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a session renamed made %d nodes", made)
	}
	e.has("改过名的会话")
	for range 100 {
		e.tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 2000)
	}
	e.settle()
	e.has("归档的会话 200", "Mac mini / 已移除的工作区 · 归档于 11月30日 07:00")
}

func TestPatchAgentKeepsTheRest(t *testing.T) {
	ns := &nodev1.NodeSettings{
		Agents:            map[string]*nodev1.AgentSettings{"codex": {Command: "/usr/local/bin/codex"}},
		TitleInstructions: "keep short", AgentPoolScope: nodev1.AgentPoolScope_AGENT_POOL_SCOPE_ALL,
	}
	patchAgent("codex", func(a *nodev1.AgentSettings) { a.Disabled = true })(ns)
	if a := ns.GetAgents()["codex"]; !a.GetDisabled() || a.GetCommand() != "/usr/local/bin/codex" || ns.GetAgentPoolScope() != nodev1.AgentPoolScope_AGENT_POOL_SCOPE_ALL {
		t.Errorf("settings %v", ns)
	}
}

func TestTitleSettingsKeepPoolScope(t *testing.T) {
	e, _ := openPage(t, 1200, 800, "/?settings=chat", func(m *state.App) {
		mac := node(m, "mac-mini")
		ns := proto.CloneOf(mac.Settings.Peek())
		ns.AgentPoolScope = nodev1.AgentPoolScope_AGENT_POOL_SCOPE_NONE
		mac.Settings.Set(ns)
	})
	mac := node(e.m, "mac-mini")
	e.click("启用 新会话自动命名")
	if ns := mac.Settings.Peek(); !ns.GetDisableAutoTitle() || ns.GetAgentPoolScope() != nodev1.AgentPoolScope_AGENT_POOL_SCOPE_NONE {
		t.Errorf("settings %v", ns)
	}
	e.click("清空")
	if ns := mac.Settings.Peek(); ns.GetTitleInstructions() != "" || ns.GetAgentPoolScope() != nodev1.AgentPoolScope_AGENT_POOL_SCOPE_NONE {
		t.Errorf("settings %v", ns)
	}
}
