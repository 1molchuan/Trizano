package settingsui

import (
	"context"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/notices"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// A word of a machine's state in its color, and the meta of an offline
	// one: font-mono text-xs muted.
	warningText = s.TextColor(theme.WarningForeground)
	dangerText  = s.TextColor(theme.DestructiveForeground)
	metaText    = s.Of(mono, theme.TextXS, muted)
	// The size of an xs button's icon: size-3.5, size-4 under sm.
	xsIconNarrow = s.Of(s.Width(16), s.Height(16))
)

// xsIcon is an icon of an xs or icon-xs button.
func (p *page) xsIcon(svg *ui.SVG) ui.Element {
	return icon.Of(svg, 14).Style(pick(p.sm, none, xsIconNarrow))
}

// machines is the page of the machines and their agents: the machines in the
// sidebar's order, each in a card with what it runs, its agents, its custom
// agents, what a new session on it starts with and the editor's ssh host for
// it; adding one stands atop (MachineSettings, AgentSettingsPage).
func machines(p *page) {
	adding := ui.NewSignal(false)
	// The index names the agents, the defaults and the hosts of "a machine":
	// the first machine online holds them.
	p.reveal = func(id string) string {
		if prefix, ok := map[string]string{"agents": "agents-", "new-session": "new-session-", "editor-hosts": "editor-host-"}[id]; ok {
			online := p.online()
			if len(online) == 0 {
				return id
			}
			id = prefix + online[0].ID
		}
		if n := p.ownerOf(id, "machine-", "agents-", "agent-", "agent-pool-scope-", "custom-agents-", "custom-agent-", "new-session-", "editor-host-"); n != nil {
			p.openCard(n.ID)
		}
		return id
	}
	p.cardsOf("machines", "机器", func() {
		ui.Button("").Label("添加机器").Style(theme.Outline, p.xs()).OnClick(func() { adding.Set(true) }).Children(func() {
			p.xsIcon(icon.Plus)
			ui.Text("添加机器")
		})
	}, func() { p.cardsOfNodes(p.m.Nodes.Get, p.machineCard) })
	ui.Show(adding.Get, func() { p.addNode(func() { adding.Set(false) }) })
}

// kindLabel is how the hub reaches a machine (nodeKindLabel).
func kindLabel(n *hubv1.Node) string {
	switch n.GetKind() {
	case hubv1.NodeKind_NODE_KIND_LOCAL:
		return "本机"
	case hubv1.NodeKind_NODE_KIND_REVERSE:
		return "主动接入"
	case hubv1.NodeKind_NODE_KIND_SSH:
		return "SSH"
	}
	switch {
	case n.GetEntryHost():
		return "本机"
	case n.GetTransport() == "reverse":
		return "主动接入"
	}
	return "SSH"
}

// machineCard is a machine: its state, its title and how it is reached, and
// what it runs and how many of its agents can run, in its head, with its
// removal but for the entry's own (MachineRow); open, what is told of it
// and, online, what it keeps.
func (p *page) machineCard(n *state.Node, count func() int) {
	info := n.Info.Get
	is := func(st hubv1.NodeState) func() bool { return func() bool { return info().GetState() == st } }
	c := foldCard{
		key: n.ID, name: ui.Untrack(info).GetTitle(), open: alone(count),
		title: func() {
			ui.Show(is(hubv1.NodeState_NODE_STATE_CONNECTING), func() { icon.Spinner(12, "Loading") }, func() {
				ui.Box().Style(pick(is(hubv1.NodeState_NODE_STATE_ONLINE), dotOn, dotOff))
			})
			ui.Text(func() string { return info().GetTitle() })
			p.badge(func() string { return kindLabel(info()) }, theme.BadgeOutline, nil)
		},
		summary: func() { p.machineSummary(n) },
		body:    func() { p.machineBody(n) },
	}
	// A machine stays on the entry's own or not.
	if !n.Info.Peek().GetEntryHost() {
		c.actions = func() {
			ui.Button("移除").Style(theme.Ghost, p.xs(), dangerText).OnClick(func() { p.removeMachine(n.Info.Peek()) })
		}
	}
	p.fold(c)
}

// agentsAvailable is how many of a machine's agents are on and can run.
func agentsAvailable(n *state.Node) int {
	own := n.Settings.Get().GetAgents()
	return len(slices.DeleteFunc(slices.Clone(n.Agents.Get()), func(a *nodev1.Agent) bool {
		return a.GetUnavailableReason() != "" || own[a.GetId()].GetDisabled()
	}))
}

// machineSummary is what a machine runs and how many agents can, while
// online, with the update it waits for; what connecting does; or why it is
// offline (MachineState).
func (p *page) machineSummary(n *state.Node) {
	info := n.Info.Get
	ui.DynamicOn(func() hubv1.NodeState { return info().GetState() }, func(st hubv1.NodeState) {
		switch st {
		case hubv1.NodeState_NODE_STATE_ONLINE:
			ui.Text(func() string {
				i := info().GetInfo()
				return strings.Join([]string{i.GetOs() + "/" + i.GetArch(), "节点 " + i.GetVersion(), strconv.Itoa(agentsAvailable(n)) + " 个智能体可用"}, " · ")
			})
			update := func() string { return notices.PendingUpdate(info()) }
			ui.Text(update).Style(warningText).Hidden(func() bool { return update() == "" })
		case hubv1.NodeState_NODE_STATE_CONNECTING:
			ui.Text(func() string { return info().GetPhase() + "…" })
		default:
			ui.Show(func() bool { return info().GetError() != "" }, func() {
				ui.Text(func() string { return info().GetError() }).Style(dangerText)
			}, func() { ui.Text("离线") })
		}
	})
}

// machineDetail is how a machine is reached, who runs it and its key, or
// when it was last seen.
func (p *page) machineDetail(n *state.Node) {
	info := n.Info.Get
	detail := func() string {
		i := info()
		var out []string
		switch i.GetState() {
		case hubv1.NodeState_NODE_STATE_ONLINE:
			out = append(out, i.GetInfo().GetUser()+"@"+i.GetInfo().GetHostname())
			if i.GetKeyFingerprint() != "" {
				out = append(out, i.GetKeyFingerprint())
			} else if i.GetTransport() != "" {
				out = append(out, i.GetTransport())
			}
		case hubv1.NodeState_NODE_STATE_CONNECTING:
			out = append(out, i.GetTransport())
		default:
			if i.GetLastSeenTime() != nil {
				out = append(out, "上次在线于 "+format.Clock(i.GetLastSeenTime().AsTime(), p.c.Now(), p.set.TimeFormat.Get()))
			}
			if i.GetKeyFingerprint() != "" {
				out = append(out, i.GetKeyFingerprint())
			}
		}
		return strings.Join(out, " · ")
	}
	p.line(line{
		id:    "machine-" + n.ID,
		title: func() { ui.Text("连接信息") },
		desc:  func() { ui.Text(detail).Style(metaText) },
	})
}

// machineBody is what an open card shows: the machine's connection, and
// online what it keeps.
func (p *page) machineBody(n *state.Node) {
	p.machineDetail(n)
	ui.Show(func() bool { return n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE }, func() {
		ui.Show(func() bool { return n.Settings.Get() != nil }, func() { p.nodeAgents(n) })
		p.nodeDefaults(n)
		p.hostRow(n)
	})
}

// removeMachine removes a machine once confirmed, as the settings ask: a
// reverse one loses its key.
func (p *page) removeMachine(n *hubv1.Node) {
	remove := func() {
		p.scope.Do(func(ctx context.Context) error {
			_, err := p.act.Hub().Nodes.RemoveNode(ctx, &hubv1.RemoveNodeRequest{Name: n.GetName()})
			return err
		}, p.orToast("无法移除机器", nil))
	}
	if !p.set.ConfirmDelete.Peek() {
		remove()
		return
	}
	desc := "机器上的节点程序和会话会保留，之后可以重新添加。"
	if n.GetKind() == hubv1.NodeKind_NODE_KIND_REVERSE {
		desc = "将吊销该节点的连接密钥并立即断开连接；机器上的节点程序和会话会保留，之后可重新 join 接入。"
	}
	toast.Confirm(p.c, toast.Request{Title: "移除「" + n.GetTitle() + "」？", Description: desc, Action: "移除", Destructive: true}, func(yes bool) {
		if yes {
			remove()
		}
	})
}
