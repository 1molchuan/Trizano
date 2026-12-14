package codex

import (
	"cmp"
	"encoding/json"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

// Option ids, as A.4 names them.
const (
	optEffort      = "reasoningEffort"
	optServiceTier = "serviceTier"
	// standardTier is the serviceTier choice that asks for no tier.
	standardTier = "default"
)

// policy is what a mode lets Codex do without asking.
type policy struct {
	approval    any
	reviewer    string
	sandbox     string         // thread/start
	sandboxTurn map[string]any // turn/start, thread/settings/update
}

var policies = map[string]policy{
	"read-only": {"untrusted", "user", "read-only", map[string]any{"type": "readOnly"}},
	"default":   {"on-request", "user", "workspace-write", map[string]any{"type": "workspaceWrite"}},
	"auto":      {"on-request", "auto_review", "workspace-write", map[string]any{"type": "workspaceWrite"}},
	// "never" would also reject browser and app access prompts before the
	// client sees them (t3code).
	"full-access": {
		map[string]any{"granular": map[string]bool{
			"mcp_elicitations":    true,
			"request_permissions": false,
			"rules":               false,
			"sandbox_approval":    false,
			"skill_approval":      false,
		}},
		"user", "danger-full-access", map[string]any{"type": "dangerFullAccess"},
	},
}

var modes = []*nodev1.AgentMode{
	{Id: "read-only", Title: "逐项询问（只读沙箱）", Description: "只读沙箱，其它操作前询问", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
	{Id: "default", Title: "工作区内自动", Description: "在工作区沙箱内执行，越界时询问", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
	{Id: "auto", Title: "自动审批", Description: "越界操作交给 Codex 的审核员判断", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
	{Id: "full-access", Title: "完全放行", Description: "无沙箱，不再询问", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
}

func policyOf(mode string) policy {
	if p, ok := policies[mode]; ok {
		return p
	}
	return policies["default"]
}

// modeOf is the mode whose policy Codex reports, or "" for none of ours.
func modeOf(sandbox, reviewer string) string {
	switch {
	case sandbox == "readOnly":
		return "read-only"
	case sandbox == "dangerFullAccess":
		return "full-access"
	case sandbox == "workspaceWrite" && (reviewer == "auto_review" || reviewer == "guardian_subagent"):
		return "auto"
	case sandbox == "workspaceWrite":
		return "default"
	}
	return ""
}

func threadParams(spec driver.Spec) threadStartParams {
	s := spec.Settings
	pol := policyOf(s.Mode)
	p := threadStartParams{
		ThreadID:          spec.Resume,
		Cwd:               spec.Cwd,
		Model:             s.Model,
		ApprovalPolicy:    pol.approval,
		ApprovalsReviewer: pol.reviewer,
		Sandbox:           pol.sandbox,
		ServiceTier:       fastTier(s),
		ExcludeTurns:      spec.Resume != "",
	}
	if spec.Pool != "" {
		if envSet := threadEnvSet(spec); len(envSet) > 0 {
			p.Config = map[string]any{
				"shell_environment_policy": map[string]any{
					"set": envSet,
				},
			}
		}
	}
	return p
}

// threadEnvSet builds per-conversation environment overrides for pooled
// threads: SessionEnv plus the shared Trizano control variables.
func threadEnvSet(spec driver.Spec) map[string]string {
	set := make(map[string]string, len(spec.SessionEnv)+3)
	for _, key := range []string{"TRIZANO_CLI", "TRIZANO_SOCKET", "TRIZANO_NODE"} {
		if v := envValue(spec.Env, key); v != "" {
			set[key] = v
		}
	}
	for _, kv := range spec.SessionEnv {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			set[k] = v
		}
	}
	return set
}

// turnParams carries all of s, as Codex keeps a turn's overrides for the
// turns after it. threadModel stands in when s names no model.
func turnParams(threadID string, input []userInput, s driver.Settings, threadModel, summary string) turnStartParams {
	pol := policyOf(s.Mode)
	p := turnStartParams{
		ThreadID:          threadID,
		Input:             input,
		Model:             s.Model,
		Effort:            s.Options[optEffort],
		Summary:           summary,
		ServiceTier:       fastTier(s),
		ApprovalPolicy:    pol.approval,
		ApprovalsReviewer: pol.reviewer,
		SandboxPolicy:     pol.sandboxTurn,
		CollaborationMode: collaboration(s, threadModel),
	}
	if s.Options[optServiceTier] == standardTier {
		p.ServiceTierForTurn = standardTier
	}
	return p
}

func settingsParams(threadID string, s driver.Settings, threadModel string) threadSettingsUpdateParams {
	pol := policyOf(s.Mode)
	p := threadSettingsUpdateParams{
		ThreadID:          threadID,
		Model:             s.Model,
		Effort:            s.Options[optEffort],
		ApprovalPolicy:    pol.approval,
		ApprovalsReviewer: pol.reviewer,
		SandboxPolicy:     pol.sandboxTurn,
		CollaborationMode: collaboration(s, threadModel),
	}
	if rawTier, set := s.Options[optServiceTier]; set {
		if rawTier == standardTier {
			p.ServiceTier = json.RawMessage("null")
		} else if rawTier != "" {
			p.ServiceTier = canonicalTier(rawTier)
		}
	}
	return p
}

func collaboration(s driver.Settings, threadModel string) *collaborationMode {
	mode := "default"
	if s.Plan {
		mode = "plan"
	}
	return &collaborationMode{
		Mode:     mode,
		Settings: collaborationModeSettings{Model: cmp.Or(s.Model, threadModel), ReasoningEffort: s.Options[optEffort]},
	}
}

// Codex uses "priority" on the wire for the legacy "fast" selection.
func canonicalTier(tier string) string {
	if tier == "fast" {
		return "priority"
	}
	return tier
}

// fastTier is the service tier s asks for, or "" for the standard one.
func fastTier(s driver.Settings) string {
	if tier := s.Options[optServiceTier]; tier != standardTier {
		return canonicalTier(tier)
	}
	return ""
}
