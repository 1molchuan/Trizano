// Package codex drives `codex app-server`, Codex's JSON-RPC protocol for
// rich clients.
package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/internal/version"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/driver/proc"
)

type Driver struct {
	// Bin is the codex executable.
	Bin string
}

func New() *Driver { return &Driver{Bin: "codex"} }

// policy is what a mode lets Codex do without asking.
type policy struct {
	approval    string
	sandbox     string
	sandboxTurn map[string]any
}

var policies = map[string]policy{
	"default":     {"on-request", "workspace-write", map[string]any{"type": "workspaceWrite"}},
	"read-only":   {"on-request", "read-only", map[string]any{"type": "readOnly"}},
	"full-access": {"never", "danger-full-access", map[string]any{"type": "dangerFullAccess"}},
}

var modes = []*nodev1.AgentMode{
	{Id: "default", Title: "沙箱内自动", Description: "在工作区沙箱内执行，越界时询问"},
	{Id: "read-only", Title: "只读", Description: "只读沙箱，写操作前询问"},
	{Id: "full-access", Title: "完全放行", Description: "无沙箱，不再询问"},
}

func (d *Driver) Agent(ctx context.Context) *nodev1.Agent {
	agent := &nodev1.Agent{Id: "codex", Title: "Codex", Modes: modes, DefaultMode: "default"}
	v, err := proc.Version(ctx, d.Bin)
	if err != nil {
		agent.UnavailableReason = fmt.Sprintf("无法运行 %s：%v", d.Bin, err)
		return agent
	}
	agent.Version = v
	return agent
}

func (d *Driver) Start(ctx context.Context, spec driver.Spec) (driver.Conn, error) {
	p, err := proc.Start(spec.Cwd, d.Bin, "app-server")
	if err != nil {
		return nil, err
	}
	c := newConn(p, spec)
	go c.run()
	c.goEmit(c.handshake)
	return c, nil
}

type rpcResult struct {
	result json.RawMessage
	err    error
}

type conn struct {
	p      *proc.Process
	spec   driver.Spec
	events chan driver.Event
	err    error
	nextID atomic.Int64

	// emitters counts the goroutines besides run that may emit; run closes
	// events only after they are done.
	emitters sync.WaitGroup

	ready     chan struct{}
	readyErr  error
	failed    atomic.Pointer[error]
	threadID  string // written before ready is closed
	mu        sync.Mutex
	calls     map[int64]chan rpcResult
	approvals map[string]json.RawMessage // prompt item id → JSON-RPC request id
	turnID    string
	model     string
	mode      string

	// Owned by the run goroutine.
	items map[string]*nodev1.Item
}

func newConn(p *proc.Process, spec driver.Spec) *conn {
	return &conn{
		p:         p,
		spec:      spec,
		events:    make(chan driver.Event, 256),
		ready:     make(chan struct{}),
		calls:     make(map[int64]chan rpcResult),
		approvals: make(map[string]json.RawMessage),
		model:     spec.Model,
		mode:      spec.Mode,
		items:     make(map[string]*nodev1.Item),
	}
}

func (c *conn) Events() <-chan driver.Event { return c.events }
func (c *conn) Err() error                  { return c.err }

func (c *conn) run() {
	readErr := c.p.ReadLines(c.handle)
	if readErr != nil {
		c.p.Close()
	}
	waitErr := c.p.Wait()
	c.emitters.Wait()
	var handshakeErr error
	if e := c.failed.Load(); e != nil {
		handshakeErr = *e
	}
	c.err = errors.Join(handshakeErr, readErr, waitErr)
	close(c.events)
}

// goEmit runs f on its own goroutine, which may emit until f returns.
func (c *conn) goEmit(f func()) {
	c.emitters.Add(1)
	go func() {
		defer c.emitters.Done()
		f()
	}()
}

func (c *conn) handshake() {
	err := c.startThread()
	if err != nil {
		c.failed.Store(&err)
		c.readyErr = err
		close(c.ready)
		c.p.Close()
		return
	}
	close(c.ready)
	c.emit(driver.Handle{Value: c.threadID})
}

func (c *conn) startThread() error {
	if _, err := c.call("initialize", initializeParams{
		ClientInfo: clientInfo{Name: "molchuan", Title: "1molchuan-code", Version: version.Version},
	}); err != nil {
		return fmt.Errorf("codex initialize: %w", err)
	}
	if err := c.p.WriteJSON(outgoingNotification{Method: "initialized"}); err != nil {
		return err
	}
	pol := policies[c.spec.Mode]
	var raw json.RawMessage
	var err error
	if c.spec.Resume != "" {
		raw, err = c.call("thread/resume", threadResumeParams{
			ThreadID: c.spec.Resume, Cwd: c.spec.Cwd, Model: c.spec.Model, ApprovalPolicy: pol.approval, Sandbox: pol.sandbox,
		})
	} else {
		raw, err = c.call("thread/start", threadStartParams{
			Cwd: c.spec.Cwd, Model: c.spec.Model, ApprovalPolicy: pol.approval, Sandbox: pol.sandbox,
		})
	}
	if err != nil {
		return fmt.Errorf("codex thread: %w", err)
	}
	var res threadResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	c.threadID = res.Thread.ID
	return nil
}

// call sends a request and waits for its response or the process to exit.
func (c *conn) call(method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	reply := make(chan rpcResult, 1)
	c.mu.Lock()
	c.calls[id] = reply
	c.mu.Unlock()
	if err := c.p.WriteJSON(outgoingRequest{ID: id, Method: method, Params: params}); err != nil {
		return nil, err
	}
	select {
	case r := <-reply:
		return r.result, r.err
	case <-c.p.Exited():
		return nil, fmt.Errorf("codex exited before answering %s", method)
	}
}

func (c *conn) Send(text string) error {
	c.goEmit(func() {
		<-c.ready
		if c.readyErr != nil {
			return
		}
		c.mu.Lock()
		model, pol := c.model, policies[c.mode]
		c.mu.Unlock()
		raw, err := c.call("turn/start", turnStartParams{
			ThreadID:       c.threadID,
			Input:          []userInput{{Type: "text", Text: text}},
			Model:          model,
			ApprovalPolicy: pol.approval,
			SandboxPolicy:  pol.sandboxTurn,
		})
		if err != nil {
			c.emit(driver.TurnEnded{Err: fmt.Errorf("codex turn/start: %w", err)})
			return
		}
		var res turnNotification
		json.Unmarshal(raw, &res)
		c.setTurn(res.Turn.ID)
	})
	return nil
}

func (c *conn) Interrupt() error {
	c.mu.Lock()
	turnID := c.turnID
	c.mu.Unlock()
	c.goEmit(func() {
		<-c.ready
		if _, err := c.call("turn/interrupt", turnInterruptParams{ThreadID: c.threadID, TurnID: turnID}); err != nil {
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, "中断失败："+err.Error()))
		}
	})
	return nil
}

// SetModel and SetMode apply from the next turn on.
func (c *conn) SetModel(model string) error {
	c.mu.Lock()
	c.model = model
	c.mu.Unlock()
	return nil
}

func (c *conn) SetMode(mode string) error {
	c.mu.Lock()
	c.mode = mode
	c.mu.Unlock()
	return nil
}

func (c *conn) Close() error { return c.p.Close() }

func (c *conn) Answer(prompt *nodev1.Item, option, text string) error {
	c.mu.Lock()
	requestID, ok := c.approvals[prompt.Id]
	delete(c.approvals, prompt.Id)
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("prompt %s is no longer pending", prompt.Id)
	}
	return c.p.WriteJSON(outgoingResult{ID: requestID, Result: approvalResult{Decision: option}})
}

func (c *conn) setTurn(id string) {
	c.mu.Lock()
	c.turnID = id
	c.mu.Unlock()
}

func (c *conn) emit(ev driver.Event) { c.events <- ev }

func (c *conn) emitItem(it *nodev1.Item) {
	c.emit(driver.Upsert{Item: proto.Clone(it).(*nodev1.Item)})
}

func (c *conn) handle(line []byte) error {
	var m rpcMessage
	if err := json.Unmarshal(line, &m); err != nil {
		return fmt.Errorf("codex wrote invalid JSON: %w", err)
	}
	switch {
	case m.Method != "" && m.ID != nil:
		return c.serverRequest(m.ID, m.Method, m.Params)
	case m.Method != "":
		return c.notification(m.Method, m.Params)
	default:
		return c.response(&m)
	}
}

func (c *conn) response(m *rpcMessage) error {
	id, err := strconv.ParseInt(string(m.ID), 10, 64)
	if err != nil {
		return fmt.Errorf("codex answered unknown request %s", m.ID)
	}
	c.mu.Lock()
	reply, ok := c.calls[id]
	delete(c.calls, id)
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("codex answered unknown request %d", id)
	}
	if m.Error != nil {
		reply <- rpcResult{err: m.Error}
	} else {
		reply <- rpcResult{result: m.Result}
	}
	return nil
}

func (c *conn) notification(method string, params json.RawMessage) error {
	switch method {
	case "turn/started":
		var n turnNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		c.setTurn(n.Turn.ID)
	case "turn/completed":
		var n turnNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		var err error
		if n.Turn.Status == "failed" {
			err = errors.New("codex turn failed")
			if n.Turn.Error != nil {
				err = errors.New(n.Turn.Error.Message)
			}
		}
		c.emit(driver.TurnEnded{Err: err})
	case "item/started", "item/completed":
		var n itemNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		if it := renderItem(&n.Item, method == "item/completed"); it != nil {
			c.items[it.Id] = it
			c.emitItem(it)
		}
	case "item/agentMessage/delta", "item/reasoning/summaryTextDelta", "item/commandExecution/outputDelta":
		var n deltaNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		if _, ok := c.items[n.ItemID]; ok {
			c.emit(driver.Delta{Item: n.ItemID, Text: n.Delta})
		}
	case "turn/plan/updated":
		var n planNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		c.emitItem(planItem(&n))
	case "error":
		var n errorNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		level, text := nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, n.Error.Message
		if n.WillRetry {
			level, text = nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, n.Error.Message+"（重试中）"
		}
		c.emitItem(notice(level, text))
	case "serverRequest/resolved":
		var n resolvedNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		c.resolved(n.RequestID)
	}
	return nil
}

func (c *conn) serverRequest(id json.RawMessage, method string, params json.RawMessage) error {
	var prompt *nodev1.Prompt
	switch method {
	case "item/commandExecution/requestApproval":
		var p commandApprovalParams
		if err := json.Unmarshal(params, &p); err != nil {
			return err
		}
		prompt = approvalPrompt("允许执行这条命令？", p.ItemID, joinParagraphs(p.Reason, fmt.Sprintf("```sh\n%s\n```", p.Command)))
	case "item/fileChange/requestApproval":
		var p fileChangeApprovalParams
		if err := json.Unmarshal(params, &p); err != nil {
			return err
		}
		prompt = approvalPrompt("允许这些文件改动？", p.ItemID, joinParagraphs(p.Reason, c.changedPaths(p.ItemID)))
	default:
		return c.p.WriteJSON(outgoingError{ID: id, Error: rpcError{Code: -32601, Message: "1molchuan-code does not handle " + method}})
	}
	it := &nodev1.Item{Id: "approval-" + strings.Trim(string(id), `"`), Body: &nodev1.Item_Prompt{Prompt: prompt}}
	c.items[it.Id] = it
	c.mu.Lock()
	c.approvals[it.Id] = id
	c.mu.Unlock()
	c.emitItem(it)
	return nil
}

// resolved cancels a prompt Codex settled without us, e.g. at turn end.
func (c *conn) resolved(requestID json.RawMessage) {
	promptID := "approval-" + strings.Trim(string(requestID), `"`)
	c.mu.Lock()
	_, pending := c.approvals[promptID]
	delete(c.approvals, promptID)
	c.mu.Unlock()
	if !pending {
		return
	}
	it := c.items[promptID]
	it.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
	c.emitItem(it)
}

func (c *conn) changedPaths(itemID string) string {
	it, ok := c.items[itemID]
	if !ok {
		return ""
	}
	var paths []string
	for _, ch := range it.GetTool().GetFileChanges().GetChanges() {
		paths = append(paths, "- `"+ch.Path+"`")
	}
	return strings.Join(paths, "\n")
}

func approvalPrompt(title, toolItem, body string) *nodev1.Prompt {
	return &nodev1.Prompt{
		Kind:     nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
		State:    nodev1.PromptState_PROMPT_STATE_PENDING,
		Title:    title,
		Body:     body,
		ToolItem: toolItem,
		Options: []*nodev1.PromptOption{
			{Id: "accept", Label: "允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			{Id: "acceptForSession", Label: "本会话内总是允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS},
			{Id: "decline", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
		},
	}
}

// renderItem maps a ThreadItem to a timeline item, or nil for kinds the
// timeline does not show. User messages are added by the session itself.
func renderItem(t *threadItem, completed bool) *nodev1.Item {
	it := &nodev1.Item{Id: t.ID}
	switch t.Type {
	case "agentMessage", "plan":
		it.Body = &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: t.Text, Streaming: !completed}}
	case "reasoning":
		text := strings.Join(t.Summary, "\n\n")
		if text == "" {
			var content []string
			json.Unmarshal(t.Content, &content)
			text = strings.Join(content, "\n\n")
		}
		it.Body = &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: text, Streaming: !completed}}
	case "commandExecution":
		call := &nodev1.ToolCall{
			Name:   t.Type,
			Kind:   nodev1.ToolKind_TOOL_KIND_SHELL,
			Title:  t.Command,
			Status: toolStatus(t.Status),
			Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: t.Command, Cwd: t.Cwd, ExitCode: t.ExitCode}},
		}
		if t.AggregatedOutput != nil {
			call.Output = *t.AggregatedOutput
		}
		it.Body = &nodev1.Item_Tool{Tool: call}
	case "fileChange":
		detail := &nodev1.FileChangesDetail{}
		for _, ch := range t.Changes {
			detail.Changes = append(detail.Changes, &nodev1.FileChange{Path: ch.Path, Kind: changeKind(ch.Kind.Type), UnifiedDiff: ch.Diff})
		}
		title := ""
		if len(t.Changes) > 0 {
			title = t.Changes[0].Path
			if n := len(t.Changes) - 1; n > 0 {
				title += fmt.Sprintf(" 等 %d 个文件", n+1)
			}
		}
		it.Body = &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: t.Type, Kind: nodev1.ToolKind_TOOL_KIND_EDIT, Title: title, Status: toolStatus(t.Status),
			Detail: &nodev1.ToolCall_FileChanges{FileChanges: detail},
		}}
	case "mcpToolCall":
		call := &nodev1.ToolCall{
			Name: t.Server + "/" + t.Tool, Kind: nodev1.ToolKind_TOOL_KIND_OTHER, Title: t.Server + " · " + t.Tool,
			Status: toolStatus(t.Status), Input: structOf(t.Arguments),
		}
		if t.Error != nil {
			call.Output = t.Error.Message
		} else if len(t.Result) > 0 {
			call.Output = string(t.Result)
		}
		it.Body = &nodev1.Item_Tool{Tool: call}
	case "webSearch":
		status := nodev1.ToolStatus_TOOL_STATUS_RUNNING
		if completed {
			status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
		}
		it.Body = &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: t.Type, Kind: nodev1.ToolKind_TOOL_KIND_FETCH, Title: t.Query, Status: status}}
	case "contextCompaction":
		it.Body = &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: nodev1.NoticeLevel_NOTICE_LEVEL_INFO, Text: "上下文已压缩"}}
	default:
		return nil
	}
	return it
}

func planItem(n *planNotification) *nodev1.Item {
	list := &nodev1.TodoList{}
	for _, s := range n.Plan {
		state := nodev1.TodoState_TODO_STATE_PENDING
		switch s.Status {
		case "inProgress":
			state = nodev1.TodoState_TODO_STATE_IN_PROGRESS
		case "completed":
			state = nodev1.TodoState_TODO_STATE_COMPLETED
		}
		list.Todos = append(list.Todos, &nodev1.Todo{Text: s.Step, State: state})
	}
	return &nodev1.Item{Id: "plan-" + n.TurnID, Body: &nodev1.Item_Todos{Todos: list}}
}

func toolStatus(s string) nodev1.ToolStatus {
	switch s {
	case "completed":
		return nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	case "failed":
		return nodev1.ToolStatus_TOOL_STATUS_FAILED
	case "declined":
		return nodev1.ToolStatus_TOOL_STATUS_CANCELED
	default:
		return nodev1.ToolStatus_TOOL_STATUS_RUNNING
	}
}

func changeKind(kind string) nodev1.FileChangeKind {
	switch kind {
	case "add":
		return nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
	case "delete":
		return nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE
	default:
		return nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE
	}
}

func structOf(raw json.RawMessage) *structpb.Struct {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	s, _ := structpb.NewStruct(m)
	return s
}

func joinParagraphs(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n\n")
}

func notice(level nodev1.NoticeLevel, text string) *nodev1.Item {
	return &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}
}
