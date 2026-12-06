package pi

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/structpb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/driver/diff"
)

const (
	optionAllow = "allow"
	optionDeny  = "deny"
)

type toolInput struct {
	Command string `json:"command"`
	Path    string `json:"path"`
	Content string `json:"content"`
	Pattern string `json:"pattern"`
	Edits   []struct {
		OldText string `json:"oldText"`
		NewText string `json:"newText"`
	} `json:"edits"`
}

// toolItem normalizes a Pi tool invocation into a Trizano ToolCall item.
func toolItem(id, name string, raw json.RawMessage) (*nodev1.Item, error) {
	call := &nodev1.ToolCall{
		Name:   name,
		Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
		Input:  structInput(raw),
	}
	var in toolInput
	switch name {
	case "bash", "powershell", "read", "edit", "write", "grep", "find", "ls":
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, connect.Errorf(connect.CodeInternal, "pi %s args: %v", name, err)
			}
		}
	}
	switch name {
	case "bash", "powershell":
		call.Kind = nodev1.ToolKind_TOOL_KIND_SHELL
		call.Title = cmp.Or(in.Command, name)
		call.Detail = &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: in.Command}}
	case "read":
		call.Kind = nodev1.ToolKind_TOOL_KIND_READ
		call.Title = cmp.Or(in.Path, name)
	case "edit", "write":
		call.Kind = nodev1.ToolKind_TOOL_KIND_EDIT
		call.Title = cmp.Or(in.Path, name)
		call.Detail = &nodev1.ToolCall_FileChanges{FileChanges: fileChanges(name, in)}
	case "grep", "find", "ls":
		call.Kind = nodev1.ToolKind_TOOL_KIND_SEARCH
		call.Title = cmp.Or(strings.TrimSpace(in.Pattern+" "+in.Path), name)
	default:
		call.Kind = nodev1.ToolKind_TOOL_KIND_OTHER
		call.Title = name
	}
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Tool{Tool: call}}, nil
}

func fileChanges(name string, in toolInput) *nodev1.FileChangesDetail {
	change := &nodev1.FileChange{
		Path: in.Path,
		Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE,
	}
	switch name {
	case "write":
		change.Kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
		change.UnifiedDiff = diff.Unified(in.Path, "", in.Content)
	case "edit":
		var hunks []string
		for _, e := range in.Edits {
			hunks = append(hunks, diff.Unified(in.Path, e.OldText, e.NewText))
		}
		change.UnifiedDiff = strings.Join(hunks, "")
	}
	return &nodev1.FileChangesDetail{Changes: []*nodev1.FileChange{change}}
}

func structInput(raw json.RawMessage) *structpb.Struct {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	s, _ := structpb.NewStruct(m)
	return s
}

func resultText(blocks []contentBlock) string {
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func shellExitCode(raw json.RawMessage) (*int32, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var sc struct {
		ExitCode *int32 `json:"exit_code"`
	}
	if err := json.Unmarshal(raw, &sc); err != nil {
		return nil, connect.Errorf(connect.CodeInternal, "pi bash structuredContent: %v", err)
	}
	return sc.ExitCode, nil
}

func guardPrompt(reqID string, g guardPayload) (*nodev1.Item, error) {
	var body string
	switch g.ToolName {
	case "bash", "powershell":
		var in toolInput
		if len(g.Input) > 0 {
			if err := json.Unmarshal(g.Input, &in); err != nil {
				return nil, connect.Errorf(connect.CodeInternal, "pi guard input: %v", err)
			}
		}
		body = fmt.Sprintf("```sh\n%s\n```", in.Command)
	default:
		pretty, err := json.MarshalIndent(g.Input, "", "  ")
		if err != nil {
			return nil, connect.Errorf(connect.CodeInternal, "pi guard input: %v", err)
		}
		body = fmt.Sprintf("```json\n%s\n```", pretty)
	}
	return &nodev1.Item{
		Id: "ui-" + reqID,
		Body: &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
			Kind:     nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
			State:    nodev1.PromptState_PROMPT_STATE_PENDING,
			Title:    "允许使用 " + g.ToolName + "？",
			Body:     body,
			ToolItem: g.ToolCallID,
			Options: []*nodev1.PromptOption{
				{Id: optionAllow, Label: "仅允许本次", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
				{Id: optionDeny, Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
			},
		}},
	}, nil
}

func extensionPrompt(req *extensionUIRequest) *nodev1.Item {
	p := &nodev1.Prompt{
		Kind:  nodev1.PromptKind_PROMPT_KIND_QUESTION,
		State: nodev1.PromptState_PROMPT_STATE_PENDING,
	}
	switch req.Method {
	case "confirm":
		p.Title = cmp.Or(req.Title, "Pi 扩展请求确认")
		p.Body = req.Message
		p.Options = []*nodev1.PromptOption{
			{Id: optionAllow, Label: "确认", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			{Id: optionDeny, Label: "取消", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
		}
	case "select":
		p.Title = cmp.Or(req.Title, "Pi 扩展请求选择")
		q := &nodev1.PromptQuestion{Question: cmp.Or(req.Title, "请选择")}
		for _, opt := range req.Options {
			q.Choices = append(q.Choices, &nodev1.PromptChoice{Label: opt})
		}
		p.Questions = []*nodev1.PromptQuestion{q}
		p.Options = []*nodev1.PromptOption{
			{Id: optionAllow, Label: "提交", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			{Id: optionDeny, Label: "取消", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
		}
	case "input", "editor":
		p.Title = cmp.Or(req.Title, "Pi 扩展请求输入")
		p.Body = cmp.Or(req.Prefill, req.Placeholder)
		p.Questions = []*nodev1.PromptQuestion{{
			Question: cmp.Or(req.Title, req.Placeholder, "请输入"),
		}}
		p.Options = []*nodev1.PromptOption{
			{Id: optionAllow, Label: "提交", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			{Id: optionDeny, Label: "取消", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
		}
	}
	return &nodev1.Item{Id: "ui-" + req.ID, Body: &nodev1.Item_Prompt{Prompt: p}}
}

func noticeFromUI(req *extensionUIRequest) *nodev1.Item {
	level := nodev1.NoticeLevel_NOTICE_LEVEL_INFO
	switch req.NotifyType {
	case "warning":
		level = nodev1.NoticeLevel_NOTICE_LEVEL_WARNING
	case "error":
		level = nodev1.NoticeLevel_NOTICE_LEVEL_ERROR
	}
	return notice(level, req.Message)
}

func notice(level nodev1.NoticeLevel, text string) *nodev1.Item {
	return &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}
}

func textItem(id, kind, text string, streaming bool) *nodev1.Item {
	if kind == "thinking" {
		return &nodev1.Item{Id: id, Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: text, Streaming: streaming}}}
	}
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: text, Streaming: streaming}}}
}
