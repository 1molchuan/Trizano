package session

import (
	"maps"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestResolveDelegationMode(t *testing.T) {
	codexWithAuto := &nodev1.Agent{
		Id:          "codex",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "read-only", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "full-access", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}
	codexLegacy := &nodev1.Agent{
		Id:          "codex",
		DefaultMode: "on-request",
		Modes: []*nodev1.AgentMode{
			{Id: "read-only"},
			{Id: "workspace-write"},
			{Id: "danger-full-access"},
		},
	}
	claudeWithAuto := &nodev1.Agent{
		Id:          "claude",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "acceptEdits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "dontAsk", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
			{Id: "bypassPermissions", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}
	claudeWithoutAuto := &nodev1.Agent{
		Id:          "claude",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "acceptEdits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "dontAsk", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
			{Id: "bypassPermissions", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}
	agy := &nodev1.Agent{
		Id:          "antigravity",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "dangerously-skip-permissions", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}
	opencode := &nodev1.Agent{
		Id:          "opencode",
		DefaultMode: "build",
		Modes: []*nodev1.AgentMode{
			{Id: "build", Level: nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED},
			{Id: "plan", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		},
	}
	cautiousOrFullOnly := &nodev1.Agent{
		Id:          "custom",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "bypass", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}

	// Default delegation selects auto posture even when parent is same-agent cautious/default.
	if got := ResolveDelegationMode(claudeWithAuto, "", "", "claude", "default"); got != "auto" {
		t.Fatalf("claude default parent -> claude with auto = %q, want auto", got)
	}
	if got := ResolveDelegationMode(claudeWithAuto, "", "", "claude", "dontAsk"); got != "auto" {
		t.Fatalf("claude dontAsk parent -> claude with auto = %q, want auto", got)
	}
	// Never silently escalates to full-auto even when parent is full-auto.
	if got := ResolveDelegationMode(claudeWithAuto, "", "", "claude", "bypassPermissions"); got != "auto" {
		t.Fatalf("claude bypassPermissions parent -> claude with auto = %q, want auto", got)
	}
	if got := ResolveDelegationMode(codexWithAuto, "", "", "claude", "bypassPermissions"); got != "auto" {
		t.Fatalf("codex with auto = %q, want auto", got)
	}
	if got := ResolveDelegationMode(agy, "", "", "claude", "bypassPermissions"); got != "auto" {
		t.Fatalf("antigravity = %q, want auto", got)
	}

	// Smooth fallback PostureAuto -> PostureAutoEdit when target lacks auto mode.
	if got := ResolveDelegationMode(claudeWithoutAuto, "", "", "claude", "default"); got != "acceptEdits" {
		t.Fatalf("claude without auto = %q, want acceptEdits", got)
	}
	if got := ResolveDelegationMode(claudeWithoutAuto, "", "", "codex", "full-access"); got != "acceptEdits" {
		t.Fatalf("claude without auto (full-access parent) = %q, want acceptEdits", got)
	}
	if got := ResolveDelegationMode(codexLegacy, "", "", "claude", "bypassPermissions"); got != "workspace-write" {
		t.Fatalf("codex without auto = %q, want workspace-write", got)
	}

	// Smooth fallback to target.DefaultMode when neither auto nor auto-edit exists; never escalate to full-auto.
	if got := ResolveDelegationMode(opencode, "", "", "claude", "auto"); got != "build" {
		t.Fatalf("opencode fallback = %q, want build", got)
	}
	if got := ResolveDelegationMode(cautiousOrFullOnly, "", "", "claude", "bypassPermissions"); got != "default" {
		t.Fatalf("cautious/full only fallback = %q, want default", got)
	}

	// Settings default overrides default auto posture when allowed; invalid setting falls back to auto.
	if got := ResolveDelegationMode(codexWithAuto, "", "read-only", "claude", "bypassPermissions"); got != "read-only" {
		t.Fatalf("settings default = %q, want read-only", got)
	}
	if got := ResolveDelegationMode(claudeWithAuto, "", "bypassPermissions", "claude", "default"); got != "bypassPermissions" {
		t.Fatalf("settings default full-auto = %q, want bypassPermissions", got)
	}
	if got := ResolveDelegationMode(claudeWithAuto, "", "unsupported-mode", "claude", "default"); got != "auto" {
		t.Fatalf("invalid settings default = %q, want auto", got)
	}

	// Explicit --mode beats everything.
	if got := ResolveDelegationMode(codexWithAuto, "full-access", "read-only", "claude", "default"); got != "full-access" {
		t.Fatalf("explicit mode = %q, want full-access", got)
	}
	if got := ResolveDelegationMode(claudeWithAuto, "default", "acceptEdits", "claude", "auto"); got != "default" {
		t.Fatalf("explicit default mode = %q, want default", got)
	}
}

func TestResolveDelegationOptions(t *testing.T) {
	claude := &nodev1.Agent{
		Id:           "claude",
		DefaultModel: "opus",
		Models: []*nodev1.AgentModel{
			{
				Id: "opus",
				Options: []*nodev1.AgentOption{
					{
						Id:           "effort",
						Role:         nodev1.OptionRole_OPTION_ROLE_REASONING,
						DefaultValue: "high",
						Choices: []*nodev1.OptionChoice{
							{Id: "low"},
							{Id: "medium"},
							{Id: "high"},
						},
					},
					{
						Id:           "fast",
						Role:         nodev1.OptionRole_OPTION_ROLE_SPEED,
						DefaultValue: "false",
					},
				},
			},
			{
				Id: "haiku",
				Options: []*nodev1.AgentOption{
					{
						Id:           "thinking",
						Role:         nodev1.OptionRole_OPTION_ROLE_THINKING,
						DefaultValue: "true",
					},
				},
			},
		},
	}

	// Precedence: explicit > settings defaults > omitted (agent default).
	got := ResolveDelegationOptions(
		claude,
		"opus",
		map[string]string{"effort": "low"},
		map[string]string{"effort": "medium", "fast": "true"},
	)
	want := map[string]string{"effort": "low", "fast": "true"}
	if !maps.Equal(got, want) {
		t.Fatalf("explicit override = %v, want %v", got, want)
	}

	// Empty explicit and defaults returns nil so agent defaults apply.
	if got := ResolveDelegationOptions(claude, "opus", nil, nil); got != nil {
		t.Fatalf("empty options = %v, want nil", got)
	}

	// Model switch prunes inapplicable settings defaults.
	if got := ResolveDelegationOptions(
		claude,
		"haiku",
		nil,
		map[string]string{"effort": "medium", "fast": "false", "thinking": "false"},
	); !maps.Equal(got, map[string]string{"thinking": "false"}) {
		t.Fatalf("pruned settings defaults for haiku = %v, want map[thinking:false]", got)
	}

	// Explicit invalid options are preserved verbatim for validate() to reject.
	if got := ResolveDelegationOptions(
		claude,
		"haiku",
		map[string]string{"fast": "true", "unknown": "x"},
		map[string]string{"effort": "medium"},
	); !maps.Equal(got, map[string]string{"fast": "true", "unknown": "x"}) {
		t.Fatalf("explicit invalid options = %v, want map[fast:true unknown:x]", got)
	}
}

func TestRewriteDelegationMentions(t *testing.T) {
	known := map[string]bool{"claude": true, "codex": true, "antigravity": true}
	registered := map[string]bool{"claude": true, "codex": true, "antigravity": true, "opencode": true, "copilot": true}

	// Normal markdown heading must NOT trigger rewrite.
	if got := RewriteDelegationMentions("# Heading\nfix bug", known, registered, ""); got != "# Heading\nfix bug" {
		t.Fatalf("markdown heading rewritten: %q", got)
	}

	// Full-width CJK hash without preceding space triggers rewrite.
	got := RewriteDelegationMentions("请让＃agy 排查前端问题，并让 [#Claude Code](trizano-delegate://vps-89/claude?ws=workspaces/w1) 审查接口", known, registered, "")
	if !strings.Contains(got, "agent=antigravity") {
		t.Fatalf("missing antigravity mention: %q", got)
	}
	if !strings.Contains(got, "agent=claude --node vps-89 --workspace workspaces/w1") {
		t.Fatalf("missing remote claude mention: %q", got)
	}
	if strings.Contains(got, "trizano-delegate://") {
		t.Fatalf("raw chip URL should be stripped: %q", got)
	}

	// Cross-node #node/agent works even when target agent is not installed on the local node.
	remoteGot := RewriteDelegationMentions("让 #gpu-box/codex 跑一下基准测试", map[string]bool{"claude": true}, registered, "")
	if !strings.Contains(remoteGot, "agent=codex --node gpu-box") {
		t.Fatalf("remote plain mention missed: %q", remoteGot)
	}
}

func TestResolveDiscussionModeByAgent(t *testing.T) {
	claude := &nodev1.Agent{
		Id:           "claude",
		SupportsPlan: true,
		DefaultMode:  "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "acceptEdits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "dontAsk", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
			{Id: "bypassPermissions", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}
	codex := &nodev1.Agent{
		Id:           "codex",
		SupportsPlan: true,
		DefaultMode:  "default",
		Modes: []*nodev1.AgentMode{
			{Id: "read-only", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
		},
	}
	opencode := &nodev1.Agent{
		Id:          "opencode",
		DefaultMode: "build",
		Modes: []*nodev1.AgentMode{
			{Id: "build", Level: nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED},
			{Id: "plan", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		},
	}
	antigravity := &nodev1.Agent{
		Id:          "antigravity",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "accept-edits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "plan", Level: nodev1.ModeLevel_MODE_LEVEL_UNSPECIFIED},
		},
	}
	grok := &nodev1.Agent{
		Id:          "grok",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "plan", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
			{Id: "yolo", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}

	for _, tc := range []struct {
		name     string
		agent    *nodev1.Agent
		explicit string
		canEdit  bool
		wantMode string
		wantPlan bool
	}{
		{"claude readonly", claude, "", false, "default", false},
		{"codex readonly", codex, "", false, "read-only", false},
		{"opencode readonly", opencode, "", false, "plan", false},
		{"antigravity readonly", antigravity, "", false, "default", false},
		{"grok readonly", grok, "", false, "plan", false},
		{"grok canEdit", grok, "", true, "default", false},
		{"claude canEdit", claude, "", true, "auto", false},
		{"antigravity canEdit", antigravity, "", true, "auto", false},
		{"explicit overrides readonly", claude, "acceptEdits", false, "acceptEdits", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode, plan := ResolveDiscussionMode(tc.agent, tc.explicit, tc.canEdit)
			if mode != tc.wantMode || plan != tc.wantPlan {
				t.Fatalf("ResolveDiscussionMode = (%q, %v), want (%q, %v)", mode, plan, tc.wantMode, tc.wantPlan)
			}
		})
	}
}
