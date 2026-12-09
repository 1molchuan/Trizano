package fixture

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Probed adds to the samples what the settings' page of agents tells of
// the Mac mini's: its agents as probed, with their paths, Antigravity not
// installed, Codex not signed in, and a custom ACP agent its settings add,
// which pool every session. Call it as the samples arrived, outside a
// view's body.
func Probed(m *state.App) {
	mac := m.Nodes.Peek()[0]
	probed := func(a *nodev1.Agent, path string, change func(*nodev1.Agent)) *nodev1.Agent {
		a = proto.CloneOf(a)
		a.Path = path
		change(a)
		return a
	}
	custom := &nodev1.CustomAgent{Id: "my-agent", Title: "我的智能体", Command: "my-acp", Args: []string{"acp", "--stdio"}, Env: []string{"API_KEY=xxx"}}
	mac.Agents.Set([]*nodev1.Agent{
		probed(claude, "/usr/local/bin/claude", func(*nodev1.Agent) {}),
		probed(codex, "/usr/local/bin/codex", func(a *nodev1.Agent) { a.Warning = "Codex 未登录" }),
		probed(antigravity, "", func(a *nodev1.Agent) { a.Version, a.UnavailableReason, a.Models = "", "未安装 agy", nil }),
		probed(agent(custom.Id, custom.Title, models("default")), "/usr/local/bin/my-acp", func(*nodev1.Agent) {}),
	})
	settings := proto.CloneOf(mac.Settings.Peek())
	settings.CustomAgents, settings.AgentPoolScope = []*nodev1.CustomAgent{custom}, nodev1.AgentPoolScope_AGENT_POOL_SCOPE_ALL
	mac.Settings.Set(settings)
}

// Archived adds n sessions archived on the Mac mini, one an hour from an
// hour before now, the last of a workspace since removed. Call it as the
// samples arrived, outside a view's body.
func Archived(m *state.App, now time.Time, n int) {
	mac := m.Nodes.Peek()[0]
	for i := range n {
		ws := "workspaces/trizano"
		if i == n-1 {
			ws = "workspaces/gone"
		}
		at := now.Add(-time.Duration(i+1) * time.Hour)
		mac.PutSession(&nodev1.Session{
			Name: fmt.Sprintf("sessions/a%d", i+1), Workspace: ws, Agent: "codex", Title: fmt.Sprintf("归档的会话 %d", i+1),
			State: nodev1.SessionState_SESSION_STATE_IDLE, CreateTime: timestamppb.New(at.Add(-time.Hour)), UpdateTime: timestamppb.New(at), ArchiveTime: timestamppb.New(at),
		})
	}
}

// SSHHosts are the hosts the sample hub's ssh config names.
var SSHHosts = []*hubv1.SshHost{
	{Alias: "vps-hk", Hostname: "203.0.113.20", User: "root", Port: "2222"},
	{Alias: "build-box", Hostname: "build-box.lan"},
}

func (n hubNodes) ListSshHosts(context.Context, *hubv1.ListSshHostsRequest) (*hubv1.ListSshHostsResponse, error) {
	return &hubv1.ListSshHostsResponse{Hosts: SSHHosts}, nil
}

// AddNode adds a machine that starts connecting, titled as the hub titles
// one; a destination starting with "fail" cannot be reached.
func (n hubNodes) AddNode(_ context.Context, req *hubv1.AddNodeRequest) (*hubv1.AddNodeResponse, error) {
	if strings.HasPrefix(req.GetSshHost(), "fail") {
		return nil, connect.NewError(connect.CodeUnavailable, "ssh: Could not resolve hostname "+req.GetSshHost())
	}
	id := req.GetSshHost()
	if req.GetWslDistro() != "" {
		id = strings.Trim(id+"-"+strings.ToLower(req.GetWslDistro()), "-")
	}
	title := req.GetTitle()
	if title == "" {
		title = req.GetSshHost()
		if req.GetWslDistro() != "" {
			title = strings.TrimPrefix(title+" · WSL "+req.GetWslDistro(), " · ")
		}
	}
	info := &hubv1.Node{Name: "nodes/" + id, Title: title, State: hubv1.NodeState_NODE_STATE_CONNECTING, Phase: "正在安装节点程序",
		Kind: hubv1.NodeKind_NODE_KIND_SSH, SshHost: req.GetSshHost(), WslDistro: req.GetWslDistro()}
	n.a.m.Nodes.Set(append(slices.Clip(n.a.m.Nodes.Peek()), state.NewNode(id, info)))
	return &hubv1.AddNodeResponse{Node: info}, nil
}

// RemoveNode takes the machine out, as the hub's event does.
func (n hubNodes) RemoveNode(_ context.Context, req *hubv1.RemoveNodeRequest) (*hubv1.RemoveNodeResponse, error) {
	n.a.m.Nodes.Set(slices.DeleteFunc(slices.Clone(n.a.m.Nodes.Peek()), func(x *state.Node) bool { return x.Info.Peek().GetName() == req.GetName() }))
	return &hubv1.RemoveNodeResponse{}, nil
}

// customAgentID is what a node takes as a custom agent's id.
var customAgentID = regexp.MustCompile(`^[a-z0-9-]+$`)

// Fleet brings the Windows PC and its WSL distribution online, as a user with
// many machines has: four are online then and one is not. The Mac mini names
// new sessions by its own instructions and the VPS does not name them, so
// that the settings' unified naming has two machines of its own (and the
// Ubuntu one keeps no backups of what is discarded). Call it as
// the samples arrived, outside a view's body.
func Fleet(m *state.App) {
	for _, id := range []string{"win", "ubuntu"} {
		var n *state.Node
		for _, x := range m.Nodes.Peek() {
			if x.ID == id {
				n = x
			}
		}
		info := proto.CloneOf(n.Info.Peek())
		info.State, info.Phase = hubv1.NodeState_NODE_STATE_ONLINE, ""
		info.Info = &nodev1.NodeInfo{Version: "0.13.0", Hostname: "win-pc", Os: "windows", Arch: "amd64", User: "me"}
		n.Info.Set(info)
		// The Windows machine keeps discarded files for a week, the Ubuntu one
		// does not keep them.
		days := int32(7)
		if id == "ubuntu" {
			days = 0
		}
		n.Settings.Set(&nodev1.NodeSettings{DiscardBackupDays: &days})
		n.Agents.Set([]*nodev1.Agent{claude, codex})
	}
}

// Crowd gives the hub more devices and entries than the settings list at
// first, as a person with many has: ten devices (this one, the samples, and six seen
// from an hour to a month ago) and six entries. Call it as the
// samples arrived, outside a view's body.
func Crowd(m *state.App, act state.Actions) {
	a := act.(*actions)
	now := time.Now()
	seen := func(ago time.Duration) *timestamppb.Timestamp { return timestamppb.New(now.Add(-ago)) }
	key, pass := hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY, hubv1.DeviceKind_DEVICE_KIND_PASSKEY
	a.devices = append(a.devices,
		&hubv1.Device{Name: "devices/d5", Title: "iPad", Kind: key, LastSeenTime: seen(2 * 24 * time.Hour)},
		&hubv1.Device{Name: "devices/d6", Title: "Chrome · 办公室", Kind: pass, LastSeenTime: seen(5 * time.Hour)},
		&hubv1.Device{Name: "devices/d7", Title: "Firefox · Ubuntu", Kind: pass, LastSeenTime: seen(9 * 24 * time.Hour)},
		&hubv1.Device{Name: "devices/d8", Title: "Pixel 7", Kind: key, LastSeenTime: seen(30 * 24 * time.Hour)},
		&hubv1.Device{Name: "devices/d9", Title: "桌面端 · macOS", Kind: key, LastSeenTime: seen(40 * time.Minute)},
		&hubv1.Device{Name: "devices/d10", Title: "Edge · 笔记本", Kind: pass, LastSeenTime: seen(14 * 24 * time.Hour)})
	entries := slices.Clone(m.Entries.Peek())
	for i, host := range []string{"nuc", "pi", "cloud-a", "cloud-b"} {
		entries = append(entries, &hubv1.Entry{Name: fmt.Sprintf("entries/%s", host), Title: strings.ToUpper(host[:1]) + host[1:], Origin: fmt.Sprintf("https://%s.example.net:%d", host, 8441+i)})
	}
	m.Entries.Set(entries)
	m.RosterRev.Set(m.RosterRev.Peek() + 1)
}
