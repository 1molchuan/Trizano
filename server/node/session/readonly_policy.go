package session

import (
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/shellro"
	"github.com/1molchuan/trizano/server/node/session/discussion"
)

const (
	denyReasonPlan  = "当前为只读分析模式，无需执行计划，请直接输出分析结论。"
	denyReasonShell = "当前为只读模式，不允许执行写操作或未授权命令，请改用只读命令完成分析。"
	denyReasonEdit  = "当前为只读模式，不允许修改、创建或删除文件，请改用只读方式完成分析。"
)

type readOnlyAction int

const (
	readOnlyPassThrough readOnlyAction = iota
	readOnlyAllow
	readOnlyDeny
)

type readOnlyDecision struct {
	action   readOnlyAction
	optionID string
	reason   string
}

// evaluateReadOnlyPrompt decides how a read-only session handles an incoming
// pending prompt synchronously.
func evaluateReadOnlyPrompt(p *nodev1.Prompt, linkedTool *nodev1.ToolCall) readOnlyDecision {
	switch p.Kind {
	case nodev1.PromptKind_PROMPT_KIND_QUESTION:
		return readOnlyDecision{action: readOnlyPassThrough}
	case nodev1.PromptKind_PROMPT_KIND_PLAN:
		return denyDecision(p.Options, denyReasonPlan)
	case nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL:
		return evaluateReadOnlyToolPrompt(p.Options, linkedTool)
	default:
		return denyDecision(p.Options, denyReasonShell)
	}
}

func evaluateReadOnlyToolPrompt(options []*nodev1.PromptOption, tool *nodev1.ToolCall) readOnlyDecision {
	if tool == nil {
		return denyDecision(options, denyReasonShell)
	}
	switch tool.Kind {
	case nodev1.ToolKind_TOOL_KIND_READ,
		nodev1.ToolKind_TOOL_KIND_SEARCH,
		nodev1.ToolKind_TOOL_KIND_FETCH,
		nodev1.ToolKind_TOOL_KIND_TASK:
		return allowDecision(options)
	case nodev1.ToolKind_TOOL_KIND_SHELL:
		if shellro.IsReadOnly(extractShellCommand(tool)) {
			return allowDecision(options)
		}
		return denyDecision(options, denyReasonShell)
	case nodev1.ToolKind_TOOL_KIND_EDIT:
		return denyDecision(options, denyReasonEdit)
	case nodev1.ToolKind_TOOL_KIND_OTHER:
		if tool.Name == "ToolSearch" {
			return allowDecision(options)
		}
		return denyDecision(options, denyReasonShell)
	default:
		return denyDecision(options, denyReasonShell)
	}
}

func allowDecision(options []*nodev1.PromptOption) readOnlyDecision {
	if optID := selectAllowOnceOption(options); optID != "" {
		return readOnlyDecision{action: readOnlyAllow, optionID: optID}
	}
	return denyDecision(options, denyReasonShell)
}

func denyDecision(options []*nodev1.PromptOption, reason string) readOnlyDecision {
	if optID := selectDenyOption(options); optID != "" {
		return readOnlyDecision{action: readOnlyDeny, optionID: optID, reason: reason}
	}
	return readOnlyDecision{action: readOnlyPassThrough}
}

// selectAllowOnceOption strictly chooses ALLOW_ONCE (never ALLOW_ALWAYS).
func selectAllowOnceOption(options []*nodev1.PromptOption) string {
	for _, o := range options {
		if o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE {
			return o.Id
		}
	}
	return ""
}

// selectDenyOption chooses a non-aborting DENY option (preferring decline /
// deny / reject_once over Codex's cancel or reject_always).
func selectDenyOption(options []*nodev1.PromptOption) string {
	var firstNonAbort, firstDeny string
	for _, o := range options {
		if o.Kind != nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY {
			continue
		}
		if firstDeny == "" {
			firstDeny = o.Id
		}
		lower := strings.ToLower(strings.TrimSpace(o.Id))
		switch lower {
		case "decline", "deny", "reject_once", "reject-once":
			return o.Id
		}
		if firstNonAbort == "" && lower != "cancel" && !strings.Contains(lower, "always") && !strings.HasPrefix(lower, "{") {
			firstNonAbort = o.Id
		}
	}
	if firstNonAbort != "" {
		return firstNonAbort
	}
	return firstDeny
}

func deniedOp(p *nodev1.Prompt, tool *nodev1.ToolCall, reason string) discussion.DeniedOp {
	switch {
	case tool.GetKind() == nodev1.ToolKind_TOOL_KIND_SHELL:
		return discussion.DeniedOp{Tool: "shell", Target: extractShellCommand(tool), Reason: reason}
	case tool.GetKind() == nodev1.ToolKind_TOOL_KIND_EDIT && len(tool.GetFileChanges().GetChanges()) > 0:
		var paths []string
		for _, ch := range tool.GetFileChanges().GetChanges() {
			paths = append(paths, ch.Path)
		}
		return discussion.DeniedOp{Tool: "edit", Target: strings.Join(paths, " "), Reason: reason}
	case tool != nil:
		return discussion.DeniedOp{Tool: tool.Name, Target: tool.Title, Reason: reason}
	default:
		return discussion.DeniedOp{Tool: "prompt", Target: p.Title, Reason: reason}
	}
}

func extractShellCommand(tool *nodev1.ToolCall) string {
	if cmd := strings.TrimSpace(tool.GetShell().GetCommand()); cmd != "" {
		return cmd
	}
	if tool.Input != nil {
		m := tool.Input.AsMap()
		for _, key := range []string{"CommandLine", "command", "cmd"} {
			if s, ok := m[key].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return strings.TrimSpace(tool.Title)
}

// isWriteOrAutoMode reports whether modeID permits file edits or automatic
// approvals and must therefore be blocked on a read_only session.
func isWriteOrAutoMode(agent *nodev1.Agent, modeID string) bool {
	if agent != nil {
		if m := find(agent.Modes, modeID); m != nil {
			switch m.Level {
			case nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS,
				nodev1.ModeLevel_MODE_LEVEL_AUTO,
				nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS:
				return true
			case nodev1.ModeLevel_MODE_LEVEL_READ_ONLY,
				nodev1.ModeLevel_MODE_LEVEL_ASK:
				return false
			}
		}
	}
	switch ClassifyMode(modeID) {
	case PostureAutoEdit, PostureAuto, PostureFullAuto:
		return true
	default:
		return false
	}
}
