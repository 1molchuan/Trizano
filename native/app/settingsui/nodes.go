package settingsui

import (
	"maps"
	"net/url"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/settingsui/sections"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What the machines' cards hold of the pages of a new session and of the
// editor: what a new session starts with, and the editor's ssh host of each.
// Those pages point to the cards.

// pickersRow lays the pickers out: wrapping, gap-1.
var pickersRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(4))

// newSession is whom a new session on each machine starts with, which the
// new-session page keeps too (NewSessionSettings); it is set per machine, in
// the machine's card.
func newSession(p *page) {
	p.section("", "默认智能体与模型", nil, func() {
		p.jumpRow("new-session-moved", "新会话默认值", "新会话预选的智能体、模型和模式，按机器设置：在「机器与智能体」里，每台机器的卡中。", "new-session")
	})
}

// jumpRow points to where a setting that each machine has now is, with a
// button that goes there, to the row of the machines page.
func (p *page) jumpRow(id, title, desc, to string) {
	p.row(row{id: id, title: title, desc: desc, control: func() {
		ui.Button("").Label("前往机器与智能体").Style(theme.Outline, p.xs()).OnClick(func() { sections.Open(p.n, "machines", to) }).Children(func() {
			ui.Text("前往机器与智能体")
			icon.Of(icon.ArrowUpRight, 14)
		})
	}})
}

func (p *page) nodeDefaults(n *state.Node) {
	prefs := p.set.Prefs(n.ID)
	choice := func() *settings.NewSessionPrefs { return settings.Resolve(prefs.Get(), n.Agents.Get()) }
	agentOf := func(id string) *nodev1.Agent {
		i := slices.IndexFunc(n.Agents.Get(), func(a *nodev1.Agent) bool { return a.Id == id })
		if i < 0 {
			return nil
		}
		return n.Agents.Get()[i]
	}
	has := func() bool { c := choice(); return c != nil && agentOf(c.Agent) != nil }
	// Another agent starts in its default mode, without plan mode.
	choose := func(next *settings.NewSessionPrefs) {
		if next.Agent != choice().Agent {
			next.Mode, next.Plan = agentOf(next.Agent).DefaultMode, false
		}
		p.set.SetPrefs(n.ID, next)
	}
	p.row(row{
		id: "new-session-" + n.ID, title: "默认智能体与模型",
		desc: func() string {
			if has() {
				return "在这台机器上新建会话时预选这些。新建页上换了选择，这里也跟着变。"
			}
			return "这台机器上没有可用的智能体。"
		},
		control: func() {
			ui.Show(has, func() {
				ui.Row().Style(pickersRow).Children(func() { p.hooks.Pickers(n, choice, choose) })
			})
		},
	})
}

// editors are the choices of the preferred editor (EDITORS), each with its
// mark.
var editors = []struct {
	value settings.Editor
	title string
}{
	{settings.EditorVSCode, "VS Code"}, {settings.EditorCursor, "Cursor"}, {settings.EditorWindsurf, "Windsurf"},
	{settings.EditorVSCodeInsiders, "VS Code Insiders"}, {settings.EditorZed, "Zed"},
}

// loopback are the hosts of a hub on this device (LOOPBACK).
var loopback = []string{"localhost", "127.0.0.1", "::1"}

func editor(p *page) {
	set := p.set
	var opts []choice[settings.Editor]
	for _, e := range editors {
		mark := icon.Editors[string(e.value)]
		opts = append(opts, choice[settings.Editor]{value: e.value, label: e.title, mark: func() {
			if mark.Image != nil {
				ui.Image(mark.Image).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			} else {
				icon.Of(mark.Icon, 16)
			}
		}})
	}
	p.section("", "外部编辑器", nil, func() {
		p.row(row{id: "editor", title: "首选编辑器", desc: "标题栏的“在 … 中打开”、" + keys.Label("mod+o") + " 和各处菜单默认用它。", setting: dev(p, set.Editor),
			control: func() { selectOf(p.shell, of(set.Editor), opts, "首选编辑器") }})
	})
	p.section("", "SSH 主机", nil, func() {
		p.jumpRow("editor-hosts-moved", "按机器设置", "这台设备经哪个 SSH 主机连到每台机器，在「机器与智能体」里，每台机器的卡中。", "editor-hosts")
	})
}

// hostRow is the ssh host this device reaches a machine by, for the editor
// (HostRow): none goes back to the machine's own.
func (p *page) hostRow(n *state.Node) {
	hosts := p.set.EditorHosts
	info := n.Info.Get
	save := func(host string) {
		next := maps.Clone(hosts.Peek())
		delete(next, n.ID)
		if host != "" {
			next[n.ID] = host
		}
		hosts.Set(next)
	}
	p.row(row{
		id: "editor-host-" + n.ID, title: "SSH 主机",
		desc: func() string {
			i := info()
			switch {
			case i.GetKind() == hubv1.NodeKind_NODE_KIND_REVERSE:
				return i.GetTitle() + " 通过节点主动接入连接到 Hub，没有默认 SSH 地址；如果本机能经内网或 Tailscale SSH 到它，请在此填 SSH 主机名或 user@host。"
			case i.GetWslDistro() != "":
				return i.GetTitle() + " 在 WSL 分发 " + i.GetWslDistro() + " 里：在它所在的 Windows 上用 VS Code 的 WSL 扩展打开；别的设备上，填这台设备的 SSH 配置里能直接连到这个分发的主机名或 user@host。"
			}
			return "这台设备的 SSH 配置里连到 " + i.GetTitle() + " 的主机名或 user@host。VS Code 需要装 Remote-SSH 扩展。"
		},
		control: func() {
			textField(p.shell, func() string { return hosts.Get()[n.ID] }, save, func() string {
				i := info()
				switch {
				case i.GetKind() == hubv1.NodeKind_NODE_KIND_REVERSE:
					return "未配置（主动接入节点）"
				case i.GetWslDistro() != "" && i.GetSshHost() == "":
					return "本机 WSL " + i.GetWslDistro()
				}
				if h := p.defaultHost(i); h != "" {
					return h
				}
				return "本机"
			}, ui.Untrack(info).GetTitle()+" 的 SSH 主机")
		},
	})
}

// defaultHost is the hub's ssh destination of a machine, or the hub's own
// host for the hub's own machine; "" for this device and a reverse node
// (defaultEditorHost). The hub's host is the one this window reaches it by.
func (p *page) defaultHost(n *hubv1.Node) string {
	if n.GetKind() == hubv1.NodeKind_NODE_KIND_REVERSE {
		return ""
	}
	if n.GetSshHost() != "" {
		return n.GetSshHost()
	}
	u, _ := url.Parse(p.act.Hub().URL)
	host := u.Hostname()
	switch {
	case slices.Contains(loopback, host):
		return ""
	case n.GetInfo() != nil:
		return n.GetInfo().GetUser() + "@" + host
	}
	return host
}
