// Package claude drives the claude CLI through its stream-json control
// protocol, the same protocol the Claude Agent SDK speaks.
package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/driver/proc"
)

type Driver struct {
	// Bin is the claude executable.
	Bin string
}

func New() *Driver { return &Driver{Bin: "claude"} }

func (d *Driver) Interactive() []string { return []string{d.Bin} }

var (
	models = []*nodev1.AgentModel{
		{Id: "default", Title: "默认模型", Description: "Claude Code 当前的默认模型"},
		{Id: "opus", Title: "Opus"},
		{Id: "sonnet", Title: "Sonnet"},
		{Id: "haiku", Title: "Haiku"},
	}
	modes = []*nodev1.AgentMode{
		{Id: "default", Title: "逐项询问", Description: "改文件和执行命令前询问"},
		{Id: "acceptEdits", Title: "自动改文件", Description: "直接改文件，执行命令前询问"},
		{Id: "plan", Title: "计划", Description: "只读分析，先给出计划"},
		{Id: "bypassPermissions", Title: "完全放行", Description: "不再询问"},
	}
)

func (d *Driver) Agent(ctx context.Context) *nodev1.Agent {
	agent := &nodev1.Agent{
		Id:           "claude",
		Title:        "Claude Code",
		Models:       models,
		Modes:        modes,
		DefaultModel: "default",
		DefaultMode:  "default",
	}
	version, err := proc.Version(ctx, d.Bin)
	if err != nil {
		agent.UnavailableReason = fmt.Sprintf("无法运行 %s：%v", d.Bin, err)
		return agent
	}
	agent.Version = version
	return agent
}

func (d *Driver) Start(ctx context.Context, spec driver.Spec) (driver.Conn, error) {
	args := []string{
		"--output-format", "stream-json",
		"--verbose",
		"--input-format", "stream-json",
		"--permission-prompt-tool=stdio",
		"--include-partial-messages",
		"--permission-mode", spec.Mode,
	}
	if spec.Model != "default" {
		args = append(args, "--model", spec.Model)
	}
	if spec.Resume != "" {
		args = append(args, "--resume", spec.Resume)
	}
	p, err := proc.Start(spec.Cwd, d.Bin, args...)
	if err != nil {
		return nil, err
	}
	c := newConn(p)
	if err := c.control(map[string]any{"subtype": "initialize", "hooks": nil}); err != nil {
		p.Close()
		return nil, err
	}
	go c.run()
	return c, nil
}

type pendingPermission struct {
	item        *nodev1.Item
	input       json.RawMessage
	suggestions json.RawMessage
}

type conn struct {
	p      *proc.Process
	events chan driver.Event
	err    error
	nextID atomic.Int64

	mu      sync.Mutex
	pending map[string]pendingPermission

	// Owned by the run goroutine.
	msgID  string
	blocks map[int]string      // stream block index → item id
	queued map[string][]string // message id + block type → streamed item ids awaiting the final block
	tools  map[string]*nodev1.Item
}

func newConn(p *proc.Process) *conn {
	return &conn{
		p:       p,
		events:  make(chan driver.Event, 256),
		pending: make(map[string]pendingPermission),
		blocks:  make(map[int]string),
		queued:  make(map[string][]string),
		tools:   make(map[string]*nodev1.Item),
	}
}

func (c *conn) Events() <-chan driver.Event { return c.events }
func (c *conn) Err() error                  { return c.err }

func (c *conn) run() {
	readErr := c.p.ReadLines(c.handle)
	if readErr != nil {
		c.p.Close()
	}
	c.err = errors.Join(readErr, c.p.Wait())
	close(c.events)
}

func (c *conn) Send(text string) error {
	return c.p.WriteJSON(userInput{
		Type:    "user",
		Message: userMessage{Role: "user", Content: text},
	})
}

func (c *conn) Interrupt() error {
	return c.control(map[string]any{"subtype": "interrupt"})
}

func (c *conn) SetModel(model string) error {
	return c.control(map[string]any{"subtype": "set_model", "model": model})
}

func (c *conn) SetMode(mode string) error {
	return c.control(map[string]any{"subtype": "set_permission_mode", "mode": mode})
}

func (c *conn) Close() error { return c.p.Close() }

func (c *conn) Answer(prompt *nodev1.Item, option, text string) error {
	requestID := strings.TrimPrefix(prompt.Id, "perm-")
	c.mu.Lock()
	perm, ok := c.pending[requestID]
	delete(c.pending, requestID)
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("prompt %s is no longer pending", prompt.Id)
	}
	var decision any
	switch option {
	case optionAllow:
		input := perm.input
		if questions := prompt.GetPrompt().GetQuestions(); len(questions) > 0 {
			var err error
			if input, err = withAnswers(input, questions); err != nil {
				return err
			}
		}
		decision = permissionAllow{Behavior: "allow", UpdatedInput: input}
	case optionAllowAlways:
		decision = permissionAllow{Behavior: "allow", UpdatedInput: perm.input, UpdatedPermissions: perm.suggestions}
	case optionDeny:
		decision = permissionDeny{Behavior: "deny", Message: firstNonEmpty(text, "用户拒绝了这次操作")}
	default:
		return fmt.Errorf("unknown option %q", option)
	}
	return c.respond(requestID, decision)
}

func (c *conn) control(request any) error {
	return c.p.WriteJSON(outgoingControlRequest{
		Type:      "control_request",
		RequestID: fmt.Sprintf("molchuan-%d", c.nextID.Add(1)),
		Request:   request,
	})
}

func (c *conn) respond(requestID string, response any) error {
	return c.p.WriteJSON(outgoingControlResponse{
		Type:     "control_response",
		Response: controlSuccess{Subtype: "success", RequestID: requestID, Response: response},
	})
}

func (c *conn) emit(ev driver.Event) { c.events <- ev }

// emitItem hands the run goroutine's item to the session as a copy, since
// the driver keeps updating its own.
func (c *conn) emitItem(it *nodev1.Item) {
	c.emit(driver.Upsert{Item: proto.Clone(it).(*nodev1.Item)})
}

func (c *conn) handle(line []byte) error {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return fmt.Errorf("claude wrote invalid JSON: %w", err)
	}
	switch m.Type {
	case "system":
		c.system(&m)
	case "stream_event":
		if m.ParentToolUseID == nil {
			c.streamEvent(m.Event)
		}
	case "assistant":
		if m.ParentToolUseID == nil {
			c.assistant(m.Message)
		}
	case "user":
		c.toolResults(m.Message)
	case "result":
		var err error
		if m.IsError {
			err = errors.New(firstNonEmpty(m.Result, m.Subtype))
		}
		c.emit(driver.TurnEnded{Err: err})
	case "control_request":
		return c.controlRequest(m.RequestID, m.Request)
	case "control_cancel_request":
		c.cancelRequest(m.RequestID)
	case "control_response":
		if m.Response.Subtype == "error" {
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, m.Response.Error))
		}
	}
	return nil
}

func (c *conn) system(m *message) {
	switch m.Subtype {
	case "init":
		c.emit(driver.Handle{Value: m.SessionID})
	case "compact_boundary":
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_INFO, "上下文已压缩"))
	}
}

func (c *conn) streamEvent(ev *streamEvent) {
	switch ev.Type {
	case "message_start":
		c.msgID = ev.Message.ID
		clear(c.blocks)
	case "content_block_start":
		kind := ev.ContentBlock.Type
		if kind != "text" && kind != "thinking" {
			return
		}
		id := fmt.Sprintf("%s-%d", c.msgID, ev.Index)
		c.blocks[ev.Index] = id
		key := c.msgID + "/" + kind
		c.queued[key] = append(c.queued[key], id)
		c.emitItem(textItem(id, kind, "", true))
	case "content_block_delta":
		id, ok := c.blocks[ev.Index]
		if !ok {
			return
		}
		switch ev.Delta.Type {
		case "text_delta":
			c.emit(driver.Delta{Item: id, Text: ev.Delta.Text})
		case "thinking_delta":
			c.emit(driver.Delta{Item: id, Text: ev.Delta.Thinking})
		}
	}
}

func (c *conn) assistant(msg *apiMessage) {
	for i, b := range msg.blocks() {
		switch b.Type {
		case "text":
			c.emitItem(textItem(c.blockID(msg.ID, b.Type, i), b.Type, b.Text, false))
		case "thinking":
			c.emitItem(textItem(c.blockID(msg.ID, b.Type, i), b.Type, b.Thinking, false))
		case "tool_use":
			it := toolItem(b.ID, b.Name, b.Input)
			c.tools[b.ID] = it
			c.emitItem(it)
		}
	}
}

// blockID is the id of the item a finished block belongs to: the item its
// stream created, or a new one when it was not streamed.
func (c *conn) blockID(msgID, kind string, index int) string {
	key := msgID + "/" + kind
	if q := c.queued[key]; len(q) > 0 {
		c.queued[key] = q[1:]
		return q[0]
	}
	return fmt.Sprintf("%s-final-%d", msgID, index)
}

func (c *conn) toolResults(msg *apiMessage) {
	for _, b := range msg.blocks() {
		if b.Type != "tool_result" {
			continue
		}
		it, ok := c.tools[b.ToolUseID]
		if !ok {
			continue
		}
		call := it.GetTool()
		if call == nil {
			continue // TodoWrite: the todo list is the result.
		}
		call.Output = b.resultText()
		call.Status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
		if b.IsError {
			call.Status = nodev1.ToolStatus_TOOL_STATUS_FAILED
		}
		c.emitItem(it)
	}
}

func (c *conn) controlRequest(id string, req *controlRequest) error {
	if req.Subtype != "can_use_tool" {
		return c.p.WriteJSON(outgoingControlResponse{
			Type:     "control_response",
			Response: controlError{Subtype: "error", RequestID: id, Error: "1molchuan-code does not handle " + req.Subtype},
		})
	}
	it := permissionPrompt(id, req)
	c.mu.Lock()
	c.pending[id] = pendingPermission{item: it, input: req.Input, suggestions: req.Suggestions}
	c.mu.Unlock()
	c.emitItem(it)
	return nil
}

func (c *conn) cancelRequest(id string) {
	c.mu.Lock()
	perm, ok := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if !ok {
		return
	}
	perm.item.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
	c.emitItem(perm.item)
}

func textItem(id, kind, text string, streaming bool) *nodev1.Item {
	if kind == "thinking" {
		return &nodev1.Item{Id: id, Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: text, Streaming: streaming}}}
	}
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: text, Streaming: streaming}}}
}

func notice(level nodev1.NoticeLevel, text string) *nodev1.Item {
	return &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}
}
