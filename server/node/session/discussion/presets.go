// Package discussion implements the Starlark-scripted multi-agent discussion
// room engine (driver.Conn + driver.Steerer + driver.WatchReceiver).
package discussion

import (
	"cmp"
	"fmt"
	"path"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// NormalizeAndValidateConfig validates a user-supplied DiscussionConfig at the
// trust boundary against a resolved DiscussionMode, assigns default
// ids/names/roles/chair, freezes the mode snapshot, and returns a cloned
// normalized config.
func NormalizeAndValidateConfig(raw *nodev1.DiscussionConfig, mode *nodev1.DiscussionMode, localNodeID string, resolveAgentTitle func(agentID string) (string, error)) (*nodev1.DiscussionConfig, error) {
	cfg := proto.Clone(raw).(*nodev1.DiscussionConfig)
	cfg.Preset = mode.Id
	cfg.ModeSnapshot = proto.Clone(mode).(*nodev1.DiscussionMode)

	if len(cfg.Participants) < 2 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "讨论室至少需要 2 名参与者")
	}
	if cfg.MaxRounds < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "max_rounds 不能为负数")
	}
	if cfg.MaxRounds == 0 {
		cfg.MaxRounds = mode.GetDefaults().GetMaxRounds()
	}
	if cfg.MaxWallSeconds < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "max_wall_seconds 不能为负数")
	}
	if cfg.MaxWallSeconds == 0 {
		cfg.MaxWallSeconds = mode.GetDefaults().GetMaxWallSeconds()
	}
	if cfg.MaxCostUsd < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "max_cost_usd 不能为负数")
	}
	if cfg.MaxCostUsd == 0 {
		cfg.MaxCostUsd = mode.GetDefaults().GetMaxCostUsd()
	}

	seenIDs := make(map[string]bool, len(cfg.Participants))
	roleCounts := make(map[string]int, len(mode.Roles))

	for i, p := range cfg.Participants {
		if p == nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "参与者 #%d 不能为空", i+1)
		}
		// Server-owned binding fields must never be accepted from clients at creation time.
		p.Session = ""
		p.LastSeenRev = 0
		p.SeenEntryIds = nil
		p.Agent = strings.TrimSpace(p.Agent)
		if p.Agent == "" {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "参与者 #%d 缺少智能体", i+1)
		}
		if p.Agent == "discussion" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "讨论室不能嵌套另一个讨论室作为参与者")
		}
		if p.NodeId != "" && p.NodeId != localNodeID {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "当前版本仅支持与讨论室同节点的参与者（收到节点 %q）", p.NodeId)
		}
		agentTitle, err := resolveAgentTitle(p.Agent)
		if err != nil {
			return nil, err
		}

		p.Id = strings.TrimSpace(p.Id)
		if p.Id == "" {
			p.Id = fmt.Sprintf("p%d", i+1)
		}
		if seenIDs[p.Id] {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "参与者 ID %q 重复", p.Id)
		}
		seenIDs[p.Id] = true

		p.Role = strings.TrimSpace(p.Role)
		if p.Role != "" {
			roleSpec, ok := ModeRole(mode, p.Role)
			if !ok {
				return nil, connect.Errorf(connect.CodeInvalidArgument, "模式 %s 不支持角色 %q", mode.Id, p.Role)
			}
			roleCounts[roleSpec.Id]++
		}

		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			p.Name = cmp.Or(agentTitle, p.Agent)
		}
	}

	usedNames := make(map[string]bool, len(cfg.Participants))
	for _, p := range cfg.Participants {
		usedNames[p.Name] = true
	}
	seenNames := make(map[string]bool, len(cfg.Participants))
	for _, p := range cfg.Participants {
		if !seenNames[p.Name] {
			seenNames[p.Name] = true
			continue
		}
		base := p.Name
		for n := 2; ; n++ {
			cand := fmt.Sprintf("%s #%d", base, n)
			if !usedNames[cand] {
				p.Name = cand
				usedNames[cand] = true
				seenNames[cand] = true
				break
			}
		}
	}

	for _, p := range cfg.Participants {
		if p.Role != "" {
			continue
		}
		assigned := pickDefaultRole(mode.Roles, roleCounts)
		p.Role = assigned
		roleCounts[assigned]++
	}

	for _, r := range mode.Roles {
		cnt := roleCounts[r.Id]
		label := r.Label
		if label == "" {
			label = r.Id
		}
		if cnt < int(r.MinCount) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "模式 %s 的「%s」角色至少需要 %d 名参与者（当前 %d 名）", mode.Title, label, r.MinCount, cnt)
		}
		if r.MaxCount > 0 && cnt > int(r.MaxCount) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "模式 %s 的「%s」角色最多允许 %d 名参与者（当前 %d 名）", mode.Title, label, r.MaxCount, cnt)
		}
	}

	cfg.ChairParticipantId = strings.TrimSpace(cfg.ChairParticipantId)
	if cfg.ChairParticipantId != "" {
		if !seenIDs[cfg.ChairParticipantId] {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "指定的主席参与者 %q 不存在", cfg.ChairParticipantId)
		}
	} else {
		for _, p := range cfg.Participants {
			if r, ok := ModeRole(mode, p.Role); ok && r.IsChair {
				cfg.ChairParticipantId = p.Id
				break
			}
		}
		if cfg.ChairParticipantId == "" {
			cfg.ChairParticipantId = cfg.Participants[0].Id
		}
	}

	return cfg, nil
}

func pickDefaultRole(roles []*nodev1.DiscussionRole, counts map[string]int) string {
	for _, r := range roles {
		if counts[r.Id] < int(r.MinCount) {
			return r.Id
		}
	}
	for _, r := range roles {
		if r.MaxCount == 0 || counts[r.Id] < int(r.MaxCount) {
			return r.Id
		}
	}
	return roles[0].Id
}

// RoomDir returns the workspace-relative directory of a room created at t.
func RoomDir(id string, t time.Time) string {
	return path.Join(".trizano", "discussions", t.Format("2006-01-02")+"-"+id)
}

// RoleWriteScope expands {room} in a read-only role's write globs. Roles with
// can_edit already write anywhere and get nil.
func RoleWriteScope(role *nodev1.DiscussionRole, roomDir string) []string {
	if role.GetCanEdit() || len(role.GetWrite()) == 0 {
		return nil
	}
	out := make([]string, len(role.GetWrite()))
	for i, g := range role.GetWrite() {
		out[i] = strings.ReplaceAll(g, "{room}", roomDir)
	}
	return out
}
