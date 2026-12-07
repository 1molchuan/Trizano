package session

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/driver"
)

// Fork branches a session at req.CutoffTurn (0 = latest completed turn).
// When forking at the latest turn on a driver with native branching (Codex
// thread/fork or Claude --fork-session), native branching is used; otherwise
// timeline items up to cutoff are copied and a deterministic handoff context
// is attached as pending_context so the branch resumes seamlessly.
func (m *Manager) Fork(ctx context.Context, req *nodev1.ForkSessionRequest) (*nodev1.Session, error) {
	src, err := m.Get(req.Session)
	if err != nil {
		return nil, err
	}

	var (
		srcData       *nodev1.Session
		srcHandle     string
		clonedItems   []*nodev1.Item
		copyIDs       []string
		actualCutoff  int
		totalTurns    int
		nativeForked  string
		claudeForkSrc bool
		forker        driver.Forker
	)
	if err := src.do(ctx, func() error {
		if src.data.Agent == DiscussionAgentID {
			return connect.NewError(connect.CodeFailedPrecondition, "讨论室不支持分叉")
		}
		if src.data.State == nodev1.SessionState_SESSION_STATE_RUNNING {
			return connect.NewError(connect.CodeFailedPrecondition, "会话正在运行中，请等待本轮结束后再分叉")
		}
		srcData = proto.Clone(src.data).(*nodev1.Session)
		srcHandle = cmp.Or(src.handle, src.forkFrom)
		// The fork copies the stored rows, so what an interrupted turn left
		// streamed in memory goes to the store first.
		src.save()
		turns := ExtractTurns(src.items)
		totalTurns = len(turns)
		cutoff := int(req.CutoffTurn)
		if cutoff <= 0 || cutoff > totalTurns {
			cutoff = totalTurns
		}
		actualCutoff = cutoff

		allowedTurns := make(map[string]bool, cutoff)
		for i := 0; i < cutoff && i < len(turns); i++ {
			allowedTurns[turns[i].TurnID] = true
		}
		for _, it := range src.items {
			if cutoff == totalTurns || it.Turn == "" || allowedTurns[it.Turn] {
				clonedItems = append(clonedItems, proto.Clone(it).(*nodev1.Item))
			}
		}
		if cutoff < totalTurns {
			copyIDs = make([]string, len(clonedItems))
			for i, it := range clonedItems {
				copyIDs[i] = it.Id
			}
		}

		atLatest := cutoff == totalTurns
		if atLatest && src.conn != nil {
			if f, ok := src.conn.(driver.Forker); ok {
				forker = f
			}
		}
		if atLatest && forker == nil && srcData.Agent == "claude" && srcHandle != "" {
			claudeForkSrc = true
		}
		return nil
	}); err != nil {
		return nil, err
	}

	if forker != nil {
		if id, ferr := forker.Fork(ctx); ferr == nil && id != "" {
			nativeForked = id
		} else if ferr != nil {
			slog.Warn("native thread/fork failed, falling back to context fork", "session", src.id, "err", ferr)
		}
	}

	var pendingCtx string
	var forkHandle, forkFrom string
	switch {
	case nativeForked != "":
		forkHandle = nativeForked
	case claudeForkSrc:
		forkFrom = srcHandle
	case actualCutoff > 0:
		cwd := srcData.WorktreePath
		if cwd == "" {
			cwd, _ = m.workspaces.Path(srcData.Workspace)
		}
		ctxText, _, berr := BuildHandoff(HandoffInput{
			SourceNodeID:  m.LocalNodeID(),
			SourceSession: srcData.Name,
			SourceAgent:   srcData.Agent,
			SourceModel:   srcData.Model,
			SourceCwd:     cwd,
			TargetAgent:   srcData.Agent,
			TargetModel:   srcData.Model,
			CutoffTurn:    actualCutoff,
			Items:         clonedItems,
		})
		if berr == nil {
			pendingCtx = ctxText
		}
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		base := strings.TrimSpace(srcData.Title)
		if base == "" {
			base = "会话"
		}
		if actualCutoff > 0 && actualCutoff < totalTurns {
			title = fmt.Sprintf("%s (第 %d 轮分叉)", base, actualCutoff)
		} else {
			title = base + " (分叉)"
		}
	}

	now := timestamppb.Now()
	newID := ids.New()
	newData := &nodev1.Session{
		Name:           "sessions/" + newID,
		Workspace:      srcData.Workspace,
		Agent:          srcData.Agent,
		Model:          srcData.Model,
		Mode:           srcData.Mode,
		Title:          title,
		State:          nodev1.SessionState_SESSION_STATE_IDLE,
		Rev:            uint64(len(clonedItems)),
		CreateTime:     now,
		UpdateTime:     now,
		Options:        maps.Clone(srcData.Options),
		Plan:           srcData.Plan,
		WorktreePath:   srcData.WorktreePath,
		WorktreeBranch: srcData.WorktreeBranch,
		ForkedFrom:     srcData.Name,
		ForkedAtTurn:   int32(actualCutoff),
	}

	if err := m.store.PutSession(newID, newData, forkHandle); err != nil {
		return nil, err
	}
	if pendingCtx != "" {
		if err := m.store.PutPendingContext(newID, pendingCtx); err != nil {
			_ = m.store.DeleteSession(newID)
			return nil, err
		}
	}
	if forkFrom != "" {
		if err := m.store.PutForkFrom(newID, forkFrom); err != nil {
			_ = m.store.DeleteSession(newID)
			return nil, err
		}
	}
	if err := m.store.ShareAttachments(src.id, newID); err != nil {
		_ = m.store.DeleteSession(newID)
		return nil, err
	}
	if err := m.store.CopyItems(src.id, newID, copyIDs); err != nil {
		_ = m.store.DeleteSession(newID)
		return nil, err
	}

	sess := newSession(m, newData, forkHandle, pendingCtx, nil)
	sess.titleLocked = true
	sess.forkFrom = forkFrom
	m.mu.Lock()
	m.sessions[newID] = sess
	m.mu.Unlock()
	go sess.run()

	snap := proto.Clone(newData).(*nodev1.Session)
	m.publish(&nodev1.Event{Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{Session: snap}}})
	return snap, nil
}

// Rewind rolls an idle session back to toTurn (1-based; 0 clears all turns)
// by delegating to the unified EditMessage truncation path without restoring
// files or starting a new turn.
func (s *Session) Rewind(ctx context.Context, toTurn int32) (*nodev1.Session, int32, error) {
	var (
		out          *nodev1.Session
		droppedTurns int32
	)
	err := s.do(ctx, func() error {
		if s.data.Agent == DiscussionAgentID {
			return connect.NewError(connect.CodeFailedPrecondition, "讨论室不支持回滚")
		}
		if s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING {
			return connect.NewError(connect.CodeFailedPrecondition, "会话正在运行中，请先停止后再回滚")
		}
		turns := ExtractTurns(s.items)
		target := int(toTurn)
		if target < 0 || target >= len(turns) {
			return connect.Errorf(connect.CodeInvalidArgument, "无效的回滚目标轮次 %d（当前共 %d 轮）", target, len(turns))
		}
		targetTurnID := turns[target].TurnID
		var itemID string
		for _, it := range s.items {
			if tid, ok := turnOf(it); ok && tid == targetTurnID && it.GetUser() != nil {
				itemID = it.Id
				break
			}
		}
		res, err := s.executeEditLocked(ctx, editSpec{itemID: itemID, clearQueue: true})
		if err != nil {
			return err
		}
		out, droppedTurns = res.Session, res.DroppedTurns
		return nil
	})
	return out, droppedTurns, err
}
