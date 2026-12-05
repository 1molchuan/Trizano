package session

import (
	"path"
	"path/filepath"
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

type readOnlyScope struct {
	wsDir string
	cwd   string
	globs []string
}

// evaluateReadOnlyPrompt decides how a read-only session handles an incoming
// pending prompt synchronously.
func evaluateReadOnlyPrompt(p *nodev1.Prompt, linkedTool *nodev1.ToolCall, scope readOnlyScope) readOnlyDecision {
	switch p.Kind {
	case nodev1.PromptKind_PROMPT_KIND_QUESTION:
		return readOnlyDecision{action: readOnlyPassThrough}
	case nodev1.PromptKind_PROMPT_KIND_PLAN:
		return denyDecision(p.Options, denyReasonPlan)
	case nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL:
		return evaluateReadOnlyToolPrompt(p.Options, linkedTool, scope)
	default:
		return denyDecision(p.Options, denyReasonShell)
	}
}

func evaluateReadOnlyToolPrompt(options []*nodev1.PromptOption, tool *nodev1.ToolCall, scope readOnlyScope) readOnlyDecision {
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
		if len(scope.globs) == 0 {
			return denyDecision(options, denyReasonEdit)
		}
		if editAllowedByScope(tool, scope) {
			return allowDecision(options)
		}
		return denyDecision(options, denyReasonWriteScope(scope.globs))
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

func denyReasonWriteScope(globs []string) string {
	return "当前角色受限写，只允许编辑：" + strings.Join(globs, ", ")
}

func editAllowedByScope(tool *nodev1.ToolCall, scope readOnlyScope) bool {
	paths := editTargetPaths(tool)
	if len(paths) == 0 {
		return false
	}
	for _, p := range paths {
		rel, ok := resolveWorkspaceRel(p, scope.wsDir, scope.cwd)
		if !ok || !matchesAnyGlob(scope.globs, rel) {
			return false
		}
	}
	return true
}

func editTargetPaths(tool *nodev1.ToolCall) []string {
	changes := tool.GetFileChanges().GetChanges()
	if len(changes) == 0 {
		return nil
	}
	paths := make([]string, 0, len(changes))
	for _, ch := range changes {
		// Codex renders renames as "old → new"; both endpoints must be checked.
		if oldP, newP, ok := strings.Cut(ch.Path, " → "); ok {
			paths = append(paths, oldP, newP)
		} else {
			paths = append(paths, ch.Path)
		}
	}
	return paths
}

func resolveWorkspaceRel(rawPath, wsDir, cwd string) (string, bool) {
	if rawPath == "" || wsDir == "" {
		return "", false
	}
	if cwd == "" {
		cwd = wsDir
	}
	p := filepath.FromSlash(rawPath)
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	rel, err := filepath.Rel(filepath.Clean(wsDir), filepath.Clean(p))
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
		return "", false
	}
	return rel, true
}

func matchesAnyGlob(globs []string, rel string) bool {
	for _, g := range globs {
		if matchWriteGlob(g, rel) {
			return true
		}
	}
	return false
}

func matchWriteGlob(pattern, rel string) bool {
	pattern = path.Clean(pattern)
	if pattern == "" || pattern == "." || pattern == ".." || strings.HasPrefix(pattern, "../") || strings.HasPrefix(pattern, "/") {
		return false
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(rel, "/"))
}

func matchSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			if len(pat) == 1 {
				return len(segs) > 0
			}
			rest := pat[1:]
			for i := 0; i <= len(segs); i++ {
				if matchSegments(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], segs[0])
		if err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

func deniedOp(p *nodev1.Prompt, tool *nodev1.ToolCall, reason string) discussion.DeniedOp {
	op := discussion.DeniedOp{Reason: reason}
	if p.Kind == nodev1.PromptKind_PROMPT_KIND_PLAN {
		op.Tool = "plan"
		op.Target = strings.TrimSpace(p.Title)
		return op
	}
	if tool == nil {
		op.Tool = "tool"
		op.Target = strings.TrimSpace(p.Title)
		return op
	}
	switch tool.Kind {
	case nodev1.ToolKind_TOOL_KIND_SHELL:
		op.Tool = "shell"
		op.Target = extractShellCommand(tool)
	case nodev1.ToolKind_TOOL_KIND_EDIT:
		op.Tool = "edit"
		if paths := editTargetPaths(tool); len(paths) > 0 {
			op.Target = strings.Join(paths, " ")
		} else {
			op.Target = strings.TrimSpace(tool.Title)
		}
	default:
		op.Tool = firstNonEmpty(tool.Name, "tool")
		op.Target = strings.TrimSpace(tool.Title)
	}
	return op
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
