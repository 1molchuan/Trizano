// Command fakecodex imitates `codex app-server` for end-to-end tests and
// browser walk-throughs. It answers the catalog requests from the driver's
// probe fixture, opens threads, and answers each turn with a short message.
// A turn whose text is "run ls" first asks to approve the command, and one
// whose text is "ask" first asks a question.
//
// With $FAKECODEX_LOG set it appends every message it receives to that file,
// one JSON object per line.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"
)

func main() {
	switch {
	case len(os.Args) > 1 && os.Args[1] == "--version":
		fmt.Println("codex-cli 0.172.0")
	case len(os.Args) > 1 && os.Args[1] == "app-server":
		serve()
	default:
		interactive()
	}
}

// probe is codex/testdata/probe.json: what a real app-server answered.
var probe map[string]json.RawMessage

func loadProbe() {
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../node/driver/codex/testdata/probe.json"))
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		panic(err)
	}
}

type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
}

var (
	outMu sync.Mutex
	out   = json.NewEncoder(os.Stdout)

	// mu guards pending and stopped, which turn goroutines share with the
	// read loop.
	mu      sync.Mutex
	pending = map[string]request{} // our requests to the client by id
	stopped = map[string]bool{}    // interrupted turns
	nextID  int

	// Owned by the read loop.
	thread  = map[string]any{}
	threads int
	turns   int
)

// request waits for the client's answer within a turn.
type request struct {
	turnID string
	answer chan json.RawMessage
}

func emit(v any) {
	outMu.Lock()
	defer outMu.Unlock()
	out.Encode(v)
}

func notify(method string, params any) { emit(map[string]any{"method": method, "params": params}) }

func respond(id json.RawMessage, result any) { emit(map[string]any{"id": id, "result": result}) }

// ask sends a request to the client and waits for its result, which is nil
// when the turn was interrupted meanwhile.
func ask(t turn, method string, params map[string]any) json.RawMessage {
	params["threadId"], params["turnId"] = t.threadID, t.id
	mu.Lock()
	id := nextID
	nextID++
	answer := make(chan json.RawMessage, 1)
	pending[strconv.Itoa(id)] = request{turnID: t.id, answer: answer}
	mu.Unlock()
	emit(map[string]any{"id": id, "method": method, "params": params})
	result := <-answer
	notify("serverRequest/resolved", map[string]any{"threadId": t.threadID, "requestId": id})
	return result
}

// answered hands the client's result to the request waiting for it.
func answered(m message) {
	mu.Lock()
	req := pending[string(m.ID)]
	delete(pending, string(m.ID))
	mu.Unlock()
	req.answer <- m.Result
}

// interrupt ends the turn now; its goroutine stops at its next step.
func interrupt(t turn) {
	mu.Lock()
	stopped[t.id] = true
	for id, req := range pending {
		if req.turnID == t.id {
			delete(pending, id)
			req.answer <- nil
		}
	}
	mu.Unlock()
	t.notify("turn/completed", map[string]any{"turn": map[string]any{"id": t.id, "items": []any{}, "status": "interrupted"}})
}

func (t turn) stopped() bool {
	mu.Lock()
	defer mu.Unlock()
	return stopped[t.id]
}

func serve() {
	loadProbe()
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		logLine(in.Bytes())
		var m message
		json.Unmarshal(in.Bytes(), &m)
		switch {
		case m.Method == "":
			answered(m)
		case m.ID != nil:
			handle(m)
		}
	}
}

func handle(m message) {
	var params map[string]any
	json.Unmarshal(m.Params, &params)
	switch m.Method {
	case "initialize":
		respond(m.ID, map[string]any{"userAgent": "fakecodex/0.172.0", "codexHome": os.TempDir(), "platformFamily": "unix", "platformOs": runtime.GOOS})
	case "model/list":
		respond(m.ID, modelPage(params))
	case "config/read":
		respond(m.ID, map[string]any{"config": probe["config/read"], "origins": map[string]any{}})
	case "account/read":
		respond(m.ID, probe["account/read"])
	case "collaborationMode/list":
		respond(m.ID, probe["collaborationMode/list"])
	case "thread/start", "thread/resume":
		respond(m.ID, openThread(params))
	case "thread/settings/update":
		for k, v := range params {
			if v != nil && k != "threadId" {
				thread[k] = v
			}
		}
		if params["serviceTier"] == nil {
			thread["serviceTier"] = nil
		}
		respond(m.ID, map[string]any{})
		notify("thread/settings/updated", map[string]any{"threadId": thread["id"], "threadSettings": thread})
	case "turn/start":
		turns++
		id := fmt.Sprintf("turn_%d", turns)
		respond(m.ID, map[string]any{"turn": map[string]any{"id": id, "items": []any{}, "status": "inProgress"}})
		text := params["input"].([]any)[0].(map[string]any)["text"].(string)
		go turn{id: id, threadID: thread["id"], cwd: thread["cwd"]}.run(text)
	case "turn/interrupt":
		respond(m.ID, map[string]any{})
		interrupt(turn{id: params["turnId"].(string), threadID: thread["id"]})
	default:
		emit(map[string]any{"id": m.ID, "error": map[string]any{"code": -32601, "message": "fakecodex does not handle " + m.Method}})
	}
}

// pageSize makes model/list page, as the real one may.
const pageSize = 5

func modelPage(params map[string]any) map[string]any {
	key := "model/list"
	if params["includeHidden"] == true {
		key = "model/list hidden"
	}
	var list struct {
		Data []json.RawMessage `json:"data"`
	}
	json.Unmarshal(probe[key], &list)
	start := 0
	if c, ok := params["cursor"].(string); ok {
		start, _ = strconv.Atoi(c)
	}
	end := min(start+pageSize, len(list.Data))
	var next any
	if end < len(list.Data) {
		next = strconv.Itoa(end)
	}
	return map[string]any{"data": list.Data[start:end], "nextCursor": next}
}

func openThread(params map[string]any) map[string]any {
	threads++
	id := fmt.Sprintf("fake-thread-%d", threads)
	if resume, ok := params["threadId"].(string); ok {
		id = resume
	}
	model := "gpt-6.2-sol"
	if m, ok := params["model"].(string); ok {
		model = m
	}
	thread = map[string]any{
		"id": id, "model": model, "modelProvider": "openai", "cwd": params["cwd"], "effort": "low", "serviceTier": params["serviceTier"],
		"approvalPolicy": params["approvalPolicy"], "approvalsReviewer": params["approvalsReviewer"],
		"sandboxPolicy":     map[string]any{"type": sandboxType(params["sandbox"])},
		"collaborationMode": map[string]any{"mode": "default", "settings": map[string]any{"model": model}},
	}
	return map[string]any{
		"thread": map[string]any{"id": id}, "model": model, "modelProvider": "openai", "cwd": params["cwd"],
		"reasoningEffort": "low", "serviceTier": params["serviceTier"],
		"approvalPolicy": params["approvalPolicy"], "approvalsReviewer": params["approvalsReviewer"], "sandbox": params["sandbox"],
	}
}

func sandboxType(sandbox any) string {
	switch sandbox {
	case "read-only":
		return "readOnly"
	case "danger-full-access":
		return "dangerFullAccess"
	}
	return "workspaceWrite"
}

// turn is one turn/start, run on its own goroutine.
type turn struct {
	id       string
	threadID any
	cwd      any
}

func (t turn) notify(method string, params map[string]any) {
	params["threadId"] = t.threadID
	notify(method, params)
}

func (t turn) item(method string, item map[string]any) {
	t.notify(method, map[string]any{"turnId": t.id, "item": item})
}

func (t turn) run(text string) {
	t.notify("turn/started", map[string]any{"turn": map[string]any{"id": t.id, "items": []any{}, "status": "inProgress"}})
	reply := "收到：" + text
	switch text {
	case "run ls":
		if !t.runCommand() {
			if !t.stopped() {
				t.notify("turn/completed", map[string]any{"turn": map[string]any{"id": t.id, "items": []any{}, "status": "interrupted"}})
			}
			return
		}
		reply = "目录里有 file.txt。"
	case "ask":
		result := ask(t, "item/tool/requestUserInput", map[string]any{
			"itemId": t.id + "-ask", "isBlocking": true,
			"questions": []any{map[string]any{
				"id": "color", "header": "颜色", "question": "选哪种颜色？",
				"options": []any{map[string]any{"label": "红", "description": "暖色"}, map[string]any{"label": "蓝", "description": "冷色"}},
			}},
		})
		reply = "你的回答：" + string(result)
	}
	item := t.id + "-msg"
	t.item("item/started", map[string]any{"type": "agentMessage", "id": item, "text": ""})
	for _, r := range reply {
		if t.stopped() {
			return
		}
		t.notify("item/agentMessage/delta", map[string]any{"turnId": t.id, "itemId": item, "delta": string(r)})
		time.Sleep(10 * time.Millisecond)
	}
	t.item("item/completed", map[string]any{"type": "agentMessage", "id": item, "text": reply})
	usage := map[string]any{"totalTokens": 1500, "inputTokens": 1200, "cachedInputTokens": 0, "outputTokens": 300, "reasoningOutputTokens": 0}
	t.notify("thread/tokenUsage/updated", map[string]any{"turnId": t.id, "tokenUsage": map[string]any{"last": usage, "total": usage, "modelContextWindow": 272000}})
	t.notify("turn/completed", map[string]any{"turn": map[string]any{"id": t.id, "items": []any{}, "status": "completed"}})
}

// runCommand asks to run ls and tells whether the turn goes on.
func (t turn) runCommand() bool {
	item := t.id + "-ls"
	cmd := map[string]any{"type": "commandExecution", "id": item, "command": "ls", "cwd": t.cwd, "commandActions": []any{}, "status": "inProgress"}
	t.item("item/started", cmd)
	result := ask(t, "item/commandExecution/requestApproval", map[string]any{
		"itemId": item, "command": "ls", "cwd": t.cwd, "reason": "列出目录内容", "startedAtMs": time.Now().UnixMilli(),
		"availableDecisions": []any{
			"accept", "acceptForSession",
			map[string]any{"acceptWithExecpolicyAmendment": map[string]any{"execpolicy_amendment": []string{"ls"}}},
			"decline", "cancel",
		},
	})
	var answer struct {
		Decision json.RawMessage `json:"decision"`
	}
	json.Unmarshal(result, &answer)
	switch string(answer.Decision) {
	case `"cancel"`, "":
		cmd["status"] = "declined"
		t.item("item/completed", cmd)
		return false
	case `"decline"`:
		cmd["status"] = "declined"
	default:
		t.notify("item/commandExecution/outputDelta", map[string]any{"turnId": t.id, "itemId": item, "delta": "file.txt\n"})
		cmd["status"], cmd["aggregatedOutput"], cmd["exitCode"] = "completed", "file.txt\n", 0
	}
	t.item("item/completed", cmd)
	return true
}

func logLine(line []byte) {
	path := os.Getenv("FAKECODEX_LOG")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	f.Write(append(append([]byte{}, line...), '\n'))
}

// interactive stands in for the CLI's own interface: it greets and echoes
// each line typed until exit.
func interactive() {
	fmt.Println("fake codex interactive")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		if in.Text() == "/exit" {
			return
		}
		fmt.Println("you said: " + in.Text())
	}
}
