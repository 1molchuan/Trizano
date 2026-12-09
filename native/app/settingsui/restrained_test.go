package settingsui

// The restrained pages: what each machine has is folded in a card of its
// own, and what every machine should have alike is shown once, with the
// machines' own values behind a button.
//
// Unified values (the naming of new sessions on Chat)
//  1. The unified value is the one most machines online hold, the first
//     machine's among equals; machines whose settings are not loaded, and
//     offline ones, do not count.   TestUnifiedValueIsTheMostCommon
//  2. Changing it saves to the machines that hold the old value, not to
//     the personal ones.             TestChangingUnifiedWritesFollowersOnly
//  3. 个性化 tells how many machines have their own values; it opens the
//     machines, each with its own controls; 跟随统一设置 gives one the
//     unified values, and goes once it has them; it shuts again.
//                                     TestPersonalizeListsMachinesWithTheirOwn
//  4. No machine online says so, and one alone has nothing to differ from.
//                                     TestUnifiedEmptyState
// Cards (machines, workspaces)
//  5. The cards start shut; one alone starts open, unless shut by hand.
//                                     TestCardsStartShutOneAloneOpen
//  6. Which cards are open is kept, and comes back with the page.
//                                     TestOpenCardsAreRemembered
//  7. A link to a row of a card opens it; the index's rows for "a machine"
//     come to the first machine online's.
//                                     TestLinkToARowOpensItsCard
//  8. The agents' page id is the machines' page now.
//                                     TestOldPageIDsComeToTheMachines
//  9. An offline machine's card has its connection and no agents.
//                                     TestOfflineMachineCard
// 10. The cards hold the new-session defaults and the ssh host, which the
//     pages they came from point to.  TestDefaultsAndHostsInCards

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// fleetWindow opens the route over the samples with four machines online.
func fleetWindow(t *testing.T, route string) *env {
	e := window(t, 1200, 1400, route)
	fixture.Fleet(e.m)
	e.settle()
	return e
}

// editSettings changes a machine's settings as the machine would.
func editSettings(m *state.App, id string, change func(*nodev1.NodeSettings)) {
	n := node(m, id)
	ns := proto.CloneOf(n.Settings.Peek())
	change(ns)
	n.Settings.Set(ns)
}

const (
	unifiedSwitch = "启用 新会话自动命名"
	unifiedText   = "标题生成补充指令（可选）"
	ownText       = "用简洁中文，以动词开头"
)

func TestUnifiedValueIsTheMostCommon(t *testing.T) {
	e := fleetWindow(t, "/?settings=chat")
	e.has("新会话自动重命名")
	if !e.tt.Checked(unifiedSwitch) {
		t.Error("the naming shows off, three of four have it on")
	}
	if got := e.value(unifiedText); got != "" {
		t.Errorf("instructions %q, three of four have none", got)
	}
	if _, ok := e.tt.AccessByRole(ui.RoleSwitch, "启用 VPS 新会话自动命名"); ok {
		t.Error("a machine's own switch shows before 个性化")
	}
	// Equal counts go to the first machine, the Mac mini, whose naming is on.
	editSettings(e.m, "win", func(ns *nodev1.NodeSettings) { ns.DisableAutoTitle, ns.TitleInstructions = true, ownText })
	e.settle()
	if !e.tt.Checked(unifiedSwitch) || e.value(unifiedText) != ownText {
		t.Errorf("a tie: checked %v, instructions %q", e.tt.Checked(unifiedSwitch), e.value(unifiedText))
	}
	// A machine offline does not count.
	editInfo(e.m, "mac-mini", func(i *hubv1.Node) { i.State = hubv1.NodeState_NODE_STATE_OFFLINE })
	e.settle()
	if e.tt.Checked(unifiedSwitch) || e.value(unifiedText) != "" {
		t.Errorf("without the Mac mini: checked %v, instructions %q", e.tt.Checked(unifiedSwitch), e.value(unifiedText))
	}
}

func TestChangingUnifiedWritesFollowersOnly(t *testing.T) {
	e := fleetWindow(t, "/?settings=chat")
	e.typeIn(unifiedText, " 用英文 ")
	e.click("保存指令")
	for id, want := range map[string]string{"mac-mini": ownText, "vps": "用英文", "win": "用英文", "ubuntu": "用英文"} {
		if got := node(e.m, id).Settings.Peek().GetTitleInstructions(); got != want {
			t.Errorf("%s: instructions %q, want %q", id, got, want)
		}
	}
	e.has("自动命名指令已保存", "个性化 · 2")
	e.press(ui.RoleSwitch, unifiedSwitch)
	for id, off := range map[string]bool{"mac-mini": true, "vps": true, "win": true, "ubuntu": true} {
		if got := node(e.m, id).Settings.Peek().GetDisableAutoTitle(); got != off {
			t.Errorf("%s: off %v, want %v", id, got, off)
		}
	}
	// Turned off for all, the unified value is off, and the Mac mini's own
	// instructions are still its own.
	if e.tt.Checked(unifiedSwitch) || node(e.m, "mac-mini").Settings.Peek().GetTitleInstructions() != ownText {
		t.Error("the unified switch or the Mac mini's instructions went")
	}
}

func TestPersonalizeListsMachinesWithTheirOwn(t *testing.T) {
	e := fleetWindow(t, "/?settings=chat")
	e.has("个性化 · 2")
	e.press(ui.RoleButton, "个性化：会话自动命名")
	for _, name := range []string{"Mac mini", "VPS", "Windows 台式机", "Ubuntu (WSL)"} {
		if _, ok := e.tt.AccessByRole(ui.RoleSwitch, "启用 "+name+" 新会话自动命名"); !ok {
			t.Errorf("no switch of %s", name)
		}
	}
	if e.tt.Checked("启用 VPS 新会话自动命名") || !e.tt.Checked("启用 Mac mini 新会话自动命名") {
		t.Error("a machine's switch is not its own")
	}
	if n := e.count("跟随统一设置"); n != 2 {
		t.Errorf("%d follow buttons, want the Mac mini's and the VPS's", n)
	}
	// The first is the Mac mini's: it takes the unified instructions, none.
	e.press(ui.RoleButton, "跟随统一设置")
	if got := node(e.m, "mac-mini").Settings.Peek().GetTitleInstructions(); got != "" {
		t.Errorf("the Mac mini keeps %q", got)
	}
	e.has("个性化 · 1")
	if n := e.count("跟随统一设置"); n != 1 {
		t.Errorf("%d follow buttons after one followed", n)
	}
	// A machine's own switch is its own: the VPS turns its naming on.
	e.press(ui.RoleSwitch, "启用 VPS 新会话自动命名")
	if node(e.m, "vps").Settings.Peek().GetDisableAutoTitle() {
		t.Error("the VPS's switch saved nothing")
	}
	e.has("个性化")
	e.lacks("个性化 · 1", "跟随统一设置")
	e.press(ui.RoleButton, "个性化：会话自动命名")
	if _, ok := e.tt.AccessByRole(ui.RoleSwitch, "启用 VPS 新会话自动命名"); ok {
		t.Error("the list stays open")
	}
}

func TestUnifiedEmptyState(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=chat")
	editInfo(e.m, "vps", func(i *hubv1.Node) { i.State = hubv1.NodeState_NODE_STATE_OFFLINE })
	e.settle()
	if _, ok := e.tt.AccessByRole(ui.RoleButton, "个性化：会话自动命名"); ok {
		t.Error("个性化 shows with one machine online")
	}
	if !e.tt.Checked(unifiedSwitch) {
		t.Error("the one machine's naming is not the unified one")
	}
	editInfo(e.m, "mac-mini", func(i *hubv1.Node) { i.State = hubv1.NodeState_NODE_STATE_OFFLINE })
	e.settle()
	e.has("没有在线的机器")
	e.lacks("新会话自动重命名")
}

func TestCardsStartShutOneAloneOpen(t *testing.T) {
	e := window(t, 1200, 1600, "/?settings=machines")
	e.lacks("连接信息", "智能体进程合用")
	all := e.m.Nodes.Peek()
	e.m.Nodes.Set(all[:1])
	e.settle()
	e.has("连接信息", "智能体进程合用")
	e.click("收起 Mac mini")
	e.lacks("连接信息")
	e.m.Nodes.Set(all)
	e.settle()
	e.lacks("连接信息")

	w := window(t, 1200, 1600, "/?settings=workspaces")
	w.lacks("trizano", "site")
	editInfo(w.m, "vps", func(i *hubv1.Node) { i.State = hubv1.NodeState_NODE_STATE_OFFLINE })
	w.settle()
	w.has("trizano", "notes", "2 个工作区")
	w.lacks("site")
}

func TestOpenCardsAreRemembered(t *testing.T) {
	e := window(t, 1200, 1600, "/?settings=machines")
	e.expand("VPS")
	if got, _ := e.st.Local.Get(cardsKey); got != "machines/vps=1" {
		t.Errorf("kept %q", got)
	}
	e.n.Replace(nav.Route{Settings: "general"})
	e.settle()
	e.n.Replace(nav.Route{Settings: "machines"})
	e.settle()
	if n := e.count("连接信息"); n != 1 {
		t.Errorf("%d cards open after the page came back, want the VPS's", n)
	}
	e.click("收起 VPS")
	if got, _ := e.st.Local.Get(cardsKey); got != "machines/vps=0" {
		t.Errorf("kept %q", got)
	}
}

func TestLinkToARowOpensItsCard(t *testing.T) {
	e := window(t, 1200, 700, "/?settings=machines")
	e.lacks("OpenCode")
	e.n.Replace(nav.Route{Settings: "machines", Row: "agent-vps-opencode"})
	e.settle()
	e.has("OpenCode")
	e.lacks("Antigravity")
	if _, ok := e.tt.NextTimer(); !ok {
		t.Error("the row is not lit")
	}
	e.tt.Advance(flashTime)

	// The index's rows for any machine open the first machine online's card.
	for _, row := range []string{"agents", "new-session", "editor-hosts"} {
		f := window(t, 1200, 700, "/?settings=machines&row="+row)
		f.has("连接信息")
		if n := f.count("连接信息"); n != 1 {
			t.Errorf("%s: %d cards open", row, n)
		}
		f.lacks("OpenCode")
		if _, ok := f.tt.NextTimer(); !ok {
			t.Errorf("row %q is not lit", row)
		}
	}
}

func TestOldPageIDsComeToTheMachines(t *testing.T) {
	for _, id := range []string{"machines", "agents"} {
		e := window(t, 1200, 800, "/?settings="+id)
		e.has("添加机器", "darwin/arm64 · 节点 0.13.0 · 3 个智能体可用")
		// The navigation's page and the breadcrumb.
		if n := e.count("机器与智能体"); n != 2 {
			t.Errorf("%s: 机器与智能体 %d times", id, n)
		}
		e.lacks("智能体 ")
	}
}

func TestOfflineMachineCard(t *testing.T) {
	e, _ := openPage(t, 1200, 1600, "/?settings=machines", func(m *state.App) { probed(m); lastSeenAtNoon(m) })
	e.expand("家里电脑")
	e.has("连接信息", "上次在线于 12:00 · sha256:9f2c41d07ab3")
	e.lacks("智能体进程合用", "重新探测", "自定义 ACP 智能体")
	if n := e.count("移除"); n != 4 {
		t.Errorf("%d removals", n)
	}
}

func TestDefaultsAndHostsInCards(t *testing.T) {
	e := window(t, 1200, 1800, "/?settings=machines")
	e.expand("Mac mini", "VPS")
	e.scroll(700)
	e.has("默认智能体与模型", "mac-mini claude ask", "vps claude ask", "在这台机器上新建会话时预选这些。新建页上换了选择，这里也跟着变。")
	e.click("换成 Codex")
	if p := e.set.Prefs("mac-mini").Peek(); p.Agent != "codex" || p.Mode != "ask" || p.Plan {
		t.Errorf("prefs %+v", p)
	}
	e.has("mac-mini codex ask")
	e.m.Nodes.Peek()[1].Agents.Set(nil)
	e.settle()
	e.has("这台机器上没有可用的智能体。")

	e = window(t, 1200, 1800, "/?settings=machines")
	e.expand("VPS")
	e.scroll(2000)
	if f, _ := e.tt.AccessNamed("VPS 的 SSH 主机"); f.Placeholder != "vps" {
		t.Errorf("VPS's placeholder %q", f.Placeholder)
	}
	e.has("这台设备的 SSH 配置里连到 VPS 的主机名或 user@host。VS Code 需要装 Remote-SSH 扩展。")
	e.typeIn("VPS 的 SSH 主机", "me@vps")
	e.key(0, ui.KeyEnter)
	if got := e.set.EditorHosts.Peek(); !reflect.DeepEqual(got, map[string]string{"vps": "me@vps"}) {
		t.Errorf("hosts %v", got)
	}
	e.typeIn("VPS 的 SSH 主机", "")
	e.key(0, ui.KeyEnter)
	if got := e.set.EditorHosts.Peek(); len(got) != 0 {
		t.Errorf("hosts %v", got)
	}

	// The pages they came from point to them.
	for route, want := range map[string]string{"new-session": "/?row=new-session&settings=machines", "editor": "/?row=editor-hosts&settings=machines"} {
		f := window(t, 1200, 800, "/?settings="+route)
		f.lacks("在这台机器上新建会话时预选这些。新建页上换了选择，这里也跟着变。", "VPS 的 SSH 主机")
		f.click("前往机器与智能体")
		f.at(want)
	}
	g := window(t, 1200, 800, "/?settings=editor")
	g.press(ui.RolePopUpButton, "首选编辑器")
	g.click("Zed")
	if g.set.Editor.Peek() != settings.EditorZed {
		t.Errorf("editor %q", g.set.Editor.Peek())
	}
}
