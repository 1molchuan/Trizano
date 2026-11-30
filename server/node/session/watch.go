package session

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
)

const (
	watchStatusWatching        = "watching"
	watchStatusPendingDelivery = "pending_delivery"
	watchStatusUndeliverable   = "undeliverable"

	defaultWatchTimeout     = 29 * time.Minute
	defaultDeliveryWindow   = 6 * time.Hour
	watchRetryInterval      = 2 * time.Second
	maxRetainedUndelivered  = 50
)

// WatchDeliverer delivers coalesced watch callbacks to a remote node via Hub.
type WatchDeliverer func(ctx context.Context, targetNodeID, targetSession string, callbacks []*nodev1.WatchCallback) (busy bool, err error)

type watchManager struct {
	mgr    *Manager
	nudge  chan struct{}
	stop   chan struct{}
	done   chan struct{}

	mu      sync.Mutex
	watches map[string]*nodev1.SessionWatch
}

func newWatchManager(mgr *Manager) *watchManager {
	return &watchManager{
		mgr:     mgr,
		nudge:   make(chan struct{}, 1),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
		watches: make(map[string]*nodev1.SessionWatch),
	}
}

func (wm *watchManager) start(stored []*nodev1.SessionWatch) {
	wm.mu.Lock()
	for _, w := range stored {
		wm.watches[w.Id] = w
	}
	wm.mu.Unlock()
	// Re-check any persisted watching entries against sessions settled by recovery.
	wm.reconcileAfterStartup()
	go wm.run()
}

func (wm *watchManager) close() {
	close(wm.stop)
	<-wm.done
}

func (wm *watchManager) trigger() {
	select {
	case wm.nudge <- struct{}{}:
	default:
	}
}

func (wm *watchManager) reconcileAfterStartup() {
	wm.mu.Lock()
	var toCheck []*nodev1.SessionWatch
	for _, w := range wm.watches {
		if w.Status == watchStatusWatching {
			toCheck = append(toCheck, proto.Clone(w).(*nodev1.SessionWatch))
		}
	}
	wm.mu.Unlock()

	changed := false
	for _, w := range toCheck {
		sess, err := wm.mgr.Get(w.Session)
		if err != nil {
			wm.markPending(w.Id, nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED, "节点重启后找不到子会话")
			changed = true
			continue
		}
		snap := sess.snapshot()
		if snap != nil && snap.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			wm.markPending(w.Id, nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED, "节点重启导致子会话中断")
			changed = true
		}
	}
	if changed {
		wm.trigger()
	}
}

func (wm *watchManager) Register(ctx context.Context, req *nodev1.WatchSessionRequest) (*nodev1.WatchSessionResponse, error) {
	return wm.register(ctx, req, false)
}

// RegisterBeforeSend inserts a watching record before starting a new turn on
// an existing (possibly already-idle) session, avoiding the race where a fast
// turn finishes before WatchSession is called.
func (wm *watchManager) RegisterBeforeSend(ctx context.Context, req *nodev1.WatchSessionRequest) (*nodev1.WatchSessionResponse, error) {
	return wm.register(ctx, req, true)
}

// Cancel removes a still-watching registration (e.g. if Send failed after RegisterBeforeSend).
func (wm *watchManager) Cancel(watchID string) {
	if watchID == "" {
		return
	}
	wm.mu.Lock()
	defer wm.mu.Unlock()
	if w, ok := wm.watches[watchID]; ok && w.Status == watchStatusWatching {
		delete(wm.watches, watchID)
		_ = wm.mgr.store.DeleteWatch(watchID)
	}
}

func (wm *watchManager) register(ctx context.Context, req *nodev1.WatchSessionRequest, expectNewTurn bool) (*nodev1.WatchSessionResponse, error) {
	if req.Session == "" || req.NotifySession == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "session 与 notify_session 不能为空")
	}
	localID := wm.mgr.LocalNodeID()
	if (req.NotifyNodeId == "" || req.NotifyNodeId == localID) && req.Session == req.NotifySession {
		return nil, connect.NewError(connect.CodeInvalidArgument, "会话不能监听自身")
	}
	sess, err := wm.mgr.Get(req.Session)
	if err != nil {
		return nil, err
	}

	// Register under wm.mu BEFORE reading session summary so a turn ending or
	// prompt arriving concurrently can never slip through a TOCTOU gap.
	var watchID string
	isNew := false
	wm.mu.Lock()
	for _, existing := range wm.watches {
		if existing.Status == watchStatusWatching &&
			existing.Session == req.Session &&
			existing.NotifyNodeId == req.NotifyNodeId &&
			existing.NotifySession == req.NotifySession {
			watchID = existing.Id
			break
		}
	}
	if watchID == "" {
		now := timestamppb.Now()
		w := &nodev1.SessionWatch{
			Id:            ids.New(),
			Session:       req.Session,
			NotifyNodeId:  req.NotifyNodeId,
			NotifySession: req.NotifySession,
			Note:          req.Note,
			Status:        watchStatusWatching,
			CreateTime:    now,
			UpdateTime:    now,
		}
		if err := wm.mgr.store.PutWatch(w.Id, idOf(w.Session), w); err != nil {
			wm.mu.Unlock()
			return nil, err
		}
		wm.watches[w.Id] = w
		watchID = w.Id
		isNew = true
	}
	wm.mu.Unlock()

	if expectNewTurn {
		return &nodev1.WatchSessionResponse{
			WatchId: watchID,
			State:   nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_WATCHING,
		}, nil
	}

	// Include the single latest turn so terminalOutcome accurately distinguishes
	// COMPLETED vs INTERRUPTED vs FAILED.
	sum, err := sess.Summary(ctx, &nodev1.ReadSessionSummaryRequest{
		Session:         req.Session,
		IncludeMessages: true,
		FromTurn:        1 << 30,
		ToTurn:          1 << 30,
	})
	if err != nil {
		if isNew {
			wm.Cancel(watchID)
		}
		return nil, err
	}
	if len(sum.PendingQuestions) > 0 {
		if isNew {
			wm.Cancel(watchID)
		}
		return &nodev1.WatchSessionResponse{
			State:            nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_ALREADY_NEEDS_INPUT,
			Outcome:          nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT,
			PendingQuestions: sum.PendingQuestions,
		}, nil
	}
	if sum.Session.State != nodev1.SessionState_SESSION_STATE_RUNNING && (sum.TotalTurns > 0 || sum.Session.State == nodev1.SessionState_SESSION_STATE_FAILED) {
		if isNew {
			wm.Cancel(watchID)
		}
		return &nodev1.WatchSessionResponse{
			State:   nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_ALREADY_TERMINAL,
			Outcome: terminalOutcome(sum),
		}, nil
	}
	return &nodev1.WatchSessionResponse{
		WatchId: watchID,
		State:   nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_WATCHING,
	}, nil
}

func (wm *watchManager) List(notifySession string) []*nodev1.SessionWatch {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	var out []*nodev1.SessionWatch
	for _, w := range wm.watches {
		if notifySession != "" && w.NotifySession != notifySession {
			continue
		}
		out = append(out, proto.Clone(w).(*nodev1.SessionWatch))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreateTime.AsTime().Before(out[j].CreateTime.AsTime())
	})
	return out
}

func (wm *watchManager) OnTurnEnded(sessionName string, outcome nodev1.TurnOutcome) {
	wo := turnOutcomeToWatch(outcome)
	if wm.transitionWatching(sessionName, wo, "") {
		wm.trigger()
	}
	// Also wake delivery if this session was a busy parent waiting to go idle.
	wm.trigger()
}

func (wm *watchManager) OnQuestionPending(sessionName string) {
	if wm.transitionWatching(sessionName, nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT, "子会话正在等待批准或提问回答") {
		wm.trigger()
	}
}

func (wm *watchManager) OnSessionDeleted(sessionName string) {
	changed := wm.transitionWatching(sessionName, nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED, "子会话已被删除")
	wm.mu.Lock()
	localID := wm.mgr.LocalNodeID()
	for id, w := range wm.watches {
		if (w.NotifyNodeId == "" || w.NotifyNodeId == localID) && w.NotifySession == sessionName {
			delete(wm.watches, id)
			_ = wm.mgr.store.DeleteWatch(id)
		}
	}
	wm.mu.Unlock()
	if changed {
		wm.trigger()
	}
}

func (wm *watchManager) transitionWatching(sessionName string, outcome nodev1.WatchOutcome, note string) bool {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	changed := false
	now := timestamppb.Now()
	for _, w := range wm.watches {
		if w.Status != watchStatusWatching || w.Session != sessionName {
			continue
		}
		w.Status = watchStatusPendingDelivery
		w.Outcome = outcome
		if note != "" && w.Note == "" {
			w.Note = note
		}
		w.UpdateTime = now
		if err := wm.mgr.store.PutWatch(w.Id, idOf(w.Session), w); err != nil {
			slog.Error("persist watch transition", "watch", w.Id, "err", err)
		}
		changed = true
	}
	return changed
}

func (wm *watchManager) markPending(id string, outcome nodev1.WatchOutcome, note string) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	w, ok := wm.watches[id]
	if !ok || w.Status != watchStatusWatching {
		return
	}
	w.Status = watchStatusPendingDelivery
	w.Outcome = outcome
	if note != "" && w.Note == "" {
		w.Note = note
	}
	w.UpdateTime = timestamppb.Now()
	_ = wm.mgr.store.PutWatch(w.Id, idOf(w.Session), w)
}

func (wm *watchManager) run() {
	defer close(wm.done)
	ticker := time.NewTicker(watchRetryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-wm.nudge:
			wm.flush()
		case <-ticker.C:
			wm.expireAndFlush()
		case <-wm.stop:
			return
		}
	}
}

func (wm *watchManager) expireAndFlush() {
	wm.mu.Lock()
	now := time.Now()
	for _, w := range wm.watches {
		if w.Status == watchStatusWatching && now.Sub(w.CreateTime.AsTime()) > defaultWatchTimeout {
			w.Status = watchStatusPendingDelivery
			w.Outcome = nodev1.WatchOutcome_WATCH_OUTCOME_TIMED_OUT
			w.UpdateTime = timestamppb.Now()
			_ = wm.mgr.store.PutWatch(w.Id, idOf(w.Session), w)
		}
	}
	wm.mu.Unlock()
	wm.flush()
}

type watchTarget struct {
	nodeID  string
	session string
}

func (wm *watchManager) flush() {
	wm.mu.Lock()
	groups := make(map[watchTarget][]*nodev1.SessionWatch)
	for _, w := range wm.watches {
		if w.Status != watchStatusPendingDelivery {
			continue
		}
		key := watchTarget{nodeID: w.NotifyNodeId, session: w.NotifySession}
		groups[key] = append(groups[key], proto.Clone(w).(*nodev1.SessionWatch))
	}
	wm.mu.Unlock()

	if len(groups) == 0 {
		return
	}
	localID := wm.mgr.LocalNodeID()
	for target, batch := range groups {
		sort.Slice(batch, func(i, j int) bool {
			return batch[i].CreateTime.AsTime().Before(batch[j].CreateTime.AsTime())
		})
		callbacks := make([]*nodev1.WatchCallback, 0, len(batch))
		var deliverable []*nodev1.SessionWatch
		var rearmed []*nodev1.SessionWatch
		for _, w := range batch {
			title, agent := w.Session, ""
			if s, err := wm.mgr.Get(w.Session); err == nil {
				if snap := s.snapshot(); snap != nil {
					title, agent = snap.Title, snap.Agent
					// If a child's pending prompt was already resolved (e.g. manually in UI)
					// before this needs_input callback could be delivered, resume watching
					// for its real completion instead of waking the parent with stale input.
					if w.Outcome == nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT &&
						snap.State == nodev1.SessionState_SESSION_STATE_RUNNING &&
						!snap.Attention {
						rearmed = append(rearmed, w)
						continue
					}
				}
			}
			deliverable = append(deliverable, w)
			callbacks = append(callbacks, &nodev1.WatchCallback{
				NodeId:  localID,
				Session: w.Session,
				Title:   title,
				Agent:   agent,
				Outcome: w.Outcome,
				Note:    w.Note,
			})
		}
		if len(rearmed) > 0 {
			wm.mu.Lock()
			now := timestamppb.Now()
			for _, w := range rearmed {
				if cur, ok := wm.watches[w.Id]; ok && cur.Status == watchStatusPendingDelivery && cur.Outcome == nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT {
					cur.Status = watchStatusWatching
					cur.Outcome = nodev1.WatchOutcome_WATCH_OUTCOME_UNSPECIFIED
					cur.Note = ""
					cur.UpdateTime = now
					_ = wm.mgr.store.PutWatch(cur.Id, idOf(cur.Session), cur)
				}
			}
			wm.mu.Unlock()
		}
		if len(callbacks) == 0 {
			continue
		}
		batch = deliverable

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		var busy bool
		var err error
		if target.nodeID == "" || target.nodeID == localID {
			busy, err = wm.mgr.DeliverWatchNotice(ctx, target.session, callbacks)
		} else {
			busy, err = wm.mgr.deliverRemoteWatch(ctx, target.nodeID, target.session, callbacks)
		}
		cancel()

		if err == nil && !busy {
			wm.mu.Lock()
			for _, w := range batch {
				delete(wm.watches, w.Id)
				_ = wm.mgr.store.DeleteWatch(w.Id)
			}
			wm.mu.Unlock()
			continue
		}

		permanent := err != nil && (connect.CodeOf(err) == connect.CodeNotFound || connect.CodeOf(err) == connect.CodeInvalidArgument)
		wm.mu.Lock()
		now := time.Now()
		for _, w := range batch {
			cur, ok := wm.watches[w.Id]
			if !ok {
				continue
			}
			if permanent || now.Sub(cur.UpdateTime.AsTime()) > defaultDeliveryWindow {
				cur.Status = watchStatusUndeliverable
				if err != nil {
					cur.LastError = err.Error()
				} else {
					cur.LastError = "目标会话长时间忙碌，超过投递窗口"
				}
				cur.UpdateTime = timestamppb.Now()
				_ = wm.mgr.store.PutWatch(cur.Id, idOf(cur.Session), cur)
			}
		}
		wm.pruneUndeliverableLocked()
		wm.mu.Unlock()
	}
}

func (wm *watchManager) pruneUndeliverableLocked() {
	var dead []*nodev1.SessionWatch
	for _, w := range wm.watches {
		if w.Status == watchStatusUndeliverable {
			dead = append(dead, w)
		}
	}
	if len(dead) <= maxRetainedUndelivered {
		return
	}
	sort.Slice(dead, func(i, j int) bool {
		return dead[i].UpdateTime.AsTime().Before(dead[j].UpdateTime.AsTime())
	})
	for _, w := range dead[:len(dead)-maxRetainedUndelivered] {
		delete(wm.watches, w.Id)
		_ = wm.mgr.store.DeleteWatch(w.Id)
	}
}

func terminalOutcome(sum *nodev1.ReadSessionSummaryResponse) nodev1.WatchOutcome {
	if sum.Session.State == nodev1.SessionState_SESSION_STATE_FAILED {
		return nodev1.WatchOutcome_WATCH_OUTCOME_FAILED
	}
	if len(sum.Turns) > 0 {
		return turnOutcomeToWatch(sum.Turns[len(sum.Turns)-1].Outcome)
	}
	return nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED
}

func turnOutcomeToWatch(o nodev1.TurnOutcome) nodev1.WatchOutcome {
	switch o {
	case nodev1.TurnOutcome_TURN_OUTCOME_FAILED:
		return nodev1.WatchOutcome_WATCH_OUTCOME_FAILED
	case nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED:
		return nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED
	default:
		return nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED
	}
}

// FormatWatchNotice builds the concise prompt sent to a parent session when
// watched child sessions finish or request input.
func FormatWatchNotice(callbacks []*nodev1.WatchCallback) string {
	var b strings.Builder
	b.WriteString("[molchuan watch] Read each watched session's result via \"$MOLCHUAN_CLI\" thread read <ref>, then continue:\n")
	for _, cb := range callbacks {
		ref := cb.Session
		if cb.NodeId != "" {
			ref = cb.NodeId + "/" + cb.Session
		}
		title := cb.Title
		if title == "" {
			title = ref
		}
		fmt.Fprintf(&b, "\n- [%s](molchuan-session://%s): %s", title, ref, watchOutcomeLabel(cb.Outcome))
		if cb.Note != "" {
			fmt.Fprintf(&b, " (%s)", cb.Note)
		}
	}
	return b.String()
}

func watchOutcomeLabel(o nodev1.WatchOutcome) string {
	switch o {
	case nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED:
		return "completed"
	case nodev1.WatchOutcome_WATCH_OUTCOME_FAILED:
		return "failed"
	case nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED:
		return "interrupted"
	case nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT:
		return "needs_input"
	case nodev1.WatchOutcome_WATCH_OUTCOME_TIMED_OUT:
		return "timed_out"
	default:
		return "completed"
	}
}
