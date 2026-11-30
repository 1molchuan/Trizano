package session

import (
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

func TestResolveDelegationMode(t *testing.T) {
	codex := &nodev1.Agent{
		Id:          "codex",
		DefaultMode: "on-request",
		Modes: []*nodev1.AgentMode{
			{Id: "read-only"},
			{Id: "workspace-write"},
			{Id: "danger-full-access"},
		},
	}
	claude := &nodev1.Agent{
		Id:          "claude",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default"},
			{Id: "acceptEdits"},
			{Id: "bypassPermissions"},
		},
	}

	// Same agent inherits parent mode directly.
	if got := ResolveDelegationMode(claude, "", "", "claude", "acceptEdits"); got != "acceptEdits" {
		t.Fatalf("same agent = %q, want acceptEdits", got)
	}
	// Cross-agent maps posture: claude bypassPermissions -> codex danger-full-access.
	if got := ResolveDelegationMode(codex, "", "", "claude", "bypassPermissions"); got != "danger-full-access" {
		t.Fatalf("cross agent full-auto = %q, want danger-full-access", got)
	}
	// Cross-agent maps posture: codex workspace-write -> claude acceptEdits.
	if got := ResolveDelegationMode(claude, "", "", "codex", "workspace-write"); got != "acceptEdits" {
		t.Fatalf("cross agent auto-edit = %q, want acceptEdits", got)
	}
	// Settings default overrides parent mapping.
	if got := ResolveDelegationMode(codex, "", "read-only", "claude", "bypassPermissions"); got != "read-only" {
		t.Fatalf("settings default = %q, want read-only", got)
	}
	// Explicit flag beats everything.
	if got := ResolveDelegationMode(codex, "workspace-write", "read-only", "claude", "bypassPermissions"); got != "workspace-write" {
		t.Fatalf("explicit = %q, want workspace-write", got)
	}
	// Safety regression: Claude dontAsk (deny-unapproved) must map to cautious, NOT full-auto.
	if got := ResolveDelegationMode(codex, "", "", "claude", "dontAsk"); got != "read-only" {
		t.Fatalf("dontAsk = %q, want read-only", got)
	}
	// Codex full-access maps to Claude bypassPermissions.
	if got := ResolveDelegationMode(claude, "", "", "codex", "full-access"); got != "bypassPermissions" {
		t.Fatalf("full-access = %q, want bypassPermissions", got)
	}

	// Antigravity/Codex auto maps to Claude auto (NOT downgraded to acceptEdits).
	claudeWithAuto := &nodev1.Agent{
		Id:          "claude",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "acceptEdits", Level: nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "dontAsk", Level: nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		},
	}
	if got := ResolveDelegationMode(claudeWithAuto, "", "", "antigravity", "auto"); got != "auto" {
		t.Fatalf("antigravity auto -> claude = %q, want auto", got)
	}
	if got := ResolveDelegationMode(claudeWithAuto, "", "", "codex", "auto"); got != "auto" {
		t.Fatalf("codex auto -> claude = %q, want auto", got)
	}
	// Full-auto steps down to auto (before acceptEdits) when target lacks bypassPermissions (e.g. root Claude).
	if got := ResolveDelegationMode(claudeWithAuto, "", "", "codex", "full-access"); got != "auto" {
		t.Fatalf("codex full-access -> root claude = %q, want auto", got)
	}
	// Auto steps down to acceptEdits when target has no auto mode.
	if got := ResolveDelegationMode(claude, "", "", "antigravity", "auto"); got != "acceptEdits" {
		t.Fatalf("antigravity auto -> claude without auto = %q, want acceptEdits", got)
	}
	// Claude bypassPermissions maps to Antigravity dangerously-skip-permissions.
	agy := &nodev1.Agent{
		Id:          "antigravity",
		DefaultMode: "default",
		Modes: []*nodev1.AgentMode{
			{Id: "default", Level: nodev1.ModeLevel_MODE_LEVEL_ASK},
			{Id: "auto", Level: nodev1.ModeLevel_MODE_LEVEL_AUTO},
			{Id: "dangerously-skip-permissions", Level: nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},
		},
	}
	if got := ResolveDelegationMode(agy, "", "", "claude", "bypassPermissions"); got != "dangerously-skip-permissions" {
		t.Fatalf("claude bypassPermissions -> antigravity = %q, want dangerously-skip-permissions", got)
	}
}

func TestRewriteDelegationMentions(t *testing.T) {
	known := map[string]bool{"claude": true, "codex": true, "antigravity": true}

	// Normal markdown heading must NOT trigger rewrite.
	if got := RewriteDelegationMentions("# Heading\nfix bug", known); got != "# Heading\nfix bug" {
		t.Fatalf("markdown heading rewritten: %q", got)
	}

	// Full-width CJK hash without preceding space triggers rewrite.
	got := RewriteDelegationMentions("请让＃agy 排查前端问题，并让 [#Claude Code](molchuan-delegate://vps-89/claude?ws=workspaces/w1) 审查接口", known)
	if !strings.Contains(got, "agent=antigravity") {
		t.Fatalf("missing antigravity mention: %q", got)
	}
	if !strings.Contains(got, "agent=claude --node vps-89 --workspace workspaces/w1") {
		t.Fatalf("missing remote claude mention: %q", got)
	}
	if strings.Contains(got, "molchuan-delegate://") {
		t.Fatalf("raw chip URL should be stripped: %q", got)
	}

	// Cross-node #node/agent works even when target agent is not installed on the local node.
	remoteGot := RewriteDelegationMentions("让 #gpu-box/codex 跑一下基准测试", map[string]bool{"claude": true})
	if !strings.Contains(remoteGot, "agent=codex --node gpu-box") {
		t.Fatalf("remote plain mention missed: %q", remoteGot)
	}
}
