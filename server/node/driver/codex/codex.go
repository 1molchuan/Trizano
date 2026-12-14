// Package codex drives `codex app-server`, Codex's JSON-RPC protocol for
// rich clients.
package codex

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/driver/proc"
	"github.com/1molchuan/trizano/server/node/driver/rpc"
)

type Driver struct {
	// Bin is the codex executable.
	Bin string

	mu    sync.Mutex
	hosts map[poolKey]*host
}

// New runs command, or codex when it is empty.
func New(command string) *Driver { return &Driver{Bin: cmp.Or(command, "codex")} }

func (d *Driver) Shares() bool        { return true }
func (d *Driver) Interactive() []string { return []string{d.Bin} }

func (d *Driver) Agent(ctx context.Context) *nodev1.Agent {
	agent := &nodev1.Agent{Id: "codex", Title: "Codex", Modes: modes, DefaultMode: "default"}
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
	if spec.Pool != "" {
		return d.startPooled(spec)
	}
	p, err := proc.StartWithEnv(spec.Cwd, slices.Concat(spec.Env, spec.SessionEnv), d.Bin, "app-server")
	if err != nil {
		return nil, err
	}
	return start(p, spec), nil
}

// handshakeTimeout bounds initialize and thread/start, which hang when
// app-server cannot reach its backend.
var handshakeTimeout = 60 * time.Second

// process is the part of proc.Process a conn uses.
type process interface {
	rpc.Writer
	ReadLines(fn func(line []byte) error) error
	Wait() error
	Exited() <-chan struct{}
	Close() error
}

type conn struct {
	connID   string
	host     *host
	peer     *rpc.Peer
	spec     driver.Spec
	events   chan driver.Event
	inbox    *inbox
	ctx      context.Context
	cancel   context.CancelFunc
	dropEmit chan struct{}
	dropOnce sync.Once
	closeOnce sync.Once
	started  bool
	err      error

	// emitters counts the goroutines besides serve that may emit; serve closes
	// events only after they are done.
	emitters sync.WaitGroup
	emitMu   sync.Mutex
	emitDone bool

	ready    chan struct{}
	readyErr error
	// Written before ready is closed.
	threadID    string
	threadModel string // what thread/start chose when the settings name no model
	summary     string

	mu         sync.Mutex
	exitErr    error
	settings   driver.Settings
	pending    map[string]pending // prompt item id → request
	turnID     string
	turnActive bool
	skills     map[string]string       // skill name → path
	tasks      map[string]*nodev1.Task // by the agent's id, see tasks.go
	outputs    map[string]*tail        // command item id → output, of running commands and tasks

	// Owned by the serve goroutine.
	items            map[string]*nodev1.Item
	reasoningSummary map[string]bool // reasoning item ids that received summaryTextDelta
	usage            tokenUsage      // of the last model call in this turn
	usageTotal       tokenUsage      // cumulative thread totals
	turnBaseline     tokenUsage      // cumulative totals at the start of the current turn
	hasTotal         bool
	hasBaseline      bool
	failure          string // the error Codex reported for this turn, given up on
}

// pending is a request of Codex that waits for the person.
type pending struct {
	request  json.RawMessage
	toolItem string
	reply    func(prompt *nodev1.Prompt, option string) (any, error)
	// Async questions are answered by steering only the turn that asked.
	asyncTurnID string
}

func newConnForHost(h *host, spec driver.Spec) *conn {
	ctx, cancel := context.WithCancel(context.Background())
	return &conn{
		connID:   ids.New()[:8],
		host:     h,
		peer:     h.peer,
		spec:     spec,
		events:   make(chan driver.Event, 256),
		inbox:    newInbox(),
		ctx:      ctx,
		cancel:   cancel,
		dropEmit: make(chan struct{}),
		ready:    make(chan struct{}),
		settings: spec.Settings,
		pending:  make(map[string]pending),
		tasks:    make(map[string]*nodev1.Task),
		outputs:  make(map[string]*tail),
		items:    make(map[string]*nodev1.Item),
	}
}

func newConn(p process, spec driver.Spec) *conn {
	return newHost(p, nil, poolKey{}, false).openLocked(spec)
}

func start(p process, spec driver.Spec) *conn {
	h := newHost(p, nil, poolKey{}, false)
	c := h.openLocked(spec)
	h.start()
	c.start()
	return c
}

func (c *conn) start() {
	c.started = true
	go c.serve()
	c.goEmit(c.handshake)
}

func (c *conn) Events() <-chan driver.Event { return c.events }
func (c *conn) Err() error                  { return c.err }

func (c *conn) serve() {
	for {
		msg, ok := c.inbox.pop()
		if !ok || c.isDropping() {
			break
		}
		if msg.id != nil {
			if err := c.Request(msg.id, msg.method, msg.params); err != nil {
				slog.Debug("codex request error", "method", msg.method, "err", err)
			}
		} else {
			if err := c.Notification(msg.method, msg.params); err != nil {
				slog.Debug("codex notification error", "method", msg.method, "err", err)
			}
		}
	}
	c.emitMu.Lock()
	c.emitDone = true
	c.emitMu.Unlock()
	c.emitters.Wait()
	c.mu.Lock()
	exitErr := c.exitErr
	c.mu.Unlock()
	c.err = errors.Join(c.readyErr, exitErr)
	close(c.events)
}

func (c *conn) hostExited(err error) {
	c.cancel()
	c.mu.Lock()
	if c.exitErr == nil {
		c.exitErr = err
	}
	c.mu.Unlock()
	c.inbox.close()
}

func (c *conn) stopEmit() {
	c.dropOnce.Do(func() { close(c.dropEmit) })
	c.inbox.close()
}

func (c *conn) isDropping() bool {
	select {
	case <-c.dropEmit:
		return true
	default:
		return false
	}
}

// goEmit runs f on its own goroutine, which may emit until f returns. Once
// serve stopped waiting for emitters there is no one to tell, and f does not run.
func (c *conn) goEmit(f func()) {
	c.emitMu.Lock()
	defer c.emitMu.Unlock()
	if c.emitDone {
		return
	}
	c.emitters.Add(1)
	go func() {
		defer c.emitters.Done()
		f()
	}()
}

func (c *conn) handshake() {
	res, err := c.startThread()
	if err != nil {
		c.readyErr = err
		close(c.ready)
		c.host.detach(c)
		c.inbox.close()
		return
	}
	close(c.ready)
	c.emit(driver.Handle{Value: c.threadID})
	c.emit(c.selection(res))
	c.loadSkills()
}

func (c *conn) startThread() (*threadResponse, error) {
	select {
	case <-c.host.initReady:
		if c.host.initErr != nil {
			return nil, c.host.initErr
		}
	case <-c.ctx.Done():
		return nil, c.ctx.Err()
	}
	ctx, cancel := context.WithTimeout(c.ctx, handshakeTimeout)
	defer cancel()
	var cfg configReadResponse
	if err := callInto(ctx, c.peer, "config/read", configReadParams{Cwd: c.spec.Cwd}, &cfg); err != nil {
		return nil, err
	}
	method := "thread/start"
	if c.spec.Resume != "" {
		method = "thread/resume"
		c.host.registerThread(c.spec.Resume, c)
	}
	var res threadResponse
	if err := callInto(ctx, c.peer, method, threadParams(c.spec), &res); err != nil {
		return nil, err
	}
	c.threadID, c.threadModel = res.Thread.ID, res.Model
	c.host.registerThread(c.threadID, c)
	c.summary = "auto"
	if cfg.Config.ModelReasoningSummary != nil {
		c.summary = *cfg.Config.ModelReasoningSummary
	}
	return &res, nil
}

// selection reports what Codex chose where the settings chose nothing; the
// settings themselves take effect with the first turn.
func (c *conn) selection(res *threadResponse) driver.Selection {
	s := c.spec.Settings
	sel := driver.Selection{ResolvedModel: res.Model, Options: map[string]string{}}
	if s.Model == "" {
		sel.Model = res.Model
	}
	if _, set := s.Options[optEffort]; !set && res.ReasoningEffort != "" {
		sel.Options[optEffort] = res.ReasoningEffort
	}
	if _, set := s.Options[optServiceTier]; !set && res.ServiceTier != "" {
		sel.Options[optServiceTier] = canonicalTier(res.ServiceTier)
	}
	return sel
}

// handshaken tells, without waiting, whether the thread is open.
func (c *conn) handshaken() bool {
	select {
	case <-c.ready:
		return c.readyErr == nil
	default:
		return false
	}
}

func (c *conn) Send(in driver.Input) error {
	c.goEmit(func() {
		<-c.ready
		if c.readyErr != nil {
			return
		}
		c.mu.Lock()
		s := c.settings
		c.mu.Unlock()
		method, params := c.turnRequest(in, s)
		raw, err := c.peer.CallContext(c.ctx, method, params)
		if errors.Is(err, rpc.ErrExited) || errors.Is(err, context.Canceled) {
			// The session ends the turn of an agent that exited, and tells why.
			return
		}
		if err != nil {
			c.emit(driver.TurnEnded{Err: fmt.Errorf("codex %s: %w", method, err)})
			return
		}
		// thread/compact/start answers no turn; turn/started tells it.
		var res turnNotification
		json.Unmarshal(raw, &res)
		if res.Turn.ID != "" {
			c.setTurn(res.Turn.ID)
		}
	})
	return nil
}

// Interrupt stops the turn, or this conversation while its thread is not open yet.
func (c *conn) Interrupt() error {
	if !c.handshaken() {
		return c.Close()
	}
	c.mu.Lock()
	turnID := ""
	if c.turnActive {
		turnID = c.turnID
	}
	c.mu.Unlock()
	c.goEmit(func() {
		if _, err := c.peer.CallContext(c.ctx, "turn/interrupt", turnInterruptParams{ThreadID: c.threadID, TurnID: turnID}); err != nil && !errors.Is(err, context.Canceled) {
			c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, "中断失败："+err.Error()))
		}
	})
	return nil
}

// Steer injects follow-up input into the currently running turn via turn/steer.
func (c *conn) Steer(in driver.Input) error {
	if !c.handshaken() {
		return errors.New("codex thread is not open yet")
	}
	c.mu.Lock()
	turnID := ""
	if c.turnActive {
		turnID = c.turnID
	}
	c.mu.Unlock()
	if turnID == "" {
		return errors.New("no active codex turn to steer")
	}
	return c.steerTurn(turnID, c.buildUserInputs(in))
}

func (c *conn) steerTurn(turnID string, input []userInput) error {
	ctx, cancel := context.WithTimeout(c.ctx, 15*time.Second)
	defer cancel()
	_, err := c.peer.CallContext(ctx, "turn/steer", turnSteerParams{
		ThreadID:       c.threadID,
		ExpectedTurnID: turnID,
		Input:          input,
	})
	return err
}

// Fork creates a native Codex branch of the current thread via thread/fork.
func (c *conn) Fork(ctx context.Context) (string, error) {
	if !c.handshaken() || c.threadID == "" {
		return "", errors.New("codex thread is not open")
	}
	var res threadResponse
	if err := callInto(ctx, c.peer, "thread/fork", threadForkParams{ThreadID: c.threadID}, &res); err != nil {
		return "", err
	}
	if res.Thread.ID == "" {
		return "", errors.New("codex thread/fork returned empty thread id")
	}
	return res.Thread.ID, nil
}

// turnsPage is how many turns Rollback asks Codex for at a time.
const turnsPage = 100

// Rollback drops the last numTurns turns from the active Codex thread.
// Codex reverts a thread to before a turn it names, so the turns are counted
// off its list, latest first. When the process was just started to resume a
// thread, Rollback waits for the handshake to finish before issuing the RPC.
func (c *conn) Rollback(ctx context.Context, numTurns int) error {
	select {
	case <-c.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	if c.readyErr != nil {
		return c.readyErr
	}
	if c.threadID == "" {
		return errors.New("codex thread is not open")
	}
	if numTurns <= 0 {
		return nil
	}
	var before string
	var cursor *string
	for left := numTurns; left > 0; {
		var page threadTurnsListResponse
		if err := callInto(ctx, c.peer, "thread/turns/list", threadTurnsListParams{
			ThreadID:      c.threadID,
			Cursor:        cursor,
			Limit:         min(left, turnsPage),
			SortDirection: "desc",
			ItemsView:     "notLoaded",
		}, &page); err != nil {
			return err
		}
		for _, turn := range page.Data[:min(left, len(page.Data))] {
			before = turn.ID
			left--
		}
		if cursor = page.NextCursor; left > 0 && (cursor == nil || len(page.Data) == 0) {
			return fmt.Errorf("codex thread has %d turns fewer than the %d to drop", left, numTurns)
		}
	}
	_, err := c.peer.CallContext(ctx, "thread/revert", threadRevertParams{ThreadID: c.threadID, BeforeTurnID: before})
	return err
}

// Apply changes the open thread right away and, once Codex took s, keeps it
// for the turns to come, which carry all of it. Before the thread is open
// the first turn carries s. On older app-server builds that do not implement
// thread/settings/update (-32601), settings are kept for the next turn/start.
func (c *conn) Apply(s driver.Settings) <-chan error {
	done := make(chan error, 1)
	if !c.handshaken() {
		c.keep(s)
		done <- nil
		return done
	}
	go func() {
		c.mu.Lock()
		threadModel := c.threadModel
		c.mu.Unlock()
		if _, err := c.peer.CallContext(c.ctx, "thread/settings/update", settingsParams(c.threadID, s, threadModel)); err != nil {
			var rpcErr *rpc.Error
			if errors.As(err, &rpcErr) && rpcErr.Code == rpc.MethodNotFound {
				c.keep(s)
				done <- nil
				return
			}
			done <- fmt.Errorf("codex thread/settings/update: %w", err)
			return
		}
		c.keep(s)
		done <- nil
	}()
	return done
}

func (c *conn) keep(s driver.Settings) {
	c.mu.Lock()
	c.settings = s
	c.mu.Unlock()
}

func (c *conn) Resumable() bool { return true }

func (c *conn) Close() error {
	c.closeOnce.Do(func() {
		if c.host.shared && c.handshaken() {
			c.mu.Lock()
			active, turnID := c.turnActive, c.turnID
			c.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), closeRPCTimeout)
			if active {
				_, _ = c.peer.CallContext(ctx, "turn/interrupt", turnInterruptParams{ThreadID: c.threadID, TurnID: turnID})
			}
			_, _ = c.peer.CallContext(ctx, "thread/unsubscribe", threadRef{ThreadID: c.threadID})
			cancel()
		}
		c.cancel()
		c.host.detach(c)
		c.stopEmit()
	})
	return nil
}

func (c *conn) Answer(prompt *nodev1.Item, option, text string) error {
	c.mu.Lock()
	req, ok := c.pending[prompt.Id]
	if req.asyncTurnID != "" {
		delete(c.pending, prompt.Id)
		c.mu.Unlock()
		if option == optionDecline {
			return nil
		}
		if err := c.answerAsyncQuestions(req.asyncTurnID, prompt); err != nil {
			c.mu.Lock()
			defer c.mu.Unlock()
			if !c.turnActive || c.turnID != req.asyncTurnID {
				return driver.ErrPromptNotPending
			}
			c.pending[prompt.Id] = req
			return err
		}
		return nil
	}
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("prompt %s: %w", prompt.Id, driver.ErrPromptNotPending)
	}
	res, err := req.reply(prompt.GetPrompt(), option)
	if err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.pending, prompt.Id)
	c.mu.Unlock()
	c.host.clearRequest(req.request)
	return c.peer.Reply(req.request, res)
}

func (c *conn) setTurn(id string) {
	c.mu.Lock()
	c.turnID = id
	c.turnActive = id != ""
	c.mu.Unlock()
}

func (c *conn) endTurn() {
	c.mu.Lock()
	c.turnActive = false
	// The session cancels unanswered prompts when it receives TurnEnded.
	for id, req := range c.pending {
		if req.asyncTurnID != "" {
			delete(c.pending, id)
		}
	}
	c.mu.Unlock()
}

func (c *conn) emit(ev driver.Event) {
	select {
	case c.events <- ev:
	case <-c.dropEmit:
	}
}

func (c *conn) emitItem(it *nodev1.Item) {
	c.emit(driver.Upsert{Item: proto.Clone(it).(*nodev1.Item)})
}

func (c *conn) handle(line []byte) error {
	if c.started {
		return c.host.handle(line)
	}
	return c.peer.Dispatch(line, c)
}

// Notification handles the main thread and routes subagent threads to their tasks.
func (c *conn) Notification(method string, params json.RawMessage) error {
	// serverRequest/resolved may belong to a subagent thread's approval request.
	if method == "serverRequest/resolved" {
		var n resolvedNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return nil
		}
		c.resolved(n.RequestID)
		return nil
	}
	var ref threadRef
	json.Unmarshal(params, &ref) // some notifications carry no params
	if ref.ThreadID != "" && c.handshaken() && ref.ThreadID != c.threadID {
		return c.agentNotification(ref.ThreadID, method, params)
	}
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
		c.endTurn()
		c.pruneItems()
		turnUsage := c.finishTurnUsage()
		c.emit(driver.TurnEnded{Err: turnErr(n.Turn, c.failure), Usage: turnUsage})
		c.usage, c.failure = tokenUsage{}, ""
		c.goEmit(c.listTerminals)
	case "item/started", "item/completed":
		var n itemNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		if n.Item.Type == "subAgentActivity" {
			c.agentActivity(&n.Item, nil)
			return nil
		}
		if n.Item.Type == "agentMessage" && c.asyncQuestions(&n) {
			return nil
		}
		if it := renderItem(&n.Item, method == "item/completed"); it != nil {
			c.items[it.Id] = it
			c.emitItem(it)
		}
		if method == "item/completed" {
			delete(c.reasoningSummary, n.Item.ID)
			c.settlePendingForTool(n.Item.ID, n.Item.Status != "failed" && n.Item.Status != "declined")
		}
		c.follow(&n.Item, method == "item/completed")
	case "item/agentMessage/delta", "item/plan/delta", "item/reasoning/summaryTextDelta", "item/reasoning/textDelta", "item/commandExecution/outputDelta":
		var n deltaNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		switch method {
		case "item/reasoning/summaryTextDelta":
			if c.reasoningSummary == nil {
				c.reasoningSummary = map[string]bool{}
			}
			c.reasoningSummary[n.ItemID] = true
		case "item/reasoning/textDelta":
			// Match renderItem: prefer concise summary stream whenever summary deltas are active.
			if c.reasoningSummary[n.ItemID] {
				return nil
			}
		case "item/commandExecution/outputDelta":
			c.commandOutput(n.ItemID, n.Delta)
		}
		c.delta(n.ItemID, n.Delta)
	case "item/reasoning/summaryPartAdded":
		var n deltaNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		if c.reasoningSummary == nil {
			c.reasoningSummary = map[string]bool{}
		}
		c.reasoningSummary[n.ItemID] = true
		if n.SummaryIndex > 0 {
			c.delta(n.ItemID, "\n\n")
		}
	case "turn/plan/updated":
		var n planNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		c.emitItem(planItem(&n))
	case "thread/tokenUsage/updated":
		var n tokenUsageNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		last := n.TokenUsage.Last
		total := n.TokenUsage.Total
		c.usage = last
		if total.InputTokens > 0 || total.OutputTokens > 0 || total.TotalTokens > 0 {
			if !c.hasBaseline && c.spec.Resume != "" {
				c.mu.Lock()
				active := c.turnActive
				c.mu.Unlock()
				if !active {
					c.turnBaseline = total
					c.hasBaseline = true
				}
			}
			c.usageTotal = total
			c.hasTotal = true
		}
		used := cmp.Or(last.TotalTokens, last.InputTokens+last.OutputTokens)
		if used > 0 && n.TokenUsage.ModelContextWindow > 0 {
			c.emit(driver.Context{UsedTokens: used, WindowTokens: n.TokenUsage.ModelContextWindow})
		}
	case "thread/settings/updated":
		var n threadSettingsNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		sel := settingsSelection(&n)
		c.syncSettings(sel)
		c.emit(sel)
	case "model/rerouted", "warning", "configWarning", "deprecationNotice":
		var n warningNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		if n.ToModel != "" {
			c.emit(driver.Selection{ResolvedModel: n.ToModel})
		}
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, warningText(&n)))
	case "error":
		var n errorNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		// An error Codex gives up on fails the turn, which shows it once.
		if !n.WillRetry {
			c.failure = n.Error.Message
			return nil
		}
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, n.Error.Message+"（重试中）"))
	case "skills/changed":
		c.goEmit(c.loadSkills)
	case "account/rateLimits/updated":
		var n rateLimitsNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		if lim := notificationRateLimits(&n.RateLimits, time.Now()); lim != nil {
			c.emit(driver.RateLimits{Limits: lim})
		}
	}
	return nil
}

// finishTurnUsage computes this turn's full token usage across all LLM calls
// in a multi-step turn by taking the delta of cumulative thread totals,
// falling back to the last call when totals were not reported.
func (c *conn) finishTurnUsage() driver.Usage {
	if c.hasTotal {
		in := max(c.usageTotal.InputTokens-c.turnBaseline.InputTokens, 0)
		out := max(c.usageTotal.OutputTokens-c.turnBaseline.OutputTokens, 0)
		cacheRead := max(c.usageTotal.CachedInputTokens-c.turnBaseline.CachedInputTokens, 0)
		cacheWrite := max(c.usageTotal.CacheWriteInputTokens-c.turnBaseline.CacheWriteInputTokens, 0)
		c.turnBaseline = c.usageTotal
		c.hasBaseline = true
		if in > 0 || out > 0 {
			return driver.Usage{
				InputTokens:      in,
				OutputTokens:     out,
				CacheReadTokens:  cacheRead,
				CacheWriteTokens: cacheWrite,
			}
		}
	}
	return driver.Usage{
		InputTokens:      c.usage.InputTokens,
		OutputTokens:     c.usage.OutputTokens,
		CacheReadTokens:  c.usage.CachedInputTokens,
		CacheWriteTokens: c.usage.CacheWriteInputTokens,
	}
}

func (c *conn) syncSettings(sel driver.Selection) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sel.Model != "" {
		c.settings.Model = sel.Model
		c.threadModel = sel.Model
	}
	if sel.Mode != "" {
		c.settings.Mode = sel.Mode
	}
	if sel.Plan != nil {
		c.settings.Plan = *sel.Plan
	}
	if len(sel.Options) > 0 {
		if c.settings.Options == nil {
			c.settings.Options = map[string]string{}
		}
		for k, v := range sel.Options {
			c.settings.Options[k] = v
		}
	}
}

// follow updates the tasks an item tells of.
func (c *conn) follow(it *threadItem, completed bool) {
	switch {
	case it.Type == "collabAgentToolCall":
		c.collab(it)
	case it.Type == "commandExecution" && completed:
		c.commandCompleted(it)
	case it.Type == "commandExecution":
		c.commandStarted(it)
	}
}

func (c *conn) agentNotification(threadID, method string, params json.RawMessage) error {
	switch method {
	case "turn/started", "turn/completed":
		var n turnNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		c.agentTurn(threadID, n.Turn.Status)
		if method == "turn/completed" {
			c.pruneItems()
		}
		return nil
	case "item/started", "item/completed":
		t := c.task(threadID)
		if t == nil || t.Kind != nodev1.TaskKind_TASK_KIND_AGENT || t.ToolItem == "" {
			return nil
		}
		var n itemNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		completed := method == "item/completed"
		if n.Item.Type == "subAgentActivity" {
			c.agentActivity(&n.Item, t)
			return nil
		}
		if it := renderItem(&n.Item, completed); it != nil {
			it.Id = "sub-" + threadID + "-" + it.Id
			it.ParentToolId = t.ToolItem
			c.items[it.Id] = it
			c.emitItem(it)
			c.noteAgentItem(threadID, it, completed)
			if completed && n.Item.Type == "agentMessage" && (n.Item.Phase == "final_answer" || n.Item.Phase == "") {
				c.agentReply(t, n.Item.Text)
			}
		}
		if completed {
			delete(c.reasoningSummary, "sub-"+threadID+"-"+n.Item.ID)
			c.settlePendingForTool(n.Item.ID, n.Item.Status != "failed" && n.Item.Status != "declined")
		}
		return nil
	case "item/agentMessage/delta", "item/plan/delta", "item/reasoning/summaryTextDelta", "item/reasoning/textDelta", "item/commandExecution/outputDelta":
		var n deltaNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		itemID := "sub-" + threadID + "-" + n.ItemID
		switch method {
		case "item/reasoning/summaryTextDelta":
			if c.reasoningSummary == nil {
				c.reasoningSummary = map[string]bool{}
			}
			c.reasoningSummary[itemID] = true
		case "item/reasoning/textDelta":
			if c.reasoningSummary[itemID] {
				return nil
			}
		}
		c.delta(itemID, n.Delta)
		return nil
	case "item/reasoning/summaryPartAdded":
		var n deltaNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		itemID := "sub-" + threadID + "-" + n.ItemID
		if c.reasoningSummary == nil {
			c.reasoningSummary = map[string]bool{}
		}
		c.reasoningSummary[itemID] = true
		if n.SummaryIndex > 0 {
			c.delta(itemID, "\n\n")
		}
		return nil
	case "thread/tokenUsage/updated":
		var n tokenUsageNotification
		if err := json.Unmarshal(params, &n); err != nil {
			return err
		}
		total := n.TokenUsage.Total
		used := cmp.Or(total.TotalTokens, total.InputTokens+total.OutputTokens)
		c.noteAgentUsage(threadID, used)
		return nil
	}
	return nil
}

func (c *conn) delta(itemID, text string) {
	if _, ok := c.items[itemID]; ok {
		c.emit(driver.Delta{Item: itemID, Text: text})
	}
}

// pruneItems drops finished items once a turn ends, keeping running tools,
// subagent parent tools, still-streaming items, and pending prompts.
func (c *conn) pruneItems() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, it := range c.items {
		switch b := it.Body.(type) {
		case *nodev1.Item_Tool:
			if b.Tool.Status != nodev1.ToolStatus_TOOL_STATUS_RUNNING && b.Tool.Kind != nodev1.ToolKind_TOOL_KIND_TASK {
				delete(c.items, id)
			}
		case *nodev1.Item_Text:
			if !b.Text.Streaming {
				delete(c.items, id)
			}
		case *nodev1.Item_Reasoning:
			if !b.Reasoning.Streaming {
				delete(c.items, id)
			}
		case *nodev1.Item_Prompt:
			// A child turn can finish while the parent still receives
			// duplicates of an async question that was already answered.
			if _, ok := c.pending[id]; !ok && !c.turnActive {
				delete(c.items, id)
			}
		default:
			delete(c.items, id)
		}
	}
}

func turnErr(t turn, failure string) error {
	switch {
	case t.Status != "failed":
		return nil
	case t.Error != nil:
		return errors.New(t.Error.Message)
	case failure != "":
		return errors.New(failure)
	}
	return errors.New("codex turn failed")
}

func settingsSelection(n *threadSettingsNotification) driver.Selection {
	t := n.ThreadSettings
	sel := driver.Selection{
		Model:         t.Model,
		ResolvedModel: t.Model,
		Mode:          modeOf(t.SandboxPolicy.Type, t.ApprovalsReviewer),
		Options:       map[string]string{},
	}
	if mode := t.CollaborationMode.Mode; mode != "" {
		plan := mode == "plan"
		sel.Plan = &plan
	}
	if t.Effort != nil {
		sel.Options[optEffort] = *t.Effort
	}
	if t.ServiceTier != nil {
		sel.Options[optServiceTier] = canonicalTier(*t.ServiceTier)
	}
	return sel
}

func warningText(n *warningNotification) string {
	if n.ToModel != "" {
		return fmt.Sprintf("Codex 把模型从 %s 换成了 %s", n.FromModel, n.ToModel)
	}
	return cmp.Or(n.Message, joinParagraphs(n.Summary, n.Details))
}
