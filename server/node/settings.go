package node

import (
	"context"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/driver/acp"
	"github.com/1molchuan/trizano/server/node/driver/claude"
	"github.com/1molchuan/trizano/server/node/driver/codex"
	"github.com/1molchuan/trizano/server/node/driver/pi"
	"github.com/1molchuan/trizano/server/node/format"
	"github.com/1molchuan/trizano/server/node/lsp"
	"github.com/1molchuan/trizano/server/node/session"
)

// factory makes an agent's driver that runs command, or the agent's usual
// one when command is empty.
type factory func(command string) driver.Driver

var customAgentIDRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// factories returns the driver factories by agent id and the ids in the
// order agents are presented.
func factories(layout Layout) (map[string]factory, []string) {
	fs := map[string]factory{
		"claude": func(c string) driver.Driver { return claude.New(c) },
		"codex":  func(c string) driver.Driver { return codex.New(c) },
		"pi":     func(c string) driver.Driver { return pi.New(layout.PiGuard(), c) },
	}
	order := []string{"claude", "codex", "pi"}
	for _, a := range acp.Agents {
		fs[a.ID] = func(c string) driver.Driver { return acp.New(a, layout.Probe(), c) }
		order = append(order, a.ID)
	}
	return fs, order
}

// customDriver constructs a generic ACP driver for a user-defined agent.
func customDriver(layout Layout, c *nodev1.CustomAgent, command string) driver.Driver {
	return acp.New(acp.Agent{
		ID:      c.Id,
		Title:   c.Title,
		Command: c.Command,
		Args:    c.Args,
		Env:     c.Env,
	}, layout.Probe(), command)
}

func validateSettings(builtin map[string]factory, next *nodev1.NodeSettings) (map[string]*nodev1.CustomAgent, error) {
	if _, ok := nodev1.AgentPoolScope_name[int32(next.AgentPoolScope)]; !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "无效的进程合用范围 %d", next.AgentPoolScope)
	}
	if next.GetDiscardBackupDays() < 0 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "丢弃备份保留天数不能是负数：%d", next.GetDiscardBackupDays())
	}
	if err := lsp.ValidateSettings(next); err != nil {
		return nil, err
	}
	if err := format.ValidateSettings(next); err != nil {
		return nil, err
	}
	if d := next.TrashRetentionDays; d != nil && *d < 1 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "回收区保留天数至少为 1：%d", *d)
	}
	customByID := make(map[string]*nodev1.CustomAgent, len(next.CustomAgents))
	for _, c := range next.CustomAgents {
		if !customAgentIDRe.MatchString(c.Id) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "自定义智能体 ID %q 格式无效，只能包含小写字母、数字和 -", c.Id)
		}
		if builtin[c.Id] != nil || c.Id == session.DiscussionAgentID {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "自定义智能体 ID %q 与内置智能体重复", c.Id)
		}
		if customByID[c.Id] != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "自定义智能体 ID %q 重复", c.Id)
		}
		if strings.TrimSpace(c.Title) == "" {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "自定义智能体 %q 的名称不能为空", c.Id)
		}
		if _, err := exec.LookPath(c.Command); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "找不到可执行文件 %s", c.Command)
		}
		for _, e := range c.Env {
			if strings.IndexByte(e, '=') <= 0 {
				return nil, connect.Errorf(connect.CodeInvalidArgument, "自定义智能体 %q 的环境变量 %q 格式无效，必须为 KEY=VALUE", c.Id, e)
			}
		}
		customByID[c.Id] = c
	}
	for id, a := range next.Agents {
		if builtin[id] == nil && customByID[id] == nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "未知的智能体 %q", id)
		}
		for k, v := range a.DelegationOptions {
			if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
				return nil, connect.Errorf(connect.CodeInvalidArgument, "智能体 %q 的委派默认选项键值不能为空", id)
			}
		}
		if a.Command == "" {
			continue
		}
		if _, err := exec.LookPath(a.Command); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "找不到可执行文件 %s", a.Command)
		}
	}
	return customByID, nil
}

// nodeSettings holds the settings the node acts on whichever client is open.
type nodeSettings struct {
	mu      sync.Mutex
	current *nodev1.NodeSettings
}

func (n *Node) Settings() *nodev1.NodeSettings {
	n.settings.mu.Lock()
	defer n.settings.mu.Unlock()
	return n.settings.current
}

// UpdateSettings replaces the settings: agents whose command changed get a
// new driver and are probed again, custom agents are registered, updated, or
// removed immediately, and the agents turned off are no longer offered.
func (n *Node) UpdateSettings(ctx context.Context, next *nodev1.NodeSettings) (*nodev1.NodeSettings, error) {
	nextCustom, err := validateSettings(n.factories, next)
	if err != nil {
		return nil, err
	}
	n.settings.mu.Lock()
	defer n.settings.mu.Unlock()
	prev := n.settings.current
	// A client that does not know the field leaves what it was.
	if next.DiscardBackupDays == nil {
		next.DiscardBackupDays = prev.DiscardBackupDays
	}
	if err := n.store.PutNodeSettings(next); err != nil {
		return nil, err
	}
	n.settings.current = next

	prevCustom := make(map[string]*nodev1.CustomAgent, len(prev.CustomAgents))
	for _, p := range prev.CustomAgents {
		prevCustom[p.Id] = p
		if nextCustom[p.Id] == nil {
			n.sessions.RemoveDriver(p.Id)
		}
	}

	var changed []string
	for id, f := range n.factories {
		if c := next.Agents[id].GetCommand(); c != prev.Agents[id].GetCommand() {
			n.sessions.SetDriver(id, f(c))
			changed = append(changed, id)
		}
	}
	for _, c := range next.CustomAgents {
		p := prevCustom[c.Id]
		cmd := next.Agents[c.Id].GetCommand()
		if p == nil || !proto.Equal(p, c) || cmd != prev.Agents[c.Id].GetCommand() {
			n.sessions.SetDriver(c.Id, customDriver(n.layout, c, cmd))
			changed = append(changed, c.Id)
		}
	}

	n.sessions.ApplySettings(next)
	for _, id := range changed {
		n.sessions.Reprobe(id)
	}
	for id := range n.factories {
		if next.Agents[id].GetCommand() != prev.Agents[id].GetCommand() ||
			next.Agents[id].GetDisabled() != prev.Agents[id].GetDisabled() {
			n.rateLimits.RefreshAgent(id)
		}
	}
	n.publish(&nodev1.Event{Kind: &nodev1.Event_Settings{Settings: &nodev1.SettingsChanged{Settings: next}}})
	return next, nil
}

// drivers makes each built-in and custom agent's driver with the command the
// settings give it, and returns the presentation order of all agent ids.
func drivers(fs map[string]factory, order []string, layout Layout, ns *nodev1.NodeSettings) (map[string]driver.Driver, []string) {
	ds := make(map[string]driver.Driver, len(fs)+len(ns.CustomAgents))
	for id, f := range fs {
		ds[id] = f(ns.Agents[id].GetCommand())
	}
	fullOrder := slices.Clone(order)
	for _, c := range ns.CustomAgents {
		ds[c.Id] = customDriver(layout, c, ns.Agents[c.Id].GetCommand())
		fullOrder = append(fullOrder, c.Id)
	}
	return ds, fullOrder
}
