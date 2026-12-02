package discussion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

// CreateParticipantSpec describes how the host node should create a bound
// participant child session.
type CreateParticipantSpec struct {
	Workspace         string
	RoomSession       string
	ParticipantID     string
	ParticipantName   string
	Agent             string
	Model             string
	Mode              string
	CanEdit           bool
	PresetTitle       string
	RoleLabel         string
	CustomInstruction string
}

// ParticipantSession is the created child session metadata returned by Backend.
type ParticipantSession struct {
	NodeID  string
	Session string
	Model   string
	Mode    string
}

// Backend abstracts participant session operations so the discussion engine
// schedules every participant uniformly via Send -> Watch(armed_turn).
// P1 provides a same-node implementation; P2 extends it over the hub bridge.
type Backend interface {
	LocalNodeID() string
	SessionExists(ctx context.Context, nodeID, session string) bool
	CreateParticipant(ctx context.Context, spec CreateParticipantSpec) (ParticipantSession, error)
	Send(ctx context.Context, nodeID, session, text string, attachments []driver.Attachment) (turnSeq int64, err error)
	Watch(ctx context.Context, nodeID, session, notifySession string, armedTurn int64, note string) (watchID string, err error)
	Unwatch(ctx context.Context, nodeID, session, notifySession, watchID string) error
	ReadSummary(ctx context.Context, nodeID, session string) (*nodev1.ReadSessionSummaryResponse, error)
	AnswerPrompt(ctx context.Context, nodeID, session, itemID, option, text string, answers []*nodev1.QuestionAnswer) error
	Interrupt(ctx context.Context, nodeID, session string) error
	WaitIdle(ctx context.Context, nodeID, session string, timeout time.Duration) error
}

// Options configures a discussion Conn instance.
type Options struct {
	RoomSession          string
	RoomTitle            string
	Workspace            string
	Config               *nodev1.DiscussionConfig
	ExistingEntries      []*nodev1.DiscussionEntry
	Backend              Backend
	Clock                func() time.Time
	ProxyReconcilePeriod time.Duration
}

type transcriptRecord struct {
	seq   int64
	runID string
	entry *nodev1.DiscussionEntry
}

type proxyPromptRef struct {
	proxyID       string
	participantID string
	nodeID        string
	session       string
	childItemID   string
	item          *nodev1.Item
}

type activeSpeaker struct {
	participant *nodev1.DiscussionParticipant
	armedTurn   int64
	watchID     string
	startedAt   time.Time
	baseInput   int64
	baseOutput  int64
	baseCacheR  int64
	baseCacheW  int64
	baseCost    float64
	state       string
}

type roundOutcome struct {
	participantID string
	ok            bool
	entry         *nodev1.DiscussionEntry
}

type connCmdKind int

const (
	cmdSend connCmdKind = iota
	cmdSteer
	cmdInterrupt
)

type connCmd struct {
	kind connCmdKind
	in   driver.Input
}

type runState int

const (
	stateIdle runState = iota
	statePreparing
	stateDispatch
	stateAwaiting
	stateRoundEval
	stateSynthesizing
)

type activeRun struct {
	id                 string
	userText           string
	attachments        []driver.Attachment
	startedAt          time.Time
	targetedIDs        map[string]bool
	singleDirect       bool
	phases             []PhaseSpec // non-synthesis phases
	synthPhase         *PhaseSpec
	phaseIdx           int
	phaseRound         int
	totalRounds        int
	effectiveMaxRounds int
	maxWall            time.Duration
	maxCostUSD         float64
	stopReason         string
	progressItemID     string
	progress           *nodev1.DiscussionProgress
	active             map[string]*activeSpeaker // keyed by child session name
	roundOutcomes      []roundOutcome
	pendingSteers      []string
	usage              driver.Usage
	failedInit         map[string]bool
	inSynthesis        bool
}

// Conn implements driver.Conn, driver.Steerer, and driver.WatchReceiver for a
// discussion room session.
type Conn struct {
	roomSession string
	roomTitle   string
	workspace   string
	backend     Backend
	preset      Preset
	cfg         *nodev1.DiscussionConfig
	clock       func() time.Time
	reconcileDT time.Duration

	ctx    context.Context
	cancel context.CancelFunc

	cmds         chan connCmd
	watchMu      sync.Mutex
	watchQueue   []*nodev1.WatchCallback
	watchNudge   chan struct{}
	proxyDoneCh  chan string
	loopDone     chan struct{}
	closeOnce    sync.Once

	// Unbounded event queue feeding Events() so loop() never blocks on Session.run().
	evMu    sync.Mutex
	evQueue []driver.Event
	evNudge chan struct{}
	evClose chan struct{}
	events  chan driver.Event
	evDone  chan struct{}

	// Shared between loop() and Answer() for forwarding prompt answers without deadlocking.
	proxyMu      sync.Mutex
	proxyPrompts map[string]*proxyPromptRef

	// Owned exclusively by loop().
	state      runState
	run        *activeRun
	transcript []transcriptRecord
	entrySeq   int64
}

var (
	_ driver.Conn          = (*Conn)(nil)
	_ driver.Steerer       = (*Conn)(nil)
	_ driver.WatchReceiver = (*Conn)(nil)
)

// NewConn constructs and starts a discussion room Conn.
func NewConn(opts Options) (*Conn, error) {
	if opts.Backend == nil {
		return nil, errors.New("discussion backend is required")
	}
	if opts.Config == nil {
		return nil, errors.New("discussion config is required")
	}
	preset, ok := LookupPreset(opts.Config.Preset)
	if !ok {
		return nil, fmt.Errorf("unknown discussion preset %q", opts.Config.Preset)
	}
	clk := opts.Clock
	if clk == nil {
		clk = time.Now
	}
	reconcileDT := opts.ProxyReconcilePeriod
	if reconcileDT <= 0 {
		reconcileDT = 300 * time.Millisecond
	}

	ctx, cancel := context.WithCancel(context.Background())
	c := &Conn{
		roomSession:  opts.RoomSession,
		roomTitle:    opts.RoomTitle,
		workspace:    opts.Workspace,
		backend:      opts.Backend,
		preset:       preset,
		cfg:          proto.Clone(opts.Config).(*nodev1.DiscussionConfig),
		clock:        clk,
		reconcileDT:  reconcileDT,
		ctx:          ctx,
		cancel:       cancel,
		cmds:         make(chan connCmd, 16),
		watchNudge:   make(chan struct{}, 1),
		proxyDoneCh:  make(chan string, 16),
		loopDone:     make(chan struct{}),
		evNudge:      make(chan struct{}, 1),
		evClose:      make(chan struct{}),
		events:       make(chan driver.Event, 32),
		evDone:       make(chan struct{}),
		proxyPrompts: make(map[string]*proxyPromptRef),
		state:        stateIdle,
	}

	// Restore entry sequence and history from persisted timeline entries (for restart continuity).
	for _, e := range opts.ExistingEntries {
		c.entrySeq++
		c.transcript = append(c.transcript, transcriptRecord{
			seq:   c.entrySeq,
			entry: proto.Clone(e).(*nodev1.DiscussionEntry),
		})
	}
	for _, p := range c.cfg.Participants {
		if p.LastSeenRev > c.entrySeq {
			c.entrySeq = p.LastSeenRev
		}
	}

	go c.pumpEvents()
	go c.loop()

	// Advertise /summarize in the room's slash command list.
	c.emit(driver.Commands{List: []*nodev1.SlashCommand{
		{
			Name:        "summarize",
			Description: "立即结束当前讨论并由主席输出总结",
		},
	}})

	return c, nil
}

func (c *Conn) Events() <-chan driver.Event { return c.events }
func (c *Conn) Err() error                  { return nil }

func (c *Conn) Send(in driver.Input) error {
	select {
	case c.cmds <- connCmd{kind: cmdSend, in: in}:
		return nil
	case <-c.ctx.Done():
		return errors.New("讨论室已关闭")
	}
}

func (c *Conn) Steer(in driver.Input) error {
	select {
	case c.cmds <- connCmd{kind: cmdSteer, in: in}:
		return nil
	case <-c.ctx.Done():
		return errors.New("讨论室已关闭")
	}
}

func (c *Conn) Interrupt() error {
	select {
	case c.cmds <- connCmd{kind: cmdInterrupt}:
		return nil
	case <-c.ctx.Done():
		return nil
	}
}

func (c *Conn) Apply(_ driver.Settings) <-chan error {
	ch := make(chan error, 1)
	ch <- connect.NewError(connect.CodeInvalidArgument, "讨论室不支持修改模型或模式")
	return ch
}

// DeliverWatch implements driver.WatchReceiver. It enqueues callbacks without
// blocking Session.run() and returns busy=false immediately.
func (c *Conn) DeliverWatch(callbacks []*nodev1.WatchCallback) bool {
	if len(callbacks) == 0 {
		return false
	}
	c.watchMu.Lock()
	for _, cb := range callbacks {
		c.watchQueue = append(c.watchQueue, proto.Clone(cb).(*nodev1.WatchCallback))
	}
	c.watchMu.Unlock()
	select {
	case c.watchNudge <- struct{}{}:
	default:
	}
	return false
}

// Answer forwards a user's response on a proxied prompt item to the underlying
// participant child session.
func (c *Conn) Answer(prompt *nodev1.Item, option string, text string) error {
	c.proxyMu.Lock()
	ref, ok := c.proxyPrompts[prompt.Id]
	c.proxyMu.Unlock()
	if !ok {
		return driver.ErrPromptNotPending
	}

	var answers []*nodev1.QuestionAnswer
	if p := prompt.GetPrompt(); p != nil && len(p.Questions) > 0 {
		for _, q := range p.Questions {
			answers = append(answers, &nodev1.QuestionAnswer{Answer: q.Answer})
		}
	}

	ansCtx, cancel := context.WithTimeout(c.ctx, 15*time.Second)
	defer cancel()
	if err := c.backend.AnswerPrompt(ansCtx, ref.nodeID, ref.session, ref.childItemID, option, text, answers); err != nil {
		if connect.CodeOf(err) == connect.CodeFailedPrecondition || connect.CodeOf(err) == connect.CodeNotFound {
			c.removeProxy(prompt.Id)
			return driver.ErrPromptNotPending
		}
		return err
	}
	c.removeProxy(prompt.Id)
	select {
	case c.proxyDoneCh <- ref.session:
	default:
	}
	return nil
}

func (c *Conn) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
		<-c.loopDone
		close(c.evClose)
		<-c.evDone
	})
	return nil
}

func (c *Conn) emit(ev driver.Event) {
	c.evMu.Lock()
	c.evQueue = append(c.evQueue, ev)
	c.evMu.Unlock()
	select {
	case c.evNudge <- struct{}{}:
	default:
	}
}

func (c *Conn) pumpEvents() {
	defer close(c.evDone)
	defer close(c.events)
	for {
		c.evMu.Lock()
		if len(c.evQueue) == 0 {
			c.evMu.Unlock()
			select {
			case <-c.evNudge:
				continue
			case <-c.evClose:
				return
			}
		}
		ev := c.evQueue[0]
		c.evQueue[0] = nil
		c.evQueue = c.evQueue[1:]
		c.evMu.Unlock()
		select {
		case c.events <- ev:
		case <-c.evClose:
			return
		}
	}
}

func (c *Conn) popWatchCallbacks() []*nodev1.WatchCallback {
	c.watchMu.Lock()
	defer c.watchMu.Unlock()
	if len(c.watchQueue) == 0 {
		return nil
	}
	out := c.watchQueue
	c.watchQueue = nil
	return out
}

func (c *Conn) loop() {
	defer close(c.loopDone)
	for {
		var reconcileTick <-chan time.Time
		var reconcileTicker *time.Ticker
		if c.hasProxyPrompts() && c.state == stateAwaiting {
			reconcileTicker = time.NewTicker(c.reconcileDT)
			reconcileTick = reconcileTicker.C
		}

		var wallTimer *time.Timer
		var wallExpired <-chan time.Time
		if c.run != nil && c.run.maxWall > 0 && c.state == stateAwaiting {
			rem := c.run.maxWall - c.clock().Sub(c.run.startedAt)
			if rem < 0 {
				rem = 0
			}
			wallTimer = time.NewTimer(rem)
			wallExpired = wallTimer.C
		}

		select {
		case <-c.ctx.Done():
			stopTimer(wallTimer)
			stopTicker(reconcileTicker)
			c.cleanupActiveRun(false)
			return

		case cmd := <-c.cmds:
			stopTimer(wallTimer)
			stopTicker(reconcileTicker)
			c.handleCmd(cmd)

		case <-c.watchNudge:
			stopTimer(wallTimer)
			stopTicker(reconcileTicker)
			for _, cb := range c.popWatchCallbacks() {
				c.handleWatchCallback(cb)
			}

		case childSession := <-c.proxyDoneCh:
			stopTimer(wallTimer)
			stopTicker(reconcileTicker)
			c.refreshParticipantStateAfterAnswer(childSession)

		case <-reconcileTick:
			stopTimer(wallTimer)
			stopTicker(reconcileTicker)
			c.reconcileProxyPrompts()

		case <-wallExpired:
			stopTimer(wallTimer)
			stopTicker(reconcileTicker)
			c.handleWallTimeout()
		}
	}
}

func stopTimer(t *time.Timer) {
	if t != nil {
		t.Stop()
	}
}

func stopTicker(t *time.Ticker) {
	if t != nil {
		t.Stop()
	}
}

func (c *Conn) handleCmd(cmd connCmd) {
	switch cmd.kind {
	case cmdSend:
		c.startRun(cmd.in)
	case cmdSteer:
		c.handleSteer(cmd.in)
	case cmdInterrupt:
		c.handleInterrupt()
	}
}

func isSummarizeCommand(text string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	return s == "/summarize" || s == "/synthesize" || strings.HasPrefix(s, "/summarize ") || strings.HasPrefix(s, "/synthesize ")
}

func (c *Conn) startRun(in driver.Input) {
	run := &activeRun{
		id:          ids.New(),
		userText:    strings.TrimSpace(in.Text),
		attachments: in.Attachments,
		startedAt:   c.clock(),
		active:      make(map[string]*activeSpeaker),
		failedInit:  make(map[string]bool),
	}

	for _, ph := range c.preset.Phases {
		if ph.Kind == PhaseSynthesize {
			cp := ph
			run.synthPhase = &cp
		} else {
			run.phases = append(run.phases, ph)
		}
	}

	maxRounds := int(c.cfg.MaxRounds)
	if maxRounds <= 0 {
		maxRounds = int(c.preset.Defaults.MaxTotalRounds)
	}
	if maxRounds <= 0 {
		maxRounds = 3
	}
	run.effectiveMaxRounds = maxRounds

	maxWallSec := c.cfg.MaxWallSeconds
	if maxWallSec <= 0 {
		maxWallSec = c.preset.Defaults.MaxWallSeconds
	}
	if maxWallSec > 0 {
		run.maxWall = time.Duration(maxWallSec) * time.Second
	}
	run.maxCostUSD = c.cfg.MaxCostUsd

	if isSummarizeCommand(in.Text) {
		if len(c.transcript) == 0 {
			c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "当前讨论室还没有可总结的发言记录")
			c.emit(driver.TurnEnded{})
			return
		}
		c.run = run
		run.stopReason = "用户请求立即总结"
		c.state = statePreparing
		if !c.prepareParticipants([]*nodev1.DiscussionParticipant{c.chairParticipant()}) {
			c.finishRun(errors.New("主席参与者初始化失败"))
			return
		}
		c.enterSynthesizing()
		return
	}

	if mentioned := ParseMentions(in.Text, c.cfg.Participants); len(mentioned) > 0 {
		run.targetedIDs = make(map[string]bool, len(mentioned))
		for _, id := range mentioned {
			run.targetedIDs[id] = true
		}
		if len(mentioned) == 1 {
			run.singleDirect = true
			run.phases = []PhaseSpec{
				{
					Name:       "定向回复",
					Kind:       PhaseBlind,
					Parallel:   false,
					Visibility: VisibilityOthersDelta,
					MaxRounds:  1,
					PromptHint: "用户直接向你提问，请结合已有讨论背景直接给出清晰、有依据的回答。",
				},
			}
			run.synthPhase = nil
		}
	}

	c.run = run
	c.state = statePreparing
	if !c.prepareParticipants(c.runParticipants(run)) {
		c.finishRun(errors.New("所有参与者子会话均初始化失败"))
		return
	}
	c.dispatchCurrentPhase()
}

func (c *Conn) runParticipants(run *activeRun) []*nodev1.DiscussionParticipant {
	if len(run.targetedIDs) == 0 {
		return c.cfg.Participants
	}
	var out []*nodev1.DiscussionParticipant
	for _, p := range c.cfg.Participants {
		if run.targetedIDs[p.Id] || p.Id == c.chairParticipant().Id {
			out = append(out, p)
		}
	}
	return out
}

func (c *Conn) chairParticipant() *nodev1.DiscussionParticipant {
	for _, p := range c.cfg.Participants {
		if p.Id == c.cfg.ChairParticipantId {
			return p
		}
	}
	return c.cfg.Participants[0]
}

func (c *Conn) prepareParticipants(list []*nodev1.DiscussionParticipant) bool {
	var createdAny bool
	var okCount int
	for _, p := range list {
		if p.Session != "" && c.backend.SessionExists(c.ctx, p.NodeId, p.Session) {
			okCount++
			continue
		}
		roleSpec, _ := c.preset.Role(p.Role)
		ws := cmp.Or(p.Workspace, c.workspace)
		ps, err := c.backend.CreateParticipant(c.ctx, CreateParticipantSpec{
			Workspace:         ws,
			RoomSession:       c.roomSession,
			ParticipantID:     p.Id,
			ParticipantName:   p.Name,
			Agent:             p.Agent,
			Model:             p.Model,
			Mode:              p.Mode,
			CanEdit:           roleSpec.CanEdit, // Always false in P1
			PresetTitle:       c.preset.Title,
			RoleLabel:         roleSpec.Label,
			CustomInstruction: p.CustomInstruction,
		})
		if err != nil {
			c.run.failedInit[p.Id] = true
			c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, fmt.Sprintf("参与者 %s 初始化失败：%v", p.Name, err))
			continue
		}
		p.NodeId = ps.NodeID
		p.Session = ps.Session
		if p.Model == "" && ps.Model != "" {
			p.Model = ps.Model
		}
		if p.Mode == "" && ps.Mode != "" {
			p.Mode = ps.Mode
		}
		createdAny = true
		okCount++
	}
	if createdAny {
		c.emit(driver.DiscussionConfigUpdate{Config: proto.Clone(c.cfg).(*nodev1.DiscussionConfig)})
	}
	return okCount > 0
}

func (c *Conn) dispatchCurrentPhase() {
	run := c.run
	for run.phaseIdx < len(run.phases) {
		ph := run.phases[run.phaseIdx]
		speakers := c.speakersForPhase(ph, run)
		if len(speakers) == 0 {
			run.phaseIdx++
			run.phaseRound = 0
			continue
		}
		run.phaseRound++
		run.totalRounds++
		c.state = stateDispatch
		c.dispatchRound(ph, speakers, false)
		return
	}
	// All non-synthesis phases finished.
	if run.singleDirect || run.synthPhase == nil {
		c.finishRun(nil)
		return
	}
	if run.stopReason == "" {
		run.stopReason = "完成预设讨论阶段"
	}
	c.enterSynthesizing()
}

func (c *Conn) speakersForPhase(ph PhaseSpec, run *activeRun) []*nodev1.DiscussionParticipant {
	var out []*nodev1.DiscussionParticipant
	for _, p := range c.cfg.Participants {
		if run.failedInit[p.Id] || p.Session == "" {
			continue
		}
		if len(run.targetedIDs) > 0 && !run.targetedIDs[p.Id] {
			continue
		}
		if len(ph.SpeakerRoles) > 0 && !containsString(ph.SpeakerRoles, p.Role) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (c *Conn) enterSynthesizing() {
	run := c.run
	if run.synthPhase == nil {
		c.finishRun(nil)
		return
	}
	chair := c.chairParticipant()
	if run.failedInit[chair.Id] || chair.Session == "" {
		// Fall back to first healthy participant as chair if designated chair failed init.
		chair = nil
		for _, p := range c.cfg.Participants {
			if !run.failedInit[p.Id] && p.Session != "" {
				chair = p
				break
			}
		}
		if chair == nil {
			c.finishRun(errors.New("没有可用的主席参与者来输出总结"))
			return
		}
	}
	run.inSynthesis = true
	c.state = stateSynthesizing
	c.dispatchRound(*run.synthPhase, []*nodev1.DiscussionParticipant{chair}, true)
}

func (c *Conn) dispatchRound(ph PhaseSpec, speakers []*nodev1.DiscussionParticipant, isSynth bool) {
	run := c.run
	run.active = make(map[string]*activeSpeaker, len(speakers))
	run.roundOutcomes = nil

	roundNum := int32(run.totalRounds)
	if isSynth {
		roundNum = int32(run.totalRounds + 1)
		run.progressItemID = fmt.Sprintf("dprog-%s-synth", run.id)
	} else {
		run.progressItemID = fmt.Sprintf("dprog-%s-r%d", run.id, run.totalRounds)
	}

	prog := &nodev1.DiscussionProgress{
		Round:     roundNum,
		PhaseName: ph.Name,
	}
	for _, p := range speakers {
		prog.Participants = append(prog.Participants, &nodev1.ParticipantProgress{
			ParticipantId:   p.Id,
			ParticipantName: p.Name,
			Agent:           p.Agent,
			NodeId:          p.NodeId,
			Session:         p.Session,
			State:           "running",
		})
	}
	run.progress = prog
	c.emitProgress()

	// Freeze the visible entry watermark BEFORE dispatching so parallel speakers
	// in this round cannot see each other's responses.
	dispatchMaxSeq := c.entrySeq
	steers := run.pendingSteers
	run.pendingSteers = nil

	var cursorChanged bool
	var sendAttachments []driver.Attachment
	if run.totalRounds == 1 && !isSynth {
		sendAttachments = run.attachments
	}

	for _, p := range speakers {
		prompt := c.buildPrompt(ph, p, dispatchMaxSeq, steers, isSynth)
		if ph.Visibility != VisibilityNone && dispatchMaxSeq > p.LastSeenRev {
			p.LastSeenRev = dispatchMaxSeq
			cursorChanged = true
		}

		base := c.readUsageSnapshot(p.NodeId, p.Session)
		turnSeq, err := c.backend.Send(c.ctx, p.NodeId, p.Session, prompt, sendAttachments)
		if err != nil {
			c.setProgressState(p.Id, "failed")
			c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, fmt.Sprintf("向 %s 派发失败：%v", p.Name, err))
			run.roundOutcomes = append(run.roundOutcomes, roundOutcome{participantID: p.Id, ok: false})
			continue
		}
		watchID, werr := c.backend.Watch(c.ctx, p.NodeId, p.Session, c.roomSession, turnSeq, fmt.Sprintf("discussion:%s:%s", p.Id, ph.Name))
		if werr != nil {
			c.setProgressState(p.Id, "failed")
			c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, fmt.Sprintf("订阅 %s 失败：%v", p.Name, werr))
			run.roundOutcomes = append(run.roundOutcomes, roundOutcome{participantID: p.Id, ok: false})
			continue
		}
		run.active[p.Session] = &activeSpeaker{
			participant: p,
			armedTurn:   turnSeq,
			watchID:     watchID,
			startedAt:   c.clock(),
			baseInput:   base.TotalInputTokens,
			baseOutput:  base.TotalOutputTokens,
			baseCacheR:  base.CacheReadTokens,
			baseCacheW:  base.CacheWriteTokens,
			baseCost:    base.CostUsd,
			state:       "running",
		}
	}

	if cursorChanged {
		c.emit(driver.DiscussionConfigUpdate{Config: proto.Clone(c.cfg).(*nodev1.DiscussionConfig)})
	}
	c.emitProgress()

	if len(run.active) == 0 {
		if isSynth {
			c.finishRun(errors.New("主席总结派发失败"))
			return
		}
		c.evaluateRound()
		return
	}
	c.state = stateAwaiting
}

func (c *Conn) handleWatchCallback(cb *nodev1.WatchCallback) {
	if c.run == nil || c.state != stateAwaiting {
		return
	}
	sp, ok := c.run.active[cb.Session]
	if !ok {
		return
	}
	p := sp.participant

	switch cb.Outcome {
	case nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT:
		sp.state = "needs_input"
		c.setProgressState(p.Id, "needs_input")
		c.emitProgress()
		c.bubblePendingPrompts(p)

	case nodev1.WatchOutcome_WATCH_OUTCOME_STALLED:
		sp.state = "stalled"
		c.setProgressState(p.Id, "stalled")
		c.emitProgress()
		detail := strings.TrimSpace(cb.Detail)
		if detail == "" {
			detail = "超过 15 分钟无新进展"
		}
		c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, fmt.Sprintf("参与者 %s 可能卡住：%s", p.Name, detail))

	case nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED,
		nodev1.WatchOutcome_WATCH_OUTCOME_FAILED,
		nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED:
		c.cancelProxiesForSession(p.Session)
		delete(c.run.active, cb.Session)

		sum, err := c.backend.ReadSummary(c.ctx, p.NodeId, p.Session)
		if err == nil && sum != nil {
			c.accumulateUsage(sp, sum.GetSession().GetContext())
		}

		durMs := max(c.clock().Sub(sp.startedAt).Milliseconds(), 0)
		if cb.Outcome == nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED && err == nil && sum != nil && strings.TrimSpace(sum.LatestResult) != "" {
			entry := c.recordEntry(p, sum.LatestResult, durMs)
			c.setProgressState(p.Id, "done")
			c.run.roundOutcomes = append(c.run.roundOutcomes, roundOutcome{
				participantID: p.Id,
				ok:            true,
				entry:         entry,
			})
		} else {
			c.setProgressState(p.Id, "failed")
			reason := cb.Outcome.String()
			if err != nil {
				reason = err.Error()
			} else if sum != nil && sum.GetSession().GetError() != "" {
				reason = sum.GetSession().GetError()
			} else if cb.Outcome == nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED {
				reason = "返回内容为空"
			}
			c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, fmt.Sprintf("参与者 %s 本轮未完成（%s）", p.Name, reason))
			c.run.roundOutcomes = append(c.run.roundOutcomes, roundOutcome{
				participantID: p.Id,
				ok:            false,
			})
		}
		c.emitProgress()

		if len(c.run.active) == 0 {
			if c.run.inSynthesis {
				c.finishRun(nil)
			} else {
				c.evaluateRound()
			}
		}
	}
}

func (c *Conn) recordEntry(p *nodev1.DiscussionParticipant, rawText string, durMs int64) *nodev1.DiscussionEntry {
	run := c.run
	var kind nodev1.DiscussionEntryKind
	var roundNum int32
	if run.inSynthesis {
		kind = nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS
		roundNum = int32(run.totalRounds + 1)
	} else {
		ph := run.phases[run.phaseIdx]
		kind = entryKindForPhase(ph.Kind)
		roundNum = int32(run.totalRounds)
	}

	var body, stance, confidence string
	var status nodev1.DiscussionVoteStatus
	if run.inSynthesis {
		parsed := ParseMeta(rawText)
		body = strings.TrimSpace(parsed.Body)
		if body == "" {
			body = strings.TrimSpace(rawText)
		}
		stance = parsed.Stance
		confidence = parsed.Confidence
		status = nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS
	} else {
		parsed := ParseMeta(rawText)
		body = parsed.Body
		stance = parsed.Stance
		confidence = parsed.Confidence
		status = parsed.Status
	}

	entry := &nodev1.DiscussionEntry{
		ParticipantId:   p.Id,
		ParticipantName: p.Name,
		Agent:           p.Agent,
		Model:           p.Model,
		Role:            p.Role,
		NodeId:          p.NodeId,
		Session:         p.Session,
		Round:           roundNum,
		Kind:            kind,
		Text:            strings.ToValidUTF8(body, "\uFFFD"),
		Stance:          strings.ToValidUTF8(stance, "\uFFFD"),
		Confidence:      confidence,
		Status:          status,
		DurationMs:      durMs,
	}

	c.entrySeq++
	c.transcript = append(c.transcript, transcriptRecord{
		seq:   c.entrySeq,
		runID: run.id,
		entry: proto.Clone(entry).(*nodev1.DiscussionEntry),
	})

	itemID := fmt.Sprintf("dentry-%s-%d-%s", run.id, c.entrySeq, p.Id)
	c.emit(driver.Upsert{Item: &nodev1.Item{
		Id:   itemID,
		Body: &nodev1.Item_Discussion{Discussion: entry},
	}})
	return entry
}

func (c *Conn) evaluateRound() {
	run := c.run
	c.state = stateRoundEval

	var succeeded []*nodev1.DiscussionEntry
	for _, o := range run.roundOutcomes {
		if o.ok && o.entry != nil {
			succeeded = append(succeeded, o.entry)
		}
	}
	if len(succeeded) == 0 {
		c.finishRun(errors.New("本轮所有参与者均执行失败，讨论已中止"))
		return
	}

	if run.singleDirect {
		c.finishRun(nil)
		return
	}

	ph := run.phases[run.phaseIdx]

	// Stopping condition 1: all succeeded speakers returned PASS.
	if ph.StopOnAllPass {
		allPass := true
		for _, e := range succeeded {
			if e.Status != nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_PASS {
				allPass = false
				break
			}
		}
		if allPass {
			run.stopReason = "全员 PASS，无新增观点"
			c.enterSynthesizing()
			return
		}
	}

	// Stopping condition 2: normalized stances converged (only in phases with StopOnAgree, e.g. cross-examine).
	if ph.StopOnAgree && len(succeeded) >= 2 {
		if commonStance, converged := stancesConverged(succeeded); converged {
			run.stopReason = fmt.Sprintf("各方立场已一致（%s）", commonStance)
			c.enterSynthesizing()
			return
		}
	}

	// Stopping condition 3: wall-time budget.
	if run.maxWall > 0 && c.clock().Sub(run.startedAt) >= run.maxWall {
		run.stopReason = "已达到耗时上限"
		c.enterSynthesizing()
		return
	}

	// Stopping condition 4: cost budget.
	if run.maxCostUSD > 0 && run.usage.CostUSD >= run.maxCostUSD {
		run.stopReason = fmt.Sprintf("已达到费用上限（$%.4f）", run.maxCostUSD)
		c.enterSynthesizing()
		return
	}

	// Stopping condition 5: total round cap.
	if run.totalRounds >= run.effectiveMaxRounds {
		run.stopReason = fmt.Sprintf("已达到轮数上限（%d 轮）", run.effectiveMaxRounds)
		c.enterSynthesizing()
		return
	}

	// Decide whether to stay in current phase or advance to next phase.
	// If user configured a larger MaxRounds than the preset default, allow the
	// last non-synthesis phase (typically cross-examine) to expand up to the cap.
	phaseCap := ph.MaxRounds
	if run.phaseIdx == len(run.phases)-1 && run.effectiveMaxRounds > int(c.preset.Defaults.MaxTotalRounds) {
		remaining := run.effectiveMaxRounds - run.totalRounds
		if remaining > 0 {
			phaseCap = run.phaseRound + remaining
		}
	}
	if run.phaseRound >= phaseCap {
		run.phaseIdx++
		run.phaseRound = 0
	}
	c.dispatchCurrentPhase()
}

func stancesConverged(entries []*nodev1.DiscussionEntry) (string, bool) {
	var normFirst, rawFirst string
	for _, e := range entries {
		if e.Status == nodev1.DiscussionVoteStatus_DISCUSSION_VOTE_STATUS_BLOCKED {
			return "", false
		}
		n := NormalizeStance(e.Stance)
		if n == "" {
			return "", false
		}
		if normFirst == "" {
			normFirst = n
			rawFirst = e.Stance
		} else if n != normFirst {
			return "", false
		}
	}
	return rawFirst, normFirst != ""
}

func (c *Conn) handleSteer(in driver.Input) {
	if c.run == nil {
		return
	}
	if isSummarizeCommand(in.Text) {
		if c.run.inSynthesis || c.run.synthPhase == nil {
			return
		}
		c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_INFO, "已收到立即总结指令，正在由主席汇总当前讨论结果…")
		c.cancelActiveSpeakers(true)
		chair := c.chairParticipant()
		if chair != nil && chair.Session != "" {
			_ = c.backend.WaitIdle(c.ctx, chair.NodeId, chair.Session, 5*time.Second)
		}
		c.run.stopReason = "用户请求立即总结"
		c.enterSynthesizing()
		return
	}
	if s := strings.TrimSpace(in.Text); s != "" {
		c.run.pendingSteers = append(c.run.pendingSteers, s)
	}
}

func (c *Conn) handleInterrupt() {
	if c.run == nil {
		return
	}
	c.cleanupActiveRun(true)
	c.finishRun(nil)
}

func (c *Conn) handleWallTimeout() {
	if c.run == nil || c.state != stateAwaiting {
		return
	}
	if c.run.inSynthesis {
		c.cleanupActiveRun(true)
		c.finishRun(errors.New("主席总结超过讨论时间上限"))
		return
	}
	c.emitNotice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "讨论已达到耗时上限，停止本轮并转入主席总结")
	c.cancelActiveSpeakers(true)
	chair := c.chairParticipant()
	if chair != nil && chair.Session != "" {
		_ = c.backend.WaitIdle(c.ctx, chair.NodeId, chair.Session, 5*time.Second)
	}
	c.run.stopReason = "已达到耗时上限"
	c.enterSynthesizing()
}

func (c *Conn) cleanupActiveRun(markProgress bool) {
	if c.run == nil {
		return
	}
	c.cancelActiveSpeakers(markProgress)
}

func (c *Conn) cancelActiveSpeakers(markProgress bool) {
	if c.run == nil {
		return
	}
	cancelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for sessName, sp := range c.run.active {
		_ = c.backend.Unwatch(cancelCtx, sp.participant.NodeId, sessName, c.roomSession, sp.watchID)
		_ = c.backend.Interrupt(cancelCtx, sp.participant.NodeId, sessName)
		c.cancelProxiesForSession(sessName)
		if markProgress {
			c.setProgressState(sp.participant.Id, "skipped")
		}
		delete(c.run.active, sessName)
	}
	if markProgress && c.run.progress != nil {
		c.emitProgress()
	}
}

func (c *Conn) finishRun(err error) {
	var usage driver.Usage
	if c.run != nil {
		usage = c.run.usage
	}
	c.cancelAllProxies()
	c.run = nil
	c.state = stateIdle
	c.emit(driver.TurnEnded{Err: err, Usage: usage})
}

func (c *Conn) bubblePendingPrompts(p *nodev1.DiscussionParticipant) {
	sum, err := c.backend.ReadSummary(c.ctx, p.NodeId, p.Session)
	if err != nil || sum == nil {
		return
	}
	for _, pq := range sum.PendingQuestions {
		proxyID := fmt.Sprintf("proxy-%s-%s", p.Id, pq.ItemId)
		c.proxyMu.Lock()
		_, exists := c.proxyPrompts[proxyID]
		c.proxyMu.Unlock()
		if exists {
			continue
		}
		kind := nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL
		if len(pq.Questions) > 0 {
			kind = nodev1.PromptKind_PROMPT_KIND_QUESTION
		}
		title := strings.TrimSpace(pq.Title)
		if title == "" {
			title = "等待确认"
		}
		opts := make([]*nodev1.PromptOption, len(pq.Options))
		for i, o := range pq.Options {
			opts[i] = proto.Clone(o).(*nodev1.PromptOption)
		}
		qs := make([]*nodev1.PromptQuestion, len(pq.Questions))
		for i, q := range pq.Questions {
			qs[i] = proto.Clone(q).(*nodev1.PromptQuestion)
		}
		it := &nodev1.Item{
			Id: proxyID,
			Body: &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
				Kind:      kind,
				State:     nodev1.PromptState_PROMPT_STATE_PENDING,
				Title:     fmt.Sprintf("[%s] %s", p.Name, title),
				Body:      pq.Body,
				Options:   opts,
				Questions: qs,
			}},
		}
		c.proxyMu.Lock()
		c.proxyPrompts[proxyID] = &proxyPromptRef{
			proxyID:       proxyID,
			participantID: p.Id,
			nodeID:        p.NodeId,
			session:       p.Session,
			childItemID:   pq.ItemId,
			item:          proto.Clone(it).(*nodev1.Item),
		}
		c.proxyMu.Unlock()
		c.emit(driver.Upsert{Item: it})
	}
}

func (c *Conn) hasProxyPrompts() bool {
	c.proxyMu.Lock()
	defer c.proxyMu.Unlock()
	return len(c.proxyPrompts) > 0
}

func (c *Conn) removeProxy(proxyID string) {
	c.proxyMu.Lock()
	delete(c.proxyPrompts, proxyID)
	c.proxyMu.Unlock()
}

func (c *Conn) cancelProxiesForSession(childSession string) {
	var canceled []*proxyPromptRef
	c.proxyMu.Lock()
	for id, ref := range c.proxyPrompts {
		if ref.session == childSession {
			canceled = append(canceled, ref)
			delete(c.proxyPrompts, id)
		}
	}
	c.proxyMu.Unlock()
	for _, ref := range canceled {
		cp := proto.Clone(ref.item).(*nodev1.Item)
		cp.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
		c.emit(driver.Upsert{Item: cp})
	}
}

func (c *Conn) cancelAllProxies() {
	var canceled []*proxyPromptRef
	c.proxyMu.Lock()
	for id, ref := range c.proxyPrompts {
		canceled = append(canceled, ref)
		delete(c.proxyPrompts, id)
	}
	c.proxyMu.Unlock()
	for _, ref := range canceled {
		cp := proto.Clone(ref.item).(*nodev1.Item)
		cp.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
		c.emit(driver.Upsert{Item: cp})
	}
}

func (c *Conn) refreshParticipantStateAfterAnswer(childSession string) {
	if c.run == nil {
		return
	}
	sp, ok := c.run.active[childSession]
	if !ok {
		return
	}
	// If no remaining proxy prompts for this participant, restore progress state to running.
	c.proxyMu.Lock()
	stillPending := false
	for _, ref := range c.proxyPrompts {
		if ref.session == childSession {
			stillPending = true
			break
		}
	}
	c.proxyMu.Unlock()
	if !stillPending && sp.state == "needs_input" {
		sp.state = "running"
		c.setProgressState(sp.participant.Id, "running")
		c.emitProgress()
	}
}

// reconcileProxyPrompts detects when a user answered a participant's prompt
// directly inside the child session and auto-cancels the stale proxy prompt in
// the discussion room.
func (c *Conn) reconcileProxyPrompts() {
	c.proxyMu.Lock()
	if len(c.proxyPrompts) == 0 {
		c.proxyMu.Unlock()
		return
	}
	bySession := make(map[string][]*proxyPromptRef)
	for _, ref := range c.proxyPrompts {
		bySession[ref.session] = append(bySession[ref.session], ref)
	}
	c.proxyMu.Unlock()

	for childSess, refs := range bySession {
		sum, err := c.backend.ReadSummary(c.ctx, refs[0].nodeID, childSess)
		if err != nil || sum == nil {
			continue
		}
		liveIDs := make(map[string]bool, len(sum.PendingQuestions))
		for _, pq := range sum.PendingQuestions {
			liveIDs[pq.ItemId] = true
		}
		var canceledAny bool
		for _, ref := range refs {
			if !liveIDs[ref.childItemID] {
				c.proxyMu.Lock()
				_, stillThere := c.proxyPrompts[ref.proxyID]
				delete(c.proxyPrompts, ref.proxyID)
				c.proxyMu.Unlock()
				if stillThere {
					cp := proto.Clone(ref.item).(*nodev1.Item)
					cp.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
					c.emit(driver.Upsert{Item: cp})
					canceledAny = true
				}
			}
		}
		if canceledAny {
			c.refreshParticipantStateAfterAnswer(childSess)
		}
	}
}

func (c *Conn) readUsageSnapshot(nodeID, session string) *nodev1.ContextUsage {
	sum, err := c.backend.ReadSummary(c.ctx, nodeID, session)
	if err != nil || sum == nil || sum.GetSession().GetContext() == nil {
		return &nodev1.ContextUsage{}
	}
	return sum.GetSession().GetContext()
}

func (c *Conn) accumulateUsage(sp *activeSpeaker, after *nodev1.ContextUsage) {
	if c.run == nil || after == nil {
		return
	}
	if d := after.TotalInputTokens - sp.baseInput; d > 0 {
		c.run.usage.InputTokens += d
	}
	if d := after.TotalOutputTokens - sp.baseOutput; d > 0 {
		c.run.usage.OutputTokens += d
	}
	if d := after.CacheReadTokens - sp.baseCacheR; d > 0 {
		c.run.usage.CacheReadTokens += d
	}
	if d := after.CacheWriteTokens - sp.baseCacheW; d > 0 {
		c.run.usage.CacheWriteTokens += d
	}
	if d := after.CostUsd - sp.baseCost; d > 0 {
		c.run.usage.CostUSD += d
	}
}

func (c *Conn) setProgressState(participantID, state string) {
	if c.run == nil || c.run.progress == nil {
		return
	}
	for _, pp := range c.run.progress.Participants {
		if pp.ParticipantId == participantID {
			pp.State = state
			return
		}
	}
}

func (c *Conn) emitProgress() {
	if c.run == nil || c.run.progress == nil {
		return
	}
	c.emit(driver.Upsert{Item: &nodev1.Item{
		Id:   c.run.progressItemID,
		Body: &nodev1.Item_DiscussionProgress{DiscussionProgress: proto.Clone(c.run.progress).(*nodev1.DiscussionProgress)},
	}})
}

func (c *Conn) emitNotice(level nodev1.NoticeLevel, text string) {
	c.emit(driver.Upsert{Item: &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}})
}

// buildPrompt constructs the bounded XML <discussion_context> prompt for one
// participant in the given phase. Phrasing intentionally avoids English trigger
// substrings used by testdata fake CLIs while remaining crisp for real LLMs.
func (c *Conn) buildPrompt(ph PhaseSpec, p *nodev1.DiscussionParticipant, maxSeq int64, steers []string, isSynth bool) string {
	roleSpec, _ := c.preset.Role(p.Role)
	roleLabel := cmp.Or(roleSpec.Label, p.Role)
	roundNum := c.run.totalRounds
	if isSynth {
		roundNum = c.run.totalRounds + 1
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<discussion_context preset=%q round=%q phase=%q role=%q participant=%q>\n",
		c.preset.ID, fmt.Sprintf("%d", roundNum), ph.Name, roleLabel, p.Name)
	b.WriteString("规则：\n")
	b.WriteString("1. 本讨论为只读分析，请勿修改、创建或删除工作区文件。\n")
	if roleSpec.SystemPrompt != "" {
		fmt.Fprintf(&b, "2. 角色定位：%s\n", roleSpec.SystemPrompt)
	}
	if p.CustomInstruction != "" {
		fmt.Fprintf(&b, "3. 补充指示：%s\n", p.CustomInstruction)
	}
	if ph.PromptHint != "" {
		fmt.Fprintf(&b, "阶段要求：%s\n", ph.PromptHint)
	}
	if isSynth && c.run.stopReason != "" {
		fmt.Fprintf(&b, "收尾触发原因：%s\n", c.run.stopReason)
	}
	if !isSynth {
		b.WriteString("回复末尾请附带以下三行元信息：\n")
		b.WriteString(metaMarker + "\n")
		b.WriteString("STANCE: <15字以内立场>\n")
		b.WriteString("CONFIDENCE: high|medium|low\n")
		b.WriteString("STATUS: CONTINUE|PASS|BLOCKED\n")
	}
	b.WriteString("</discussion_context>\n\n")

	if c.run.userText != "" && !isSummarizeCommand(c.run.userText) {
		fmt.Fprintf(&b, "议题：\n%s\n", c.run.userText)
	}

	switch ph.Visibility {
	case VisibilityOthersDelta:
		var delta []transcriptRecord
		for _, rec := range c.transcript {
			if rec.seq > p.LastSeenRev && rec.seq <= maxSeq && rec.entry.ParticipantId != p.Id {
				delta = append(delta, rec)
			}
		}
		if len(delta) > 0 {
			b.WriteString("\n其他参与者的最新发言：\n")
			for _, rec := range delta {
				writeTranscriptEntry(&b, rec.entry)
			}
		}
	case VisibilityFullTranscript:
		var entries []transcriptRecord
		for _, rec := range c.transcript {
			if rec.runID == c.run.id || isSummarizeCommand(c.run.userText) {
				entries = append(entries, rec)
			}
		}
		if len(entries) > 0 {
			b.WriteString("\n讨论全过程记录：\n")
			for _, rec := range entries {
				writeTranscriptEntry(&b, rec.entry)
			}
		}
	}

	if len(steers) > 0 {
		b.WriteString("\n主持人补充的用户插话：\n")
		for _, s := range steers {
			fmt.Fprintf(&b, "- %s\n", s)
		}
	}

	return strings.TrimSpace(b.String())
}

func writeTranscriptEntry(b *strings.Builder, e *nodev1.DiscussionEntry) {
	fmt.Fprintf(b, "\n--- [%s | 第%d轮", e.ParticipantName, e.Round)
	if e.Stance != "" {
		fmt.Fprintf(b, " | 立场：%s", e.Stance)
	}
	if e.Confidence != "" {
		fmt.Fprintf(b, " | 置信度：%s", e.Confidence)
	}
	b.WriteString("] ---\n")
	b.WriteString(strings.TrimSpace(e.Text))
	b.WriteByte('\n')
}

func entryKindForPhase(k PhaseKind) nodev1.DiscussionEntryKind {
	switch k {
	case PhaseBlind:
		return nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_BLIND
	case PhaseCrossExamine:
		return nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_CROSS_EXAMINE
	case PhaseVote:
		return nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_VOTE
	case PhaseSynthesize:
		return nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS
	default:
		return nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_UNSPECIFIED
	}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
