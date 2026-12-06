package session

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

type editSpec struct {
	itemID        string
	text          string
	attachmentIDs []string
	resolved      []driver.Attachment
	restoreFiles  bool
	clearQueue    bool
}

type pendingEdit struct {
	withdrawOnlyThinking bool
	spec                 editSpec
	done                 chan pendingEditResult
}

type pendingEditResult struct {
	resp      *nodev1.EditMessageResponse
	withdrawn *nodev1.UserMessage
	err       error
}

type editTarget struct {
	targetIdx    int      // 0-based chronological turn index
	droppedTurns []string // target turn and every later turn, ascending
	item         *nodev1.Item
	firstDropPos int
}

// findEditTarget verifies that itemID is the first non-callback user message of
// its turn and returns the turns that editing or withdrawing it drops.
func findEditTarget(items []*nodev1.Item, itemID string) (editTarget, error) {
	if itemID == "" {
		return editTarget{}, connect.NewError(connect.CodeInvalidArgument, "消息 ID 不能为空")
	}
	var turns []string
	turnPos := make(map[string]int)
	firstItemPos := make(map[string]int)
	firstUserID := make(map[string]string)
	var found *nodev1.Item
	var foundTurn string
	for i, it := range items {
		tid, ok := turnOf(it)
		if !ok {
			continue
		}
		if _, seen := turnPos[tid]; !seen {
			turnPos[tid] = len(turns)
			turns = append(turns, tid)
			firstItemPos[tid] = i
		}
		if it.GetUser() != nil {
			if _, hasUser := firstUserID[tid]; !hasUser {
				firstUserID[tid] = it.Id
			}
		}
		if it.Id == itemID {
			found = it
			foundTurn = tid
		}
	}
	if found == nil || found.GetUser() == nil || len(found.GetUser().WatchCallbacks) > 0 || firstUserID[foundTurn] != itemID {
		return editTarget{}, connect.NewError(connect.CodeInvalidArgument, "只能编辑或撤回每轮的第一条用户消息")
	}
	idx := turnPos[foundTurn]
	return editTarget{
		targetIdx:    idx,
		droppedTurns: slices.Clone(turns[idx:]),
		item:         found,
		firstDropPos: firstItemPos[foundTurn],
	}, nil
}

func partitionItems(items []*nodev1.Item, target editTarget) (kept, removed []*nodev1.Item, removedIDs []string) {
	drop := make(map[string]bool, len(target.droppedTurns))
	for _, tid := range target.droppedTurns {
		drop[tid] = true
	}
	for i, it := range items {
		var dropped bool
		switch {
		case it.Turn != "":
			dropped = drop[it.Turn]
		case it.GetNotice() != nil:
			dropped = i >= target.firstDropPos
		default:
			dropped = drop[it.Id]
		}
		if dropped {
			removed = append(removed, it)
			removedIDs = append(removedIDs, it.Id)
		} else {
			kept = append(kept, it)
		}
	}
	return kept, removed, removedIDs
}

// PreviewEdit tells what EditMessage would do for the user message item,
// changing nothing.
func (s *Session) PreviewEdit(ctx context.Context, item string) (*nodev1.PreviewEditResponse, error) {
	var (
		target     editTarget
		running    bool
		queued     int32
		truncation nodev1.ConversationTruncation
		truncator  driver.Truncator
		cwd        string
		handle     string
		r          Reviewer
		ws, dir    string
	)
	if err := s.do(ctx, func() error {
		if s.data.Agent == DiscussionAgentID {
			return connect.NewError(connect.CodeFailedPrecondition, "讨论室不支持编辑或撤回消息")
		}
		var err error
		target, err = findEditTarget(s.items, item)
		if err != nil {
			return err
		}
		running = s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING
		queued = int32(len(s.data.QueuedMessages))
		r, ws, dir = s.checkpointTarget()
		if target.targetIdx == 0 {
			truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET
			return nil
		}
		if tr, ok := s.mgr.driver(s.data.Agent).(driver.Truncator); ok {
			truncator = tr
			cwd = s.sessionCwdLocked()
			handle = s.handle
			return nil
		}
		if s.conn != nil {
			if _, ok := s.conn.(driver.Rollbacker); ok {
				truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE
			} else {
				truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD
			}
		} else if s.data.Agent == "codex" && s.handle != "" {
			truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE
		} else {
			truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD
		}
		return nil
	}); err != nil {
		return nil, err
	}

	if truncator != nil {
		if handle == "" {
			truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD
		} else {
			_, ok, err := truncator.ResumePoint(cwd, handle, target.item.Id)
			if err != nil {
				return nil, err
			}
			if ok {
				truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE
			} else {
				truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD
			}
		}
	}

	resp := &nodev1.PreviewEditResponse{
		DroppedTurns:   int32(len(target.droppedTurns)),
		QueuedMessages: queued,
		Running:        running,
		Truncation:     truncation,
	}
	if r != nil {
		rp, err := r.PreviewRestore(ctx, ws, dir, s.id, target.droppedTurns)
		if err != nil {
			return nil, err
		}
		resp.FilesAvailability = rp.Availability
		resp.FilesUnavailableReason = rp.Reason
		resp.Files = rp.Files
	} else {
		resp.FilesAvailability = nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_UNAVAILABLE
		resp.FilesUnavailableReason = "文件检查点未启用"
	}
	return resp, nil
}

// EditMessage drops the turn req.Item starts and every later turn, restores
// the files they changed when req.RestoreFiles, and sends req.Text and
// req.Attachments as a new turn when there are any. A running turn is
// interrupted first and the call returns once the edit is done.
func (s *Session) EditMessage(ctx context.Context, req *nodev1.EditMessageRequest) (*nodev1.EditMessageResponse, error) {
	var resolved []driver.Attachment
	if len(req.Attachments) > 0 {
		var err error
		resolved, err = s.mgr.resolveAttachments(req.Attachments)
		if err != nil {
			return nil, err
		}
	}
	spec := editSpec{
		itemID:        req.Item,
		text:          req.Text,
		attachmentIDs: req.Attachments,
		resolved:      resolved,
		restoreFiles:  req.RestoreFiles,
		clearQueue:    true,
	}

	var (
		resp *nodev1.EditMessageResponse
		pe   *pendingEdit
	)
	err := s.do(ctx, func() error {
		if s.data.Agent == DiscussionAgentID {
			return connect.NewError(connect.CodeFailedPrecondition, "讨论室不支持编辑或撤回消息")
		}
		if _, err := findEditTarget(s.items, spec.itemID); err != nil {
			return err
		}
		if s.pendingEdit != nil {
			return connect.NewError(connect.CodeFailedPrecondition, "已有正在进行的编辑或撤回操作")
		}
		if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			var err error
			resp, err = s.executeEditLocked(ctx, spec)
			return err
		}
		pe = &pendingEdit{spec: spec, done: make(chan pendingEditResult, 1)}
		s.pendingEdit = pe
		s.pendingSteer = nil
		if !s.interrupting {
			s.interrupting = true
			if err := s.conn.Interrupt(); err != nil {
				s.interrupting = false
				s.pendingEdit = nil
				pe = nil
				return err
			}
		}
		return nil
	})
	if err != nil || pe == nil {
		return resp, err
	}
	select {
	case out := <-pe.done:
		return out.resp, out.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Session) planTruncationLocked(target editTarget) (nodev1.ConversationTruncation, string, error) {
	if target.targetIdx == 0 {
		return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET, "", nil
	}
	if tr, ok := s.mgr.driver(s.data.Agent).(driver.Truncator); ok {
		if s.handle == "" {
			return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD, "", nil
		}
		pt, ok, err := tr.ResumePoint(s.sessionCwdLocked(), s.handle, target.item.Id)
		if err != nil {
			return 0, "", err
		}
		if ok {
			return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE, pt, nil
		}
		return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD, "", nil
	}
	if s.conn != nil {
		if _, ok := s.conn.(driver.Rollbacker); ok {
			return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE, "", nil
		}
		return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD, "", nil
	}
	if s.data.Agent == "codex" && s.handle != "" {
		return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE, "", nil
	}
	return nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD, "", nil
}

func (s *Session) executeEditLocked(ctx context.Context, spec editSpec) (*nodev1.EditMessageResponse, error) {
	target, err := findEditTarget(s.items, spec.itemID)
	if err != nil {
		return nil, err
	}
	mode, anchor, err := s.planTruncationLocked(target)
	if err != nil {
		return nil, err
	}
	return s.truncateLocked(ctx, target, mode, anchor, spec)
}

func (s *Session) truncateLocked(ctx context.Context, target editTarget, mode nodev1.ConversationTruncation, anchor string, spec editSpec) (*nodev1.EditMessageResponse, error) {
	r, ws, dir := s.checkpointTarget()
	if spec.restoreFiles {
		if r == nil {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "文件检查点不可用")
		}
		rp, err := r.PreviewRestore(ctx, ws, dir, s.id, target.droppedTurns)
		if err != nil {
			return nil, err
		}
		if rp.Availability != nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE {
			return nil, connect.NewError(connect.CodeFailedPrecondition, cmp.Or(rp.Reason, "文件检查点不可用"))
		}
	}

	kept, removed, removedIDs := partitionItems(s.items, target)

	var rebuildCtx string
	if mode == nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD {
		var err error
		rebuildCtx, _, err = BuildHandoff(HandoffInput{
			SourceNodeID:    s.mgr.LocalNodeID(),
			SourceSession:   s.data.Name,
			SourceAgent:     s.data.Agent,
			SourceModel:     s.data.Model,
			SourceCwd:       s.sessionCwdLocked(),
			TargetAgent:     s.data.Agent,
			TargetModel:     s.data.Model,
			CutoffTurn:      target.targetIdx,
			AllowIncomplete: true,
			Items:           kept,
		})
		if err != nil {
			return nil, err
		}
	}

	switch mode {
	case nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET:
		if s.conn != nil {
			s.closeConn()
		}
		s.handle, s.forkFrom, s.resumeAt = "", "", ""
		if err := s.mgr.store.PutForkFrom(s.id, ""); err != nil {
			return nil, err
		}
		if err := s.mgr.store.PutResumeAt(s.id, ""); err != nil {
			return nil, err
		}
		s.pendingContext = s.data.GetHandoff().GetPreview()
		if err := s.mgr.store.PutPendingContext(s.id, s.pendingContext); err != nil {
			return nil, err
		}
	case nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE:
		if anchor != "" {
			if s.conn != nil {
				s.closeConn()
			}
			s.forkFrom = ""
			s.resumeAt = anchor
			if err := s.mgr.store.PutForkFrom(s.id, ""); err != nil {
				return nil, err
			}
			if err := s.mgr.store.PutResumeAt(s.id, anchor); err != nil {
				return nil, err
			}
		} else {
			started := false
			if s.conn == nil {
				if err := s.startConn(ctx); err != nil {
					return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
				}
				started = true
			}
			rb, ok := s.conn.(driver.Rollbacker)
			if !ok {
				if started {
					s.closeConn()
				}
				return nil, connect.NewError(connect.CodeFailedPrecondition, "当前智能体不支持原生截断")
			}
			if err := rb.Rollback(ctx, len(target.droppedTurns)); err != nil {
				if started {
					s.closeConn()
				}
				return nil, err
			}
			s.closeConn()
			s.forkFrom, s.resumeAt = "", ""
			if err := s.mgr.store.PutForkFrom(s.id, ""); err != nil {
				return nil, err
			}
			if err := s.mgr.store.PutResumeAt(s.id, ""); err != nil {
				return nil, err
			}
		}
	case nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD:
		if s.conn != nil {
			s.closeConn()
		}
		s.handle, s.forkFrom, s.resumeAt = "", "", ""
		s.pendingContext = rebuildCtx
		if err := s.mgr.store.PutForkFrom(s.id, ""); err != nil {
			return nil, err
		}
		if err := s.mgr.store.PutResumeAt(s.id, ""); err != nil {
			return nil, err
		}
		if err := s.mgr.store.PutPendingContext(s.id, rebuildCtx); err != nil {
			return nil, err
		}
	}

	if spec.restoreFiles {
		if err := r.RestoreTurns(ctx, ws, dir, s.id, target.droppedTurns); err != nil {
			return nil, err
		}
	}
	if r != nil {
		if err := r.DropCheckpoints(s.id, target.droppedTurns); err != nil {
			return nil, err
		}
	}
	if err := s.mgr.store.DeleteItems(s.id, removedIDs); err != nil {
		return nil, err
	}

	s.items = kept
	s.index = make(map[string]int, len(kept))
	for i, it := range kept {
		s.index[it.Id] = i
	}
	s.unsaved = nil

	if s.mgr.watches != nil {
		for _, it := range removed {
			if sub := it.GetTool().GetSubagent(); sub != nil && sub.Session != "" {
				if _, err := s.mgr.watches.Unwatch(&nodev1.UnwatchSessionRequest{
					Session:       sub.Session,
					NotifySession: s.data.Name,
				}); err != nil {
					slog.Error("unwatch dropped delegation", "session", s.id, "child", sub.Session, "err", err)
				}
			}
		}
	}

	s.pinnedState = resetPinnedState(kept, mode)
	if err := s.mgr.store.PutPinnedState(s.id, encodePinnedState(s.pinnedState)); err != nil {
		return nil, err
	}

	s.pendingSteer = nil
	if spec.clearQueue {
		s.data.QueuedMessages = nil
	}
	if s.data.Context != nil {
		s.data.Context.UsedTokens = 0
		s.data.Context.Categories = nil
	}
	if target.targetIdx == 0 && !s.titleLocked {
		s.titleGenSeq++
		s.data.TitleGenerating = false
		s.titleAutoRan = false
		s.titleNeedsRefine = false
		s.data.Title = "新会话"
	}
	s.data.Error = ""
	s.data.State = nodev1.SessionState_SESSION_STATE_IDLE
	s.data.TurnStartTime = nil
	s.data.Attention = s.pendingPrompt()
	s.data.LastTurnOutcome = lastOutcome(kept)

	s.data.Rev++
	s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{
		Session: s.data.Name,
		Rev:     s.data.Rev,
		Remove:  removedIDs,
	}}})
	s.changed()

	var turnSeq int64
	if spec.text != "" || len(spec.resolved) > 0 {
		if len(spec.attachmentIDs) > 0 {
			if err := s.mgr.store.PutAttachments(s.id, spec.attachmentIDs); err != nil {
				return nil, err
			}
		}
		if err := s.beginTurnLocked(ctx, spec.text, spec.resolved, nil, false); err != nil {
			return nil, err
		}
		turnSeq = s.data.TurnSeq
	}
	return &nodev1.EditMessageResponse{
		Session:      proto.Clone(s.data).(*nodev1.Session),
		DroppedTurns: int32(len(target.droppedTurns)),
		TurnSeq:      turnSeq,
	}, nil
}

func (s *Session) tryWithdrawOnlyThinkingLocked(turnID string) (*nodev1.UserMessage, error) {
	userItem := onlyThinkingUserItem(s.items, turnID)
	if userItem == nil {
		return nil, nil
	}
	target, err := findEditTarget(s.items, userItem.Id)
	if err != nil {
		return nil, nil
	}
	mode, anchor, err := s.planTruncationLocked(target)
	if err != nil {
		return nil, err
	}
	if mode != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET &&
		mode != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE {
		return nil, nil
	}
	withdrawn := proto.Clone(userItem.GetUser()).(*nodev1.UserMessage)
	if _, err := s.truncateLocked(context.Background(), target, mode, anchor, editSpec{
		itemID:     userItem.Id,
		clearQueue: false,
	}); err != nil {
		return nil, err
	}
	return withdrawn, nil
}

func onlyThinkingUserItem(items []*nodev1.Item, turnID string) *nodev1.Item {
	var user *nodev1.Item
	for _, it := range items {
		if it.Turn != turnID {
			continue
		}
		if it.ParentToolId != "" {
			return nil
		}
		switch b := it.Body.(type) {
		case *nodev1.Item_User:
			if user != nil || len(b.User.WatchCallbacks) > 0 {
				return nil
			}
			user = it
		case *nodev1.Item_Reasoning, *nodev1.Item_Notice, *nodev1.Item_TurnEnd:
		case *nodev1.Item_Text:
			if strings.TrimSpace(b.Text.Text) != "" {
				return nil
			}
		default:
			return nil
		}
	}
	return user
}

// resetPinnedState rolls pinnedState back to what the agent still knows after
// truncation, forcing the next turn to re-sync attached or detached pins.
func resetPinnedState(kept []*nodev1.Item, mode nodev1.ConversationTruncation) sessionPinState {
	if mode != nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE {
		return sessionPinState{}
	}
	for i := len(kept) - 1; i >= 0; i-- {
		u := kept[i].GetUser()
		if u == nil || len(u.Pinned) == 0 {
			continue
		}
		var attached []sessionPinEntry
		for _, p := range u.Pinned {
			if p.Attached {
				attached = append(attached, sessionPinEntry{Name: p.Name, Title: p.Title})
			}
		}
		if len(attached) == 0 {
			return sessionPinState{}
		}
		return sessionPinState{Hash: "-", Items: attached}
	}
	return sessionPinState{}
}

func lastOutcome(items []*nodev1.Item) nodev1.TurnOutcome {
	for i := len(items) - 1; i >= 0; i-- {
		if end := items[i].GetTurnEnd(); end != nil {
			return end.Outcome
		}
	}
	return nodev1.TurnOutcome_TURN_OUTCOME_UNSPECIFIED
}
