// Package acp drives any agent that speaks the Agent Client Protocol over
// stdio: Antigravity (agy acp), Gemini CLI, OpenCode, Copilot and others.
package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/internal/version"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/driver/diff"
	"github.com/1molchuan/1molchuan-code/server/node/driver/proc"
	"github.com/1molchuan/1molchuan-code/server/node/driver/rpc"
)

// Agent is how to launch one ACP agent.
type Agent struct {
	ID      string
	Title   string
	Command string
	Args    []string
}

// Agents are the ACP agents a node offers when their CLI is installed.
var Agents = []Agent{
	{ID: "antigravity", Title: "Antigravity", Command: "agy", Args: []string{"acp"}},
	{ID: "gemini", Title: "Gemini CLI", Command: "gemini", Args: []string{"--acp"}},
	{ID: "opencode", Title: "OpenCode", Command: "opencode", Args: []string{"acp"}},
	{ID: "copilot", Title: "GitHub Copilot", Command: "copilot", Args: []string{"--acp"}},
}

type Driver struct{ agent Agent }

func New(a Agent) *Driver { return &Driver{agent: a} }

// Agent reports the CLI's version. Models and modes are negotiated per
// conversation, so they arrive as driver.Options once one starts.
func (d *Driver) Agent(ctx context.Context) *nodev1.Agent {
	agent := &nodev1.Agent{Id: d.agent.ID, Title: d.agent.Title}
	v, err := proc.Version(ctx, d.agent.Command)
	if err != nil {
		agent.UnavailableReason = fmt.Sprintf("无法运行 %s：%v", d.agent.Command, err)
		return agent
	}
	agent.Version = v
	return agent
}

func (d *Driver) Interactive() []string { return []string{d.agent.Command} }

func (d *Driver) Start(ctx context.Context, spec driver.Spec) (driver.Conn, error) {
	p, err := proc.Start(spec.Cwd, d.agent.Command, d.agent.Args...)
	if err != nil {
		return nil, err
	}
	c := newConn(p, p.Exited(), spec)
	c.p = p
	go c.run()
	c.goEmit(c.handshake)
	return c, nil
}

type conn struct {
	p      *proc.Process
	peer   *rpc.Peer
	spec   driver.Spec
	events chan driver.Event
	err    error

	// emitters counts the goroutines besides run that may emit; run closes
	// events only after they are done.
	emitters sync.WaitGroup
	ready    chan struct{}
	readyErr error
	failed   atomic.Pointer[error]
	// loading is set while session/load replays history the session already has.
	loading   atomic.Bool
	sessionID string // written before ready is closed

	mu          sync.Mutex
	approvals   map[string]json.RawMessage // prompt item id → JSON-RPC request id
	options     driver.Options
	modelConfig string // id of the config option choosing the model, if the agent has one
	stream      *stream

	// planID names the plan item of the current turn.
	planID atomic.Pointer[string]

	// Owned by the run goroutine.
	tools map[string]*nodev1.Item
}

// stream is the text or thought item chunks are being appended to.
type stream struct {
	id        string
	kind      string // "text" or "thought"
	messageID string
	text      strings.Builder
}

func newConn(w rpc.Writer, exited <-chan struct{}, spec driver.Spec) *conn {
	return &conn{
		peer:      rpc.New(w, exited, "2.0"),
		spec:      spec,
		events:    make(chan driver.Event, 256),
		ready:     make(chan struct{}),
		approvals: make(map[string]json.RawMessage),
		tools:     make(map[string]*nodev1.Item),
	}
}

func (c *conn) Events() <-chan driver.Event { return c.events }
func (c *conn) Err() error                  { return c.err }

func (c *conn) run() {
	readErr := c.p.ReadLines(func(line []byte) error { return c.peer.Dispatch(line, c) })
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
	if err := c.openSession(); err != nil {
		c.failed.Store(&err)
		c.readyErr = err
		close(c.ready)
		c.p.Close()
		return
	}
	close(c.ready)
	c.emit(driver.Handle{Value: c.sessionID})
	c.mu.Lock()
	opts := c.options
	c.mu.Unlock()
	c.emit(opts)
}

func (c *conn) openSession() error {
	raw, err := c.peer.Call("initialize", initializeParams{
		ProtocolVersion: protocolVersion,
		ClientInfo:      implementation{Name: "molchuan", Title: "1molchuan-code", Version: version.Version},
	})
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	var init initializeResult
	if err := json.Unmarshal(raw, &init); err != nil {
		return err
	}
	var setup sessionSetup
	switch {
	case c.spec.Resume != "" && init.AgentCapabilities.LoadSession:
		c.loading.Store(true)
		raw, err = c.peer.Call("session/load", loadSessionParams{SessionID: c.spec.Resume, Cwd: c.spec.Cwd, McpServers: []any{}})
		c.loading.Store(false)
		setup.SessionID = c.spec.Resume
	default:
		if c.spec.Resume != "" {
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "这个智能体不能恢复之前的对话，已开始新的对话"))
		}
		raw, err = c.peer.Call("session/new", newSessionParams{Cwd: c.spec.Cwd, McpServers: []any{}})
	}
	if err != nil {
		return fmt.Errorf("open session: %w", err)
	}
	if err := json.Unmarshal(raw, &setup); err != nil {
		return err
	}
	if setup.SessionID == "" {
		setup.SessionID = c.spec.Resume
	}
	c.sessionID = setup.SessionID
	c.mu.Lock()
	c.learnModes(setup.Modes)
	c.learnModels(setup.ConfigOptions, setup.Models)
	model, mode := c.options.Model, c.options.Mode
	c.mu.Unlock()
	if c.spec.Model != "" && c.spec.Model != model {
		if err := c.selectModel(c.spec.Model); err != nil {
			return err
		}
	}
	if c.spec.Mode != "" && c.spec.Mode != mode {
		if err := c.selectMode(c.spec.Mode); err != nil {
			return err
		}
	}
	return nil
}

// learnModes and learnModels record what the agent offers; c.mu is held.
func (c *conn) learnModes(m *modeState) {
	if m == nil {
		return
	}
	c.options.Modes = nil
	for _, mode := range m.AvailableModes {
		c.options.Modes = append(c.options.Modes, &nodev1.AgentMode{Id: mode.ID, Title: mode.Name, Description: mode.Description})
	}
	c.options.Mode = m.CurrentModeID
}

func (c *conn) learnModels(config []configOption, legacy *modelState) {
	for _, opt := range config {
		if opt.Type != "select" || (opt.Category != "model" && opt.ID != "model") {
			continue
		}
		c.modelConfig = opt.ID
		c.options.Models = nil
		var options []selectOption
		json.Unmarshal(opt.Options, &options)
		for _, o := range options {
			for _, leaf := range append([]selectOption{o}, o.Options...) {
				if leaf.Value != "" {
					c.options.Models = append(c.options.Models, &nodev1.AgentModel{Id: leaf.Value, Title: leaf.Name, Description: leaf.Description})
				}
			}
		}
		json.Unmarshal(opt.CurrentValue, &c.options.Model)
		return
	}
	if legacy != nil && c.modelConfig == "" {
		c.options.Models = nil
		for _, m := range legacy.AvailableModels {
			c.options.Models = append(c.options.Models, &nodev1.AgentModel{Id: m.ModelID, Title: m.Name, Description: m.Description})
		}
		c.options.Model = legacy.CurrentModelID
	}
}

func (c *conn) selectModel(model string) error {
	var err error
	if c.modelConfig != "" {
		var raw json.RawMessage
		raw, err = c.peer.Call("session/set_config_option", setConfigOptionParams{SessionID: c.sessionID, ConfigID: c.modelConfig, Value: model})
		if err == nil {
			var res configOptionUpdate
			json.Unmarshal(raw, &res)
			c.mu.Lock()
			c.learnModels(res.ConfigOptions, nil)
			c.mu.Unlock()
		}
	} else {
		_, err = c.peer.Call("session/set_model", setModelParams{SessionID: c.sessionID, ModelID: model})
		if err == nil {
			c.mu.Lock()
			c.options.Model = model
			c.mu.Unlock()
		}
	}
	if err != nil {
		return fmt.Errorf("select model %s: %w", model, err)
	}
	return nil
}

func (c *conn) selectMode(mode string) error {
	if _, err := c.peer.Call("session/set_mode", setModeParams{SessionID: c.sessionID, ModeID: mode}); err != nil {
		return fmt.Errorf("select mode %s: %w", mode, err)
	}
	c.mu.Lock()
	c.options.Mode = mode
	c.mu.Unlock()
	return nil
}

func (c *conn) Send(text string) error {
	c.goEmit(func() {
		<-c.ready
		if c.readyErr != nil {
			return
		}
		planID := "plan-" + ids.New()
		c.planID.Store(&planID)
		raw, err := c.peer.Call("session/prompt", promptParams{SessionID: c.sessionID, Prompt: []textBlock{{Type: "text", Text: text}}})
		c.endStream()
		if err != nil {
			c.emit(driver.TurnEnded{Err: err})
			return
		}
		var res promptResult
		json.Unmarshal(raw, &res)
		c.emit(driver.TurnEnded{Err: stopError(res.StopReason)})
	})
	return nil
}

func stopError(reason string) error {
	switch reason {
	case "end_turn", "cancelled":
		return nil
	case "refusal":
		return errors.New("智能体拒绝了这个请求")
	case "max_tokens":
		return errors.New("回复达到了长度上限")
	case "max_turn_requests":
		return errors.New("达到了单轮的请求上限")
	default:
		return fmt.Errorf("回合结束：%s", reason)
	}
}

// Interrupt cancels the turn; ACP has the client settle the permission
// requests still open as cancelled.
func (c *conn) Interrupt() error {
	c.mu.Lock()
	pending := c.approvals
	c.approvals = make(map[string]json.RawMessage)
	c.mu.Unlock()
	for _, id := range pending {
		if err := c.peer.Reply(id, permissionResult{Outcome: permissionOutcome{Outcome: "cancelled"}}); err != nil {
			return err
		}
	}
	return c.peer.Notify("session/cancel", sessionParams{SessionID: c.sessionID})
}

func (c *conn) SetModel(model string) error {
	c.goEmit(func() {
		<-c.ready
		if err := c.selectModel(model); err != nil {
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, err.Error()))
		}
		c.emitOptions()
	})
	return nil
}

func (c *conn) SetMode(mode string) error {
	c.goEmit(func() {
		<-c.ready
		if err := c.selectMode(mode); err != nil {
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, err.Error()))
		}
		c.emitOptions()
	})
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
	return c.peer.Reply(requestID, permissionResult{Outcome: permissionOutcome{Outcome: "selected", OptionID: option}})
}

func (c *conn) emit(ev driver.Event) { c.events <- ev }

func (c *conn) emitItem(it *nodev1.Item) {
	c.emit(driver.Upsert{Item: proto.Clone(it).(*nodev1.Item)})
}

func (c *conn) emitOptions() {
	c.mu.Lock()
	opts := c.options
	c.mu.Unlock()
	c.emit(opts)
}

// Request handles the agent asking the client. Only permission is handled;
// the client advertised no file system or terminal.
func (c *conn) Request(id json.RawMessage, method string, params json.RawMessage) error {
	if method != "session/request_permission" {
		return c.peer.ReplyError(id, rpc.MethodNotFound, "1molchuan-code does not handle "+method)
	}
	var p permissionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return err
	}
	c.endStream()
	call := c.updateTool(&p.ToolCall)
	prompt := &nodev1.Prompt{
		Kind:     nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
		State:    nodev1.PromptState_PROMPT_STATE_PENDING,
		Title:    "允许" + firstNonEmpty(call.Title, call.Name, "这个操作") + "？",
		ToolItem: p.ToolCall.ToolCallID,
		Body:     approvalBody(call),
	}
	for _, o := range p.Options {
		prompt.Options = append(prompt.Options, &nodev1.PromptOption{Id: o.OptionID, Label: o.Name, Kind: optionKind(o.Kind)})
	}
	it := &nodev1.Item{Id: "perm-" + rpc.Key(id), Body: &nodev1.Item_Prompt{Prompt: prompt}}
	c.mu.Lock()
	c.approvals[it.Id] = id
	c.mu.Unlock()
	c.emitItem(it)
	return nil
}

// Notification handles session/update, the agent reporting on a turn.
func (c *conn) Notification(method string, params json.RawMessage) error {
	if method != "session/update" || c.loading.Load() {
		return nil
	}
	var n sessionNotification
	if err := json.Unmarshal(params, &n); err != nil {
		return err
	}
	var kind updateKind
	if err := json.Unmarshal(n.Update, &kind); err != nil {
		return err
	}
	switch kind.SessionUpdate {
	case "agent_message_chunk", "agent_thought_chunk":
		var chunk contentChunk
		if err := json.Unmarshal(n.Update, &chunk); err != nil {
			return err
		}
		if chunk.Content.Type == "text" {
			c.appendStream(strings.TrimSuffix(strings.TrimPrefix(kind.SessionUpdate, "agent_"), "_chunk"), chunk.MessageID, chunk.Content.Text)
		}
	case "tool_call", "tool_call_update":
		var u toolCallUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			return err
		}
		c.endStream()
		c.updateTool(&u)
		c.emitItem(c.tools[u.ToolCallID])
	case "plan":
		var u planUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			return err
		}
		c.endStream()
		c.emitItem(planItem(*c.planID.Load(), &u))
	case "current_mode_update":
		var u modeUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			return err
		}
		c.mu.Lock()
		c.options.Mode = u.CurrentModeID
		c.mu.Unlock()
		c.emitOptions()
	case "config_option_update":
		var u configOptionUpdate
		if err := json.Unmarshal(n.Update, &u); err != nil {
			return err
		}
		c.mu.Lock()
		c.learnModels(u.ConfigOptions, nil)
		c.mu.Unlock()
		c.emitOptions()
	}
	return nil
}

// appendStream adds a chunk to the open text or thought item, opening a new
// one when the kind or the message changes. The stream is shared with the
// goroutine that ends turns, so it changes under c.mu; events go out after
// the lock is released, since the session may be waiting on it.
func (c *conn) appendStream(kind, messageID, text string) {
	var events []driver.Event
	c.mu.Lock()
	s := c.stream
	if s == nil || s.kind != kind || (messageID != "" && messageID != s.messageID) {
		if s != nil {
			events = append(events, driver.Upsert{Item: streamItem(s, false)})
		}
		s = &stream{id: "acp-" + ids.New(), kind: kind, messageID: messageID}
		c.stream = s
		events = append(events, driver.Upsert{Item: streamItem(s, true)})
	}
	s.text.WriteString(text)
	c.mu.Unlock()
	for _, ev := range append(events, driver.Delta{Item: s.id, Text: text}) {
		c.emit(ev)
	}
}

// endStream finishes the open text or thought item, if any.
func (c *conn) endStream() {
	c.mu.Lock()
	s := c.stream
	c.stream = nil
	var final *nodev1.Item
	if s != nil {
		final = streamItem(s, false)
	}
	c.mu.Unlock()
	if final != nil {
		c.emit(driver.Upsert{Item: final})
	}
}

func streamItem(s *stream, streaming bool) *nodev1.Item {
	if s.kind == "thought" {
		return &nodev1.Item{Id: s.id, Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: s.text.String(), Streaming: streaming}}}
	}
	return &nodev1.Item{Id: s.id, Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: s.text.String(), Streaming: streaming}}}
}

// updateTool merges a tool call or an update of one into the tool's item.
func (c *conn) updateTool(u *toolCallUpdate) *nodev1.ToolCall {
	it, ok := c.tools[u.ToolCallID]
	if !ok {
		it = &nodev1.Item{Id: u.ToolCallID, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Kind:   nodev1.ToolKind_TOOL_KIND_OTHER,
			Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
		}}}
		c.tools[u.ToolCallID] = it
	}
	call := it.GetTool()
	if u.Kind != nil {
		call.Kind = toolKind(*u.Kind)
		call.Name = *u.Kind
	}
	if u.Name != nil {
		call.Name = *u.Name
	}
	if u.Title != nil {
		call.Title = *u.Title
	}
	if u.Status != nil {
		call.Status = toolStatus(*u.Status)
	}
	if len(u.RawInput) > 0 {
		call.Input = structOf(u.RawInput)
		if call.Kind == nodev1.ToolKind_TOOL_KIND_SHELL {
			var in struct {
				Command any `json:"command"`
			}
			json.Unmarshal(u.RawInput, &in)
			call.Detail = &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: commandText(in.Command, call.Title)}}
		}
	}
	if u.Content != nil {
		applyContent(call, *u.Content)
	}
	if call.Output == "" && len(u.RawOutput) > 0 && string(u.RawOutput) != "null" {
		call.Output = rawText(u.RawOutput)
	}
	return call
}

// applyContent replaces the call's output and file changes with content.
func applyContent(call *nodev1.ToolCall, content []toolContent) {
	var out []string
	var changes []*nodev1.FileChange
	for _, tc := range content {
		switch tc.Type {
		case "content":
			if tc.Content != nil && tc.Content.Type == "text" {
				out = append(out, tc.Content.Text)
			}
		case "diff":
			change := &nodev1.FileChange{Path: tc.Path, Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE}
			old := ""
			if tc.OldText == nil {
				change.Kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
			} else {
				old = *tc.OldText
			}
			change.UnifiedDiff = diff.Unified(tc.Path, old, tc.NewText)
			changes = append(changes, change)
		}
	}
	call.Output = strings.Join(out, "\n")
	if len(changes) > 0 {
		call.Detail = &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{Changes: changes}}
	}
}

func approvalBody(call *nodev1.ToolCall) string {
	if changes := call.GetFileChanges().GetChanges(); len(changes) > 0 {
		var b strings.Builder
		for _, ch := range changes {
			fmt.Fprintf(&b, "```diff\n%s```\n", ch.UnifiedDiff)
		}
		return b.String()
	}
	if cmd := call.GetShell().GetCommand(); cmd != "" {
		return fmt.Sprintf("```sh\n%s\n```", cmd)
	}
	if call.Input != nil {
		pretty, _ := json.MarshalIndent(call.Input.AsMap(), "", "  ")
		return fmt.Sprintf("```json\n%s\n```", pretty)
	}
	return ""
}

func planItem(id string, u *planUpdate) *nodev1.Item {
	list := &nodev1.TodoList{}
	for _, e := range u.Entries {
		state := nodev1.TodoState_TODO_STATE_PENDING
		switch e.Status {
		case "in_progress":
			state = nodev1.TodoState_TODO_STATE_IN_PROGRESS
		case "completed":
			state = nodev1.TodoState_TODO_STATE_COMPLETED
		}
		list.Todos = append(list.Todos, &nodev1.Todo{Text: e.Content, State: state})
	}
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Todos{Todos: list}}
}

func toolKind(kind string) nodev1.ToolKind {
	switch kind {
	case "execute":
		return nodev1.ToolKind_TOOL_KIND_SHELL
	case "read":
		return nodev1.ToolKind_TOOL_KIND_READ
	case "edit", "delete", "move":
		return nodev1.ToolKind_TOOL_KIND_EDIT
	case "search":
		return nodev1.ToolKind_TOOL_KIND_SEARCH
	case "fetch":
		return nodev1.ToolKind_TOOL_KIND_FETCH
	default:
		return nodev1.ToolKind_TOOL_KIND_OTHER
	}
}

func toolStatus(status string) nodev1.ToolStatus {
	switch status {
	case "completed":
		return nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	case "failed":
		return nodev1.ToolStatus_TOOL_STATUS_FAILED
	default:
		return nodev1.ToolStatus_TOOL_STATUS_RUNNING
	}
}

func optionKind(kind string) nodev1.PromptOptionKind {
	switch kind {
	case "allow_once":
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE
	case "allow_always":
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS
	case "reject_once", "reject_always":
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY
	default:
		return nodev1.PromptOptionKind_PROMPT_OPTION_KIND_CHOICE
	}
}

// commandText renders a shell command given as a string or an argv list.
func commandText(cmd any, fallback string) string {
	switch v := cmd.(type) {
	case string:
		return v
	case []any:
		parts := make([]string, len(v))
		for i, p := range v {
			parts[i] = fmt.Sprint(p)
		}
		return strings.Join(parts, " ")
	default:
		return fallback
	}
}

// rawText shows a raw tool output: strings as they are, anything else as JSON.
func rawText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func structOf(raw json.RawMessage) *structpb.Struct {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	s, _ := structpb.NewStruct(m)
	return s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func notice(level nodev1.NoticeLevel, text string) *nodev1.Item {
	return &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}
}
