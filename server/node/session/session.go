package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/internal/pricing"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/git"
	"github.com/1molchuan/trizano/server/node/session/discussion"
	"github.com/1molchuan/trizano/server/node/store"
)

var errStopped = connect.NewError(connect.CodeNotFound, "session was deleted")

type promptSource bool

const (
	humanPrompt    promptSource = true  // Sent from a client, including edits and steers.
	internalPrompt promptSource = false // Agent and node messages must not affect prompt order.
)

// Delivery IDs are opaque and persisted with the session. A dash cannot occur
// in an existing base32 ID, so old queues keep their human origin.
const internalQueuePrefix = "internal-"

func (source promptSource) deliveryID() string {
	if source == internalPrompt {
		return internalQueuePrefix + ids.New()
	}
	return ids.New()
}

type pendingSteerMsg struct {
	id       string
	turnID   string
	text     string
	resolved []driver.Attachment
}

func queuedMessage(id, text string, attachments []*nodev1.Attachment) *nodev1.QueuedMessage {
	return &nodev1.QueuedMessage{
		Id:          id,
		Text:        text,
		Attachments: attachments,
		Mode:        nodev1.SendMode_SEND_MODE_QUEUE,
		CreateTime:  timestamppb.Now(),
	}
}

// command is what another goroutine has the session's own run: f, with the
// timeline in memory unless it does without (light).
type command struct {
	f     func() error
	light bool
	done  chan error
}

// timelineIdle is how long a session without an agent process keeps its
// timeline in memory after it was last asked for anything. Two minutes covers
// quick tab switches and follow-up reads while dropping megabyte-scale
// histories promptly once the user moves on.
var timelineIdle = 2 * time.Minute

// agentIdle is how long a resumable agent process stays alive after its last
// activity: measured ~290 MB per claude and ~580 MB per agy process, so 10m
// reclaims memory promptly while keeping back-to-back turns warm.
var agentIdle = 10 * time.Minute

// nonResumableAgentIdle preserves the legacy 30m idle window for connections
// that cannot resume without losing conversation context.
var nonResumableAgentIdle = 30 * time.Minute

// childAgentIdle is the grace window after a delegated child session's turn
// ends and its watch callback is delivered to the parent, leaving room for an
// immediate follow-up before releasing the agent process.
var childAgentIdle = 30 * time.Second

// Session is one conversation. Its fields after mgr are owned by the run
// goroutine; every other goroutine goes through do.
type Session struct {
	mgr      *Manager
	id       string
	agent    string
	sideHost string // immutable creation-time owner for manager lookups
	running  atomic.Bool
	cmds     chan command
	quit     chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once

	data           *nodev1.Session
	handle         string
	pendingContext string
	// forkFrom is the handle of the conversation this one branches off: until
	// the agent told a handle of its own, every start forks that one.
	forkFrom string
	// resumeAt is the anchor passed via Spec.ResumeAt on the next start after
	// native truncation (Claude --resume-session-at); cleared once Send succeeds.
	resumeAt     string
	pinnedState  sessionPinState
	pendingSteer *pendingSteerMsg
	pendingEdit  *pendingEdit
	// items is the timeline and index where each of its items is in it. The
	// store holds the timeline too, so a session holds it only while it is
	// in use: both are nil while the session sleeps, see wake and sleep.
	items []*nodev1.Item
	index map[string]int
	// Older nodes skipped Codex's subAgentActivity items. Read the native
	// record lazily, only for sessions that already have a thread on disk.
	codexSubagents func() []*nodev1.Item
	// unsaved are the items streamed into since they were stored.
	unsaved map[string]bool
	// idle fires once the session was left alone for timelineIdle.
	idle *time.Timer
	// agentIdle fires once the agent process was left alone for agentIdle.
	agentIdle        *time.Timer
	childGrace       bool
	sessionAllows    map[string]bool
	driverToSession  map[string]string
	sessionToDriver  map[string]string
	conn             driver.Conn
	sessionCLI       string
	turn             string
	turnReadOnly     bool
	turnIDBySeq      map[int64]string
	autoDeniedByTurn map[string][]discussion.DeniedOp
	turnStart        time.Time
	lastProgress     time.Time
	genStart         time.Time
	genElapsed       time.Duration
	interrupting     bool
	// restart tells Send to start the agent again before the next turn, as
	// settings it took need.
	restart bool
	// tasks are by the agent's own id.
	tasks    map[string]*nodev1.Task
	commands []*nodev1.SlashCommand
	// streamed holds the text streamed into items and not yet applied, in
	// the order the items were first streamed into; flushDue fires when it
	// is to be. See delta.
	streamed []*streamedText
	flushDue *time.Timer
	// cappedTools holds head+rolling-tail buffers for tool items whose streamed
	// output exceeded maxToolOutputBytes and stopped emitting ItemDelta events.
	cappedTools map[string]*cappedToolStream

	// T3code-style automatic title generation state (owned by run goroutine).
	titleLocked      bool
	titleAutoRan     bool
	titleNeedsRefine bool
	titleGenSeq      uint64
}

// newSession makes the session of a stored conversation. It sleeps: its
// timeline stays in the store until something asks for it.
func newSession(m *Manager, data *nodev1.Session, handle, pendingContext string, tasks []*nodev1.Task) *Session {
	s := &Session{
		mgr:            m,
		id:             idOf(data.Name),
		agent:          data.Agent,
		sideHost:       data.SideSessionOf,
		cmds:           make(chan command),
		quit:           make(chan struct{}),
		stopped:        make(chan struct{}),
		data:           data,
		handle:         handle,
		pendingContext: pendingContext,
		tasks:          make(map[string]*nodev1.Task, len(tasks)),
		idle:           time.NewTimer(timelineIdle),
		agentIdle:      time.NewTimer(nonResumableAgentIdle),
		sessionAllows:  make(map[string]bool),
	}
	s.running.Store(data.State == nodev1.SessionState_SESSION_STATE_RUNNING)
	if data.Agent == "codex" && handle != "" {
		s.codexSubagents = sync.OnceValue(func() []*nodev1.Item { return readCodexSubagents(handle) })
	}
	for _, t := range tasks {
		s.tasks[taskID(t.Name)] = t
	}
	return s
}

// wake reads the timeline from the store unless the session holds it, and
// puts off forgetting it. Legacy full tool items are split into items +
// item_details in one transaction so awake memory holds only brief items.
func (s *Session) wake() error {
	if s.index == nil {
		items, err := s.mgr.store.Items(s.id)
		if err != nil {
			return err
		}
		var splits []store.ItemDetail
		for i, it := range items {
			fillDiffStats(it)
			if brief, ok := abbreviateItem(it); ok {
				splits = append(splits, store.ItemDetail{Brief: brief, Full: it})
				items[i] = brief
			}
		}
		if len(splits) > 0 {
			if err := s.mgr.store.SplitItems(s.id, splits); err != nil {
				return err
			}
		}
		s.items, s.index = items, make(map[string]int, len(items))
		for i, it := range items {
			s.index[it.Id] = i
		}
	}
	s.idle.Reset(timelineIdle)
	if s.conn != nil {
		s.agentIdle.Reset(s.agentIdleDuration())
	}
	return nil
}

// save stores the items streamed into since they were stored: text streams
// into the timeline in memory, and an item is stored when its agent reports
// it whole, which it does not for one it was interrupted in.
func (s *Session) save() {
	for id := range s.unsaved {
		// A rewind may have dropped the item since.
		if i, ok := s.index[id]; ok {
			s.mgr.persistItem(s.id, s.items[i])
		}
	}
	s.unsaved = nil
}

// sleep forgets the timeline, which the store holds.
func (s *Session) sleep() {
	s.flushCappedTools()
	s.save()
	s.items, s.index = nil, nil
}

// recover settles what a previous node process left running. It runs
// before the session's goroutine starts. Only a session that was in a turn
// or waited for an answer has anything in its timeline to settle; the
// others stay asleep.
func (s *Session) recover() error {
	s.endTasks()
	d := s.data.Delivery
	waiting := d.GetState() == nodev1.DeliveryState_DELIVERY_STATE_WAITING_RESEND
	if s.data.TitleGenerating || waiting {
		s.data.TitleGenerating = false
		if waiting {
			d.State = nodev1.DeliveryState_DELIVERY_STATE_RESEND_FAILED
			d.Error = "节点重启，重发中断，消息已保留在队列中"
		}
		s.persist()
	}
	running := s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING
	if !running && !s.data.Attention {
		return nil
	}
	if err := s.wake(); err != nil {
		return err
	}
	s.cancelPrompts()
	if running {
		if s.data.Agent == DiscussionAgentID {
			s.settleDiscussionProgress()
		}
		if tid := s.lastUnclosedTurn(); tid != "" {
			s.turn = tid
			s.settleRunningTools(nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED)
			s.settleStreaming(false)
			s.upsert(&nodev1.Item{
				Id: "end-" + tid,
				Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{
					Outcome: nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED,
				}},
			})
			s.turn = ""
		}
		s.upsert(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "节点重启，上一轮对话已中断"))
		s.data.LastTurnOutcome = nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED
		s.setState(nodev1.SessionState_SESSION_STATE_IDLE, "")
	}
	return nil
}

// settleDiscussionProgress marks any non-terminal participant progress states
// left over from a crash/restart as skipped so UI progress cards never hang.
func (s *Session) settleDiscussionProgress() {
	for _, it := range s.items {
		prog := it.GetDiscussionProgress()
		if prog == nil {
			continue
		}
		dirty := false
		for _, pp := range prog.Participants {
			if pp.State == "running" || pp.State == "needs_input" || pp.State == "stalled" || pp.State == "waiting" {
				dirty = true
				break
			}
		}
		if !dirty {
			continue
		}
		cp := proto.Clone(it).(*nodev1.Item)
		for _, pp := range cp.GetDiscussionProgress().Participants {
			if pp.State == "running" || pp.State == "needs_input" || pp.State == "stalled" || pp.State == "waiting" {
				pp.State = "skipped"
			}
		}
		s.upsert(cp)
	}
}

// lastUnclosedTurn returns the turn id of the latest turn in s.items that has
// no TurnEnd item yet, or "" if every turn is already closed.
func (s *Session) lastUnclosedTurn() string {
	for i := len(s.items) - 1; i >= 0; i-- {
		tid, ok := turnOf(s.items[i])
		if !ok {
			continue
		}
		if _, closed := s.index["end-"+tid]; closed {
			return ""
		}
		return tid
	}
	return ""
}

func (s *Session) run() {
	defer close(s.stopped)
	for {
		var events <-chan driver.Event
		if s.conn != nil {
			events = s.conn.Events()
		}
		var due <-chan time.Time
		if s.flushDue != nil {
			due = s.flushDue.C
		}
		// An agent process reports into the timeline whenever it likes, so
		// only a session without one sleeps.
		var idle, agentIdled <-chan time.Time
		if s.index != nil && s.conn == nil {
			idle = s.idle.C
		}
		if s.conn != nil {
			agentIdled = s.agentIdle.C
		}
		select {
		case c := <-s.cmds:
			s.flushStreamed()
			if !c.light {
				if err := s.wake(); err != nil {
					c.done <- err
					continue
				}
				s.drainEvents()
			}
			c.done <- c.f()
		case ev, ok := <-events:
			s.onEvent(ev, ok)
		case <-due:
			s.flushStreamed()
		case <-idle:
			s.sleep()
		case <-agentIdled:
			if !s.agentCloseBlocked() {
				s.closeConn()
				s.sleep()
			} else {
				s.agentIdle.Reset(s.agentIdleDuration())
			}
		case <-s.quit:
			if s.pendingEdit != nil {
				s.pendingEdit.done <- pendingEditResult{err: errStopped}
				s.pendingEdit = nil
			}
			if s.conn != nil {
				s.closeConn()
			}
			// What an agent streamed into a turn that ends here is stored
			// like that of a turn that ended.
			s.flushStreamed()
			s.flushCappedTools()
			s.save()
			return
		}
	}
}

// onEvent takes what the agent reported; ok is false once its process exited.
func (s *Session) onEvent(ev driver.Event, ok bool) {
	s.idle.Reset(timelineIdle)
	if !ok {
		s.flushStreamed()
		s.connExited()
		return
	}
	if _, ok := ev.(driver.Delta); !ok {
		s.flushStreamed()
	}
	s.apply(ev)
	if s.conn != nil {
		s.agentIdle.Reset(s.agentIdleDuration())
	}
}

// drainEvents takes what the agent already reported before a command runs,
// so that the command sees the session as the agent left it: a send must not
// open a turn that the end of an earlier one, still waiting here, closes.
func (s *Session) drainEvents() {
	for s.conn != nil {
		select {
		case ev, ok := <-s.conn.Events():
			s.onEvent(ev, ok)
		default:
			s.flushStreamed()
			return
		}
	}
}

func (s *Session) stop() {
	s.stopOnce.Do(func() { close(s.quit) })
	<-s.stopped
}

// do runs f on the session's goroutine, with the timeline in memory, and
// returns its error.
func (s *Session) do(ctx context.Context, f func() error) error {
	return s.ask(ctx, command{f: f})
}

// look is do without the timeline, for what concerns the session alone:
// listing the sessions or archiving one must not read its timeline.
func (s *Session) look(ctx context.Context, f func() error) error {
	return s.ask(ctx, command{f: f, light: true})
}

func (s *Session) ask(ctx context.Context, c command) error {
	c.done = make(chan error, 1)
	select {
	case s.cmds <- c:
	case <-s.stopped:
		return errStopped
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-c.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Session) snapshot() *nodev1.Session {
	out, _ := s.Snapshot(context.Background())
	return out
}

// Snapshot reads a light clone of Session metadata without waking a sleeping
// timeline, respecting ctx cancellation.
func (s *Session) Snapshot(ctx context.Context) (*nodev1.Session, error) {
	var out *nodev1.Session
	err := s.look(ctx, func() error {
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	return out, err
}

type watchSnapshot struct {
	Title           string
	Agent           string
	State           nodev1.SessionState
	TurnSeq         int64
	LastTurnOutcome nodev1.TurnOutcome
	Attention       bool
	PendingPrompts  []*nodev1.PendingQuestionSummary
	LastProgress    time.Time
}

// watchView reads the fields needed by watch reconciliation without waking a
// sleeping session or cloning the full Session proto.
func (s *Session) watchView(ctx context.Context) (*watchSnapshot, error) {
	var out *watchSnapshot
	err := s.look(ctx, func() error {
		snap := &watchSnapshot{
			Title:           s.data.Title,
			Agent:           s.data.Agent,
			State:           s.data.State,
			TurnSeq:         s.data.TurnSeq,
			LastTurnOutcome: s.data.LastTurnOutcome,
			Attention:       s.data.Attention,
			LastProgress:    s.lastProgress,
		}
		if s.data.Attention && len(s.items) > 0 {
			snap.PendingPrompts = s.pendingQuestionSummariesLocked()
		}
		out = snap
		return nil
	})
	return out, err
}

func (s *Session) pendingQuestionSummariesLocked() []*nodev1.PendingQuestionSummary {
	var out []*nodev1.PendingQuestionSummary
	for _, it := range s.items {
		p := it.GetPrompt()
		if p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
			cp := proto.Clone(p).(*nodev1.Prompt)
			out = append(out, &nodev1.PendingQuestionSummary{
				ItemId:    it.Id,
				Kind:      cp.Kind,
				Title:     cp.Title,
				Body:      cp.Body,
				Questions: cp.Questions,
				Options:   cp.Options,
			})
		}
	}
	return out
}

// View returns the session's timeline with full (unabbreviated) tool items.
func (s *Session) View(ctx context.Context, lastTurns int) (*nodev1.GetSessionViewResponse, error) {
	return s.GetView(ctx, lastTurns, false)
}

// GetView is the session's timeline: all of it, or with lastTurns > 0 the last
// that many turns, from the first item of the earliest on, without the items of
// earlier turns that came later (their subagents' steps). When briefTools is
// false, abbreviated tool items are hydrated from item_details.
func (s *Session) GetView(ctx context.Context, lastTurns int, briefTools bool) (*nodev1.GetSessionViewResponse, error) {
	var view *nodev1.GetSessionViewResponse
	err := s.look(ctx, func() error {
		view = &nodev1.GetSessionViewResponse{
			Session:  proto.Clone(s.data).(*nodev1.Session),
			Commands: cloneCommands(s.commands),
		}
		if lastTurns > 0 && s.index == nil && s.conn == nil {
			return s.viewTailFromStore(lastTurns, briefTools, view)
		}
		if err := s.wake(); err != nil {
			return err
		}
		// The view leaves out the items of earlier turns: those before the
		// first of the last turns, and their subagents' later steps.
		items, earlier, left := s.items, map[string]bool{}, []*nodev1.Item(nil)
		if lastTurns > 0 {
			var turns []string
			first := map[string]int{}
			for i, it := range s.items {
				if t, ok := turnOf(it); ok {
					if _, seen := first[t]; !seen {
						first[t] = i
						turns = append(turns, t)
					}
				}
			}
			if cut := len(turns) - lastTurns; cut > 0 {
				for _, t := range turns[:cut] {
					earlier[t] = true
				}
				left = slices.Clone(s.items[:first[turns[cut]]])
				items = s.items[first[turns[cut]]:]
				view.EarlierTurns = int32(cut)
			}
		}
		for _, it := range items {
			if earlier[it.Turn] {
				left = append(left, it)
			} else {
				view.Items = append(view.Items, proto.Clone(it).(*nodev1.Item))
			}
		}
		if view.EarlierTurns > 0 {
			view.EarlierChanges = changeTotals(left)
		}
		if !briefTools {
			return s.hydrateItems(view.Items)
		}
		return nil
	})
	if err == nil && s.codexSubagents != nil && len(view.Items) > 0 {
		view.Items = mergeCodexSubagents(view.Items, s.codexSubagents())
	}
	// Old timelines stored OpenCode echoes as text. Normalize the returned
	// copies for both sleeping tail views and full views without rewriting history.
	if err == nil && s.agent == "opencode" {
		for i, it := range view.Items {
			openCodeResult(it, view.Items[:i])
		}
	}
	return view, err
}

// viewTailFromStore fills view with the last lastTurns turns by streaming
// stored items through a bounded window so sleeping sessions stay asleep.
func (s *Session) viewTailFromStore(lastTurns int, briefTools bool, view *nodev1.GetSessionViewResponse) error {
	type turnStart struct {
		id    string
		start int
	}
	var (
		window  []*nodev1.Item
		active  []turnStart
		seen    = map[string]bool{}
		earlier = map[string]bool{}
		totals  = &nodev1.FileChangeTotals{}
	)
	err := s.mgr.store.ScanItems(s.id, func(it *nodev1.Item) error {
		fillDiffStats(it)
		if briefTools {
			it, _ = abbreviateItem(it)
		}
		if t, ok := turnOf(it); ok && !seen[t] {
			seen[t] = true
			active = append(active, turnStart{id: t, start: len(window)})
			if len(active) > lastTurns {
				earlier[active[0].id] = true
				shift := active[1].start
				for _, old := range window[:shift] {
					addChangeTotals(totals, old)
				}
				rem := len(window) - shift
				copy(window, window[shift:])
				clear(window[rem:])
				window = window[:rem]
				copy(active, active[1:])
				active = active[:len(active)-1]
				for i := range active {
					active[i].start -= shift
				}
			}
		}
		window = append(window, it)
		return nil
	})
	if err != nil {
		return err
	}
	if len(earlier) > 0 {
		view.EarlierTurns = int32(len(earlier))
		for _, it := range window {
			if earlier[it.Turn] {
				addChangeTotals(totals, it)
			} else {
				view.Items = append(view.Items, it)
			}
		}
		view.EarlierChanges = totals
	} else {
		view.Items = window
	}
	if !briefTools {
		return s.hydrateItems(view.Items)
	}
	return nil
}

// hydrateItems replaces abbreviated items in slice with their full rows from
// item_details.
func (s *Session) hydrateItems(items []*nodev1.Item) error {
	var briefIDs []string
	for _, it := range items {
		if IsBriefItem(it) {
			briefIDs = append(briefIDs, it.Id)
		}
	}
	if len(briefIDs) == 0 {
		return nil
	}
	details, err := s.mgr.store.ItemDetails(s.id, briefIDs)
	if err != nil {
		return err
	}
	for i, it := range items {
		if full, ok := details[it.Id]; ok {
			fillDiffStats(full)
			items[i] = full
		}
	}
	return nil
}

// ItemDetails returns the full (unabbreviated) items for itemIDs without
// waking a sleeping session.
func (s *Session) ItemDetails(ctx context.Context, itemIDs []string) ([]*nodev1.Item, error) {
	if len(itemIDs) == 0 {
		return nil, nil
	}
	var out []*nodev1.Item
	err := s.look(ctx, func() error {
		if s.index != nil {
			details, err := s.mgr.store.ItemDetails(s.id, itemIDs)
			if err != nil {
				return err
			}
			for _, id := range itemIDs {
				if full, ok := details[id]; ok {
					fillDiffStats(full)
					out = append(out, full)
				} else if i, ok := s.index[id]; ok {
					out = append(out, proto.Clone(s.items[i]).(*nodev1.Item))
				}
			}
			return nil
		}
		fulls, err := s.mgr.store.FullItems(s.id, itemIDs)
		if err != nil {
			return err
		}
		for _, id := range itemIDs {
			if full, ok := fulls[id]; ok {
				fillDiffStats(full)
				out = append(out, full)
			}
		}
		return nil
	})
	return out, err
}

// SearchItems searches the entire session timeline (including full tool outputs
// and earlier turns) in timeline order without waking a sleeping session.
func (s *Session) SearchItems(ctx context.Context, query string, reasoning bool) ([]string, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil
	}
	var ids []string
	err := s.look(ctx, func() error {
		return s.mgr.store.ScanFullItems(s.id, func(it *nodev1.Item) error {
			if s.unsaved[it.Id] {
				if i, ok := s.index[it.Id]; ok {
					it = s.items[i]
				}
			}
			if !reasoning && it.ParentToolId == "" && it.GetReasoning() != nil {
				return nil
			}
			if itemMatchesQuery(it, q) {
				ids = append(ids, it.Id)
			}
			return nil
		})
	})
	return ids, err
}

// changeTotals sums the file changes of the items' tool calls.
func changeTotals(items []*nodev1.Item) *nodev1.FileChangeTotals {
	t := &nodev1.FileChangeTotals{}
	for _, it := range items {
		addChangeTotals(t, it)
	}
	return t
}

func addChangeTotals(t *nodev1.FileChangeTotals, it *nodev1.Item) {
	for _, c := range it.GetTool().GetFileChanges().GetChanges() {
		t.Paths = append(slices.DeleteFunc(t.Paths, func(p string) bool { return p == c.Path }), c.Path)
		t.Additions += c.Additions
		t.Deletions += c.Deletions
	}
}

func (s *Session) Send(ctx context.Context, text string, attachmentIDs []string) error {
	_, err := s.SendWithMode(ctx, text, attachmentIDs, nodev1.SendMode_SEND_MODE_UNSPECIFIED)
	return err
}

func (s *Session) SendWithMode(ctx context.Context, text string, attachmentIDs []string, mode nodev1.SendMode) (int64, error) {
	res, err := s.send(ctx, text, attachmentIDs, mode, humanPrompt)
	return res.GetTurnSeq(), err
}

// SendOrchestration takes messages from local agents and the hub's control bridge.
func (s *Session) SendOrchestration(ctx context.Context, text string, attachmentIDs []string, mode nodev1.SendMode) (int64, error) {
	res, err := s.send(ctx, text, attachmentIDs, mode, internalPrompt)
	return res.GetTurnSeq(), err
}

// SendMessage captures the delivery and sequence in the same actor command.
func (s *Session) SendMessage(ctx context.Context, req *nodev1.SendMessageRequest, orchestration bool) (*nodev1.SendMessageResponse, error) {
	source := humanPrompt
	if orchestration {
		source = internalPrompt
	}
	return s.send(ctx, req.Text, req.Attachments, req.Mode, source)
}

func (s *Session) send(ctx context.Context, text string, attachmentIDs []string, mode nodev1.SendMode, source promptSource) (*nodev1.SendMessageResponse, error) {
	if text == "" && len(attachmentIDs) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "消息不能为空")
	}
	resolved, err := s.mgr.resolveAttachments(attachmentIDs)
	if err != nil {
		return nil, err
	}
	// The session has them from here on, sent or queued, and they go with it.
	if err := s.mgr.store.PutAttachments(s.id, attachmentIDs); err != nil {
		return nil, err
	}
	return s.sendTurnWithMode(ctx, text, resolved, source, mode)
}

func (s *Session) sendResolved(ctx context.Context, text string, resolved []driver.Attachment, source promptSource) error {
	_, err := s.sendTurnWithMode(ctx, text, resolved, source, nodev1.SendMode_SEND_MODE_UNSPECIFIED)
	return err
}

// SendWatchNotice starts a new turn carrying coalesced watch callbacks when
// the session is idle, or returns busy=true so the watcher retries later.
// Sessions whose conn implements driver.WatchReceiver (discussion rooms)
// consume callbacks directly while RUNNING without opening a new user turn.
func (s *Session) SendWatchNotice(ctx context.Context, callbacks []*nodev1.WatchCallback) (bool, error) {
	if len(callbacks) == 0 {
		return false, nil
	}
	var busy bool
	err := s.do(ctx, func() error {
		if s.data.Agent == DiscussionAgentID {
			if wr, ok := s.conn.(driver.WatchReceiver); ok {
				busy = wr.DeliverWatch(callbacks)
			}
			return nil
		}
		// WATCH_OUTCOME_INPUT_CLEARED is only meaningful to WatchReceiver
		// consumers; ordinary LLM sessions ignore it without starting a turn.
		var filtered []*nodev1.WatchCallback
		for _, cb := range callbacks {
			if cb.Outcome != nodev1.WatchOutcome_WATCH_OUTCOME_INPUT_CLEARED {
				filtered = append(filtered, cb)
			}
		}
		if len(filtered) == 0 {
			return nil
		}
		if s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING || s.pendingPrompt() || len(s.data.QueuedMessages) > 0 || s.pendingSteer != nil {
			busy = true
			return nil
		}
		return s.beginTurnLocked(ctx, "", nil, filtered, false, internalPrompt)
	})
	return busy, err
}

// sendExclusiveTurn starts a brand-new turn and returns its newly incremented
// turn_seq, failing with CodeFailedPrecondition if the session is currently busy
// instead of queuing onto an existing turn.
func (s *Session) sendExclusiveTurn(ctx context.Context, text string, resolved []driver.Attachment, skipMentionRewrite bool) (int64, error) {
	var turnSeq int64
	err := s.do(ctx, func() error {
		if s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING || s.pendingPrompt() || len(s.data.QueuedMessages) > 0 || s.pendingSteer != nil {
			return connect.NewError(connect.CodeFailedPrecondition, "参与者会话当前正忙，无法派发新轮次")
		}
		if err := s.beginTurnLocked(ctx, text, resolved, nil, skipMentionRewrite, internalPrompt); err != nil {
			return err
		}
		turnSeq = s.data.TurnSeq
		return nil
	})
	if err != nil {
		return 0, err
	}
	return turnSeq, nil
}

func (s *Session) sendTurnWithMode(ctx context.Context, text string, resolved []driver.Attachment, source promptSource, mode nodev1.SendMode) (*nodev1.SendMessageResponse, error) {
	var out *nodev1.SendMessageResponse
	err := s.do(ctx, func() error {
		if err := s.submitLocked(ctx, source.deliveryID(), text, resolved, mode); err != nil {
			return err
		}
		out = &nodev1.SendMessageResponse{
			TurnSeq:  s.data.TurnSeq,
			Delivery: proto.Clone(s.data.Delivery).(*nodev1.MessageDelivery),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Session) submitLocked(ctx context.Context, id, text string, resolved []driver.Attachment, mode nodev1.SendMode) error {
	if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
		return s.startMessage(ctx, text, resolved, nil, false, id, nodev1.DeliveryState_DELIVERY_STATE_STARTED)
	}
	if mode == nodev1.SendMode_SEND_MODE_STEER {
		err := s.steerLocked(id, text, resolved)
		if !errors.Is(err, driver.ErrSteerQueue) {
			return err
		}
	}
	s.data.QueuedMessages = append(s.data.QueuedMessages, queuedMessage(id, text, protoAttachments(resolved)))
	s.data.Delivery = &nodev1.MessageDelivery{Id: id, State: nodev1.DeliveryState_DELIVERY_STATE_QUEUED}
	s.publish()
	return nil
}

// UpdateQueued edits a queued message's text or promotes it to SEND_MODE_STEER.
func (s *Session) UpdateQueued(ctx context.Context, id string, text *string, mode nodev1.SendMode) (*nodev1.Session, error) {
	if id == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "排队消息 ID 不能为空")
	}
	var out *nodev1.Session
	err := s.do(ctx, func() error {
		idx := slices.IndexFunc(s.data.QueuedMessages, func(q *nodev1.QueuedMessage) bool { return q.Id == id })
		if idx < 0 {
			return connect.Errorf(connect.CodeNotFound, "queued message %s not found", id)
		}
		q := s.data.QueuedMessages[idx]
		if text != nil {
			if strings.TrimSpace(*text) == "" && len(q.Attachments) == 0 {
				return connect.NewError(connect.CodeInvalidArgument, "消息不能为空")
			}
			q.Text = *text
		}
		if mode == nodev1.SendMode_SEND_MODE_STEER {
			var attIDs []string
			for _, a := range q.Attachments {
				attIDs = append(attIDs, a.Id)
			}
			resolved, rerr := s.mgr.resolveAttachments(attIDs)
			if rerr != nil {
				return rerr
			}
			s.data.QueuedMessages = slices.Delete(s.data.QueuedMessages, idx, idx+1)
			var serr error
			if s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING {
				serr = s.steerLocked(q.Id, q.Text, resolved)
				if errors.Is(serr, driver.ErrSteerQueue) {
					serr = connect.NewError(connect.CodeFailedPrecondition, "当前无法插话，消息已保留在队列中")
				}
			} else {
				serr = s.startQueued(ctx, q, resolved)
			}
			if serr != nil {
				s.data.QueuedMessages = slices.Insert(s.data.QueuedMessages, idx, q)
				s.publish()
				return serr
			}
		} else {
			s.publish()
		}
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	return out, err
}

// DeleteQueued removes a pending server-side queued message.
func (s *Session) DeleteQueued(ctx context.Context, id string) (*nodev1.Session, error) {
	if id == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "排队消息 ID 不能为空")
	}
	var out *nodev1.Session
	err := s.do(ctx, func() error {
		idx := slices.IndexFunc(s.data.QueuedMessages, func(q *nodev1.QueuedMessage) bool { return q.Id == id })
		if idx < 0 {
			return connect.Errorf(connect.CodeNotFound, "queued message %s not found", id)
		}
		s.data.QueuedMessages = slices.Delete(s.data.QueuedMessages, idx, idx+1)
		if s.data.Delivery.GetId() == id {
			s.data.Delivery = nil
		}
		s.publish()
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	return out, err
}

// steerLocked performs 2-level mid-turn steering:
// 1. Native driver steering (Codex turn/steer, Claude priority="now") when supported.
// 2. Strict turnID-validated interrupt-and-resend fallback for drivers without native steering.
func (s *Session) steerLocked(id, text string, resolved []driver.Attachment) error {
	if s.interrupting {
		return driver.ErrSteerQueue
	}
	var (
		pinBlock    string
		pinnedItems []*nodev1.PinnedKnowledge
		nextPins    *sessionPinState
	)
	if s.data.Agent != DiscussionAgentID && !strings.HasPrefix(strings.TrimSpace(text), "/") {
		var err error
		pinBlock, pinnedItems, nextPins, err = s.preparePinsLocked()
		if err != nil {
			return err
		}
	}
	promptText := text
	if s.data.Agent != DiscussionAgentID {
		promptText = RewriteDelegationMentions(text, s.mgr.KnownAgents(), s.mgr.RegisteredAgents(), s.sessionCLI)
	}
	if pinBlock != "" {
		if promptText != "" {
			promptText = pinBlock + "\n\n" + promptText
		} else {
			promptText = pinBlock
		}
	}
	if steerer, ok := s.conn.(driver.Steerer); ok {
		userItemID := "user-" + ids.New()
		if err := steerer.Steer(driver.Input{ID: userItemID, Text: promptText, Attachments: resolved}); err != nil {
			return err
		}
		s.commitPinsLocked(nextPins)
		s.lastProgress = s.mgr.now()
		s.upsert(&nodev1.Item{Id: userItemID, Body: &nodev1.Item_User{User: &nodev1.UserMessage{
			DeliveryId:  id,
			Text:        text,
			Attachments: protoAttachments(resolved),
			Pinned:      pinnedItems,
		}}})
		s.accepted(id, nodev1.DeliveryState_DELIVERY_STATE_STEERED)
		s.changed()
		return nil
	}
	if s.conn == nil {
		return connect.NewError(connect.CodeFailedPrecondition, "智能体进程未运行")
	}
	if err := s.conn.Interrupt(); err != nil {
		return err
	}
	s.lastProgress = s.mgr.now()
	s.pendingSteer = &pendingSteerMsg{id: id, turnID: s.turn, text: text, resolved: resolved}
	s.interrupting = true
	s.data.Delivery = &nodev1.MessageDelivery{Id: id, State: nodev1.DeliveryState_DELIVERY_STATE_WAITING_RESEND}
	s.publish()
	return nil
}

func (s *Session) accepted(id string, state nodev1.DeliveryState) {
	s.data.Delivery = &nodev1.MessageDelivery{Id: id, State: state}
	s.data.ArchiveTime = nil
	if !strings.HasPrefix(id, internalQueuePrefix) {
		s.data.LastPromptTime = timestamppb.Now()
	}
}

func protoAttachments(resolved []driver.Attachment) []*nodev1.Attachment {
	if len(resolved) == 0 {
		return nil
	}
	out := make([]*nodev1.Attachment, 0, len(resolved))
	for _, a := range resolved {
		out = append(out, &nodev1.Attachment{
			Id:       a.ID,
			Name:     a.Name,
			MimeType: a.MimeType,
			Size:     a.Size,
		})
	}
	return out
}

// openTurnLocked starts the bookkeeping of a new turn, whether a message or
// the agent itself starts it.
func (s *Session) openTurnLocked(ctx context.Context) {
	s.data.TurnSeq++
	s.turn, s.turnStart, s.lastProgress, s.genStart, s.genElapsed = ids.New(), time.Now(), s.mgr.now(), time.Time{}, 0
	if s.turnIDBySeq == nil {
		s.turnIDBySeq = make(map[int64]string)
	}
	s.turnIDBySeq[s.data.TurnSeq] = s.turn
	s.interrupting = false
	if r, ws, dir := s.checkpointTarget(); r != nil {
		r.OnTurnStart(ctx, ws, dir)
		if err := r.Checkpoint(ctx, ws, dir, s.id, s.turn, false); err != nil {
			slog.Error("record turn start checkpoint", "session", s.id, "turn", s.turn, "err", err)
		}
	}
}

func (s *Session) beginTurnLocked(ctx context.Context, text string, resolved []driver.Attachment, callbacks []*nodev1.WatchCallback, skipMentionRewrite bool, source promptSource) error {
	return s.startMessage(ctx, text, resolved, callbacks, skipMentionRewrite, source.deliveryID(), nodev1.DeliveryState_DELIVERY_STATE_STARTED)
}

func (s *Session) startQueued(ctx context.Context, q *nodev1.QueuedMessage, resolved []driver.Attachment) error {
	state := nodev1.DeliveryState_DELIVERY_STATE_STARTED
	if q.Requeued {
		state = nodev1.DeliveryState_DELIVERY_STATE_STARTED_FROM_REQUEUE
	}
	return s.startMessage(ctx, q.Text, resolved, nil, false, q.Id, state)
}

func (s *Session) startMessage(ctx context.Context, text string, resolved []driver.Attachment, callbacks []*nodev1.WatchCallback, skipMentionRewrite bool, id string, started nodev1.DeliveryState) error {
	fail := func(err error) error {
		s.data.Delivery = failedDelivery(id, err, started == nodev1.DeliveryState_DELIVERY_STATE_RESENT)
		s.data.LastTurnOutcome = nodev1.TurnOutcome_TURN_OUTCOME_FAILED
		s.setState(nodev1.SessionState_SESSION_STATE_FAILED, err.Error())
		return err
	}
	var (
		pinBlock    string
		pinnedItems []*nodev1.PinnedKnowledge
		nextPins    *sessionPinState
	)
	if len(callbacks) == 0 && s.data.Agent != DiscussionAgentID && !strings.HasPrefix(strings.TrimSpace(text), "/") {
		var err error
		pinBlock, pinnedItems, nextPins, err = s.preparePinsLocked()
		if err != nil {
			return fail(err)
		}
	}
	if s.restart && s.conn != nil {
		s.closeConn()
	}
	s.restart = false
	s.childGrace = false
	if s.conn == nil {
		if err := s.startConn(ctx); err != nil {
			return fail(connect.NewError(connect.CodeFailedPrecondition, err.Error()))
		}
	} else {
		s.agentIdle.Reset(s.agentIdleDuration())
	}
	if len(callbacks) > 0 && text == "" {
		text = FormatWatchNotice(callbacks, s.sessionCLI)
	}
	s.openTurnLocked(ctx)
	userItemID := "user-" + ids.New()
	s.upsert(&nodev1.Item{Id: userItemID, Body: &nodev1.Item_User{User: &nodev1.UserMessage{
		DeliveryId:     id,
		Text:           text,
		Attachments:    protoAttachments(resolved),
		WatchCallbacks: callbacks,
		Pinned:         pinnedItems,
	}}})

	promptText := text
	if len(callbacks) == 0 && s.data.Agent != DiscussionAgentID && !skipMentionRewrite {
		promptText = RewriteDelegationMentions(promptText, s.mgr.KnownAgents(), s.mgr.RegisteredAgents(), s.sessionCLI)
	}
	// Lazily prepend handoff context on the first non-slash user message;
	// UserMessage above keeps only the clean user text for UI replay.
	// Only clear pendingContext after Send succeeds so a failed turn never loses it.
	consumePending := s.pendingContext != "" && !strings.HasPrefix(strings.TrimSpace(text), "/")
	if consumePending {
		ctxBlock := rewriteHandoffCLI(s.pendingContext, s.sessionCLI)
		if promptText != "" {
			promptText = ctxBlock + "\n\n" + promptText
		} else {
			promptText = ctxBlock
		}
	}
	if pinBlock != "" {
		if promptText != "" {
			promptText = pinBlock + "\n\n" + promptText
		} else {
			promptText = pinBlock
		}
	}

	if err := s.conn.Send(driver.Input{ID: userItemID, Text: promptText, Attachments: resolved}); err != nil {
		return fail(err)
	}
	s.accepted(id, started)
	if s.resumeAt != "" {
		s.resumeAt = ""
		if err := s.mgr.store.PutResumeAt(s.id, ""); err != nil {
			slog.Error("clear resume_at", "session", s.id, "err", err)
		}
	}
	if consumePending {
		s.pendingContext = ""
		if err := s.mgr.store.PutPendingContext(s.id, ""); err != nil {
			slog.Error("clear pending handoff context", "session", s.id, "err", err)
		}
	}
	s.commitPinsLocked(nextPins)
	if !s.titleLocked && !s.titleAutoRan && len(callbacks) == 0 && !isSlashOnlyMessage(text) {
		s.titleAutoRan = true
		if strings.TrimSpace(s.data.Title) == "" || s.data.Title == "新会话" {
			s.data.Title = titleFrom(text, resolved)
		}
		s.scheduleAutoTitleLocked(false, text, resolved, false)
	}
	s.setState(nodev1.SessionState_SESSION_STATE_RUNNING, "")
	return nil
}

// Summary returns structured turn summaries, latest result, and pending questions.
func (s *Session) Summary(ctx context.Context, req *nodev1.ReadSessionSummaryRequest) (*nodev1.ReadSessionSummaryResponse, error) {
	var out *nodev1.ReadSessionSummaryResponse
	err := s.do(ctx, func() error {
		turns := ExtractTurns(s.items)
		out = &nodev1.ReadSessionSummaryResponse{
			Session:    proto.Clone(s.data).(*nodev1.Session),
			TotalTurns: int32(len(turns)),
		}
		for i := len(turns) - 1; i >= 0; i-- {
			if strings.TrimSpace(turns[i].AssistantText) != "" {
				out.LatestResult = turns[i].AssistantText
				break
			}
		}
		out.PendingQuestions = s.pendingQuestionSummariesLocked()
		if req.IncludeMessages && len(turns) > 0 {
			from := int(req.FromTurn)
			to := int(req.ToTurn)
			if to <= 0 || to > len(turns) {
				to = len(turns)
			}
			if from <= 0 {
				from = max(1, to-9)
			}
			if from > to {
				from = to
			}
			if to-from+1 > 50 {
				from = to - 49
			}
			for _, t := range turns[from-1 : to] {
				out.Turns = append(out.Turns, &nodev1.TurnSummary{
					Index:         int32(t.Index),
					TurnId:        t.TurnID,
					Outcome:       t.Outcome,
					UserText:      t.UserText,
					AssistantText: t.AssistantText,
					Activities:    t.Activities,
				})
			}
		}
		return nil
	})
	return out, err
}

// readUsage returns a light clone of the session's current ContextUsage without
// waking a sleeping timeline.
func (s *Session) readUsage(ctx context.Context) (*nodev1.ContextUsage, error) {
	var out *nodev1.ContextUsage
	err := s.look(ctx, func() error {
		if s.data.Context != nil {
			out = proto.Clone(s.data.Context).(*nodev1.ContextUsage)
		}
		return nil
	})
	return out, err
}

// readTurnResult returns the exact AssistantText produced by the given turnSeq
// (never falling back to an earlier turn), plus session error and context usage.
func (s *Session) readTurnResult(ctx context.Context, turnSeq int64) (discussion.TurnResult, error) {
	var out discussion.TurnResult
	err := s.do(ctx, func() error {
		out.SessionError = s.data.Error
		if s.data.Context != nil {
			out.Context = proto.Clone(s.data.Context).(*nodev1.ContextUsage)
		}
		turns := ExtractTurns(s.items)
		if turnID := s.turnIDBySeq[turnSeq]; turnID != "" {
			out.Denied = slices.Clone(s.autoDeniedByTurn[turnID])
			out.AutoDenied = len(out.Denied)
			for i := len(turns) - 1; i >= 0; i-- {
				if turns[i].TurnID == turnID {
					out.Text = turns[i].AssistantText
					return nil
				}
			}
			return nil
		}
		// After a restart where turnIDBySeq is empty, match only if turnSeq is the
		// latest recorded turn_seq on the session.
		if turnSeq > 0 && turnSeq == s.data.TurnSeq && len(turns) > 0 {
			last := turns[len(turns)-1]
			out.Text = last.AssistantText
			out.Denied = slices.Clone(s.autoDeniedByTurn[last.TurnID])
			out.AutoDenied = len(out.Denied)
		}
		return nil
	})
	if err != nil {
		return discussion.TurnResult{}, err
	}
	return out, nil
}

func (s *Session) startConn(ctx context.Context) error {
	if s.data.Agent == DiscussionAgentID {
		var existing []*nodev1.DiscussionEntry
		for _, it := range s.items {
			if e := it.GetDiscussion(); e != nil {
				existing = append(existing, e)
			}
		}
		wsDir, err := s.mgr.workspaces.Path(s.data.Workspace)
		if err != nil {
			return err
		}
		conn, err := discussion.NewConn(discussion.Options{
			RoomSession:     s.data.Name,
			RoomTitle:       s.data.Title,
			Workspace:       s.data.Workspace,
			WorkspaceDir:    cmp.Or(s.data.WorktreePath, wsDir),
			WorktreePath:    s.data.WorktreePath,
			RoomDir:         discussion.RoomDir(s.mgr.NodeRoot(), s.id, s.data.CreateTime.AsTime().Local()),
			ParentHopCount:  s.data.GetParent().GetHopCount(),
			Config:          s.data.Discussion,
			ExistingEntries: existing,
			Backend:         &localDiscussionBackend{mgr: s.mgr},
			Clock:           s.mgr.now,
		})
		if err != nil {
			return err
		}
		s.driverToSession = nil
		s.sessionToDriver = nil
		s.childGrace = false
		s.conn = conn
		s.agentIdle.Reset(s.agentIdleDuration())
		return nil
	}
	cwd := s.data.WorktreePath
	if cwd == "" {
		var err error
		cwd, err = s.mgr.workspaces.Path(s.data.Workspace)
		if err != nil {
			return err
		}
	}
	agent, err := s.mgr.agent(s.data.Agent)
	if err != nil {
		return err
	}
	d := s.mgr.driver(s.data.Agent)
	env, sessionEnv := s.mgr.sessionEnv(s.data.Name, int(s.data.GetParent().GetHopCount()))
	pool := s.mgr.poolKey(ctx, d, cwd)
	var sessionCLI string
	if pool != "" && len(env) > 0 && s.mgr.NodeRoot() != "" {
		var err error
		sessionCLI, err = writeSessionCLI(filepath.Join(s.mgr.NodeRoot(), "orch", "s", s.id), slices.Concat(env, sessionEnv))
		if err != nil {
			return err
		}
	}
	conn, err := d.Start(ctx, driver.Spec{
		Cwd:           cwd,
		Resume:        cmp.Or(s.handle, s.forkFrom),
		Fork:          s.handle == "" && s.forkFrom != "",
		ResumeAt:      s.resumeAt,
		ReadOnly:      s.data.ReadOnly,
		Settings:      effective(agent, settings(s.data)),
		Env:           env,
		SessionEnv:    sessionEnv,
		Pool:          pool,
		SessionCLI:    sessionCLI,
		SessionAllows: s.sessionAllows,
	})
	if err != nil {
		if sessionCLI != "" {
			_ = os.RemoveAll(filepath.Dir(sessionCLI))
		}
		return err
	}
	s.driverToSession = nil
	s.sessionToDriver = nil
	s.childGrace = false
	s.sessionCLI = sessionCLI
	s.conn = conn
	s.agentIdle.Reset(s.agentIdleDuration())
	return nil
}

// closeConn stops the agent process and drops what it still reports.
func (s *Session) closeConn() {
	s.conn.Close()
	for range s.conn.Events() {
	}
	s.conn = nil
	s.clearSessionCLI()
	s.childGrace = false
	s.endTasks()
}

func (s *Session) clearSessionCLI() {
	if s.sessionCLI == "" {
		return
	}
	_ = os.RemoveAll(filepath.Dir(s.sessionCLI))
	s.sessionCLI = ""
}

func (s *Session) resumable() bool {
	return s.conn != nil && s.handle != "" && s.conn.Resumable()
}

func (s *Session) agentIdleDuration() time.Duration {
	if !s.resumable() {
		return nonResumableAgentIdle
	}
	if s.childGrace {
		return childAgentIdle
	}
	return agentIdle
}

func (s *Session) agentCloseBlocked() bool {
	return s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING ||
		s.taskRunning() ||
		s.pendingPrompt() ||
		len(s.data.QueuedMessages) > 0 || s.pendingSteer != nil || s.pendingEdit != nil ||
		(s.mgr.watches != nil && s.mgr.watches.isWatching(s.data.Name)) ||
		s.inRunningDiscussion()
}

func (s *Session) inRunningDiscussion() bool {
	p := s.data.GetParent()
	if p == nil || p.Session == "" || !sameTargetNode(p.NodeId, "", s.mgr.LocalNodeID()) {
		return false
	}
	parent, err := s.mgr.Get(p.Session)
	return err == nil && parent.agent == DiscussionAgentID && parent.running.Load()
}

// onWatchDelivered starts the short post-delivery grace window on a delegated
// child session once its terminal watch callback reaches its parent.
func (s *Session) onWatchDelivered(notifyNodeID, notifySession string) {
	ctx, cancel := context.WithTimeout(context.Background(), watchViewTimeout)
	defer cancel()
	_ = s.look(ctx, func() error {
		p := s.data.GetParent()
		if p == nil || p.Session != notifySession || !sameTargetNode(p.NodeId, notifyNodeID, s.mgr.LocalNodeID()) {
			return nil
		}
		if s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING || !s.resumable() {
			return nil
		}
		s.childGrace = true
		s.agentIdle.Reset(childAgentIdle)
		return nil
	})
}

func settings(d *nodev1.Session) driver.Settings {
	return driver.Settings{Model: d.Model, Mode: d.Mode, Plan: d.Plan, Options: d.Options}
}

func sameSettings(a, b *nodev1.Session) bool {
	return a.Model == b.Model && a.Mode == b.Mode && a.Plan == b.Plan && maps.Equal(a.Options, b.Options)
}

// Interrupt stops the running turn. A second Interrupt while already
// interrupting forcefully closes the agent process so the turn settles and any
// waiting edit or withdraw completes. With withdrawIfOnlyThinking, the first
// Interrupt waits for turnEnded and withdraws the turn when it held only the
// prompt and thinking.
func (s *Session) Interrupt(ctx context.Context, withdrawIfOnlyThinking bool) (*nodev1.UserMessage, error) {
	var pe *pendingEdit
	err := s.do(ctx, func() error {
		if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			return connect.NewError(connect.CodeFailedPrecondition, "没有正在进行的对话")
		}
		if s.interrupting {
			s.closeConn()
			s.turnEnded(nil, driver.Usage{}, nil)
			return nil
		}
		s.interrupting = true
		if withdrawIfOnlyThinking && s.data.Agent != DiscussionAgentID {
			pe = &pendingEdit{withdrawOnlyThinking: true, done: make(chan pendingEditResult, 1)}
			s.pendingEdit = pe
		}
		if err := s.conn.Interrupt(); err != nil {
			s.interrupting = false
			if pe != nil {
				s.pendingEdit = nil
				pe = nil
			}
			return err
		}
		return nil
	})
	if err != nil || pe == nil {
		return nil, err
	}
	select {
	case res := <-pe.done:
		return res.withdrawn, res.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Answer settles a pending prompt. Questions are answered together, one
// answer each, with the prompt's ALLOW_ONCE option.
func (s *Session) Answer(ctx context.Context, itemID, option, text string, answers []*nodev1.QuestionAnswer) error {
	return s.do(ctx, func() error {
		i, ok := s.index[itemID]
		if !ok {
			return connect.Errorf(connect.CodeNotFound, "item %s not found", itemID)
		}
		prompt := s.items[i].GetPrompt()
		switch {
		case prompt == nil:
			return connect.Errorf(connect.CodeInvalidArgument, "item %s is not a prompt", itemID)
		case prompt.State != nodev1.PromptState_PROMPT_STATE_PENDING:
			return connect.NewError(connect.CodeFailedPrecondition, "这个请求已经处理过了")
		}
		if option == "" {
			option = defaultAllowOption(prompt)
		}
		if !hasID(prompt.Options, option, (*nodev1.PromptOption).GetId) {
			return connect.Errorf(connect.CodeInvalidArgument, "prompt has no option %q", option)
		}
		answered := proto.Clone(s.items[i]).(*nodev1.Item)
		p := answered.GetPrompt()
		if answering(p, option) {
			if len(answers) != len(p.Questions) {
				return connect.Errorf(connect.CodeInvalidArgument, "%d questions need %d answers", len(p.Questions), len(answers))
			}
			for i, q := range p.Questions {
				q.Answer = answers[i].Answer
			}
		}
		forDriver := proto.Clone(answered).(*nodev1.Item)
		if origID, ok := s.sessionToDriver[itemID]; ok {
			forDriver.Id = origID
		}
		if s.conn == nil {
			p.State = nodev1.PromptState_PROMPT_STATE_CANCELED
			s.upsert(answered)
			return connect.NewError(connect.CodeFailedPrecondition, "这个请求已经处理过了")
		}
		if err := s.conn.Answer(forDriver, option, text); err != nil {
			if errors.Is(err, driver.ErrPromptNotPending) {
				p.State = nodev1.PromptState_PROMPT_STATE_CANCELED
				s.upsert(answered)
				return connect.NewError(connect.CodeFailedPrecondition, "这个请求已经处理过了")
			}
			return err
		}
		s.lastProgress = s.mgr.now()
		p.State, p.AnswerOption, p.AnswerText = nodev1.PromptState_PROMPT_STATE_ANSWERED, option, text
		s.upsert(answered)
		if s.mgr.watches != nil {
			s.mgr.watches.trigger()
		}
		return nil
	})
}

// defaultAllowOption resolves the prompt's primary ALLOW_ONCE option id (e.g.
// "allow" on Claude, "answer"/"accept" on Codex, agent-specific IDs on ACP).
func defaultAllowOption(p *nodev1.Prompt) string {
	for _, o := range p.Options {
		if o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE {
			return o.Id
		}
	}
	if len(p.Options) > 0 {
		return p.Options[0].Id
	}
	return ""
}

// answering tells whether option answers the prompt's questions.
func answering(p *nodev1.Prompt, option string) bool {
	for _, o := range p.Options {
		if o.Id == option {
			return len(p.Questions) > 0 && o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE
		}
	}
	return false
}

// replyTimeout bounds how long the session waits for the agent to answer a
// request: to take settings, to stop a task, to tell its output.
const replyTimeout = 15 * time.Second

// Update changes the fields that are set; an empty option value clears the
// option. A running agent must take the new settings first, which Update
// waits for off the session's goroutine so that the agent's events keep
// flowing meanwhile. Pinning and archiving are the node's alone and leave
// the conversation's update time.
func (s *Session) Update(ctx context.Context, req *nodev1.UpdateSessionRequest) (*nodev1.Session, error) {
	var nextPins []string
	if req.KnowledgePins != nil {
		nextPins = dedupPinNames(req.KnowledgePins.Names)
		if k := s.mgr.getKnowledge(); k != nil {
			if err := k.ValidatePins(s.data.Workspace, nextPins); err != nil {
				return nil, err
			}
		}
	}
	if s.data.Agent == DiscussionAgentID {
		if req.Model != nil || req.Mode != nil || req.Plan != nil || len(req.Options) > 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, "讨论室不支持修改模型或模式")
		}
		var out *nodev1.Session
		err := s.look(ctx, func() error {
			if req.Title != nil {
				s.data.Title = *req.Title
				s.titleLocked = true
				s.titleNeedsRefine = false
				s.titleGenSeq++
				s.data.TitleGenerating = false
			}
			if req.Pinned != nil {
				s.data.Pinned = *req.Pinned
			}
			if req.KnowledgePins != nil {
				s.data.KnowledgePins = nextPins
			}
			if req.Archived != nil {
				s.data.ArchiveTime = nil
				if *req.Archived {
					s.data.ArchiveTime = timestamppb.Now()
					if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
						if s.conn != nil {
							s.closeConn()
						}
						s.sleep()
					}
				}
			}
			if req.Title != nil {
				s.changed()
			} else {
				s.publish()
			}
			out = proto.Clone(s.data).(*nodev1.Session)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if req.Archived != nil && *req.Archived && out.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			if err := s.mgr.archiveDiscussionParticipants(ctx, out.Name, out.Discussion); err != nil {
				return out, err
			}
		}
		return out, nil
	}
	agent, err := s.mgr.agent(s.data.Agent)
	if err != nil {
		return nil, err
	}
	var from string // the model the change starts from
	var next *nodev1.Session
	var applied <-chan error
	err = s.look(ctx, func() error {
		from = s.data.Model
		next = withChanges(s.data, agent, from, req)
		if s.data.ReadOnly && req.Mode != nil && isWriteOrAutoMode(agent, next.Mode) {
			return connect.NewError(connect.CodeFailedPrecondition, "只读会话不允许切换到可写或自动放行模式")
		}
		if err := validate(agent, settings(s.data), settings(next)); err != nil {
			return err
		}
		if s.conn != nil && !sameSettings(s.data, next) {
			applied = s.conn.Apply(effective(agent, settings(next)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var restart bool
	if applied != nil {
		refused, err := await(ctx, applied, "智能体没有确认新设置")
		if err != nil {
			return nil, err
		}
		if restart = errors.Is(refused, driver.ErrRestart); refused != nil && !restart {
			return nil, refused
		}
	}
	var out *nodev1.Session
	err = s.look(ctx, func() error {
		s.restart = s.restart || restart
		// Applied again on top of what the agent reported while it applied,
		// which may already be the new model.
		next = withChanges(s.data, agent, from, req)
		s.data.Title, s.data.Model, s.data.Mode = next.Title, next.Model, next.Mode
		s.data.Plan, s.data.Options = next.Plan, next.Options
		s.data.Pinned, s.data.ArchiveTime, s.data.KnowledgePins = next.Pinned, next.ArchiveTime, next.KnowledgePins
		if req.Title != nil {
			// Manual rename always takes precedence over in-flight or future auto-naming.
			s.titleLocked = true
			s.titleNeedsRefine = false
			s.titleGenSeq++
			s.data.TitleGenerating = false
		}
		if req.Archived != nil && *req.Archived && s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			if s.conn != nil {
				s.closeConn()
			}
			s.sleep()
		}
		if talks(req) {
			s.changed()
		} else {
			s.publish()
		}
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	return out, err
}

// setTurnWrite switches a writable discussion participant between its write
// posture and read-only posture before a turn.
func (s *Session) setTurnWrite(ctx context.Context, write bool) error {
	agent, err := s.mgr.agent(s.data.Agent)
	if err != nil {
		return err
	}
	mode, _ := ResolveDiscussionMode(agent, "", write)
	var needMode bool
	err = s.look(ctx, func() error {
		if s.data.Mode == mode {
			s.turnReadOnly = !write
			return nil
		}
		needMode = true
		return nil
	})
	if err != nil || !needMode {
		return err
	}
	if _, err := s.Update(ctx, &nodev1.UpdateSessionRequest{Mode: &mode}); err != nil {
		return err
	}
	return s.look(ctx, func() error {
		s.turnReadOnly = !write
		return nil
	})
}

// talks tells whether the request changes the conversation, not only where
// clients list it.
func talks(req *nodev1.UpdateSessionRequest) bool {
	return req.Title != nil || req.Model != nil || req.Mode != nil || req.Plan != nil || len(req.Options) > 0
}

// withChanges returns a copy of data with the fields that are set. A model
// other than from keeps only the options it has too.
func withChanges(data *nodev1.Session, agent *nodev1.Agent, from string, req *nodev1.UpdateSessionRequest) *nodev1.Session {
	next := proto.Clone(data).(*nodev1.Session)
	if req.Title != nil {
		next.Title = *req.Title
	}
	if req.Model != nil && *req.Model != from {
		next.Model = *req.Model
		next.Options = prune(agent, next.Model, next.Options)
	}
	if req.Mode != nil {
		next.Mode = *req.Mode
	}
	if req.Plan != nil {
		next.Plan = *req.Plan
	}
	if req.Pinned != nil {
		next.Pinned = *req.Pinned
	}
	if req.KnowledgePins != nil {
		next.KnowledgePins = dedupPinNames(req.KnowledgePins.Names)
	}
	if req.Archived != nil {
		next.ArchiveTime = nil
		if *req.Archived {
			next.ArchiveTime = timestamppb.Now()
		}
	}
	for id, v := range req.Options {
		if v == "" {
			delete(next.Options, id)
			continue
		}
		if next.Options == nil {
			next.Options = make(map[string]string)
		}
		next.Options[id] = v
	}
	return next
}

// await waits for the agent's reply, at most replyTimeout; what says what
// is missing when it does not come.
func await[T any](ctx context.Context, reply <-chan T, what string) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, replyTimeout)
	defer cancel()
	select {
	case v := <-reply:
		return v, nil
	case <-ctx.Done():
		var none T
		return none, fmt.Errorf("%s：%w", what, ctx.Err())
	}
}

func (s *Session) flushGenBurst() {
	if !s.genStart.IsZero() {
		s.genElapsed += time.Since(s.genStart)
		s.genStart = time.Time{}
	}
}

func (s *Session) apply(ev driver.Event) {
	switch ev := ev.(type) {
	case driver.Upsert:
		if ev.Item.ParentToolId == "" {
			switch {
			case ev.Item.GetText().GetStreaming() || ev.Item.GetReasoning().GetStreaming():
				if s.genStart.IsZero() {
					s.genStart = time.Now()
				}
			case ev.Item.GetText() != nil || ev.Item.GetReasoning() != nil || ev.Item.GetTool() != nil || ev.Item.GetPrompt() != nil:
				s.flushGenBurst()
			}
		}
		s.upsertFromDriver(ev.Item)
	case driver.Delta:
		itemID := ev.Item
		if mapped, ok := s.driverToSession[itemID]; ok {
			itemID = mapped
		}
		if i, ok := s.index[itemID]; ok && s.items[i].ParentToolId == "" && (s.items[i].GetText() != nil || s.items[i].GetReasoning() != nil) {
			if s.genStart.IsZero() {
				s.genStart = time.Now()
			}
		}
		s.delta(itemID, ev.Text)
	case driver.Handle:
		s.handle = ev.Value
		s.persist()
	case driver.TurnStarted:
		if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			s.openTurnLocked(context.Background())
			s.setState(nodev1.SessionState_SESSION_STATE_RUNNING, "")
		}
	case driver.TurnEnded:
		s.turnEnded(ev.Err, ev.Usage, ev.UnconsumedSteers)
	case driver.Catalog:
		s.mgr.learn(s.data.Agent, ev)
	case driver.Selection:
		if s.selected(ev) {
			s.changed()
		}
	case driver.Context:
		usage := s.usage()
		usage.UsedTokens, usage.WindowTokens = ev.UsedTokens, ev.WindowTokens
		usage.Categories, usage.CompactThreshold = ev.Categories, ev.CompactThreshold
		s.changed()
	case driver.TaskUpdate:
		s.taskUpdated(ev.Task)
	case driver.Commands:
		s.commandsChanged(ev.List)
	case driver.DiscussionConfigUpdate:
		s.data.Discussion = proto.Clone(ev.Config).(*nodev1.DiscussionConfig)
		s.changed()
	case driver.RateLimits:
		if rl := s.mgr.getRateLimits(); rl != nil {
			rl.Observe(s.data.Agent, ev.Limits)
		}
	}
}

// selected takes what the agent says the conversation runs with and tells
// whether that changed anything.
func (s *Session) selected(sel driver.Selection) bool {
	before := proto.Clone(s.data)
	d := s.data
	d.Model = firstNonEmpty(sel.Model, d.Model)
	d.ResolvedModel = firstNonEmpty(sel.ResolvedModel, d.ResolvedModel)
	d.Mode = firstNonEmpty(sel.Mode, d.Mode)
	if sel.Plan != nil {
		d.Plan = *sel.Plan
	}
	if len(sel.Options) > 0 {
		if d.Options == nil {
			d.Options = make(map[string]string)
		}
		maps.Copy(d.Options, sel.Options)
	}
	return !proto.Equal(before, d)
}

// usage returns the session's context usage, which older sessions lack.
func (s *Session) usage() *nodev1.ContextUsage {
	if s.data.Context == nil {
		s.data.Context = new(nodev1.ContextUsage)
	}
	return s.data.Context
}

func failedDelivery(id string, err error, resend bool) *nodev1.MessageDelivery {
	state := nodev1.DeliveryState_DELIVERY_STATE_FAILED
	if resend {
		state = nodev1.DeliveryState_DELIVERY_STATE_RESEND_FAILED
	}
	return &nodev1.MessageDelivery{Id: id, State: state, Error: err.Error()}
}

func (s *Session) restoreFailed(q *nodev1.QueuedMessage, err error, resend bool) {
	s.data.QueuedMessages = slices.Insert(s.data.QueuedMessages, 0, q)
	s.data.Delivery = failedDelivery(q.Id, err, resend)
	s.publish()
}

// turnEnded closes the turn with a TurnEnd item. A failed turn also gets a
// notice that carries the error.
func (s *Session) turnEnded(err error, usage driver.Usage, unconsumedSteers []string) {
	s.flushCappedTools()
	s.save()
	s.cancelPrompts()
	s.driverToSession = nil
	s.sessionToDriver = nil
	elapsed := time.Since(s.turnStart)
	model := firstNonEmpty(s.data.ResolvedModel, s.data.Model)
	cost := usage.CostUSD
	if cost == 0 && (usage.InputTokens > 0 || usage.OutputTokens > 0) {
		cost = pricing.EstimateUSD(model, usage.InputTokens, usage.OutputTokens, usage.CacheReadTokens, usage.CacheWriteTokens, nil)
	}
	s.flushGenBurst()
	genDur := usage.GenerationDuration
	if genDur <= 0 && s.genElapsed > 0 {
		genDur = s.genElapsed
	}
	if genDur <= 0 {
		genDur = elapsed
	}
	var tps float64
	if usage.OutputTokens > 0 && genDur >= 50*time.Millisecond {
		tps = float64(usage.OutputTokens) / genDur.Seconds()
	}

	end := &nodev1.TurnEnd{
		Outcome:            nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED,
		Duration:           durationpb.New(elapsed),
		InputTokens:        usage.InputTokens,
		OutputTokens:       usage.OutputTokens,
		CostUsd:            cost,
		CacheReadTokens:    usage.CacheReadTokens,
		CacheWriteTokens:   usage.CacheWriteTokens,
		OutputTokensPerSec: tps,
	}
	state, errMsg := nodev1.SessionState_SESSION_STATE_IDLE, ""
	switch {
	case s.interrupting:
		end.Outcome = nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED
	case err != nil:
		end.Outcome = nodev1.TurnOutcome_TURN_OUTCOME_FAILED
		state, errMsg = nodev1.SessionState_SESSION_STATE_FAILED, err.Error()
		s.upsert(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, errMsg))
	}
	s.settleRunningTools(end.Outcome)
	s.settleStreaming(true)
	s.upsert(&nodev1.Item{Id: "end-" + s.turn, Body: &nodev1.Item_TurnEnd{TurnEnd: end}})
	ctxUsage := s.usage()
	ctxUsage.CostUsd += cost
	ctxUsage.CacheReadTokens += usage.CacheReadTokens
	ctxUsage.CacheWriteTokens += usage.CacheWriteTokens
	ctxUsage.TotalInputTokens += usage.InputTokens
	ctxUsage.TotalOutputTokens += usage.OutputTokens
	if tps > 0 {
		ctxUsage.LastTokensPerSec = tps
	}
	if s.data.Agent != DiscussionAgentID && (usage.InputTokens > 0 || usage.OutputTokens > 0 || cost > 0) {
		now := time.Now()
		rec := &nodev1.UsageRecord{
			Id:                 s.id + "-" + s.turn,
			Session:            s.data.Name,
			Agent:              s.data.Agent,
			Model:              model,
			InputTokens:        usage.InputTokens,
			OutputTokens:       usage.OutputTokens,
			CacheReadTokens:    usage.CacheReadTokens,
			CacheWriteTokens:   usage.CacheWriteTokens,
			CostUsd:            cost,
			DurationMs:         elapsed.Milliseconds(),
			OutputTokensPerSec: tps,
			CreateTime:         timestamppb.New(now),
		}
		if perr := s.mgr.store.PutUsage(rec.Id, s.id, rec.Agent, now.UnixMilli(), rec); perr != nil {
			slog.Error("persist usage record", "session", s.id, "err", perr)
		}
	}
	endedTurn := s.turn
	s.data.LastTurnOutcome = end.Outcome
	if r, ws, dir := s.checkpointTarget(); r != nil {
		r.OnTurnEnd(ws, dir)
		if cerr := r.Checkpoint(context.Background(), ws, dir, s.id, endedTurn, true); cerr != nil {
			slog.Error("record turn end checkpoint", "session", s.id, "turn", endedTurn, "err", cerr)
		}
	}
	if rl := s.mgr.getRateLimits(); rl != nil && s.data.Agent != DiscussionAgentID {
		rl.OnTurnEnd(s.data.Agent)
	}
	s.setState(state, errMsg)
	s.interrupting = false
	s.genStart = time.Time{}
	s.genElapsed = 0

	if pe := s.pendingEdit; pe != nil {
		s.pendingEdit = nil
		if pe.withdrawOnlyThinking {
			withdrawn, werr := s.tryWithdrawOnlyThinkingLocked(endedTurn)
			pe.done <- pendingEditResult{withdrawn: withdrawn, err: werr}
			if withdrawn != nil || werr != nil {
				if s.mgr.watches != nil {
					s.mgr.watches.OnTurnEnded()
				}
				return
			}
		} else {
			resp, eerr := s.executeEditLocked(context.Background(), pe.spec)
			pe.done <- pendingEditResult{resp: resp, err: eerr}
			if s.mgr.watches != nil {
				s.mgr.watches.OnTurnEnded()
			}
			return
		}
	}

	// T3code-style Turn-1 refinement pass when the opening message was too vague.
	if end.Outcome == nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED && s.titleNeedsRefine && !s.titleLocked {
		s.titleNeedsRefine = false
		if transcript := FormatConversationForTitle(ExtractTurns(s.items), titleInitialContextCap); transcript != "" {
			s.scheduleAutoTitleLocked(true, transcript, nil, true)
		}
	}

	if len(unconsumedSteers) > 0 {
		requeued := make([]*nodev1.QueuedMessage, 0, len(unconsumedSteers))
		for _, itemID := range unconsumedSteers {
			user := s.items[s.index[itemID]].GetUser()
			q := queuedMessage(user.DeliveryId, user.Text, user.Attachments)
			q.Requeued = true
			requeued = append(requeued, q)
		}
		s.data.QueuedMessages = append(requeued, s.data.QueuedMessages...)
		for _, q := range requeued {
			s.data.Delivery = &nodev1.MessageDelivery{Id: q.Id, State: nodev1.DeliveryState_DELIVERY_STATE_REQUEUED}
			s.publish()
		}
	}

	if ps := s.pendingSteer; ps != nil {
		s.pendingSteer = nil
		var err error
		if ps.turnID != endedTurn {
			err = errors.New("原回合已变更，无法重发")
		} else {
			err = s.startMessage(context.Background(), ps.text, ps.resolved, nil, false, ps.id, nodev1.DeliveryState_DELIVERY_STATE_RESENT)
		}
		if err == nil {
			return
		}
		s.restoreFailed(queuedMessage(ps.id, ps.text, protoAttachments(ps.resolved)), err, true)
	} else if end.Outcome == nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED && len(s.data.QueuedMessages) > 0 {
		q := s.data.QueuedMessages[0]
		var attIDs []string
		for _, a := range q.Attachments {
			attIDs = append(attIDs, a.Id)
		}
		resolved, err := s.mgr.resolveAttachments(attIDs)
		s.data.QueuedMessages = s.data.QueuedMessages[1:]
		if err == nil {
			err = s.startQueued(context.Background(), q, resolved)
		}
		if err == nil {
			return
		}
		s.restoreFailed(q, err, false)
	}

	if s.mgr.watches != nil {
		s.mgr.watches.OnTurnEnded()
	}
	if s.data.Agent == DiscussionAgentID && s.conn != nil {
		s.closeConn()
	}
}

// connExited handles the agent process ending. It is started again on the
// next message, resuming the conversation by its handle.
func (s *Session) taskRunning() bool {
	for _, t := range s.tasks {
		if t.State == nodev1.TaskState_TASK_STATE_RUNNING {
			return true
		}
	}
	return false
}

func (s *Session) connExited() {
	err := s.conn.Err()
	s.conn = nil
	s.clearSessionCLI()
	s.childGrace = false
	s.endTasks()
	if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
		if err != nil {
			slog.Warn("agent exited", "session", s.id, "err", err)
		}
		return
	}
	msg := "智能体进程退出了"
	if err != nil {
		msg += "：" + err.Error()
	}
	s.turnEnded(errors.New(msg), driver.Usage{}, nil)
}

func (s *Session) cancelPrompts() {
	for _, it := range s.items {
		if p := it.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
			canceled := proto.Clone(it).(*nodev1.Item)
			canceled.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
			s.upsert(canceled)
		}
	}
}

func (s *Session) runningTaskTools() map[string]bool {
	// Tasks without a tool item (workflows) hold no item open.
	running := make(map[string]bool)
	for _, t := range s.tasks {
		if t.State == nodev1.TaskState_TASK_STATE_RUNNING && t.ToolItem != "" {
			running[t.ToolItem] = true
		}
	}
	return running
}

// settleRunningTools closes tool items left RUNNING in the ending turn when it
// was interrupted or failed, leaving tools bound to still-running Tasks alone.
func (s *Session) settleRunningTools(outcome nodev1.TurnOutcome) {
	var settled nodev1.ToolStatus
	switch outcome {
	case nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED:
		settled = nodev1.ToolStatus_TOOL_STATUS_CANCELED
	case nodev1.TurnOutcome_TURN_OUTCOME_FAILED:
		settled = nodev1.ToolStatus_TOOL_STATUS_FAILED
	default:
		return
	}
	runningTaskTools := s.runningTaskTools()
	for _, it := range s.items {
		if it.Turn != s.turn || it.GetTool().GetStatus() != nodev1.ToolStatus_TOOL_STATUS_RUNNING ||
			runningTaskTools[it.Id] || runningTaskTools[it.ParentToolId] {
			continue
		}
		cp := proto.Clone(it).(*nodev1.Item)
		cp.GetTool().Status = settled
		s.upsert(cp)
	}
}

// settleStreaming marks text and reasoning items left streaming in the ending
// turn as finished, skipping children of still-running task tools. Reasoning
// duration ends at the next item in the same turn and parent, or at now when
// useNow is true (left unset on recovery).
func (s *Session) settleStreaming(useNow bool) {
	runningTaskTools := s.runningTaskTools()
	for i, it := range s.items {
		if it.Turn != s.turn || runningTaskTools[it.ParentToolId] {
			continue
		}
		switch {
		case it.GetText().GetStreaming():
			cp := proto.Clone(it).(*nodev1.Item)
			cp.GetText().Streaming = false
			s.upsert(cp)
		case it.GetReasoning().GetStreaming():
			cp := proto.Clone(it).(*nodev1.Item)
			r := cp.GetReasoning()
			r.Streaming = false
			if r.Duration == nil {
				var end time.Time
				for _, next := range s.items[i+1:] {
					if next.Turn == it.Turn && next.ParentToolId == it.ParentToolId {
						end = next.CreateTime.AsTime()
						break
					}
				}
				if end.IsZero() && useNow {
					end = s.mgr.now()
				}
				if !end.IsZero() {
					r.Duration = durationpb.New(max(end.Sub(it.CreateTime.AsTime()), 0))
				}
			}
			s.upsert(cp)
		}
	}
}

// upsertFromDriver guards against a driver subprocess reusing an item ID from
// an earlier turn (e.g. JSON-RPC request id "perm-1" after a restart). Without
// remapping, upsert would overwrite the old turn's item in place and bury a
// live pending approval inside an old collapsed turn.
func (s *Session) upsertFromDriver(it *nodev1.Item) {
	s.lastProgress = s.mgr.now()
	slashPaths(it)
	origID := it.Id
	if it.ParentToolId != "" {
		if mappedParent, ok := s.driverToSession[it.ParentToolId]; ok {
			cp := proto.Clone(it).(*nodev1.Item)
			cp.ParentToolId = mappedParent
			it = cp
		}
	}
	if mapped, ok := s.driverToSession[it.Id]; ok {
		cp := proto.Clone(it).(*nodev1.Item)
		cp.Id = mapped
		it = cp
	} else if i, exists := s.index[it.Id]; exists && s.turn != "" && s.items[i].Turn != s.turn {
		// Background subagent tasks and their child trace items legitimately keep
		// updating after the spawning turn has completed, so update them in place.
		sameSubagentChild := it.ParentToolId != "" && s.items[i].ParentToolId == it.ParentToolId
		sameTaskTool := it.GetTool().GetKind() == nodev1.ToolKind_TOOL_KIND_TASK && s.items[i].GetTool().GetKind() == nodev1.ToolKind_TOOL_KIND_TASK
		if !sameSubagentChild && !sameTaskTool {
			freshID := origID + "-" + ids.New()[:8]
			if s.driverToSession == nil {
				s.driverToSession = make(map[string]string)
				s.sessionToDriver = make(map[string]string)
			}
			s.driverToSession[origID] = freshID
			s.sessionToDriver[freshID] = origID
			cp := proto.Clone(it).(*nodev1.Item)
			cp.Id = freshID
			it = cp
		}
	}
	if (s.data.ReadOnly || s.turnReadOnly) && s.conn != nil {
		if p := it.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
			it = s.handleReadOnlyPromptLocked(it, origID)
		}
	}
	if i, exists := s.index[it.Id]; exists {
		if prev, cur := s.items[i].GetReasoning(), it.GetReasoning(); prev != nil && prev.Streaming && cur != nil && !cur.Streaming && cur.Duration == nil {
			cur.Duration = durationpb.New(s.mgr.now().Sub(s.items[i].CreateTime.AsTime()))
		}
	}
	delete(s.cappedTools, it.Id)
	capToolItem(it)
	s.upsert(it)
	if t := it.GetTool(); t != nil && t.Status == nodev1.ToolStatus_TOOL_STATUS_COMPLETED && len(t.GetFileChanges().GetChanges()) > 0 {
		if r, ws, dir := s.checkpointTarget(); r != nil {
			r.NotifyFileChange(ws, dir)
		}
	}
}

// Reviews and turn checkpoints share the editor's workspace name and directory.
func (s *Session) checkpointTarget() (Reviewer, string, string) {
	if s.data.Agent == DiscussionAgentID {
		return nil, "", ""
	}
	r := s.mgr.getReviewer()
	if r == nil {
		return nil, "", ""
	}
	ws, dir, err := s.reviewTarget()
	if err != nil {
		slog.Error("resolve session review directory", "session", s.id, "err", err)
		return nil, "", ""
	}
	return r, ws, dir
}

func (s *Session) reviewTarget() (string, string, error) {
	ws := s.data.Workspace
	dir, err := s.mgr.workspaces.Path(ws)
	if err != nil || s.data.WorktreePath == "" {
		return ws, dir, err
	}
	wt, err := git.ResolveWorktree(context.Background(), dir, s.data.WorktreePath)
	if err != nil {
		return "", "", err
	}
	return wt.WorkspaceName(ws, dir), wt.Path, nil
}

func (s *Session) handleReadOnlyPromptLocked(it *nodev1.Item, driverID string) *nodev1.Item {
	p := it.GetPrompt()
	var linkedTool *nodev1.ToolCall
	if p.ToolItem != "" {
		toolID := p.ToolItem
		if mapped, ok := s.driverToSession[toolID]; ok {
			toolID = mapped
		}
		if idx, ok := s.index[toolID]; ok {
			linkedTool = s.items[idx].GetTool()
		}
	}
	decision := evaluateReadOnlyPrompt(p, linkedTool)
	if decision.action == readOnlyPassThrough {
		return it
	}
	forDriver := proto.Clone(it).(*nodev1.Item)
	forDriver.Id = driverID
	err := s.conn.Answer(forDriver, decision.optionID, decision.reason)
	answered := proto.Clone(it).(*nodev1.Item)
	ap := answered.GetPrompt()
	if err != nil {
		if errors.Is(err, driver.ErrPromptNotPending) {
			ap.State = nodev1.PromptState_PROMPT_STATE_CANCELED
			return answered
		}
		slog.Warn("read-only auto-answer failed", "session", s.id, "item", it.Id, "err", err)
		return it
	}
	ap.State = nodev1.PromptState_PROMPT_STATE_ANSWERED
	ap.AnswerOption = decision.optionID
	ap.AnswerText = decision.reason
	if decision.action == readOnlyDeny && s.turn != "" {
		if s.autoDeniedByTurn == nil {
			s.autoDeniedByTurn = make(map[string][]discussion.DeniedOp)
		}
		s.autoDeniedByTurn[s.turn] = append(s.autoDeniedByTurn[s.turn], deniedOp(p, linkedTool, decision.reason))
	}
	return answered
}

// RecordDelegation appends a completed TASK tool item pointing at a delegated
// child session to the session's current turn.
func (s *Session) RecordDelegation(ctx context.Context, childNodeID, childSession, title, agent, model, prompt string) error {
	return s.do(ctx, func() error {
		s.upsert(&nodev1.Item{
			Id: "del-" + ids.New(),
			Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
				Name:   "delegate",
				Kind:   nodev1.ToolKind_TOOL_KIND_TASK,
				Title:  title,
				Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
				Detail: &nodev1.ToolCall_Subagent{Subagent: &nodev1.SubagentDetail{
					NodeId:       childNodeID,
					Session:      childSession,
					SubagentType: agent,
					Model:        model,
					Prompt:       prompt,
					Background:   true,
				}},
			}},
		})
		return nil
	})
}

// upsert puts the item into the timeline, keeping its place and creation
// time when it replaces one, and publishes the change. Terminal tool items
// past the brief thresholds are stored full in item_details while items,
// memory, and events hold their brief form.
func (s *Session) upsert(it *nodev1.Item) {
	i, exists := s.index[it.Id]
	if exists {
		it.Turn, it.CreateTime = s.items[i].Turn, s.items[i].CreateTime
	} else {
		turn := s.turn
		if it.ParentToolId != "" {
			if pi, ok := s.index[it.ParentToolId]; ok && s.items[pi].Turn != "" {
				turn = s.items[pi].Turn
			}
		}
		it.Turn, it.CreateTime = turn, timestamppb.New(s.mgr.now())
		i = len(s.items)
	}
	if s.agent == "opencode" && openCodeResult(it, s.items[:i]) {
		capToolItem(it)
	}
	brief, abbreviated := abbreviateItem(it)
	if exists {
		s.items[i] = brief
	} else {
		s.index[brief.Id] = len(s.items)
		s.items = append(s.items, brief)
	}
	if abbreviated {
		s.mgr.persistItemWithDetail(s.id, brief, it)
	} else {
		s.mgr.persistItem(s.id, brief)
	}
	delete(s.unsaved, brief.Id)
	s.data.Rev++
	s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{
		Session: s.data.Name,
		Rev:     s.data.Rev,
		Upsert:  []*nodev1.Item{proto.Clone(brief).(*nodev1.Item)},
	}}})
	if attention := s.pendingPrompt(); attention != s.data.Attention {
		s.data.Attention = attention
		s.changed()
	}
	if p := brief.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING && s.mgr.watches != nil {
		s.mgr.watches.OnQuestionPending()
	}
}

// streamWindow is how long text streamed into items gathers before it goes
// out: agents print a few characters at a time, often dozens at once, and
// each event costs every client a pass over the timeline.
const streamWindow = 50 * time.Millisecond

type streamedText struct {
	item, text string
}

// delta streams text into an item. The text gathers for streamWindow, or
// until anything else happens to the session, and then goes out as one
// event per item; until then neither the item nor the rev shows it, so a
// view taken meanwhile and the events after it agree.
func (s *Session) delta(itemID, text string) {
	i, ok := s.index[itemID]
	if !ok {
		slog.Error("driver streamed into an unknown item", "session", s.id, "item", itemID)
		return
	}
	s.lastProgress = s.mgr.now()
	if tool := s.items[i].GetTool(); tool != nil {
		if cs := s.cappedTools[itemID]; cs != nil {
			cs.write(text)
			return
		}
		pendingIdx, pendingText := -1, ""
		for idx, st := range s.streamed {
			if st.item == itemID {
				pendingIdx, pendingText = idx, st.text
				break
			}
		}
		if len(tool.Output)+len(pendingText)+len(text) > maxToolOutputBytes {
			if s.cappedTools == nil {
				s.cappedTools = make(map[string]*cappedToolStream)
			}
			s.cappedTools[itemID] = newCappedToolStream(tool.Output + pendingText + text)
			if pendingIdx >= 0 {
				s.streamed = slices.Delete(s.streamed, pendingIdx, pendingIdx+1)
			}
			return
		}
	}
	if s.flushDue == nil {
		s.flushDue = time.NewTimer(streamWindow)
	}
	for _, st := range s.streamed {
		if st.item == itemID {
			st.text += text
			return
		}
	}
	s.streamed = append(s.streamed, &streamedText{item: itemID, text: text})
}

func (s *Session) flushCappedTools() {
	if len(s.cappedTools) == 0 {
		return
	}
	capped := s.cappedTools
	s.cappedTools = nil
	for _, it := range s.items {
		cs, ok := capped[it.Id]
		if !ok {
			continue
		}
		cp := proto.Clone(it).(*nodev1.Item)
		cp.GetTool().Output = cs.format()
		s.upsert(cp)
	}
}

// flushStreamed applies the text streamed since the last flush and
// publishes it.
func (s *Session) flushStreamed() {
	if s.flushDue == nil {
		return
	}
	s.flushDue.Stop()
	s.flushDue = nil
	if s.unsaved == nil {
		s.unsaved = make(map[string]bool)
	}
	for _, st := range s.streamed {
		s.unsaved[st.item] = true
		i := s.index[st.item]
		it := s.items[i]
		switch body := it.Body.(type) {
		case *nodev1.Item_Text:
			body.Text.Text += st.text
			// The marker may span deltas. Publish the type change before
			// subsequent deltas start appending to tool output.
			if s.agent == "opencode" && openCodeResult(it, s.items[:i]) {
				s.upsert(it)
				continue
			}
		case *nodev1.Item_Reasoning:
			body.Reasoning.Text += st.text
		case *nodev1.Item_Tool:
			body.Tool.Output += st.text
		}
		s.data.Rev++
		s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Delta{Delta: &nodev1.ItemDelta{
			Session: s.data.Name,
			Rev:     s.data.Rev,
			Item:    st.item,
			Text:    st.text,
		}}})
	}
	s.streamed = nil
}

func (s *Session) pendingPrompt() bool {
	for _, it := range s.items {
		if p := it.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
			return true
		}
	}
	return false
}

func (s *Session) setState(state nodev1.SessionState, errMsg string) {
	s.data.State, s.data.Error = state, errMsg
	s.running.Store(state == nodev1.SessionState_SESSION_STATE_RUNNING)
	if state == nodev1.SessionState_SESSION_STATE_RUNNING {
		s.data.TurnStartTime = timestamppb.New(s.turnStart)
	} else {
		s.data.TurnStartTime = nil
	}
	s.changed()
}

// changed records activity in the conversation, then persists and
// publishes the session.
func (s *Session) changed() {
	s.data.UpdateTime = timestamppb.Now()
	s.publish()
}

// A pending resend belongs to the actor until the stopped turn settles.
// Store it at the head of the queue so a restart leaves the message editable.
func (s *Session) persist() {
	data := s.data
	if ps := s.pendingSteer; ps != nil {
		data = proto.Clone(data).(*nodev1.Session)
		data.Delivery = &nodev1.MessageDelivery{Id: ps.id, State: nodev1.DeliveryState_DELIVERY_STATE_WAITING_RESEND}
		data.QueuedMessages = slices.Insert(data.QueuedMessages, 0, queuedMessage(ps.id, ps.text, protoAttachments(ps.resolved)))
	}
	s.mgr.persistSession(s.id, data, s.handle)
}

// publish persists the session and publishes it.
func (s *Session) publish() {
	s.persist()
	s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{
		Session: proto.Clone(s.data).(*nodev1.Session),
	}}})
}

func notice(level nodev1.NoticeLevel, text string) *nodev1.Item {
	return &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}
}

func (s *Session) sessionCwdLocked() string {
	if s.data.WorktreePath != "" {
		return s.data.WorktreePath
	}
	cwd, _ := s.mgr.workspaces.Path(s.data.Workspace)
	return cwd
}

// scheduleAutoTitleLocked launches asynchronous title generation (initial or
// Turn-1 refinement) off the session goroutine, guarded by titleGenSeq and
// titleLocked so manual renames are never overwritten.
func (s *Session) scheduleAutoTitleLocked(refinement bool, message string, attachments []driver.Attachment, publishNow bool) {
	disabled, instructions, gen := s.mgr.titleConfig()
	if disabled || gen == nil || !gen.Available() {
		return
	}
	s.titleGenSeq++
	seq := s.titleGenSeq
	cwd := s.sessionCwdLocked()
	projectTitle := ""
	if cwd != "" {
		projectTitle = filepath.Base(cwd)
	}
	req := TitleGenRequest{
		Cwd:           cwd,
		ProjectTitle:  projectTitle,
		AgentID:       s.data.Agent,
		Message:       message,
		PreviousTitle: s.data.Title,
		Instructions:  instructions,
		Attachments:   slices.Clone(attachments),
		Refinement:    refinement,
	}
	s.data.TitleGenerating = true
	if publishNow {
		s.publish()
	}

	s.mgr.probes.Go(func() {
		genCtx, cancel := context.WithCancel(s.mgr.probeCtx)
		defer cancel()
		stopWatch := make(chan struct{})
		defer close(stopWatch)
		go func() {
			select {
			case <-s.quit:
				cancel()
			case <-stopWatch:
			}
		}()

		res, err := gen.GenerateTitle(genCtx, req)
		if err != nil && genCtx.Err() == nil && !refinement && !errors.Is(err, errNoTitleProvider) && !isProviderRefusal(err.Error()) {
			// Single transient retry for initial auto-naming (matching t3code).
			res, err = gen.GenerateTitle(genCtx, req)
		}
		if err != nil {
			slog.Debug("auto session title skipped", "session", s.id, "refinement", refinement, "err", err)
		}

		applyCtx, applyCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer applyCancel()
		_ = s.do(applyCtx, func() error {
			if s.titleGenSeq != seq || s.titleLocked {
				return nil
			}
			s.data.TitleGenerating = false
			triggerImmediateRefine := false
			if err == nil && res.Title != "" {
				s.data.Title = res.Title
				if !refinement && res.NeedsRefinement {
					if s.data.State == nodev1.SessionState_SESSION_STATE_IDLE && len(ExtractTurns(s.items)) > 0 {
						triggerImmediateRefine = true
					} else {
						s.titleNeedsRefine = true
					}
				}
			}
			s.publish()
			if triggerImmediateRefine {
				if transcript := FormatConversationForTitle(ExtractTurns(s.items), titleInitialContextCap); transcript != "" {
					s.scheduleAutoTitleLocked(true, transcript, nil, true)
				}
			}
			return nil
		})
	})
}

// RegenerateTitle generates a fresh concise title from the session's
// conversation transcript and applies it unless manually superseded.
func (s *Session) RegenerateTitle(ctx context.Context) (*nodev1.Session, error) {
	_, instructions, gen := s.mgr.titleConfig()
	if gen == nil || !gen.Available() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errNoTitleProvider.Error())
	}

	var (
		seq uint64
		req TitleGenRequest
	)
	err := s.do(ctx, func() error {
		transcript := FormatConversationForTitle(ExtractTurns(s.items), titleRegenContextCap)
		if transcript == "" {
			return connect.NewError(connect.CodeFailedPrecondition, "会话还没有可总结的对话内容")
		}
		cwd := s.sessionCwdLocked()
		projectTitle := ""
		if cwd != "" {
			projectTitle = filepath.Base(cwd)
		}
		s.titleGenSeq++
		seq = s.titleGenSeq
		s.titleNeedsRefine = false
		s.data.TitleGenerating = true
		req = TitleGenRequest{
			Cwd:           cwd,
			ProjectTitle:  projectTitle,
			AgentID:       s.data.Agent,
			Message:       transcript,
			PreviousTitle: s.data.Title,
			Instructions:  instructions,
			Regenerate:    true,
		}
		s.publish()
		return nil
	})
	if err != nil {
		return nil, err
	}

	genCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-s.quit:
			cancel()
		case <-s.mgr.probeCtx.Done():
			cancel()
		case <-stopWatch:
		}
	}()

	res, genErr := gen.GenerateTitle(genCtx, req)

	var out *nodev1.Session
	applyCtx, applyCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer applyCancel()
	doErr := s.do(applyCtx, func() error {
		if s.titleGenSeq == seq {
			s.data.TitleGenerating = false
			if genErr == nil && res.Title != "" {
				s.data.Title = res.Title
				s.titleLocked = true
			}
			s.publish()
		}
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	if genErr != nil {
		if errors.Is(genErr, errNoTitleProvider) {
			return nil, connect.NewError(connect.CodeFailedPrecondition, genErr.Error())
		}
		return nil, connect.Errorf(connect.CodeInternal, "自动生成标题失败：%v", genErr)
	}
	if doErr != nil {
		return nil, doErr
	}
	return out, nil
}

// slashPaths writes the paths an agent gave a tool call with forward slashes,
// as the node gives every path: on Windows an agent says C:\Users\me\a.go.
func slashPaths(it *nodev1.Item) {
	tool := it.GetTool()
	if shell := tool.GetShell(); shell != nil {
		shell.Cwd = filepath.ToSlash(shell.Cwd)
	}
	for _, change := range tool.GetFileChanges().GetChanges() {
		change.Path = filepath.ToSlash(change.Path)
	}
}
