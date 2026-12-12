package node

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/orch"
	"github.com/1molchuan/trizano/server/node/session"
)

const maxOrchBodyBytes = 2 << 20

// orchHandler serves POST /internal/orch/{method} on the node's orch unix
// socket (<root>/orch/s.sock) for agent subprocesses running `trizano-h3
// delegate|thread ...`. Every request is authenticated with a session-bound
// HMAC token.
type orchHandler struct{ n *Node }

func (h orchHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOrchError(w, connect.NewError(connect.CodeInvalidArgument, "method not allowed"))
		return
	}
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		writeOrchError(w, connect.NewError(connect.CodeUnauthenticated, "缺少会话编排令牌"))
		return
	}
	claims, ok := h.n.sessions.VerifyToken(tok)
	if !ok {
		writeOrchError(w, connect.NewError(connect.CodeUnauthenticated, "无效的会话编排令牌"))
		return
	}

	method := r.PathValue("method")
	body := http.MaxBytesReader(w, r.Body, maxOrchBodyBytes)
	defer body.Close()

	resp, err := h.dispatch(r.Context(), claims, method, body)
	if err != nil {
		writeOrchError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func isOrchMutationMethod(method string) bool {
	switch method {
	case orch.MethodDelegateStart,
		orch.MethodDiscussStart,
		orch.MethodDiscussPost,
		orch.MethodDiscussStop,
		orch.MethodThreadSend,
		orch.MethodThreadAnswer,
		orch.MethodThreadCancel,
		orch.MethodThreadArchive,
		orch.MethodThreadWatch:
		return true
	default:
		return false
	}
}

func (h orchHandler) forbidOrchMutation(ctx context.Context, callerSession string) error {
	callerSess, err := h.n.sessions.Get(callerSession)
	if err != nil {
		return err
	}
	caller, err := callerSess.Snapshot(ctx)
	if err != nil {
		return err
	}
	if caller.ReadOnly {
		return connect.NewError(connect.CodePermissionDenied, "讨论室参与者或只读会话不能委派、监听或控制其他会话，请在当前轮次直接完成分析")
	}
	if p := caller.GetParent(); p != nil && p.Session != "" && (p.NodeId == "" || p.NodeId == h.n.sessions.LocalNodeID()) {
		if parentSess, err := h.n.sessions.Get(p.Session); err == nil {
			if parentSnap, err := parentSess.Snapshot(ctx); err == nil && parentSnap.Agent == session.DiscussionAgentID {
				return connect.NewError(connect.CodePermissionDenied, "讨论室参与者或只读会话不能委派、监听或控制其他会话，请在当前轮次直接完成分析")
			}
		}
	}
	return nil
}

func (h orchHandler) dispatch(ctx context.Context, claims session.CallerClaims, method string, body interface{ Read([]byte) (int, error) }) (any, error) {
	if isOrchMutationMethod(method) {
		if err := h.forbidOrchMutation(ctx, claims.Session); err != nil {
			return nil, err
		}
	}
	localID := h.n.sessions.LocalNodeID()
	isRemote := func(target string) bool {
		return target != "" && target != localID
	}

	switch method {
	case orch.MethodNodesList:
		var res orch.NodesListResponse
		if err := h.n.bridge.Call(ctx, method, struct{}{}, &res); err == nil {
			res.LocalNodeID = localID
			return res, nil
		}
		// Fallback when node runs standalone without a hub bridge.
		return orch.NodesListResponse{
			LocalNodeID: localID,
			Nodes:       []orch.NodeSummary{h.localNodeSummary(localID)},
		}, nil

	case orch.MethodDelegateStart:
		var req orch.DelegateStartRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if strings.TrimSpace(req.Agent) == "" || strings.TrimSpace(req.Task) == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "agent 和 task 不能为空")
		}
		parentSess, err := h.n.sessions.Get(claims.Session)
		if err != nil {
			return nil, err
		}
		parent, err := parentSess.Snapshot(ctx)
		if err != nil {
			return nil, err
		}

		if isRemote(req.TargetNode) {
			if claims.HopCount >= orch.MaxCrossNodeHops {
				return nil, connect.NewError(connect.CodePermissionDenied, "跨节点委派最多允许 1 跳，禁止远程子会话继续跨机委派")
			}
			req.CallerNodeID = localID
			req.CallerSession = claims.Session
			req.CallerHop = claims.HopCount
			req.ParentAgent = parent.Agent
			req.ParentMode = parent.Mode
			var res orch.DelegateStartResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			if err := parentSess.RecordDelegation(ctx, res.NodeID, res.Session, res.Title, res.Agent, res.Model, req.Task); err != nil {
				return nil, err
			}
			return res, nil
		}

		ws := req.TargetWorkspace
		if ws == "" {
			ws = parent.Workspace
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = firstLineOf(req.Task)
		}
		// When --watch is set, create the session idle first, send the task to
		// obtain its turn_seq (propagating send errors), then arm the watch on
		// that turn_seq so fast turns still deliver via state reconciliation.
		initialText := req.Task
		if req.Watch {
			initialText = ""
		}
		created, err := h.n.sessions.Create(ctx, &nodev1.CreateSessionRequest{
			Workspace: ws,
			Agent:     req.Agent,
			Model:     req.Model,
			Mode:      req.Mode,
			Options:   req.Options,
			Title:     title,
			Text:      initialText,
			Parent: &nodev1.SessionParent{
				NodeId:   localID,
				Session:  claims.Session,
				HopCount: int32(claims.HopCount),
			},
			WorktreeBranch: req.WorktreeBranch,
			WorktreeBase:   req.WorktreeBase,
		})
		if err != nil {
			return nil, err
		}
		out := orch.DelegateStartResponse{
			NodeID:         localID,
			Session:        created.Name,
			Title:          created.Title,
			Agent:          created.Agent,
			Model:          created.Model,
			Mode:           created.Mode,
			Options:        created.Options,
			Workspace:      created.Workspace,
			WorktreePath:   created.WorktreePath,
			WorktreeBranch: created.WorktreeBranch,
		}
		if req.Watch {
			s, err := h.n.sessions.Get(created.Name)
			if err != nil {
				return nil, err
			}
			turnSeq, err := s.SendOrchestration(ctx, req.Task, nil, nodev1.SendMode_SEND_MODE_UNSPECIFIED)
			if err != nil {
				return nil, err
			}
			wres, werr := h.n.sessions.Watch(ctx, &nodev1.WatchSessionRequest{
				Session:       created.Name,
				NotifyNodeId:  localID,
				NotifySession: claims.Session,
				Note:          req.Note,
				ArmedTurn:     turnSeq,
			})
			if werr != nil {
				return nil, werr
			}
			out.WatchID = wres.WatchId
			out.WatchState = orch.WatchStateString(wres.State)
		}
		if err := parentSess.RecordDelegation(ctx, out.NodeID, out.Session, out.Title, out.Agent, out.Model, req.Task); err != nil {
			return nil, err
		}
		return out, nil

	case orch.MethodThreadList:
		var req orch.ThreadListRequest
		_ = json.NewDecoder(body).Decode(&req)
		if isRemote(req.TargetNode) {
			var res orch.ThreadListResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		list := h.n.sessions.List()
		out := orch.ThreadListResponse{}
		for _, s := range list {
			if s.ArchiveTime != nil {
				continue
			}
			if req.ParentSession != "" && s.GetParent().GetSession() != req.ParentSession {
				continue
			}
			out.Threads = append(out.Threads, orch.ThreadListItem{
				NodeID:         localID,
				Session:        s.Name,
				Title:          s.Title,
				Agent:          s.Agent,
				Workspace:      s.Workspace,
				State:          orch.SessionStateString(s.State),
				Attention:      s.Attention,
				ParentNodeID:   s.GetParent().GetNodeId(),
				ParentSession:  s.GetParent().GetSession(),
				WorktreeBranch: s.WorktreeBranch,
			})
		}
		return out, nil

	case orch.MethodThreadRead:
		var req orch.ThreadReadRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if isRemote(req.TargetNode) {
			var res orch.ThreadReadResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		sum, err := h.n.sessions.ReadSummary(ctx, &nodev1.ReadSessionSummaryRequest{
			Session:         req.Session,
			IncludeMessages: req.IncludeMessages,
			FromTurn:        req.FromTurn,
			ToTurn:          req.ToTurn,
		})
		if err != nil {
			return nil, err
		}
		return orch.ConvertSummary(localID, sum), nil

	case orch.MethodThreadSend:
		var req orch.ThreadSendRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if isRemote(req.TargetNode) {
			req.CallerNodeID = localID
			req.CallerSession = claims.Session
			var res orch.ThreadSendResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		s, err := h.n.sessions.Get(req.Session)
		if err != nil {
			return nil, err
		}
		if req.Interrupt {
			_, _ = s.Interrupt(ctx, false)
			if err := waitSessionIdle(ctx, s, 30*time.Second); err != nil {
				return nil, err
			}
		}
		mode := nodev1.SendMode_SEND_MODE_UNSPECIFIED
		if req.Steer {
			mode = nodev1.SendMode_SEND_MODE_STEER
		}
		turnSeq, err := s.SendOrchestration(ctx, req.Text, nil, mode)
		if err != nil {
			return nil, err
		}
		out := orch.ThreadSendResponse{NodeID: localID, Session: req.Session}
		if req.Watch {
			wres, werr := h.n.sessions.Watch(ctx, &nodev1.WatchSessionRequest{
				Session:       req.Session,
				NotifyNodeId:  localID,
				NotifySession: claims.Session,
				Note:          req.Note,
				ArmedTurn:     turnSeq,
			})
			if werr != nil {
				return nil, werr
			}
			out.WatchID = wres.WatchId
			out.WatchState = orch.WatchStateString(wres.State)
		}
		return out, nil

	case orch.MethodThreadAnswer:
		var req orch.ThreadAnswerRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if isRemote(req.TargetNode) {
			var res orch.ThreadAnswerResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		s, err := h.n.sessions.Get(req.Session)
		if err != nil {
			return nil, err
		}
		var answers []*nodev1.QuestionAnswer
		for _, a := range req.Answers {
			answers = append(answers, &nodev1.QuestionAnswer{Answer: a})
		}
		if err := s.Answer(ctx, req.ItemID, req.Option, req.Text, answers); err != nil {
			return nil, err
		}
		return orch.ThreadAnswerResponse{OK: true}, nil

	case orch.MethodThreadCancel:
		var req orch.ThreadCancelRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if isRemote(req.TargetNode) {
			var res orch.ThreadCancelResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		s, err := h.n.sessions.Get(req.Session)
		if err != nil {
			return nil, err
		}
		if _, err := s.Interrupt(ctx, false); err != nil {
			return nil, err
		}
		return orch.ThreadCancelResponse{OK: true}, nil

	case orch.MethodThreadArchive:
		var req orch.ThreadArchiveRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if strings.TrimSpace(req.Session) == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "session 不能为空")
		}
		if isRemote(req.TargetNode) {
			req.CallerNodeID = localID
			req.CallerSession = claims.Session
			var res orch.ThreadArchiveResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		s, err := h.n.sessions.Get(req.Session)
		if err != nil {
			return nil, err
		}
		snap, err := s.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		p := snap.GetParent()
		if p == nil || p.Session != claims.Session || (p.NodeId != "" && p.NodeId != localID) {
			return nil, connect.NewError(connect.CodePermissionDenied, "只能归档当前会话派生的子会话")
		}
		if snap.State == nodev1.SessionState_SESSION_STATE_RUNNING {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "子会话仍在运行，请先等待完成或使用 thread cancel 停止后再归档")
		}
		if _, err := h.n.sessions.Unwatch(&nodev1.UnwatchSessionRequest{
			Session:       req.Session,
			NotifyNodeId:  localID,
			NotifySession: claims.Session,
		}); err != nil {
			return nil, err
		}
		if snap.ArchiveTime == nil {
			archived := true
			if _, err := s.Update(ctx, &nodev1.UpdateSessionRequest{
				Name:     req.Session,
				Archived: &archived,
			}); err != nil {
				return nil, err
			}
		}
		return orch.ThreadArchiveResponse{NodeID: localID, Session: req.Session, Archived: true}, nil

	case orch.MethodThreadWatch:
		var req orch.ThreadWatchRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if isRemote(req.TargetNode) {
			req.CallerNodeID = localID
			req.CallerSession = claims.Session
			var res orch.ThreadWatchResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		wres, err := h.n.sessions.Watch(ctx, &nodev1.WatchSessionRequest{
			Session:       req.Session,
			NotifyNodeId:  localID,
			NotifySession: claims.Session,
			Note:          req.Note,
		})
		if err != nil {
			return nil, err
		}
		return orch.ThreadWatchResponse{
			WatchID:          wres.WatchId,
			State:            orch.WatchStateString(wres.State),
			Outcome:          orch.WatchOutcomeString(wres.Outcome),
			PendingQuestions: orch.ConvertPendingQuestions(wres.PendingQuestions),
		}, nil

	case orch.MethodThreadUnwatch:
		var req orch.ThreadUnwatchRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if isRemote(req.TargetNode) {
			req.CallerNodeID = localID
			req.CallerSession = claims.Session
			var res orch.ThreadUnwatchResponse
			if err := h.n.bridge.Call(ctx, method, req, &res); err != nil {
				return nil, err
			}
			return res, nil
		}
		ures, err := h.n.sessions.Unwatch(&nodev1.UnwatchSessionRequest{
			WatchId:       req.WatchID,
			Session:       req.Session,
			NotifyNodeId:  localID,
			NotifySession: claims.Session,
		})
		if err != nil {
			return nil, err
		}
		return orch.ThreadUnwatchResponse{Removed: ures.Removed}, nil

	case orch.MethodThreadWatches:
		out := orch.ThreadWatchesResponse{}
		seen := make(map[string]bool)
		var remote orch.ThreadWatchesResponse
		if err := h.n.bridge.Call(ctx, method, orch.ThreadWatchesRequest{
			CallerNodeID:  localID,
			CallerSession: claims.Session,
		}, &remote); err == nil {
			for _, w := range remote.Watches {
				if !seen[w.ID] {
					seen[w.ID] = true
					out.Watches = append(out.Watches, w)
				}
			}
		}
		for _, w := range h.n.sessions.ListWatches(claims.Session) {
			if seen[w.Id] {
				continue
			}
			seen[w.Id] = true
			out.Watches = append(out.Watches, orch.ConvertWatchRecord(localID, w))
		}
		return out, nil

	case orch.MethodDiscussStart:
		var req orch.DiscussStartRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if strings.TrimSpace(req.Topic) == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "topic 不能为空")
		}
		parentSess, err := h.n.sessions.Get(claims.Session)
		if err != nil {
			return nil, err
		}
		parentSnap, err := parentSess.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		ws := req.TargetWorkspace
		if ws == "" {
			ws = parentSnap.Workspace
		}
		cfg := &nodev1.DiscussionConfig{
			Preset:             req.Preset,
			MaxRounds:          req.MaxRounds,
			MaxWallSeconds:     req.MaxWallSeconds,
			MaxCostUsd:         req.MaxCostUSD,
			ChairParticipantId: req.ChairParticipantID,
		}
		for _, p := range req.Participants {
			cfg.Participants = append(cfg.Participants, &nodev1.DiscussionParticipant{
				Id:                p.ID,
				Name:              p.Name,
				Agent:             p.Agent,
				Model:             p.Model,
				Mode:              p.Mode,
				Options:           p.Options,
				Role:              p.Role,
				CustomInstruction: p.CustomInstruction,
			})
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = firstLineOf(req.Topic)
		}
		created, err := h.n.sessions.Create(ctx, &nodev1.CreateSessionRequest{
			Workspace:  ws,
			Agent:      session.DiscussionAgentID,
			Title:      title,
			Discussion: cfg,
			Parent: &nodev1.SessionParent{
				NodeId:   localID,
				Session:  claims.Session,
				HopCount: int32(claims.HopCount),
			},
		})
		if err != nil {
			return nil, err
		}
		roomSess, err := h.n.sessions.Get(created.Name)
		if err != nil {
			return nil, err
		}
		turnSeq, err := roomSess.SendOrchestration(ctx, req.Topic, nil, nodev1.SendMode_SEND_MODE_UNSPECIFIED)
		if err != nil {
			return nil, err
		}
		out := orch.DiscussStartResponse{
			NodeID:       localID,
			Session:      created.Name,
			Title:        created.Title,
			Preset:       created.GetDiscussion().GetPreset(),
			Workspace:    created.Workspace,
			Participants: convertDiscussionParticipants(created.GetDiscussion().GetParticipants()),
		}
		if req.Watch {
			wres, werr := h.n.sessions.Watch(ctx, &nodev1.WatchSessionRequest{
				Session:       created.Name,
				NotifyNodeId:  localID,
				NotifySession: claims.Session,
				Note:          req.Note,
				ArmedTurn:     turnSeq,
			})
			if werr != nil {
				return nil, werr
			}
			out.WatchID = wres.WatchId
			out.WatchState = orch.WatchStateString(wres.State)
		}
		return out, nil

	case orch.MethodDiscussPost:
		var req orch.DiscussPostRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		s, err := h.n.sessions.Get(req.Session)
		if err != nil {
			return nil, err
		}
		snap, err := s.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		if snap.Agent != session.DiscussionAgentID {
			return nil, connect.NewError(connect.CodeInvalidArgument, "目标会话不是讨论室")
		}
		text := req.Text
		mode := nodev1.SendMode_SEND_MODE_UNSPECIFIED
		if req.Summarize {
			text = "/summarize"
			if snap.State == nodev1.SessionState_SESSION_STATE_RUNNING {
				mode = nodev1.SendMode_SEND_MODE_STEER
			}
		} else if req.Steer {
			mode = nodev1.SendMode_SEND_MODE_STEER
		}
		turnSeq, err := s.SendOrchestration(ctx, text, nil, mode)
		if err != nil {
			return nil, err
		}
		out := orch.DiscussPostResponse{NodeID: localID, Session: req.Session}
		if req.Watch {
			wres, werr := h.n.sessions.Watch(ctx, &nodev1.WatchSessionRequest{
				Session:       req.Session,
				NotifyNodeId:  localID,
				NotifySession: claims.Session,
				Note:          req.Note,
				ArmedTurn:     turnSeq,
			})
			if werr != nil {
				return nil, werr
			}
			out.WatchID = wres.WatchId
			out.WatchState = orch.WatchStateString(wres.State)
		}
		return out, nil

	case orch.MethodDiscussRead:
		var req orch.DiscussReadRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		s, err := h.n.sessions.Get(req.Session)
		if err != nil {
			return nil, err
		}
		view, err := s.GetView(ctx, 0, true)
		if err != nil {
			return nil, err
		}
		if view.Session.Agent != session.DiscussionAgentID {
			return nil, connect.NewError(connect.CodeInvalidArgument, "目标会话不是讨论室")
		}
		sum, err := s.Summary(ctx, &nodev1.ReadSessionSummaryRequest{Session: req.Session})
		if err != nil {
			return nil, err
		}
		out := orch.DiscussReadResponse{
			NodeID:           localID,
			Session:          view.Session.Name,
			Title:            view.Session.Title,
			Preset:           view.Session.GetDiscussion().GetPreset(),
			State:            orch.SessionStateString(view.Session.State),
			Error:            view.Session.Error,
			Participants:     convertDiscussionParticipants(view.Session.GetDiscussion().GetParticipants()),
			PendingQuestions: orch.ConvertPendingQuestions(sum.PendingQuestions),
		}
		for _, it := range view.Items {
			e := it.GetDiscussion()
			if e == nil {
				continue
			}
			out.Entries = append(out.Entries, orch.DiscussEntryItem{
				ParticipantID:   e.ParticipantId,
				ParticipantName: e.ParticipantName,
				Agent:           e.Agent,
				Model:           e.Model,
				Role:            e.Role,
				Session:         e.Session,
				Round:           e.Round,
				Kind:            orch.DiscussionEntryKindString(e.Kind),
				Text:            e.Text,
				Stance:          e.Stance,
				Confidence:      e.Confidence,
				Status:          orch.DiscussionVoteStatusString(e.Status),
				DurationMs:      e.DurationMs,
			})
			if e.Kind == nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS {
				out.Synthesis = e.Text
			}
		}
		return out, nil

	case orch.MethodDiscussStop:
		var req orch.DiscussStopRequest
		if err := json.NewDecoder(body).Decode(&req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		s, err := h.n.sessions.Get(req.Session)
		if err != nil {
			return nil, err
		}
		snap, err := s.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		if snap.Agent != session.DiscussionAgentID {
			return nil, connect.NewError(connect.CodeInvalidArgument, "目标会话不是讨论室")
		}
		if _, err := s.Interrupt(ctx, false); err != nil {
			return nil, err
		}
		return orch.DiscussStopResponse{OK: true}, nil

	default:
		return nil, connect.Errorf(connect.CodeNotFound, "unknown orchestration method %q", method)
	}
}

func convertDiscussionParticipants(list []*nodev1.DiscussionParticipant) []orch.DiscussParticipantSpec {
	out := make([]orch.DiscussParticipantSpec, 0, len(list))
	for _, p := range list {
		out = append(out, orch.DiscussParticipantSpec{
			ID:                p.Id,
			Name:              p.Name,
			Agent:             p.Agent,
			Model:             p.Model,
			Mode:              p.Mode,
			Options:           p.Options,
			Role:              p.Role,
			CustomInstruction: p.CustomInstruction,
			Session:           p.Session,
		})
	}
	return out
}

func (h orchHandler) localNodeSummary(localID string) orch.NodeSummary {
	sum := orch.NodeSummary{ID: localID, Title: h.n.info.Hostname, Online: true}
	for _, ws := range h.n.workspaces.list() {
		sum.Workspaces = append(sum.Workspaces, orch.WorkspaceSummary{Name: ws.Name, Title: ws.Title, Path: ws.Path})
	}
	for _, a := range h.n.sessions.RefreshAgents(context.Background(), false) {
		if a.UnavailableReason == "" {
			defModel, defMode, defOptions := h.n.sessions.DelegationDefault(a.Id)
			model := session.ResolveDelegationModel(a, "", defModel)
			mode := session.ResolveDelegationMode(a, "", defMode, "", "")
			defaults := session.ResolveDelegationOptions(a, model, nil, defOptions)
			sum.Agents = append(sum.Agents, orch.SummarizeAgent(a, model, mode, session.OptionsOf(a, model), defaults))
		}
	}
	return sum
}

func firstLineOf(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if r := []rune(line); len(r) > 48 {
		return string(r[:48]) + "…"
	}
	return line
}

func waitSessionIdle(ctx context.Context, s *session.Session, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		snap, err := s.Snapshot(ctx)
		if err != nil {
			return err
		}
		if snap.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			return nil
		}
		if time.Now().After(deadline) {
			return connect.NewError(connect.CodeDeadlineExceeded, "等待子会话中断超时")
		}
		select {
		case <-time.After(50 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func writeOrchError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal"
	switch connect.CodeOf(err) {
	case connect.CodeInvalidArgument:
		status, code = http.StatusBadRequest, "invalid_argument"
	case connect.CodeUnauthenticated:
		status, code = http.StatusUnauthorized, "unauthenticated"
	case connect.CodePermissionDenied:
		status, code = http.StatusForbidden, "permission_denied"
	case connect.CodeNotFound:
		status, code = http.StatusNotFound, "not_found"
	case connect.CodeAlreadyExists:
		status, code = http.StatusConflict, "already_exists"
	case connect.CodeFailedPrecondition:
		status, code = http.StatusPreconditionFailed, "failed_precondition"
	case connect.CodeUnavailable:
		status, code = http.StatusServiceUnavailable, "unavailable"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"code": code, "message": err.Error()})
}
