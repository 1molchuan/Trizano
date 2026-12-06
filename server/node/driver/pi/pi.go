// Package pi drives the Pi CLI natively over `pi --mode rpc` JSONL stdio.
package pi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/driver/proc"
)

var piImageTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

type Driver struct {
	// Bin is the pi executable.
	Bin string
	// GuardPath is the materialized trizano-guard.js path attached in ask/read-only modes.
	GuardPath string
}

// New runs command, or pi when it is empty.
func New(guardPath, command string) *Driver {
	return &Driver{
		Bin:       cmp.Or(command, "pi"),
		GuardPath: guardPath,
	}
}

func (d *Driver) Interactive() []string { return []string{d.Bin} }

// Agent reports Pi's installed binary and version; models and commands come from Probe.
func (d *Driver) Agent(ctx context.Context) *nodev1.Agent {
	agent := &nodev1.Agent{
		Id:          "pi",
		Title:       "Pi",
		DefaultMode: modeDefault,
	}
	path, err := exec.LookPath(d.Bin)
	if err == nil {
		agent.Path = filepath.ToSlash(path)
		agent.Version, err = proc.Version(ctx, path)
	}
	if err != nil {
		agent.UnavailableReason = proc.Unavailable(d.Bin, err)
	}
	return agent
}

func (d *Driver) Start(ctx context.Context, spec driver.Spec) (driver.Conn, error) {
	mode := effectiveMode(spec.Settings.Mode, spec.ReadOnly)
	args := []string{"--mode", "rpc", "--no-themes"}
	if spec.Resume != "" {
		if spec.Fork {
			args = append(args, "--fork", spec.Resume)
		} else {
			args = append(args, "--session", spec.Resume)
		}
	}
	if spec.Settings.Model != "" {
		if provider, modelID, ok := splitModel(spec.Settings.Model); ok {
			args = append(args, "--provider", provider, "--model", modelID)
		} else {
			args = append(args, "--model", spec.Settings.Model)
		}
	}
	if lvl := spec.Settings.Options[optThinking]; lvl != "" {
		args = append(args, "--thinking", lvl)
	}

	env := append([]string(nil), spec.Env...)
	if mode == modeAsk || mode == modeReadOnly {
		if d.GuardPath == "" {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "pi guard extension path is not configured")
		}
		args = append(args, "-e", d.GuardPath)
		env = append(env, "TRIZANO_PI_MODE="+mode)
	}

	p, err := proc.StartWithEnv(spec.Cwd, env, d.Bin, args...)
	if err != nil {
		return nil, connect.Errorf(connect.CodeUnavailable, "start pi: %v", err)
	}
	c := newConn(p, spec, mode)
	if err := c.initialize(); err != nil {
		p.Close()
		return nil, err
	}
	go c.run()
	return c, nil
}

func effectiveMode(mode string, readOnly bool) string {
	if readOnly {
		return modeReadOnly
	}
	if mode == "" {
		return modeDefault
	}
	return mode
}

type pendingUI struct {
	item       *nodev1.Item
	method     string
	toolCallID string
}

type streamBlock struct {
	id   string
	kind string
}

type conn struct {
	p        *proc.Process
	events   chan driver.Event
	err      error
	exited   chan struct{}
	nextID   atomic.Int64
	mode     string
	readOnly bool

	mu       sync.Mutex
	settings driver.Settings
	waiters  map[string]func(*rpcEnvelope)
	pending  map[string]pendingUI

	// Turn state (guarded by mu).
	turnActive     bool
	turnUsage      driver.Usage
	lastStopReason string
	lastErrorMsg   string
	contextWindow  int64

	// Send holds inputs until startup get_state/get_commands finish.
	sendMu sync.Mutex
	ready  bool
	held   []driver.Input

	// Owned by the run goroutine.
	msgSeq int
	blocks map[int]streamBlock
	tools  map[string]*nodev1.Item
}

func newConn(p *proc.Process, spec driver.Spec, mode string) *conn {
	s := spec.Settings
	s.Mode = mode
	return &conn{
		p:        p,
		events:   make(chan driver.Event, 256),
		exited:   make(chan struct{}),
		mode:     mode,
		readOnly: spec.ReadOnly,
		settings: s,
		waiters:  make(map[string]func(*rpcEnvelope)),
		pending:  make(map[string]pendingUI),
		blocks:   make(map[int]streamBlock),
		tools:    make(map[string]*nodev1.Item),
	}
}

func (c *conn) Events() <-chan driver.Event { return c.events }
func (c *conn) Err() error                  { return c.err }
func (c *conn) Close() error                { return c.p.Close() }

func (c *conn) emit(ev driver.Event) { c.events <- ev }

func (c *conn) emitItem(it *nodev1.Item) {
	c.emit(driver.Upsert{Item: proto.Clone(it).(*nodev1.Item)})
}

func (c *conn) initialize() error {
	return errors.Join(
		c.request("get_state", nil, func(resp *rpcEnvelope) {
			if !resp.Success {
				c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, resp.Error))
				return
			}
			var st stateData
			if err := json.Unmarshal(resp.Data, &st); err != nil {
				return
			}
			if st.SessionFile != "" {
				c.emit(driver.Handle{Value: st.SessionFile})
			}
			sel := driver.Selection{Mode: c.mode}
			if st.Model != nil {
				sel.Model = modelKey(st.Model.Provider, st.Model.ID)
				c.mu.Lock()
				c.contextWindow = st.Model.ContextWindow
				c.settings.Model = sel.Model
				c.mu.Unlock()
			}
			if st.ThinkingLevel != "" {
				sel.Options = map[string]string{optThinking: st.ThinkingLevel}
				c.mu.Lock()
				if c.settings.Options == nil {
					c.settings.Options = make(map[string]string)
				}
				c.settings.Options[optThinking] = st.ThinkingLevel
				c.mu.Unlock()
			}
			c.emit(sel)
		}),
		c.request("get_commands", nil, func(resp *rpcEnvelope) {
			if resp.Success {
				var cmds commandsData
				if json.Unmarshal(resp.Data, &cmds) == nil {
					c.emit(driver.Commands{List: slashCommands(cmds.Commands)})
				}
			}
			c.release()
		}),
	)
}

func (c *conn) run() {
	readErr := c.p.ReadLines(c.handle)
	if readErr != nil {
		c.p.Close()
	}
	c.err = errors.Join(readErr, c.p.Wait())
	close(c.exited)
	close(c.events)
}

func (c *conn) Send(in driver.Input) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	c.beginTurn()
	if !c.ready {
		c.held = append(c.held, in)
		return nil
	}
	if err := c.sendPrompt(in); err != nil {
		c.mu.Lock()
		c.turnActive = false
		c.mu.Unlock()
		return err
	}
	return nil
}

func (c *conn) beginTurn() {
	c.mu.Lock()
	c.turnActive = true
	c.turnUsage = driver.Usage{}
	c.lastStopReason = ""
	c.lastErrorMsg = ""
	c.mu.Unlock()
}

func (c *conn) release() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	c.ready = true
	for _, in := range c.held {
		if err := c.sendPrompt(in); err != nil {
			c.finishTurn(err)
		}
	}
	c.held = nil
}

func (c *conn) sendPrompt(in driver.Input) error {
	var images []imageContent
	var pathOnly []driver.Attachment
	for _, a := range in.Attachments {
		if mime, data, ok := driver.ReadImageBase64(a, piImageTypes); ok {
			images = append(images, imageContent{Type: "image", Data: data, MimeType: mime})
		} else {
			pathOnly = append(pathOnly, a)
		}
	}
	fields := map[string]any{
		"message": driver.TextWithFiles(in.Text, pathOnly),
	}
	if len(images) > 0 {
		fields["images"] = images
	}
	return c.request("prompt", fields, func(resp *rpcEnvelope) {
		if !resp.Success {
			c.finishTurn(connect.Errorf(connect.CodeFailedPrecondition, "pi prompt: %s", resp.Error))
			return
		}
		var pd promptData
		if len(resp.Data) > 0 && json.Unmarshal(resp.Data, &pd) == nil && pd.Disposition == "handled" {
			c.finishTurn(nil)
		}
	})
}

func (c *conn) Interrupt() error {
	return c.request("abort", nil, nil)
}

func (c *conn) Answer(prompt *nodev1.Item, option, text string) error {
	reqID := strings.TrimPrefix(prompt.Id, "ui-")
	c.mu.Lock()
	p, ok := c.pending[reqID]
	delete(c.pending, reqID)
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("prompt %s: %w", prompt.Id, driver.ErrPromptNotPending)
	}

	var resp map[string]any
	switch p.method {
	case "confirm":
		switch option {
		case optionAllow:
			resp = map[string]any{"type": "extension_ui_response", "id": reqID, "confirmed": true}
		case optionDeny:
			resp = map[string]any{"type": "extension_ui_response", "id": reqID, "confirmed": false}
		default:
			c.restorePending(reqID, p)
			return connect.Errorf(connect.CodeInvalidArgument, "unknown option %q", option)
		}
	case "select", "input", "editor":
		switch option {
		case optionAllow:
			val := text
			if qs := prompt.GetPrompt().GetQuestions(); len(qs) > 0 && len(qs[0].Answer) > 0 {
				val = strings.Join(qs[0].Answer, "\n")
			}
			resp = map[string]any{"type": "extension_ui_response", "id": reqID, "value": val}
		case optionDeny:
			resp = map[string]any{"type": "extension_ui_response", "id": reqID, "cancelled": true}
		default:
			c.restorePending(reqID, p)
			return connect.Errorf(connect.CodeInvalidArgument, "unknown option %q", option)
		}
	default:
		return connect.Errorf(connect.CodeInternal, "unsupported extension_ui_request method %q", p.method)
	}
	return c.p.WriteJSON(resp)
}

func (c *conn) restorePending(reqID string, p pendingUI) {
	c.mu.Lock()
	c.pending[reqID] = p
	c.mu.Unlock()
}

func (c *conn) Apply(next driver.Settings) <-chan error {
	done := make(chan error, 1)
	go func() { done <- c.apply(next) }()
	return done
}

func (c *conn) apply(next driver.Settings) error {
	wantMode := effectiveMode(next.Mode, c.readOnly)
	if wantMode != c.mode {
		return driver.ErrRestart
	}
	c.mu.Lock()
	prev := c.settings
	c.mu.Unlock()

	if next.Model != "" && next.Model != prev.Model {
		provider, modelID, ok := splitModel(next.Model)
		if !ok {
			return connect.Errorf(connect.CodeInvalidArgument, "invalid pi model %q", next.Model)
		}
		err := c.call("set_model", map[string]any{"provider": provider, "modelId": modelID}, func(data json.RawMessage) {
			var m modelInfo
			if json.Unmarshal(data, &m) == nil {
				c.mu.Lock()
				c.contextWindow = m.ContextWindow
				c.mu.Unlock()
			}
			c.emit(driver.Selection{Model: next.Model})
		})
		if err != nil {
			return err
		}
	}

	if nextLvl := next.Options[optThinking]; nextLvl != "" && nextLvl != prev.Options[optThinking] {
		err := c.call("set_thinking_level", map[string]any{"level": nextLvl}, func(json.RawMessage) {
			c.emit(driver.Selection{Options: map[string]string{optThinking: nextLvl}})
		})
		if err != nil {
			return err
		}
	}

	c.mu.Lock()
	c.settings = next
	c.settings.Mode = c.mode
	c.mu.Unlock()
	return nil
}

func (c *conn) request(typ string, fields map[string]any, then func(*rpcEnvelope)) error {
	id := fmt.Sprintf("trizano-%d", c.nextID.Add(1))
	payload := map[string]any{"id": id, "type": typ}
	for k, v := range fields {
		payload[k] = v
	}
	if then != nil {
		c.mu.Lock()
		c.waiters[id] = then
		c.mu.Unlock()
	}
	if err := c.p.WriteJSON(payload); err != nil {
		if then != nil {
			c.mu.Lock()
			delete(c.waiters, id)
			c.mu.Unlock()
		}
		return err
	}
	return nil
}

func (c *conn) call(typ string, fields map[string]any, then func(json.RawMessage)) error {
	done := make(chan error, 1)
	err := c.request(typ, fields, func(resp *rpcEnvelope) {
		if !resp.Success {
			done <- connect.Errorf(connect.CodeFailedPrecondition, "pi %s: %s", resp.Command, resp.Error)
			return
		}
		if then != nil {
			then(resp.Data)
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
		return connect.NewError(connect.CodeUnavailable, "pi 已退出")
	}
}

func (c *conn) handle(line []byte) error {
	var rec rpcRecord
	if err := json.Unmarshal(line, &rec); err != nil {
		return connect.Errorf(connect.CodeInternal, "pi wrote invalid JSON: %v", err)
	}
	if rec.Type == "extension_ui_request" {
		var req extensionUIRequest
		if err := json.Unmarshal(line, &req); err != nil {
			return connect.Errorf(connect.CodeInternal, "pi wrote invalid extension_ui_request: %v", err)
		}
		c.handleUIRequest(&req)
		return nil
	}

	var env rpcEnvelope
	if err := json.Unmarshal(line, &env); err != nil {
		return connect.Errorf(connect.CodeInternal, "pi wrote invalid event JSON: %v", err)
	}
	switch env.Type {
	case "response":
		c.mu.Lock()
		then, ok := c.waiters[env.ID]
		delete(c.waiters, env.ID)
		c.mu.Unlock()
		if ok {
			then(&env)
		}
	case "thinking_level_changed":
		if env.Level != "" {
			c.mu.Lock()
			if c.settings.Options == nil {
				c.settings.Options = make(map[string]string)
			}
			c.settings.Options[optThinking] = env.Level
			c.mu.Unlock()
			c.emit(driver.Selection{Options: map[string]string{optThinking: env.Level}})
		}
	case "message_start":
		if env.Message != nil && env.Message.Role == "assistant" {
			c.msgSeq++
			clear(c.blocks)
		}
	case "message_update":
		if env.AssistantMessageEvent != nil {
			c.handleStreamEvent(env.AssistantMessageEvent)
		}
	case "message_end":
		if env.Message != nil && env.Message.Role == "assistant" {
			c.handleAssistantEnd(env.Message)
		}
	case "tool_execution_start":
		c.handleToolStart(&env)
	case "tool_execution_update":
		c.handleToolUpdate(&env)
	case "tool_execution_end":
		c.handleToolEnd(&env)
	case "agent_settled":
		c.handleSettled(env.Aborted)
	}
	return nil
}

func (c *conn) handleStreamEvent(ev *assistantMessageEvent) {
	switch ev.Type {
	case "text_start":
		id := fmt.Sprintf("pi-m%d-%d", c.msgSeq, ev.ContentIndex)
		c.blocks[ev.ContentIndex] = streamBlock{id: id, kind: "text"}
		c.emitItem(textItem(id, "text", "", true))
	case "text_delta":
		blk, ok := c.blocks[ev.ContentIndex]
		if !ok {
			blk = streamBlock{id: fmt.Sprintf("pi-m%d-%d", c.msgSeq, ev.ContentIndex), kind: "text"}
			c.blocks[ev.ContentIndex] = blk
			c.emitItem(textItem(blk.id, "text", "", true))
		}
		c.emit(driver.Delta{Item: blk.id, Text: ev.Delta})
	case "text_end":
		blk, ok := c.blocks[ev.ContentIndex]
		if !ok {
			blk = streamBlock{id: fmt.Sprintf("pi-m%d-%d", c.msgSeq, ev.ContentIndex), kind: "text"}
		}
		delete(c.blocks, ev.ContentIndex)
		c.emitItem(textItem(blk.id, "text", ev.Content, false))
	case "thinking_start":
		id := fmt.Sprintf("pi-m%d-%d", c.msgSeq, ev.ContentIndex)
		c.blocks[ev.ContentIndex] = streamBlock{id: id, kind: "thinking"}
		c.emitItem(textItem(id, "thinking", "", true))
	case "thinking_delta":
		blk, ok := c.blocks[ev.ContentIndex]
		if !ok {
			blk = streamBlock{id: fmt.Sprintf("pi-m%d-%d", c.msgSeq, ev.ContentIndex), kind: "thinking"}
			c.blocks[ev.ContentIndex] = blk
			c.emitItem(textItem(blk.id, "thinking", "", true))
		}
		c.emit(driver.Delta{Item: blk.id, Text: ev.Delta})
	case "thinking_end":
		blk, ok := c.blocks[ev.ContentIndex]
		if !ok {
			blk = streamBlock{id: fmt.Sprintf("pi-m%d-%d", c.msgSeq, ev.ContentIndex), kind: "thinking"}
		}
		delete(c.blocks, ev.ContentIndex)
		c.emitItem(textItem(blk.id, "thinking", ev.Content, false))
	}
}

func (c *conn) handleAssistantEnd(msg *agentMessage) {
	c.mu.Lock()
	c.lastStopReason = msg.StopReason
	c.lastErrorMsg = msg.ErrorMessage
	var used, win int64
	if u := msg.Usage; u != nil {
		inTok := u.Input + u.CacheRead + u.CacheWrite
		c.turnUsage.InputTokens += inTok
		c.turnUsage.OutputTokens += u.Output
		c.turnUsage.CacheReadTokens += u.CacheRead
		c.turnUsage.CacheWriteTokens += u.CacheWrite
		c.turnUsage.CostUSD += u.Cost.Total
		used, win = inTok, c.contextWindow
	}
	if msg.DurationMs > 0 {
		c.turnUsage.GenerationDuration += time.Duration(msg.DurationMs) * time.Millisecond
	}
	c.mu.Unlock()
	if win > 0 && used > 0 {
		c.emit(driver.Context{UsedTokens: used, WindowTokens: win})
	}
}

func (c *conn) handleToolStart(env *rpcEnvelope) {
	it := toolItem(env.ToolCallID, env.ToolName, env.Args)
	if env.ParentToolCallID != "" {
		if _, ok := c.tools[env.ParentToolCallID]; ok {
			it.ParentToolId = env.ParentToolCallID
		}
	}
	c.tools[env.ToolCallID] = it
	c.emitItem(it)
}

func (c *conn) handleToolUpdate(env *rpcEnvelope) {
	it, ok := c.tools[env.ToolCallID]
	if !ok || env.PartialResult == nil {
		return
	}
	call := it.GetTool()
	text := resultText(env.PartialResult.Content)
	if text == "" || text == call.Output {
		return
	}
	call.Output = text
	c.emitItem(it)
}

func (c *conn) handleToolEnd(env *rpcEnvelope) {
	it, ok := c.tools[env.ToolCallID]
	if !ok {
		it = toolItem(env.ToolCallID, env.ToolName, env.Args)
		c.tools[env.ToolCallID] = it
	}
	call := it.GetTool()
	if env.Result != nil {
		if text := resultText(env.Result.Content); text != "" {
			call.Output = text
		}
		if shell := call.GetShell(); shell != nil {
			if code := shellExitCode(env.Result.StructuredContent); code != nil {
				shell.ExitCode = code
			}
		}
	}
	if env.IsError {
		call.Status = nodev1.ToolStatus_TOOL_STATUS_FAILED
	} else {
		call.Status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	}
	c.emitItem(it)
	c.settlePendingForTool(env.ToolCallID, !env.IsError)
}

func (c *conn) handleUIRequest(req *extensionUIRequest) {
	switch req.Method {
	case "notify":
		c.emitItem(noticeFromUI(req))
	case "confirm":
		var it *nodev1.Item
		var toolCallID string
		if req.Title == guardConfirmPrefix {
			var g guardPayload
			if err := json.Unmarshal([]byte(req.Message), &g); err == nil && g.ToolName != "" {
				it = guardPrompt(req.ID, g)
				toolCallID = g.ToolCallID
			}
		}
		if it == nil {
			it = extensionPrompt(req)
		}
		c.mu.Lock()
		c.pending[req.ID] = pendingUI{item: it, method: req.Method, toolCallID: toolCallID}
		c.mu.Unlock()
		c.emitItem(it)
	case "select", "input", "editor":
		it := extensionPrompt(req)
		c.mu.Lock()
		c.pending[req.ID] = pendingUI{item: it, method: req.Method}
		c.mu.Unlock()
		c.emitItem(it)
	}
}

func (c *conn) handleSettled(aborted bool) {
	c.cancelAllPending()
	c.mu.Lock()
	stopReason := c.lastStopReason
	errMsg := c.lastErrorMsg
	c.mu.Unlock()
	var err error
	if !aborted && stopReason == "error" {
		err = errors.New(cmp.Or(errMsg, "Pi 执行失败"))
	}
	c.finishTurn(err)
}

func (c *conn) finishTurn(err error) {
	c.mu.Lock()
	if !c.turnActive {
		c.mu.Unlock()
		return
	}
	usage := c.turnUsage
	c.turnActive = false
	c.turnUsage = driver.Usage{}
	c.lastStopReason = ""
	c.lastErrorMsg = ""
	c.mu.Unlock()
	c.emit(driver.TurnEnded{Err: err, Usage: usage})
}

func (c *conn) settlePendingForTool(toolCallID string, succeeded bool) {
	if toolCallID == "" {
		return
	}
	var settled []*nodev1.Item
	c.mu.Lock()
	for id, p := range c.pending {
		if p.toolCallID != toolCallID {
			continue
		}
		delete(c.pending, id)
		cp := proto.Clone(p.item).(*nodev1.Item)
		if pr := cp.GetPrompt(); pr != nil {
			if succeeded {
				pr.State = nodev1.PromptState_PROMPT_STATE_ANSWERED
				pr.AnswerOption = optionAllow
			} else {
				pr.State = nodev1.PromptState_PROMPT_STATE_CANCELED
			}
		}
		settled = append(settled, cp)
	}
	c.mu.Unlock()
	for _, it := range settled {
		c.emitItem(it)
	}
}

func (c *conn) cancelAllPending() {
	var canceled []*nodev1.Item
	c.mu.Lock()
	for id, p := range c.pending {
		delete(c.pending, id)
		cp := proto.Clone(p.item).(*nodev1.Item)
		if pr := cp.GetPrompt(); pr != nil {
			pr.State = nodev1.PromptState_PROMPT_STATE_CANCELED
		}
		canceled = append(canceled, cp)
	}
	c.mu.Unlock()
	for _, it := range canceled {
		c.emitItem(it)
	}
}
