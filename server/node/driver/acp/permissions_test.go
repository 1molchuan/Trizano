package acp

import (
	"encoding/json"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

func TestAgyTwoTierAllowAndSessionAutoApprove(t *testing.T) {
	w := &captureWriter{}
	c := newConn(w, nil, driver.Spec{})
	c.agentID = "antigravity"
	c.sessionID = "s-agy"

	// 1. Real agy 1.5.x permission payload: only allow_once + reject_once.
	req1 := `{"jsonrpc":"2.0","id":"1","method":"session/request_permission","params":{"sessionId":"s-agy","toolCall":{"toolCallId":"c1","name":"run_command","kind":"execute","title":"git status","rawInput":{"CommandLine":"git status"}},"options":[{"optionId":"allow","name":"Allow","kind":"allow_once"},{"optionId":"deny","name":"Deny","kind":"reject_once"}]}}`
	if err := c.peer.Dispatch([]byte(req1), c); err != nil {
		t.Fatal(err)
	}
	<-c.events // tool upsert
	it1 := (<-c.events).(driver.Upsert).Item
	p1 := it1.GetPrompt()
	if len(p1.Options) != 3 {
		t.Fatalf("got %d options %v, want 3 (allow once, allow session class, deny)", len(p1.Options), p1.Options)
	}
	if p1.Options[0].Id != "allow" || p1.Options[0].Label != "仅允许本次" || p1.Options[0].Kind != nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE {
		t.Fatalf("option 0 = %v", p1.Options[0])
	}
	if !strings.HasPrefix(p1.Options[1].Id, sessionAllowPrefix) || p1.Options[1].Kind != nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS || !strings.Contains(p1.Options[1].Label, "git status") {
		t.Fatalf("option 1 = %v", p1.Options[1])
	}
	if p1.Options[2].Id != "deny" || p1.Options[2].Label != "拒绝" || p1.Options[2].Kind != nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY {
		t.Fatalf("option 2 = %v", p1.Options[2])
	}

	// Answering with allow_once approves once without remembering the class.
	if err := c.Answer(it1, "allow", ""); err != nil {
		t.Fatal(err)
	}
	if len(w.lines) != 1 || w.lines[0]["result"].(map[string]any)["outcome"].(map[string]any)["optionId"] != "allow" {
		t.Fatalf("reply 1 = %v", w.lines)
	}

	// 2. Next `git status -s` still prompts because only allow_once was picked.
	req2 := `{"jsonrpc":"2.0","id":"2","method":"session/request_permission","params":{"sessionId":"s-agy","toolCall":{"toolCallId":"c2","name":"run_command","kind":"execute","title":"git status -s","rawInput":{"CommandLine":"git status -s"}},"options":[{"optionId":"allow","name":"Allow","kind":"allow_once"},{"optionId":"deny","name":"Deny","kind":"reject_once"}]}}`
	if err := c.peer.Dispatch([]byte(req2), c); err != nil {
		t.Fatal(err)
	}
	<-c.events // tool upsert
	it2 := (<-c.events).(driver.Upsert).Item
	// Choose the session-class allow option.
	if err := c.Answer(it2, it2.GetPrompt().Options[1].Id, ""); err != nil {
		t.Fatal(err)
	}
	if len(w.lines) != 2 || w.lines[1]["result"].(map[string]any)["outcome"].(map[string]any)["optionId"] != "allow" {
		t.Fatalf("reply 2 = %v", w.lines)
	}

	// 3. Subsequent `git status --short` auto-approves immediately without emitting a prompt!
	req3 := `{"jsonrpc":"2.0","id":"3","method":"session/request_permission","params":{"sessionId":"s-agy","toolCall":{"toolCallId":"c3","name":"run_command","kind":"execute","title":"git status --short","rawInput":{"CommandLine":"git status --short"}},"options":[{"optionId":"allow","name":"Allow","kind":"allow_once"},{"optionId":"deny","name":"Deny","kind":"reject_once"}]}}`
	if err := c.peer.Dispatch([]byte(req3), c); err != nil {
		t.Fatal(err)
	}
	<-c.events // tool upsert only
	select {
	case ev := <-c.events:
		t.Fatalf("expected auto-approve with no prompt, got %#v", ev)
	default:
	}
	if len(w.lines) != 3 || w.lines[2]["id"] != "3" || w.lines[2]["result"].(map[string]any)["outcome"].(map[string]any)["optionId"] != "allow" {
		t.Fatalf("auto-approve reply 3 = %v", w.lines)
	}

	// 4. Same command with BypassSandbox=true MUST still prompt (separate sandbox tier).
	req4 := `{"jsonrpc":"2.0","id":"4","method":"session/request_permission","params":{"sessionId":"s-agy","toolCall":{"toolCallId":"c4","name":"run_command","kind":"execute","title":"git status","rawInput":{"CommandLine":"git status","BypassSandbox":true}},"options":[{"optionId":"allow","name":"Allow","kind":"allow_once"},{"optionId":"deny","name":"Deny","kind":"reject_once"}]}}`
	if err := c.peer.Dispatch([]byte(req4), c); err != nil {
		t.Fatal(err)
	}
	<-c.events // tool upsert
	it4 := (<-c.events).(driver.Upsert).Item
	if p4 := it4.GetPrompt(); p4 == nil || len(p4.Options) != 3 || !strings.Contains(p4.Options[1].Label, "无沙箱") {
		t.Fatalf("expected unsandboxed prompt, got %v", it4)
	}

	// 5. Different subcommand `git diff` MUST still prompt.
	req5 := `{"jsonrpc":"2.0","id":"5","method":"session/request_permission","params":{"sessionId":"s-agy","toolCall":{"toolCallId":"c5","name":"run_command","kind":"execute","title":"git diff","rawInput":{"CommandLine":"git diff"}},"options":[{"optionId":"allow","name":"Allow","kind":"allow_once"},{"optionId":"deny","name":"Deny","kind":"reject_once"}]}}`
	if err := c.peer.Dispatch([]byte(req5), c); err != nil {
		t.Fatal(err)
	}
	<-c.events // tool upsert
	it5 := (<-c.events).(driver.Upsert).Item
	if p5 := it5.GetPrompt(); p5 == nil || !strings.Contains(p5.Options[1].Label, "git diff") {
		t.Fatalf("expected git diff prompt, got %v", it5)
	}
}

func TestSessionRuleSafetyGuards(t *testing.T) {
	shell := func(cmd string, bypass bool) sessionAllowRule {
		raw, _ := json.Marshal(map[string]any{"CommandLine": cmd, "BypassSandbox": bypass})
		call := &nodev1.ToolCall{
			Name:   "run_command",
			Kind:   nodev1.ToolKind_TOOL_KIND_SHELL,
			Title:  cmd,
			Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: cmd}},
		}
		return sessionRuleFor(call, raw)
	}

	// Destructive / shell wrapper / mutating subcommands never synthesize a session rule.
	for _, cmd := range []string{
		"rm -rf /tmp/foo",
		"sudo git status",
		"bash -c 'echo hi'",
		"sh -c 'ls'",
		"git push origin main",
		"git reset --hard HEAD",
		"ls && rm -f a.txt",
		"kubectl delete pod foo",
	} {
		if r := shell(cmd, false); r.Key != "" {
			t.Errorf("cmd %q unexpectedly got session rule %+v", cmd, r)
		}
	}

	// Inline interpreter eval and network tools only match exact command, never broad prefix.
	for _, cmd := range []string{
		`python3 -c "print(1)"`,
		`node -e "console.log(1)"`,
		`curl -I https://example.com`,
		`ssh vps-89 uptime`,
		`echo a && echo b`,
		`CGO_ENABLED=0 go test ./...`,
	} {
		r := shell(cmd, false)
		if !strings.HasPrefix(r.Key, "shell:exact:sandbox:") {
			t.Errorf("cmd %q got key %q, want shell:exact:sandbox:*", cmd, r.Key)
		}
	}

	// Concrete script invocation generalizes by interpreter + script path.
	if r := shell("python3 scripts/check.py --fast", false); r.Key != "shell:prefix:sandbox:python3 scripts/check.py" {
		t.Errorf("python script rule = %+v", r)
	}

	// Multi-subcommand CLI with full path generalizes by binary + subcommand.
	if r := shell("/root/.1molchuan/bin/abc/molchuan-node delegate start --agent claude", true); r.Key != "shell:prefix:unsandboxed:/root/.1molchuan/bin/abc/molchuan-node delegate" || !strings.Contains(r.Label, "molchuan-node delegate") {
		t.Errorf("molchuan-node rule = %+v", r)
	}

	// Non-shell edit/read tools map to category rules.
	editRule := sessionRuleFor(&nodev1.ToolCall{Name: "write_file", Kind: nodev1.ToolKind_TOOL_KIND_EDIT}, nil)
	if editRule.Key != "tool:edit" || editRule.Label != "本会话内允许编辑文件" {
		t.Errorf("edit rule = %+v", editRule)
	}
}

func TestNativeAllowAlwaysAndSecurityWarning(t *testing.T) {
	w := &captureWriter{}
	c := newConn(w, nil, driver.Spec{})
	c.sessionID = "s-native"

	// Agent already offers allow_always + agy.security.warning metadata:
	// must NOT add a duplicate synthetic option, must preserve custom label, and must surface warning.
	line := `{"jsonrpc":"2.0","id":9,"method":"session/request_permission","params":{"sessionId":"s-native","toolCall":{"toolCallId":"tc9","kind":"execute","title":"go test ./...","rawInput":{"command":"go test ./..."}},"options":[{"optionId":"once","name":"Allow once","kind":"allow_once"},{"optionId":"always","name":"Always allow 'go test'","kind":"allow_always","_meta":{"agy.security.warning":{"title":"Risk","message":"Allows any go test invocation"}}},{"optionId":"reject","name":"Reject","kind":"reject_once"}]}}`
	if err := c.peer.Dispatch([]byte(line), c); err != nil {
		t.Fatal(err)
	}
	<-c.events // tool upsert
	p := (<-c.events).(driver.Upsert).Item.GetPrompt()
	if len(p.Options) != 3 {
		t.Fatalf("got %d options %v, want 3 (no synthetic duplicate)", len(p.Options), p.Options)
	}
	if p.Options[0].Label != "仅允许本次" || p.Options[1].Label != "Always allow 'go test'" || p.Options[2].Label != "拒绝" {
		t.Fatalf("option labels = %v", p.Options)
	}
	if !strings.Contains(p.Body, "安全提示") || !strings.Contains(p.Body, "Allows any go test invocation") {
		t.Fatalf("expected security warning in prompt body, got %q", p.Body)
	}
}
