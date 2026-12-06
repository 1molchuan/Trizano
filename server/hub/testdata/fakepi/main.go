// Command fakepi imitates `pi --mode rpc` strictly from real Pi recordings
// (01-text, 02-tools-approval, 04-model-thinking, 05-cancel, 06-resume,
// 07-edit-write, 08-readonly-bash, 09-ext-ui-dialogs, and raw/pi-rpc-*)
// for driver tests.
//
// With $FAKEPI_LOG set it appends its argv and every received stdin command to
// that file, one JSON object per line.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

var (
	outMu sync.Mutex
	out   = json.NewEncoder(os.Stdout)
)

func emit(v any) {
	outMu.Lock()
	defer outMu.Unlock()
	_ = out.Encode(v)
}

func logLine(v any) {
	path := os.Getenv("FAKEPI_LOG")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	_ = json.NewEncoder(f).Encode(v)
}

type modelDef struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	API              string             `json:"api"`
	Provider         string             `json:"provider"`
	BaseURL          string             `json:"baseUrl"`
	Reasoning        bool               `json:"reasoning"`
	ThinkingLevelMap map[string]*string `json:"thinkingLevelMap,omitempty"`
	Input            []string           `json:"input"`
	ContextWindow    int64              `json:"contextWindow"`
	MaxTokens        int64              `json:"maxTokens"`
}

func strPtr(s string) *string { return &s }

// Recorded models from real/pi/04-model-thinking.jsonl L3 and raw/pi-rpc-prompt/transcript.json L112.
var catalogModels = []modelDef{
	{
		ID: "deepseek-flash", Name: "DeepSeek V4.1 Flash", API: "openai-completions",
		Provider: "deepseek", BaseURL: "https://api.deepseek.com", Reasoning: true,
		ThinkingLevelMap: map[string]*string{
			"minimal": nil, "low": strPtr("low"), "medium": nil, "high": strPtr("high"), "max": strPtr("max"),
		},
		Input: []string{"text", "image"}, ContextWindow: 1000000, MaxTokens: 384000,
	},
	{
		ID: "deepseek-v4-pro", Name: "DeepSeek V4 Pro", API: "openai-completions",
		Provider: "deepseek", BaseURL: "https://api.deepseek.com", Reasoning: true,
		ThinkingLevelMap: map[string]*string{
			"minimal": nil, "low": nil, "medium": nil, "high": strPtr("high"), "max": strPtr("max"),
		},
		Input: []string{"text"}, ContextWindow: 1000000, MaxTokens: 384000,
	},
	{
		ID: "deepseek-flash", Name: "DeepSeek Flash", API: "openai-completions",
		Provider: "deepseek-custom", BaseURL: "https://api.deepseek.com", Reasoning: true,
		Input: []string{"text"}, ContextWindow: 128000, MaxTokens: 8192,
	},
	{
		ID: "glm-5.3-flash", Name: "GLM 5.3 Flash", API: "openai-completions",
		Provider: "bigmodel-custom", BaseURL: "https://open.bigmodel.cn/api/coding/paas/v4", Reasoning: true,
		Input: []string{"text"}, ContextWindow: 128000, MaxTokens: 8192,
	},
	{
		ID: "gpt-4o-mini", Name: "GPT-4o mini", API: "openai-responses",
		Provider: "openai", BaseURL: "https://api.openai.com/v1", Reasoning: false,
		Input: []string{"text", "image"}, ContextWindow: 128000, MaxTokens: 16384,
	},
}

// Recorded commands from raw/pi-rpc-ext-ui/transcript.json L17-62.
var catalogCommands = []map[string]any{
	{"name": "llama", "description": "Manage llama.cpp router models", "source": "extension"},
	{"name": "mcp", "description": "Manage MCP servers: sign in, reconnect, enable or disable, and change exposure", "source": "extension"},
	{"name": "skill:trizano-delegation", "description": "Delegate parallel sub-tasks to other coding agents", "source": "skill"},
}

var state struct {
	mu            sync.Mutex
	model         modelDef
	thinkingLevel string
	sessionID     string
	sessionFile   string
	messageCount  int
	resumed       bool
	guardEnabled  bool
	guardMode     string
}

func flag(name string) string {
	if i := slices.Index(os.Args, name); i >= 0 && i+1 < len(os.Args) {
		return os.Args[i+1]
	}
	return ""
}

func findModel(provider, id string) (modelDef, bool) {
	for _, m := range catalogModels {
		if (provider == "" || m.Provider == provider) && m.ID == id {
			return m, true
		}
	}
	return modelDef{}, false
}

func main() {
	if slices.Contains(os.Args, "--version") || slices.Contains(os.Args, "-v") {
		fmt.Println("1.8.0")
		return
	}
	logLine(map[string]any{"argv": os.Args[1:]})

	state.model = catalogModels[2] // deepseek-custom/deepseek-flash
	state.thinkingLevel = "low"
	state.sessionID = "01a24a67-6928-771b-8ce7-f4aac1f0bd4b"

	if p, m := flag("--provider"), flag("--model"); m != "" {
		if found, ok := findModel(p, m); ok {
			state.model = found
		}
	}
	if lvl := flag("--thinking"); lvl != "" {
		state.thinkingLevel = lvl
	}
	if sess := flag("--session"); sess != "" {
		state.sessionFile = sess
		state.messageCount = 3
		state.resumed = true
	} else if !slices.Contains(os.Args, "--no-session") {
		cwd, _ := os.Getwd()
		state.sessionFile = filepath.Join(cwd, "2026-12-06T08-10-20-841Z_01a24a67-6928-771b-8ce7-f4aac1f0bd4b.jsonl")
	}
	if flag("-e") != "" || flag("--extension") != "" {
		state.guardEnabled = true
		state.guardMode = os.Getenv("TRIZANO_PI_MODE")
	}

	inCh := make(chan map[string]any, 32)
	go func() {
		defer close(inCh)
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 1<<20), 4<<20)
		for sc.Scan() {
			var msg map[string]any
			if json.Unmarshal(sc.Bytes(), &msg) == nil {
				logLine(msg)
				inCh <- msg
			}
		}
	}()

	for msg := range inCh {
		handleCommand(msg, inCh)
	}
}

func handleCommand(msg map[string]any, inCh <-chan map[string]any) {
	id, _ := msg["id"].(string)
	typ, _ := msg["type"].(string)
	switch typ {
	case "get_state":
		state.mu.Lock()
		data := map[string]any{
			"model":                 state.model,
			"thinkingLevel":         state.thinkingLevel,
			"isStreaming":           false,
			"isCompacting":          false,
			"steeringMode":          "one-at-a-time",
			"followUpMode":          "one-at-a-time",
			"sessionId":             state.sessionID,
			"autoCompactionEnabled": true,
			"messageCount":          state.messageCount,
			"pendingMessageCount":   0,
		}
		if state.sessionFile != "" {
			data["sessionFile"] = state.sessionFile
		}
		state.mu.Unlock()
		emit(map[string]any{"id": id, "type": "response", "command": "get_state", "success": true, "data": data})
	case "get_available_models":
		emit(map[string]any{
			"id": id, "type": "response", "command": "get_available_models", "success": true,
			"data": map[string]any{"models": catalogModels},
		})
	case "get_commands":
		emit(map[string]any{
			"id": id, "type": "response", "command": "get_commands", "success": true,
			"data": map[string]any{"commands": catalogCommands},
		})
	case "set_model":
		provider, _ := msg["provider"].(string)
		modelID, _ := msg["modelId"].(string)
		found, ok := findModel(provider, modelID)
		if !ok {
			emit(map[string]any{"id": id, "type": "response", "command": "set_model", "success": false, "error": "Model not found: " + provider + "/" + modelID})
			return
		}
		state.mu.Lock()
		state.model = found
		if !found.Reasoning && state.thinkingLevel != "off" {
			state.thinkingLevel = "off"
			emit(map[string]any{"type": "thinking_level_changed", "level": "off"})
		}
		state.mu.Unlock()
		emit(map[string]any{"id": id, "type": "response", "command": "set_model", "success": true, "data": found})
	case "set_thinking_level":
		lvl, _ := msg["level"].(string)
		state.mu.Lock()
		if state.model.Reasoning {
			state.thinkingLevel = lvl
			emit(map[string]any{"type": "thinking_level_changed", "level": lvl})
		}
		state.mu.Unlock()
		emit(map[string]any{"id": id, "type": "response", "command": "set_thinking_level", "success": true})
	case "prompt":
		text, _ := msg["message"].(string)
		emit(map[string]any{"id": id, "type": "response", "command": "prompt", "success": true, "data": map[string]any{"disposition": "started"}})
		runPrompt(text, inCh)
	case "abort":
		emit(map[string]any{"id": id, "type": "response", "command": "abort", "success": true})
	}
}

func zeroUsage() map[string]any {
	return map[string]any{
		"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0,
		"cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0},
	}
}

func runPrompt(text string, inCh <-chan map[string]any) {
	switch {
	case strings.Contains(text, "error"):
		runErrorTurn(text)
	case strings.Contains(text, "tools"):
		runToolsApprovalTurn(text, inCh)
	case strings.Contains(text, "abort"):
		runAbortTurn(text, inCh)
	default:
		runTextTurn(text)
	}
}

// Replays real/pi/01-text.jsonl (or 06-resume.jsonl when --session was passed).
func runTextTurn(text string) {
	reply := "OK"
	deltas := []string{"OK"}
	usage := map[string]any{
		"input": 1658, "output": 2, "cacheRead": 0, "cacheWrite": 0, "reasoning": 0, "totalTokens": 1660,
		"cost": map[string]any{"input": 0.0001658, "output": 0.0000004, "cacheRead": 0, "cacheWrite": 0, "total": 0.0001662},
	}
	if state.resumed {
		reply = "BLUE42"
		deltas = []string{"BL", "UE", "42"}
		usage = map[string]any{
			"input": 171, "output": 4, "cacheRead": 1664, "cacheWrite": 0, "reasoning": 0, "totalTokens": 1839,
			"cost": map[string]any{"input": 0.0000171, "output": 0.0000008, "cacheRead": 0.00001664, "cacheWrite": 0, "total": 0.00003454},
		}
	}
	emit(map[string]any{"type": "agent_start"})
	emit(map[string]any{"type": "turn_start"})
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
	emit(map[string]any{"type": "message_start", "message": map[string]any{
		"role": "assistant", "content": []any{}, "provider": state.model.Provider, "model": state.model.ID,
		"usage": zeroUsage(), "stopReason": "pending",
	}})
	emit(map[string]any{"type": "message_update", "usage": zeroUsage(), "assistantMessageEvent": map[string]any{"type": "text_start", "contentIndex": 0}})
	for _, d := range deltas {
		emit(map[string]any{"type": "message_update", "usage": zeroUsage(), "assistantMessageEvent": map[string]any{"type": "text_delta", "contentIndex": 0, "delta": d}})
	}
	emit(map[string]any{"type": "message_update", "usage": usage, "assistantMessageEvent": map[string]any{"type": "text_end", "contentIndex": 0, "content": reply}})
	assistantMsg := map[string]any{
		"role": "assistant", "content": []any{map[string]any{"type": "text", "text": reply}},
		"provider": state.model.Provider, "model": state.model.ID,
		"usage": usage, "stopReason": "stop", "durationMs": 534, "thinkingLevel": state.thinkingLevel,
	}
	emit(map[string]any{"type": "message_end", "message": assistantMsg})
	emit(map[string]any{"type": "turn_end", "message": assistantMsg, "toolResults": []any{}})
	emit(map[string]any{"type": "agent_end", "messages": []any{assistantMsg}, "willRetry": false})
	emit(map[string]any{"type": "agent_settled", "aborted": false})
}

// Replays raw/pi-rpc-prompt/transcript.json (401 error).
func runErrorTurn(text string) {
	errMsg := `OpenAI API error (401): {"message":"Incorrect API key provided.","type":"invalid_request_error","code":"invalid_api_key"}`
	assistantMsg := map[string]any{
		"role": "assistant", "content": []any{}, "provider": state.model.Provider, "model": state.model.ID,
		"usage": zeroUsage(), "stopReason": "error", "errorMessage": errMsg, "durationMs": 405, "thinkingLevel": state.thinkingLevel,
	}
	emit(map[string]any{"type": "agent_start"})
	emit(map[string]any{"type": "turn_start"})
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
	emit(map[string]any{"type": "message_start", "message": assistantMsg})
	emit(map[string]any{"type": "message_end", "message": assistantMsg})
	emit(map[string]any{"type": "turn_end", "message": assistantMsg, "toolResults": []any{}})
	emit(map[string]any{"type": "agent_end", "messages": []any{assistantMsg}, "willRetry": false})
	emit(map[string]any{"type": "agent_settled", "aborted": false})
}

// Replays real/pi/02-tools-approval.jsonl (read auto-allowed, bash 1 confirm, bash 2 confirm).
func runToolsApprovalTurn(text string, inCh <-chan map[string]any) {
	emit(map[string]any{"type": "agent_start"})
	emit(map[string]any{"type": "turn_start"})
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})

	// Step 1: read hello.txt (readonly tool -> auto-allowed)
	u1 := map[string]any{"input": 166, "output": 69, "cacheRead": 1536, "cacheWrite": 0, "totalTokens": 1771, "cost": map[string]any{"total": 0.00004576}}
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "assistant", "content": []any{}, "usage": zeroUsage(), "stopReason": "pending"}})
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "assistant", "content": []any{}, "usage": u1, "stopReason": "toolUse", "durationMs": 966}})
	emit(map[string]any{"type": "tool_execution_start", "toolCallId": "call_read_1", "toolName": "read", "args": map[string]any{"path": "hello.txt"}})
	emit(map[string]any{"type": "tool_execution_end", "toolCallId": "call_read_1", "toolName": "read", "result": map[string]any{"content": []any{map[string]any{"type": "text", "text": "hello from issue10 real test\n"}}}, "isError": false, "durationMs": 20})
	emit(map[string]any{"type": "turn_end", "message": map[string]any{"role": "assistant", "usage": u1, "stopReason": "toolUse"}, "toolResults": []any{}})

	// Step 2: bash echo approved_ok
	runBashWithGuard("call_bash_1", "ui-req-1", "echo approved_ok", "approved_ok\n", inCh)

	// Step 3: bash echo should_deny
	runBashWithGuard("call_bash_2", "ui-req-2", "echo should_deny", "should_deny\n", inCh)

	// Step 4: summary text
	u4 := map[string]any{"input": 239, "output": 85, "cacheRead": 1664, "cacheWrite": 0, "totalTokens": 1988, "cost": map[string]any{"total": 0.00005754}}
	emit(map[string]any{"type": "turn_start"})
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "assistant", "content": []any{}, "usage": zeroUsage(), "stopReason": "pending"}})
	emit(map[string]any{"type": "message_update", "usage": zeroUsage(), "assistantMessageEvent": map[string]any{"type": "text_start", "contentIndex": 0}})
	emit(map[string]any{"type": "message_update", "usage": zeroUsage(), "assistantMessageEvent": map[string]any{"type": "text_delta", "contentIndex": 0, "delta": "done"}})
	emit(map[string]any{"type": "message_update", "usage": u4, "assistantMessageEvent": map[string]any{"type": "text_end", "contentIndex": 0, "content": "done"}})
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": "done"}}, "usage": u4, "stopReason": "stop", "durationMs": 693}})
	emit(map[string]any{"type": "turn_end", "message": map[string]any{"role": "assistant", "usage": u4, "stopReason": "stop"}, "toolResults": []any{}})
	emit(map[string]any{"type": "agent_end", "messages": []any{}, "willRetry": false})
	emit(map[string]any{"type": "agent_settled", "aborted": false})
}

func runBashWithGuard(callID, uiID, command, output string, inCh <-chan map[string]any) {
	u := map[string]any{"input": 254, "output": 40, "cacheRead": 1536, "cacheWrite": 0, "totalTokens": 1830, "cost": map[string]any{"total": 0.00004876}}
	emit(map[string]any{"type": "turn_start"})
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "assistant", "content": []any{}, "usage": zeroUsage(), "stopReason": "pending"}})
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "assistant", "content": []any{}, "usage": u, "stopReason": "toolUse", "durationMs": 811}})
	args := map[string]any{"command": command}
	emit(map[string]any{"type": "tool_execution_start", "toolCallId": callID, "toolName": "bash", "args": args})

	allowed := true
	if state.guardEnabled && (state.guardMode == "ask" || state.guardMode == "read-only") {
		payload, _ := json.Marshal(map[string]any{"toolCallId": callID, "toolName": "bash", "input": args})
		emit(map[string]any{
			"type": "extension_ui_request", "id": uiID, "method": "confirm",
			"title": "[trizano:guard]", "message": string(payload),
		})
		allowed = awaitConfirm(uiID, inCh)
	}

	if allowed {
		emit(map[string]any{
			"type": "tool_execution_update", "toolCallId": callID, "toolName": "bash", "args": args,
			"partialResult": map[string]any{"content": []any{map[string]any{"type": "text", "text": output}}},
		})
		emit(map[string]any{
			"type": "tool_execution_end", "toolCallId": callID, "toolName": "bash",
			"result": map[string]any{
				"content":           []any{map[string]any{"type": "text", "text": output}},
				"structuredContent": map[string]any{"output": output, "truncated": false, "exit_code": 0, "wall_time_seconds": 0},
			},
			"isError": false, "durationMs": 20,
		})
	} else {
		reason := "Denied by user"
		if state.guardMode == "read-only" {
			reason = "Blocked in read-only mode"
		}
		emit(map[string]any{
			"type": "tool_execution_end", "toolCallId": callID, "toolName": "bash",
			"result":  map[string]any{"content": []any{map[string]any{"type": "text", "text": reason}}, "details": map[string]any{}},
			"isError": true,
		})
	}
	emit(map[string]any{"type": "turn_end", "message": map[string]any{"role": "assistant", "usage": u, "stopReason": "toolUse"}, "toolResults": []any{}})
}

func awaitConfirm(uiID string, inCh <-chan map[string]any) bool {
	for msg := range inCh {
		if msg["type"] == "extension_ui_response" && msg["id"] == uiID {
			confirmed, _ := msg["confirmed"].(bool)
			return confirmed
		}
		handleCommand(msg, inCh)
	}
	os.Exit(1)
	return false
}

// Replays real/pi/05-cancel.jsonl (thinking_delta followed by abort -> agent_settled{aborted:true}).
func runAbortTurn(text string, inCh <-chan map[string]any) {
	emit(map[string]any{"type": "agent_start"})
	emit(map[string]any{"type": "turn_start"})
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
	emit(map[string]any{"type": "message_end", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
	emit(map[string]any{"type": "message_start", "message": map[string]any{"role": "assistant", "content": []any{}, "usage": zeroUsage(), "stopReason": "pending"}})
	emit(map[string]any{"type": "message_update", "usage": zeroUsage(), "assistantMessageEvent": map[string]any{"type": "thinking_start", "contentIndex": 0}})
	for _, d := range []string{"The", " user", " wants", " me", " to"} {
		emit(map[string]any{"type": "message_update", "usage": zeroUsage(), "assistantMessageEvent": map[string]any{"type": "thinking_delta", "contentIndex": 0, "delta": d}})
	}
	for msg := range inCh {
		if msg["type"] == "abort" {
			id, _ := msg["id"].(string)
			emit(map[string]any{"type": "message_update", "usage": zeroUsage(), "assistantMessageEvent": map[string]any{"type": "thinking_end", "contentIndex": 0, "content": "The user wants me to"}})
			assistantMsg := map[string]any{
				"role": "assistant", "content": []any{map[string]any{"type": "thinking", "thinking": "The user wants me to"}},
				"usage": zeroUsage(), "stopReason": "aborted", "errorMessage": "Request was aborted", "durationMs": 507,
			}
			emit(map[string]any{"type": "message_end", "message": assistantMsg})
			emit(map[string]any{"type": "turn_end", "message": assistantMsg, "toolResults": []any{}})
			emit(map[string]any{"type": "agent_end", "messages": []any{assistantMsg}, "willRetry": false})
			emit(map[string]any{"type": "agent_settled", "aborted": true})
			emit(map[string]any{"id": id, "type": "response", "command": "abort", "success": true})
			return
		}
		handleCommand(msg, inCh)
	}
}
