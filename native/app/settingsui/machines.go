package settingsui

import (
	"context"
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

// machines lists the machines in the sidebar's order, each with its state,
// and adds one (MachineSettings).
func machines(p *page) {
	adding := ui.NewSignal(false)
	p.block("machines", func() string { return "机器" }, "", func() {
		ui.Button("").Label("添加机器").Style(theme.Outline, p.xs()).OnClick(func() { adding.Set(true) }).Children(func() {
			p.xsIcon(icon.Plus)
			ui.Text("添加机器")
		})
	}, func() {
		ui.For(p.m.Nodes, func(n *state.Node) *state.Node { return n }, p.machineRow)
	})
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

// machineRow is a machine: its state, its title and how it is reached, what
// it runs, and its removal, but for the entry's own (MachineRow).
func (p *page) machineRow(n *state.Node) {
	info := n.Info.Get
	is := func(st hubv1.NodeState) func() bool { return func() bool { return info().GetState() == st } }
	l := line{
		id: "machine-" + n.ID,
		title: func() {
			ui.Show(is(hubv1.NodeState_NODE_STATE_CONNECTING), func() { icon.Spinner(12, "Loading") }, func() {
				ui.Box().Style(pick(is(hubv1.NodeState_NODE_STATE_ONLINE), dotOn, dotOff))
			})
			ui.Text(func() string { return info().GetTitle() })
			p.badge(func() string { return kindLabel(info()) }, theme.BadgeOutline, nil)
		},
		desc: func() { p.machineState(n) },
	}
	// A machine stays on the entry's own or not.
	if !n.Info.Peek().GetEntryHost() {
		l.control = func() {
			ui.Button("移除").Style(theme.Ghost, p.xs(), dangerText).OnClick(func() { p.removeMachine(n.Info.Peek()) })
		}
	}
	p.line(l)
}

// machineState is what a machine runs while online, what connecting does,
// or why it is offline and when it was last seen (MachineState).
func (p *page) machineState(n *state.Node) {
	info := n.Info.Get
	ui.DynamicOn(func() hubv1.NodeState { return info().GetState() }, func(st hubv1.NodeState) {
		switch st {
		case hubv1.NodeState_NODE_STATE_ONLINE:
			ui.Row().Style(wrapped).Children(func() {
				ui.Text(func() string {
					i := info()
					parts := []string{i.GetInfo().GetOs() + "/" + i.GetInfo().GetArch(), "节点 " + i.GetInfo().GetVersion(), i.GetInfo().GetUser() + "@" + i.GetInfo().GetHostname()}
					switch {
					case i.GetKeyFingerprint() != "":
						parts = append(parts, i.GetKeyFingerprint())
					case i.GetTransport() != "":
						parts = append(parts, i.GetTransport())
					}
					return strings.Join(parts, " · ")
				})
				update := func() string { return notices.PendingUpdate(info()) }
				ui.Text(update).Style(warningText).Hidden(func() bool { return update() == "" })
			})
		case hubv1.NodeState_NODE_STATE_CONNECTING:
			ui.Text(func() string { return info().GetPhase() + "…" })
		default:
			meta := func() string {
				i := info()
				var out []string
				if i.GetLastSeenTime() != nil {
					out = append(out, "上次在线于 "+format.Clock(i.GetLastSeenTime().AsTime(), p.c.Now(), p.set.TimeFormat.Get()))
				}
				if i.GetKeyFingerprint() != "" {
					out = append(out, i.GetKeyFingerprint())
				}
				return strings.Join(out, " · ")
			}
			ui.Row().Style(wrapped).Children(func() {
				ui.Show(func() bool { return info().GetError() != "" }, func() {
					ui.Text(func() string { return info().GetError() }).Style(dangerText)
				}, func() { ui.Text("离线") })
				ui.Text(meta).Style(metaText).Hidden(func() bool { return meta() == "" })
			})
		}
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
