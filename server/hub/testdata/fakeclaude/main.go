// Command fakeclaude imitates the claude CLI's stream-json protocol for the
// end-to-end test. It echoes each message; a message containing "run" also
// asks to run a Bash command and waits for the permission answer, "ask"
// asks questions, and one starting with "plan:" proposes a plan.
//
// With $FAKECLAUDE_LOG set it appends its arguments and then every control
// request it receives to that file, one JSON object per line.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

var out = json.NewEncoder(os.Stdout)

func emit(v any) { out.Encode(v) }

// state is what the session runs with, as the real CLI would report it.
var state struct {
	session, model, mode string
	fast, bypass         bool
}

func main() {
	if !slices.Contains(os.Args, "--output-format") {
		interactive()
		return
	}
	logLine(map[string]any{"argv": os.Args[1:]})
	state.session = firstNonEmpty(flag("--session-id"), flag("--resume"), "fake-session")
	state.model = firstNonEmpty(flag("--model"), "default")
	state.mode = firstNonEmpty(flag("--permission-mode"), "default")
	state.fast = flag("--fast-mode") == "on"
	state.bypass = slices.Contains(os.Args, "--allow-dangerously-skip-permissions")

	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	turn := 0
	for in.Scan() {
		var msg map[string]any
		json.Unmarshal(in.Bytes(), &msg)
		switch msg["type"] {
		case "control_request":
			control(msg)
		case "user":
			turn++
			text := msg["message"].(map[string]any)["content"].(string)
			reply(in, turn, text)
		}
	}
}

// flag is the value after name on the command line.
func flag(name string) string {
	if i := slices.Index(os.Args, name); i >= 0 && i+1 < len(os.Args) {
		return os.Args[i+1]
	}
	return ""
}

func logLine(v any) {
	path := os.Getenv("FAKECLAUDE_LOG")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(v)
}

// control answers a control request the way the real CLI does.
func control(msg map[string]any) {
	logLine(msg)
	req := msg["request"].(map[string]any)
	respond := func(response map[string]any) {
		response["request_id"] = msg["request_id"]
		emit(map[string]any{"type": "control_response", "response": response})
	}
	success := func(payload any) { respond(map[string]any{"subtype": "success", "response": payload}) }
	switch req["subtype"] {
	case "initialize":
		// Claude Code 2.1.321 asks its UI to render before it answers.
		emit(map[string]any{"type": "system", "subtype": "ui_invalidate", "event": "ui.render", "session_id": state.session})
		init := map[string]any{"models": models, "current_permission_mode": state.mode, "fast_mode_state": onOff(state.fast)}
		if !state.fast {
			init["fast_mode_disabled_reason"] = "sdk_opt_in_required"
		}
		success(init)
	case "get_settings":
		success(map[string]any{
			"applied":   map[string]any{"model": "claude-opus-5-5", "effort": "high"},
			"effective": map[string]any{"effortLevel": "high"},
		})
	case "set_model":
		state.model = req["model"].(string)
		success(map[string]any{"model": resolve(state.model)})
	case "apply_flag_settings":
		if fast, ok := req["settings"].(map[string]any)["fastMode"].(bool); ok {
			state.fast = fast
		}
		success(nil)
	case "set_permission_mode":
		mode := req["mode"].(string)
		if mode == "bypassPermissions" && !state.bypass {
			respond(map[string]any{
				"subtype": "error", "error_code": "bypass_not_launched",
				"error": "Cannot set permission mode to bypassPermissions because the session was not launched with --dangerously-skip-permissions",
			})
			return
		}
		state.mode = mode
		success(map[string]any{"mode": mode})
		status()
	case "get_context_usage":
		success(map[string]any{"totalTokens": 1200, "maxTokens": 200000})
	case "interrupt":
		success(map[string]any{"still_queued": []any{}})
		emit(map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true, "errors": []string{"interrupted"}})
	default:
		success(map[string]any{})
	}
}

func status() {
	emit(map[string]any{"type": "system", "subtype": "status", "status": nil, "permissionMode": state.mode, "session_id": state.session})
}

var efforts = []string{"low", "medium", "high", "xhigh", "max"}

var models = []map[string]any{
	{
		"value": "default", "resolvedModel": "claude-opus-5-5", "displayName": "Default (recommended)",
		"description": "Use the default model (currently Opus 5.5)", "supportsEffort": true,
		"supportedEffortLevels": efforts, "supportsFastMode": true, "supportsAutoMode": true,
	},
	{
		"value": "claude-opus-5-5[1m]", "resolvedModel": "claude-opus-5-5", "displayName": "Opus 5.5",
		"description": "Opus 5.5 with 1M context", "supportsEffort": true,
		"supportedEffortLevels": efforts, "supportsFastMode": true, "supportsAutoMode": true,
	},
	{
		"value": "claude-haiku-4-5-20251001", "resolvedModel": "claude-haiku-4-5-20251001", "displayName": "Haiku 4.5",
		"description": "Fast and light", "supportsThinkingOff": true,
	},
}

// resolve is the concrete model an id stands for.
func resolve(model string) string {
	if model == "default" {
		return "claude-opus-5-5"
	}
	return strings.TrimSuffix(model, "[1m]")
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// interactive stands in for the CLI's own interface: it greets and echoes
// each line typed until exit.
func interactive() {
	fmt.Println("fake claude interactive")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		if in.Text() == "/exit" {
			return
		}
		fmt.Println("you said: " + strings.ToUpper(in.Text()))
	}
}

// run tells this process's ids apart from an earlier one's, as the real
// CLI's are unique across runs of a resumed session.
var run = time.Now().UnixNano()

func reply(in *bufio.Scanner, turn int, text string) {
	msgID := fmt.Sprintf("msg_%d_%d", run, turn)
	emit(map[string]any{
		"type": "system", "subtype": "init", "session_id": state.session, "model": resolve(state.model),
		"permissionMode": state.mode, "fast_mode_state": onOff(state.fast),
	})
	stream := func(ev map[string]any) {
		emit(map[string]any{"type": "stream_event", "parent_tool_use_id": nil, "event": ev})
	}
	stream(map[string]any{"type": "message_start", "message": map[string]any{"id": msgID}})
	stream(map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
	stream(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "echo: "}})
	stream(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text}})
	assistant(msgID, map[string]any{"type": "text", "text": "echo: " + text})

	if plan, ok := strings.CutPrefix(text, "plan:"); ok {
		proposePlan(in, msgID, turn, strings.TrimSpace(plan))
	}
	if strings.Contains(text, "run") {
		toolID := fmt.Sprintf("toolu_%d_%d", run, turn)
		input := map[string]any{"command": "echo hi"}
		assistant(msgID, map[string]any{"type": "tool_use", "id": toolID, "name": "Bash", "input": input})
		reqID := fmt.Sprintf("req_%d_%d", run, turn)
		emit(map[string]any{"type": "control_request", "request_id": reqID, "request": map[string]any{
			"subtype": "can_use_tool", "tool_name": "Bash", "input": input, "tool_use_id": toolID,
		}})
		allowed := awaitResponse(in, reqID).Behavior == "allow"
		result := map[string]any{"type": "tool_result", "tool_use_id": toolID, "content": "hi", "is_error": false}
		if !allowed {
			result["content"], result["is_error"] = "denied", true
		}
		emit(map[string]any{"type": "user", "parent_tool_use_id": nil, "message": map[string]any{"role": "user", "content": []any{result}}})
	}
	if strings.Contains(text, "ask") {
		toolID := fmt.Sprintf("toolu_ask_%d_%d", run, turn)
		input := map[string]any{"questions": []any{
			map[string]any{"question": "Which color?", "header": "Color", "multiSelect": false, "options": []any{
				map[string]any{"label": "Red", "description": "warm"},
				map[string]any{"label": "Blue", "description": "cool"},
			}},
			map[string]any{"question": "Which sizes?", "header": "Size", "multiSelect": true, "options": []any{
				map[string]any{"label": "S"}, map[string]any{"label": "M"}, map[string]any{"label": "L"},
			}},
		}}
		assistant(msgID, map[string]any{"type": "tool_use", "id": toolID, "name": "AskUserQuestion", "input": input})
		reqID := fmt.Sprintf("req_ask_%d_%d", run, turn)
		emit(map[string]any{"type": "control_request", "request_id": reqID, "request": map[string]any{
			"subtype": "can_use_tool", "tool_name": "AskUserQuestion", "input": input, "tool_use_id": toolID,
		}})
		// Sorted keys, as encoding/json writes maps.
		answers, _ := json.Marshal(awaitResponse(in, reqID).UpdatedInput.Answers)
		assistant(fmt.Sprintf("%s_answers", msgID), map[string]any{"type": "text", "text": "answers: " + string(answers)})
	}
	emit(map[string]any{
		"type": "result", "subtype": "success", "is_error": false, "result": "echo: " + text, "session_id": state.session,
		"usage":          map[string]any{"input_tokens": 10, "cache_read_input_tokens": 90, "output_tokens": 5},
		"total_cost_usd": 0.01 * float64(turn),
	})
}

// proposePlan calls ExitPlanMode. Accepting the plan leaves plan mode, for
// acceptEdits when the answer took the suggestion.
func proposePlan(in *bufio.Scanner, msgID string, turn int, plan string) {
	toolID := fmt.Sprintf("toolu_plan_%d_%d", run, turn)
	input := map[string]any{"plan": plan}
	assistant(msgID, map[string]any{"type": "tool_use", "id": toolID, "name": "ExitPlanMode", "input": input})
	reqID := fmt.Sprintf("req_plan_%d_%d", run, turn)
	emit(map[string]any{"type": "control_request", "request_id": reqID, "request": map[string]any{
		"subtype": "can_use_tool", "tool_name": "ExitPlanMode", "input": input, "tool_use_id": toolID,
		"permission_suggestions": []any{map[string]any{"type": "setMode", "mode": "acceptEdits", "destination": "session"}},
	}})
	resp := awaitResponse(in, reqID)
	result := map[string]any{"type": "tool_result", "tool_use_id": toolID, "content": "User has approved your plan.", "is_error": false}
	if resp.Behavior == "allow" {
		state.mode = "default"
		for _, p := range resp.UpdatedPermissions {
			if p.Type == "setMode" {
				state.mode = p.Mode
			}
		}
		status()
	} else {
		result["content"], result["is_error"] = resp.Message, true
	}
	emit(map[string]any{"type": "user", "parent_tool_use_id": nil, "message": map[string]any{"role": "user", "content": []any{result}}})
}

// permissionResponse is the host's answer to can_use_tool.
type permissionResponse struct {
	Behavior     string `json:"behavior"`
	Message      string `json:"message"`
	UpdatedInput struct {
		Answers map[string]string `json:"answers"`
	} `json:"updatedInput"`
	UpdatedPermissions []struct {
		Type string `json:"type"`
		Mode string `json:"mode"`
	} `json:"updatedPermissions"`
}

// awaitResponse reads until the answer to reqID, answering the control
// requests that come in between.
func awaitResponse(in *bufio.Scanner, reqID string) permissionResponse {
	for in.Scan() {
		var msg struct {
			Type     string `json:"type"`
			Response struct {
				RequestID string             `json:"request_id"`
				Response  permissionResponse `json:"response"`
			} `json:"response"`
		}
		json.Unmarshal(in.Bytes(), &msg)
		switch {
		case msg.Type == "control_request":
			var req map[string]any
			json.Unmarshal(in.Bytes(), &req)
			control(req)
		case msg.Type == "control_response" && msg.Response.RequestID == reqID:
			return msg.Response.Response
		}
	}
	os.Exit(1)
	return permissionResponse{}
}

func assistant(msgID string, block map[string]any) {
	emit(map[string]any{"type": "assistant", "parent_tool_use_id": nil, "message": map[string]any{"id": msgID, "role": "assistant", "content": []any{block}}})
}
