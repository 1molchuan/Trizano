// Command fakeclaude imitates the claude CLI's stream-json protocol for the
// end-to-end test. It echoes each message; a message containing "run" also
// asks to run a Bash command and waits for the permission answer.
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

func main() {
	if !slices.Contains(os.Args, "--output-format") {
		interactive()
		return
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	turn := 0
	for in.Scan() {
		var msg map[string]any
		json.Unmarshal(in.Bytes(), &msg)
		switch msg["type"] {
		case "control_request":
			req := msg["request"].(map[string]any)
			emit(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": msg["request_id"], "response": map[string]any{}}})
			if req["subtype"] == "interrupt" {
				emit(map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true, "result": "interrupted"})
			}
		case "user":
			turn++
			text := msg["message"].(map[string]any)["content"].(string)
			reply(in, turn, text)
		}
	}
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
	emit(map[string]any{"type": "system", "subtype": "init", "session_id": "fake-session"})
	stream := func(ev map[string]any) {
		emit(map[string]any{"type": "stream_event", "parent_tool_use_id": nil, "event": ev})
	}
	stream(map[string]any{"type": "message_start", "message": map[string]any{"id": msgID}})
	stream(map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
	stream(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "echo: "}})
	stream(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text}})
	assistant(msgID, map[string]any{"type": "text", "text": "echo: " + text})

	if strings.Contains(text, "run") {
		toolID := fmt.Sprintf("toolu_%d_%d", run, turn)
		input := map[string]any{"command": "echo hi"}
		assistant(msgID, map[string]any{"type": "tool_use", "id": toolID, "name": "Bash", "input": input})
		reqID := fmt.Sprintf("req_%d_%d", run, turn)
		emit(map[string]any{"type": "control_request", "request_id": reqID, "request": map[string]any{
			"subtype": "can_use_tool", "tool_name": "Bash", "input": input, "tool_use_id": toolID,
		}})
		allowed := awaitPermission(in, reqID)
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
		answers := awaitAnswers(in, reqID)
		assistant(fmt.Sprintf("%s_answers", msgID), map[string]any{"type": "text", "text": "answers: " + answers})
	}
	emit(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "echo: " + text, "session_id": "fake-session"})
}

// awaitAnswers returns AskUserQuestion's answers as the response carried
// them, in JSON with sorted keys.
func awaitAnswers(in *bufio.Scanner, reqID string) string {
	for in.Scan() {
		var msg struct {
			Type     string `json:"type"`
			Response struct {
				RequestID string `json:"request_id"`
				Response  struct {
					UpdatedInput struct {
						Answers map[string]string `json:"answers"`
					} `json:"updatedInput"`
				} `json:"response"`
			} `json:"response"`
		}
		json.Unmarshal(in.Bytes(), &msg)
		if msg.Type == "control_response" && msg.Response.RequestID == reqID {
			out, _ := json.Marshal(msg.Response.Response.UpdatedInput.Answers)
			return string(out)
		}
	}
	os.Exit(1)
	return ""
}

func assistant(msgID string, block map[string]any) {
	emit(map[string]any{"type": "assistant", "parent_tool_use_id": nil, "message": map[string]any{"id": msgID, "role": "assistant", "content": []any{block}}})
}

func awaitPermission(in *bufio.Scanner, reqID string) bool {
	for in.Scan() {
		var msg struct {
			Type     string `json:"type"`
			Response struct {
				RequestID string `json:"request_id"`
				Response  struct {
					Behavior string `json:"behavior"`
				} `json:"response"`
			} `json:"response"`
		}
		json.Unmarshal(in.Bytes(), &msg)
		if msg.Type == "control_response" && msg.Response.RequestID == reqID {
			return msg.Response.Response.Behavior == "allow"
		}
	}
	os.Exit(1)
	return false
}
