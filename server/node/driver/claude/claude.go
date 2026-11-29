// Package claude drives the claude CLI through its stream-json control
// protocol, the same protocol the Claude Agent SDK speaks.
package claude

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/driver/elicitation"
	"github.com/1molchuan/1molchuan-code/server/node/driver/proc"
)

type Driver struct {
	// Bin is the claude executable.
	Bin string
}

// New runs command, or claude when it is empty.
func New(command string) *Driver { return &Driver{Bin: cmp.Or(command, "claude")} }

func (d *Driver) Interactive() []string { return []string{d.Bin} }

// Agent leaves models and modes to Probe.
func (d *Driver) Agent(ctx context.Context) *nodev1.Agent {
	agent := &nodev1.Agent{
		Id:           "claude",
		Title:        "Claude Code",
		DefaultModel: "default",
		DefaultMode:  "default",
	}
	path, err := exec.LookPath(d.Bin)
	if err == nil {
		agent.Path = path
		agent.Version, err = proc.Version(ctx, path)
	}
	if err != nil {
		agent.UnavailableReason = proc.Unavailable(d.Bin, err)
	}
	return agent
}

func (d *Driver) Start(ctx context.Context, spec driver.Spec) (driver.Conn, error) {
	session := spec.Resume
	if session == "" {
		session = newUUID()
	}
	p, err := proc.StartWithEnv(spec.Cwd, spec.Env, d.Bin, args(spec, session)...)
	if err != nil {
		return nil, err
	}
	c := newConn(p, spec.Settings)
	c.resumed = spec.Resume != ""
	if !spec.Fork {
		c.emit(driver.Handle{Value: session})
	}
	if err := c.initialize(); err != nil {
		p.Close()
		return nil, err
	}
	go c.run()
	return c, nil
}

// args is the command line of a conversation; session is its id, new or
// the one spec.Resume continues.
func args(spec driver.Spec, session string) []string {
	s := spec.Settings
	out := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--input-format", "stream-json",
		"--permission-prompt-tool=stdio",
		"--include-partial-messages",
		// -p hides thinking unless a display is asked for.
		"--thinking-display", "summarized",
	}
	if !asRoot {
		// Lets the conversation switch to bypassPermissions later.
		out = append(out, "--allow-dangerously-skip-permissions")
	}
	if s.Model != "" {
		out = append(out, "--model", s.Model)
	}
	if effort := s.Options[optEffort]; effort != "" && effort != "default" {
		out = append(out, "--effort", effort)
	}
	if fast, ok := s.Options[optFast]; ok {
		out = append(out, "--settings", fmt.Sprintf(`{"fastMode":%t}`, fast == "true"))
	}
	if pm := permissionMode(s); pm != "" {
		out = append(out, "--permission-mode", pm)
	}
	if thinkingOff(s) {
		out = append(out, "--thinking", "disabled")
	}
	if spec.Resume != "" {
		out = append(out, "--resume", session)
		if spec.Fork {
			out = append(out, "--fork-session")
		}
		return out
	}
	return append(out, "--session-id", session)
}

// permissionMode is the CLI's mode for s: plan is a mode there.
func permissionMode(s driver.Settings) string {
	if s.Plan {
		return "plan"
	}
	return s.Mode
}

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// process is what a conn needs of proc.Process.
type process interface {
	WriteJSON(v any) error
	ReadLines(fn func(line []byte) error) error
	Wait() error
	Close() error
}

type pendingPermission struct {
	item        *nodev1.Item
	toolUseID   string
	input       json.RawMessage
	suggestions json.RawMessage
	form        *elicitation.Form
}

type conn struct {
	p       process
	events  chan driver.Event
	err     error
	exited  chan struct{}
	nextID  atomic.Int64
	resumed bool

	mu      sync.Mutex
	pending map[string]pendingPermission
	// Called on the run goroutine with the response to the request of that id.
	waiters map[string]func(*controlResponse)
	// What the CLI runs with as far as this conn knows.
	settings driver.Settings

	// Send holds messages until the CLI is set up, so the first turn runs
	// with the settings.
	sendMu sync.Mutex
	ready  bool
	held   []driver.Input

	// Owned by the run goroutine.
	msgID           string
	blocks          map[int]string      // stream block index → item id
	queued          map[string][]string // message id + block type → streamed item ids awaiting the final block
	tools           map[string]*nodev1.Item
	tasks           map[string]*nodev1.Task
	cost            float64 // the CLI's running total of the conversation's cost
	costInitialized bool
	fastWarning     string // the fast mode warning shown last
}

func newConn(p process, s driver.Settings) *conn {
	return &conn{
		p:        p,
		events:   make(chan driver.Event, 256),
		exited:   make(chan struct{}),
		pending:  make(map[string]pendingPermission),
		waiters:  make(map[string]func(*controlResponse)),
		settings: s,
		blocks:   make(map[int]string),
		queued:   make(map[string][]string),
		tools:    make(map[string]*nodev1.Item),
		tasks:    make(map[string]*nodev1.Task),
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
	close(c.exited)
	close(c.events)
}

// maxClaudeImageBytes matches Anthropic Messages API's 5 MiB per-image limit.
const maxClaudeImageBytes = 5 << 20

var claudeImageTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

func (c *conn) Send(in driver.Input) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if !c.ready {
		c.held = append(c.held, in)
		return nil
	}
	return c.sendWithPriority(in, "")
}

// Steer injects a mid-turn follow-up message with priority="now" into Claude's
// stream-json stdin so it is processed without canceling the active turn.
func (c *conn) Steer(in driver.Input) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if !c.ready {
		return errors.New("claude is still initializing")
	}
	return c.sendWithPriority(in, "now")
}

func (c *conn) send(in driver.Input) error { return c.sendWithPriority(in, "") }

func (c *conn) sendWithPriority(in driver.Input, priority string) error {
	var content any = in.Text
	if len(in.Attachments) > 0 {
		var blocks []any
		var pathOnly []driver.Attachment
		for _, a := range in.Attachments {
			if mime, data, ok := driver.ReadImageBase64Limit(a, claudeImageTypes, maxClaudeImageBytes); ok {
				blocks = append(blocks, imageContentBlock{
					Type:   "image",
					Source: imageSource{Type: "base64", MediaType: mime, Data: data},
				})
			} else {
				pathOnly = append(pathOnly, a)
			}
		}
		// Claude reads the trailing text block for slash commands, so text goes last.
		if text := driver.TextWithFiles(in.Text, pathOnly); text != "" {
			blocks = append(blocks, textContentBlock{Type: "text", Text: text})
		}
		content = blocks
	}
	return c.p.WriteJSON(userInput{
		Type:     "user",
		Message:  userMessage{Role: "user", Content: content},
		Priority: priority,
	})
}

// release sends the messages Send held; it runs once the CLI is set up.
func (c *conn) release() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	c.ready = true
	for _, in := range c.held {
		c.send(in)
	}
	c.held = nil
}

func (c *conn) Interrupt() error {
	return c.control(map[string]any{"subtype": "interrupt"}, c.report)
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
	if perm.form != nil {
		res, err := perm.form.Reply(prompt.GetPrompt(), option)
		if err != nil {
			c.mu.Lock()
			c.pending[requestID] = perm
			c.mu.Unlock()
			return err
		}
		return c.respond(requestID, res)
	}
	var decision any
	switch option {
	case optionAllow:
		input := perm.input
		if questions := prompt.GetPrompt().GetQuestions(); len(questions) > 0 {
			var err error
			if input, err = withAnswers(input, questions); err != nil {
				c.mu.Lock()
				c.pending[requestID] = perm
				c.mu.Unlock()
				return err
			}
		}
		decision = permissionAllow{Behavior: "allow", UpdatedInput: input, ToolUseID: perm.toolUseID}
	case optionAllowAlways:
		decision = permissionAllow{
			Behavior:           "allow",
			UpdatedInput:       perm.input,
			UpdatedPermissions: scopeSuggestionsToSession(perm.suggestions),
			ToolUseID:          perm.toolUseID,
		}
	case optionDeny:
		decision = permissionDeny{Behavior: "deny", Message: firstNonEmpty(text, "用户拒绝了这次操作"), ToolUseID: perm.toolUseID}
	default:
		c.mu.Lock()
		c.pending[requestID] = perm
		c.mu.Unlock()
		return fmt.Errorf("unknown option %q", option)
	}
	return c.respond(requestID, decision)
}

// scopeSuggestionsToSession rewrites destination on every permission suggestion
// to "session" so "本会话内总是允许" never persists rules to user/project disk settings.
func scopeSuggestionsToSession(raw json.RawMessage) json.RawMessage {
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil || len(list) == 0 {
		return raw
	}
	for _, entry := range list {
		if entry != nil {
			entry["destination"] = "session"
		}
	}
	out, err := json.Marshal(list)
	if err != nil {
		return raw
	}
	return out
}

// control sends a control request. then, when not nil, gets its response.
func (c *conn) control(request any, then func(*controlResponse)) error {
	id := fmt.Sprintf("molchuan-%d", c.nextID.Add(1))
	if then != nil {
		c.mu.Lock()
		c.waiters[id] = then
		c.mu.Unlock()
	}
	if err := c.p.WriteJSON(outgoingControlRequest{Type: "control_request", RequestID: id, Request: request}); err != nil {
		if then != nil {
			c.mu.Lock()
			delete(c.waiters, id)
			c.mu.Unlock()
		}
		return err
	}
	return nil
}

// call sends a control request and waits for its response. then, when not
// nil, gets a successful response on the run goroutine before call returns.
func (c *conn) call(request any, then func(json.RawMessage)) error {
	done := make(chan error, 1)
	err := c.control(request, func(r *controlResponse) {
		if r.Subtype == "error" {
			done <- errors.New(r.Error)
			return
		}
		if then != nil {
			then(r.Response)
		}
		done <- nil
	})
	if err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-c.exited:
		return errors.New("claude 已退出")
	}
}

// report shows why the CLI refused a request nobody waits for.
func (c *conn) report(r *controlResponse) {
	if r.Subtype == "error" {
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, r.Error))
	}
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
		c.system(&m, line)
	case "stream_event":
		if m.ParentToolUseID == nil {
			c.streamEvent(m.streamEvent())
		}
	case "assistant":
		// An API error's text is the result's error too.
		if m.ParentToolUseID == nil && !m.IsAPIErrorMessage {
			c.assistant(m.api())
		}
	case "user":
		c.toolResults(m.api())
	case "result":
		if m.ParentToolUseID == nil && (m.Origin == nil || m.Origin.Kind != "task-notification") {
			c.result(&m)
		}
	case "control_request":
		return c.controlRequest(m.RequestID, m.Request)
	case "control_cancel_request":
		c.cancelRequest(m.RequestID)
	case "control_response":
		if m.Response == nil {
			return nil
		}
		c.mu.Lock()
		then, ok := c.waiters[m.Response.RequestID]
		delete(c.waiters, m.Response.RequestID)
		c.mu.Unlock()
		if ok {
			then(m.Response)
		}
	}
	return nil
}

func (c *conn) system(m *message, line []byte) {
	switch m.Subtype {
	case "init":
		c.emit(driver.Handle{Value: m.SessionID})
		if m.PermissionMode != "" {
			c.permissionModeIs(m.PermissionMode, m.Model)
		} else if m.Model != "" {
			c.emit(driver.Selection{ResolvedModel: m.Model})
		}
		c.checkFast(m.FastModeState, m.FastModeDisabledReason)
	case "status":
		if m.PermissionMode != "" {
			c.permissionModeIs(m.PermissionMode, "")
		}
		c.checkFast(m.FastModeState, m.FastModeDisabledReason)
	case "compact_boundary":
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_INFO, "上下文已压缩"))
		c.askContext()
	case "local_command_output":
		var out localCommandOutput
		json.Unmarshal(line, &out)
		c.emitItem(textItem("local-"+ids.New(), "text", out.Content, false))
	case "commands_changed":
		var changed commandsChanged
		json.Unmarshal(line, &changed)
		c.emit(driver.Commands{List: slashCommands(changed.Commands)})
	case "task_started", "task_progress", "task_updated", "task_notification":
		var ev taskEvent
		json.Unmarshal(line, &ev)
		c.task(m.Subtype, &ev)
	case "background_tasks_changed":
		var set backgroundTasks
		json.Unmarshal(line, &set)
		c.backgroundTasks(&set)
	case "api_retry":
		var r apiRetry
		json.Unmarshal(line, &r)
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING,
			fmt.Sprintf("API 请求失败（%s），正在重试 %d/%d", r.Error, r.Attempt, r.MaxRetries)))
	case "informational":
		var info informational
		json.Unmarshal(line, &info)
		level := nodev1.NoticeLevel_NOTICE_LEVEL_INFO
		if info.Level == "warning" {
			level = nodev1.NoticeLevel_NOTICE_LEVEL_WARNING
		}
		c.emitItem(notice(level, info.Content))
	case "permission_denied":
		var denied permissionDenied
		json.Unmarshal(line, &denied)
		it := c.tools[denied.ToolUseID]
		if call := it.GetTool(); call != nil {
			call.Status = nodev1.ToolStatus_TOOL_STATUS_FAILED
			call.Output = firstNonEmpty(denied.DecisionReason, denied.Message)
			c.emitItem(it)
		}
	}
}

// permissionModeIs reports the mode the CLI says it runs in, and the model
// when it tells.
func (c *conn) permissionModeIs(mode, resolvedModel string) {
	if mode == "manual" {
		mode = "default"
	}
	plan := mode == "plan"
	sel := driver.Selection{ResolvedModel: resolvedModel, Plan: &plan}
	c.mu.Lock()
	c.settings.Plan = plan
	if !plan {
		sel.Mode = mode
		c.settings.Mode = mode
	}
	c.mu.Unlock()
	c.emit(sel)
}

// checkFast warns once per reason when fast mode is asked for but off.
func (c *conn) checkFast(state, reason string) {
	warning := ""
	if c.current().Options[optFast] == "true" && state != "" && state != "on" {
		warning = "Fast 未生效：" + firstNonEmpty(reason, state)
	}
	if warning != "" && warning != c.fastWarning {
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, warning))
	}
	c.fastWarning = warning
}

func (c *conn) result(m *message) {
	clear(c.queued)
	var err error
	if m.IsError {
		err = errors.New(firstNonEmpty(strings.Join(m.Errors, "\n"), m.Result, m.Subtype))
	}
	// total_cost_usd is the conversation's so far, the turn's is the growth.
	// On a resumed conversation, the first result carries the historical total,
	// so seed c.cost as baseline rather than billing historical spend to turn 1.
	var cost float64
	if m.TotalCostUSD > 0 {
		if c.resumed && !c.costInitialized {
			c.cost = m.TotalCostUSD
		} else {
			cost = max(m.TotalCostUSD-c.cost, 0)
			c.cost = m.TotalCostUSD
		}
		c.costInitialized = true
	}
	u := m.Usage
	inTok := u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
	outTok := u.OutputTokens
	cacheRead := u.CacheReadInputTokens
	cacheWrite := u.CacheCreationInputTokens
	if inTok == 0 && outTok == 0 && len(m.ModelUsage) > 0 {
		for _, mu := range m.ModelUsage {
			inTok += mu.InputTokens + mu.CacheCreationInputTokens + mu.CacheReadInputTokens
			outTok += mu.OutputTokens
			cacheRead += mu.CacheReadInputTokens
			cacheWrite += mu.CacheCreationInputTokens
		}
	}
	c.emit(driver.TurnEnded{Err: err, Usage: driver.Usage{
		InputTokens:        inTok,
		OutputTokens:       outTok,
		CacheReadTokens:    cacheRead,
		CacheWriteTokens:   cacheWrite,
		CostUSD:            cost,
		GenerationDuration: time.Duration(m.DurationAPIMs) * time.Millisecond,
	}})
	c.askContext()
}

func (c *conn) streamEvent(ev *streamEvent) {
	if ev == nil {
		return
	}
	switch ev.Type {
	case "message_start":
		if ev.Message != nil {
			c.msgID = ev.Message.ID
		}
		clear(c.blocks)
	case "content_block_start":
		if ev.ContentBlock == nil {
			return
		}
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
		if ev.Delta == nil {
			return
		}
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

func (c *conn) controlRequest(id string, raw json.RawMessage) error {
	var req controlRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return c.p.WriteJSON(outgoingControlResponse{
			Type:     "control_response",
			Response: controlError{Subtype: "error", RequestID: id, Error: "invalid control_request: " + err.Error()},
		})
	}
	switch req.Subtype {
	case "can_use_tool":
		it := permissionPrompt(id, &req)
		c.mu.Lock()
		c.pending[id] = pendingPermission{item: it, toolUseID: req.ToolUseID, input: req.Input, suggestions: req.Suggestions}
		c.mu.Unlock()
		c.emitItem(it)
		return nil
	case "elicitation":
		form, err := elicitation.Parse(raw, "Claude 想问你")
		if err != nil {
			return c.respond(id, elicitation.Cancel())
		}
		it := promptItem(id, form.Prompt)
		c.mu.Lock()
		c.pending[id] = pendingPermission{item: it, form: form}
		c.mu.Unlock()
		c.emitItem(it)
		return nil
	case "request_user_dialog":
		return c.respond(id, map[string]any{"behavior": "cancelled"})
	case "remote_tool_call", "remote_plumbing_call", "remote_tools_probe", "remote_tools_reannounce":
		return nil
	default:
		return c.p.WriteJSON(outgoingControlResponse{
			Type:     "control_response",
			Response: controlError{Subtype: "error", RequestID: id, Error: "1molchuan-code does not handle " + req.Subtype},
		})
	}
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
