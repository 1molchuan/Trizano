package hub

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/internal/orch"
	"github.com/1molchuan/trizano/server/node/session"
)

type orchService struct{ h *Hub }

// HandoffSession packages context deterministically on source_node and creates
// a new session seeded with that context on target_node (same or remote).
func (s orchService) HandoffSession(ctx context.Context, req *hubv1.HandoffSessionRequest) (*hubv1.HandoffSessionResponse, error) {
	sourceNode := strings.TrimSpace(req.SourceNode)
	if sourceNode == "" || req.SourceSession == "" || req.TargetAgent == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "source_node、source_session 和 target_agent 不能为空")
	}
	targetNode := strings.TrimSpace(req.TargetNode)
	if targetNode == "" {
		targetNode = sourceNode
	}

	srcClient, err := s.h.nodes.Client(sourceNode)
	if err != nil {
		return nil, err
	}
	srcSessions := nodev1connect.NewSessionServiceClient(srcClient)
	built, err := srcSessions.BuildHandoffContext(ctx, &nodev1.BuildHandoffContextRequest{
		Session:      req.SourceSession,
		CutoffTurn:   req.CutoffTurn,
		SourceNodeId: sourceNode,
		TargetAgent:  req.TargetAgent,
		TargetModel:  req.TargetModel,
	})
	if err != nil {
		return nil, err
	}
	// The summary and not the view: a long session's timeline is more than
	// a client reads in one message.
	source, err := srcSessions.ReadSessionSummary(ctx, &nodev1.ReadSessionSummaryRequest{Session: req.SourceSession})
	if err != nil {
		return nil, err
	}

	dstClient, err := s.h.nodes.Client(targetNode)
	if err != nil {
		return nil, err
	}
	targetWS := strings.TrimSpace(req.TargetWorkspace)
	if targetWS == "" {
		if targetNode == sourceNode {
			targetWS = built.SourceWorkspace
		} else {
			wsList, err := nodev1connect.NewWorkspaceServiceClient(dstClient).ListWorkspaces(ctx, &nodev1.ListWorkspacesRequest{})
			if err != nil {
				return nil, err
			}
			if len(wsList.Workspaces) == 1 {
				targetWS = wsList.Workspaces[0].Name
			} else {
				return nil, connect.NewError(connect.CodeInvalidArgument, "跨节点交接时请指定目标工作区")
			}
		}
	}

	title := source.Session.Title
	if title == "" {
		title = "交接会话"
	}
	created, err := nodev1connect.NewSessionServiceClient(dstClient).CreateSession(ctx, &nodev1.CreateSessionRequest{
		Workspace:      targetWS,
		Agent:          req.TargetAgent,
		Model:          req.TargetModel,
		Mode:           req.TargetMode,
		Options:        req.TargetOptions,
		Title:          title,
		Handoff:        built.Handoff,
		PendingContext: built.ContextText,
	})
	if err != nil {
		return nil, err
	}
	return &hubv1.HandoffSessionResponse{
		TargetNode: targetNode,
		Session:    created.Session,
	}, nil
}

func orchestrationSend(ctx context.Context) context.Context {
	ctx, call := connect.NewClientContext(ctx)
	call.RequestHeader().Set(orch.SendHeader, "1")
	return ctx
}

// bridgeNodeClient looks up targetNode for a cross-node control bridge call.
// Missing nodes are reported as Unavailable rather than NotFound so callers
// such as watch delivery retry while a node is temporarily absent.
func (h *Hub) bridgeNodeClient(targetNode string) (*connect.Client, error) {
	c, err := h.nodes.Client(targetNode)
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, connect.Errorf(connect.CodeUnavailable, "节点 %q 暂时不可用", targetNode)
	}
	return c, err
}

// handleBridgeCall routes cross-node orchestration calls initiated by sessions
// running on any connected node.
func (h *Hub) handleBridgeCall(ctx context.Context, fromNodeID, method string, payload []byte) ([]byte, error) {
	switch method {
	case orch.MethodNodesList:
		all := h.nodes.List()
		out := orch.NodesListResponse{LocalNodeID: fromNodeID, Nodes: make([]orch.NodeSummary, len(all))}
		var (
			wg       sync.WaitGroup
			errMu    sync.Mutex
			firstErr error
		)
		for i, n := range all {
			id := strings.TrimPrefix(n.Name, "nodes/")
			out.Nodes[i] = orch.NodeSummary{
				ID:     id,
				Title:  n.Title,
				Online: n.State == hubv1.NodeState_NODE_STATE_ONLINE,
			}
			if !out.Nodes[i].Online {
				continue
			}
			wg.Add(1)
			go func(idx int, nodeID string) {
				defer wg.Done()
				c, err := h.nodes.Client(nodeID)
				if err != nil {
					return
				}
				if wsRes, err := nodev1connect.NewWorkspaceServiceClient(c).ListWorkspaces(ctx, &nodev1.ListWorkspacesRequest{}); err == nil {
					for _, w := range wsRes.Workspaces {
						out.Nodes[idx].Workspaces = append(out.Nodes[idx].Workspaces, orch.WorkspaceSummary{
							Name: w.Name, Title: w.Title, Path: w.Path,
						})
					}
				}
				setRes, err := nodev1connect.NewSystemServiceClient(c).GetSettings(ctx, &nodev1.GetSettingsRequest{})
				if err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					return
				}
				if agRes, err := nodev1connect.NewAgentServiceClient(c).ListAgents(ctx, &nodev1.ListAgentsRequest{}); err == nil {
					for _, a := range agRes.Agents {
						if a.UnavailableReason == "" {
							as := setRes.GetSettings().GetAgents()[a.Id]
							model := session.ResolveDelegationModel(a, "", as.GetDelegationModel())
							mode := session.ResolveDelegationMode(a, "", as.GetDelegationMode(), "", "")
							defaults := session.ResolveDelegationOptions(a, model, nil, as.GetDelegationOptions())
							out.Nodes[idx].Agents = append(out.Nodes[idx].Agents, orch.SummarizeAgent(a, model, mode, session.OptionsOf(a, model), defaults))
						}
					}
				}
			}(i, id)
		}
		wg.Wait()
		if firstErr != nil {
			return nil, firstErr
		}
		return json.Marshal(out)

	case orch.MethodDelegateStart:
		var req orch.DelegateStartRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效委派请求：%v", err)
		}
		if req.CallerHop >= orch.MaxCrossNodeHops {
			return nil, connect.NewError(connect.CodePermissionDenied, "跨节点委派最多允许 1 跳")
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		targetWS := req.TargetWorkspace
		if targetWS == "" {
			wsRes, err := nodev1connect.NewWorkspaceServiceClient(c).ListWorkspaces(ctx, &nodev1.ListWorkspacesRequest{})
			if err != nil {
				return nil, err
			}
			if len(wsRes.Workspaces) == 1 {
				targetWS = wsRes.Workspaces[0].Name
			} else {
				return nil, connect.Errorf(connect.CodeInvalidArgument, "目标节点 %s 有多个工作区，请用 --workspace 指定", req.TargetNode)
			}
		}

		sessionsAPI := nodev1connect.NewSessionServiceClient(c)
		title := strings.TrimSpace(req.Title)
		if title == "" {
			line, _, _ := strings.Cut(strings.TrimSpace(req.Task), "\n")
			if r := []rune(line); len(r) > 48 {
				line = string(r[:48]) + "…"
			}
			title = line
		}
		initialText := req.Task
		if req.Watch {
			initialText = ""
		}
		created, err := sessionsAPI.CreateSession(ctx, &nodev1.CreateSessionRequest{
			Workspace: targetWS,
			Agent:     req.Agent,
			Model:     req.Model,
			Mode:      req.Mode,
			Options:   req.Options,
			Title:     title,
			Text:      initialText,
			Parent: &nodev1.SessionParent{
				NodeId:   fromNodeID,
				Session:  req.CallerSession,
				HopCount: int32(req.CallerHop + 1),
			},
			WorktreeBranch: req.WorktreeBranch,
			WorktreeBase:   req.WorktreeBase,
		})
		if err != nil {
			return nil, err
		}
		out := orch.DelegateStartResponse{
			NodeID:         req.TargetNode,
			Session:        created.Session.Name,
			Title:          created.Session.Title,
			Agent:          created.Session.Agent,
			Model:          created.Session.Model,
			Mode:           created.Session.Mode,
			Options:        created.Session.Options,
			Workspace:      created.Session.Workspace,
			WorktreePath:   created.Session.WorktreePath,
			WorktreeBranch: created.Session.WorktreeBranch,
		}
		if req.Watch {
			sendRes, err := sessionsAPI.SendMessage(orchestrationSend(ctx), &nodev1.SendMessageRequest{
				Session: created.Session.Name,
				Text:    req.Task,
			})
			if err != nil {
				return nil, err
			}
			wres, werr := sessionsAPI.WatchSession(ctx, &nodev1.WatchSessionRequest{
				Session:       created.Session.Name,
				NotifyNodeId:  fromNodeID,
				NotifySession: req.CallerSession,
				Note:          req.Note,
				ArmedTurn:     sendRes.TurnSeq,
			})
			if werr != nil {
				return nil, werr
			}
			out.WatchID = wres.WatchId
			out.WatchState = orch.WatchStateString(wres.State)
		}
		return json.Marshal(out)

	case orch.MethodThreadList:
		var req orch.ThreadListRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		list, err := nodev1connect.NewSessionServiceClient(c).ListSessions(ctx, &nodev1.ListSessionsRequest{})
		if err != nil {
			return nil, err
		}
		out := orch.ThreadListResponse{}
		for _, s := range list.Sessions {
			if s.ArchiveTime != nil {
				continue
			}
			if req.ParentSession != "" && s.GetParent().GetSession() != req.ParentSession {
				continue
			}
			out.Threads = append(out.Threads, orch.ThreadListItem{
				NodeID:         req.TargetNode,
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
		return json.Marshal(out)

	case orch.MethodThreadRead:
		var req orch.ThreadReadRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		sum, err := nodev1connect.NewSessionServiceClient(c).ReadSessionSummary(ctx, &nodev1.ReadSessionSummaryRequest{
			Session:         req.Session,
			IncludeMessages: req.IncludeMessages,
			FromTurn:        req.FromTurn,
			ToTurn:          req.ToTurn,
		})
		if err != nil {
			return nil, err
		}
		return json.Marshal(orch.ConvertSummary(req.TargetNode, sum))

	case orch.MethodThreadSend:
		var req orch.ThreadSendRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		api := nodev1connect.NewSessionServiceClient(c)
		if req.Interrupt {
			_, _ = api.Interrupt(ctx, &nodev1.InterruptRequest{Session: req.Session})
			deadline := time.Now().Add(30 * time.Second)
			idle := false
			for time.Now().Before(deadline) {
				v, verr := api.ReadSessionSummary(ctx, &nodev1.ReadSessionSummaryRequest{Session: req.Session})
				if verr != nil {
					return nil, verr
				}
				if v.Session.State != nodev1.SessionState_SESSION_STATE_RUNNING {
					idle = true
					break
				}
				select {
				case <-time.After(80 * time.Millisecond):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			if !idle {
				return nil, connect.NewError(connect.CodeDeadlineExceeded, "等待远端会话中断超时")
			}
		}
		mode := nodev1.SendMode_SEND_MODE_UNSPECIFIED
		if req.Steer {
			mode = nodev1.SendMode_SEND_MODE_STEER
		}
		sendRes, err := api.SendMessage(orchestrationSend(ctx), &nodev1.SendMessageRequest{Session: req.Session, Text: req.Text, Mode: mode})
		if err != nil {
			return nil, err
		}
		out := orch.ThreadSendResponse{NodeID: req.TargetNode, Session: req.Session}
		if req.Watch {
			wres, werr := api.WatchSession(ctx, &nodev1.WatchSessionRequest{
				Session:       req.Session,
				NotifyNodeId:  fromNodeID,
				NotifySession: req.CallerSession,
				Note:          req.Note,
				ArmedTurn:     sendRes.TurnSeq,
			})
			if werr != nil {
				return nil, werr
			}
			out.WatchID = wres.WatchId
			out.WatchState = orch.WatchStateString(wres.State)
		}
		return json.Marshal(out)

	case orch.MethodThreadAnswer:
		var req orch.ThreadAnswerRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		var answers []*nodev1.QuestionAnswer
		for _, a := range req.Answers {
			answers = append(answers, &nodev1.QuestionAnswer{Answer: a})
		}
		if _, err := nodev1connect.NewSessionServiceClient(c).AnswerPrompt(ctx, &nodev1.AnswerPromptRequest{
			Session: req.Session,
			Item:    req.ItemID,
			Option:  req.Option,
			Text:    req.Text,
			Answers: answers,
		}); err != nil {
			return nil, err
		}
		return json.Marshal(orch.ThreadAnswerResponse{OK: true})

	case orch.MethodThreadCancel:
		var req orch.ThreadCancelRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		if _, err := nodev1connect.NewSessionServiceClient(c).Interrupt(ctx, &nodev1.InterruptRequest{Session: req.Session}); err != nil {
			return nil, err
		}
		return json.Marshal(orch.ThreadCancelResponse{OK: true})

	case orch.MethodThreadArchive:
		var req orch.ThreadArchiveRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		if strings.TrimSpace(req.Session) == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "session 不能为空")
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		api := nodev1connect.NewSessionServiceClient(c)
		sum, err := api.ReadSessionSummary(ctx, &nodev1.ReadSessionSummaryRequest{Session: req.Session})
		if err != nil {
			return nil, err
		}
		p := sum.Session.GetParent()
		if p == nil || p.NodeId != fromNodeID || p.Session != req.CallerSession {
			return nil, connect.NewError(connect.CodePermissionDenied, "只能归档当前会话派生的子会话")
		}
		if sum.Session.State == nodev1.SessionState_SESSION_STATE_RUNNING {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "子会话仍在运行，请先等待完成或使用 thread cancel 停止后再归档")
		}
		if _, err := api.UnwatchSession(ctx, &nodev1.UnwatchSessionRequest{
			Session:       req.Session,
			NotifyNodeId:  fromNodeID,
			NotifySession: req.CallerSession,
		}); err != nil {
			return nil, err
		}
		if sum.Session.ArchiveTime == nil {
			archived := true
			if _, err := api.UpdateSession(ctx, &nodev1.UpdateSessionRequest{
				Name:     req.Session,
				Archived: &archived,
			}); err != nil {
				return nil, err
			}
		}
		return json.Marshal(orch.ThreadArchiveResponse{
			NodeID:   req.TargetNode,
			Session:  req.Session,
			Archived: true,
		})

	case orch.MethodThreadWatch:
		var req orch.ThreadWatchRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		wres, err := nodev1connect.NewSessionServiceClient(c).WatchSession(ctx, &nodev1.WatchSessionRequest{
			Session:       req.Session,
			NotifyNodeId:  fromNodeID,
			NotifySession: req.CallerSession,
			Note:          req.Note,
		})
		if err != nil {
			return nil, err
		}
		return json.Marshal(orch.ThreadWatchResponse{
			WatchID:          wres.WatchId,
			State:            orch.WatchStateString(wres.State),
			Outcome:          orch.WatchOutcomeString(wres.Outcome),
			PendingQuestions: orch.ConvertPendingQuestions(wres.PendingQuestions),
		})

	case orch.MethodThreadUnwatch:
		var req orch.ThreadUnwatchRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		ures, err := nodev1connect.NewSessionServiceClient(c).UnwatchSession(ctx, &nodev1.UnwatchSessionRequest{
			WatchId:       req.WatchID,
			Session:       req.Session,
			NotifyNodeId:  fromNodeID,
			NotifySession: req.CallerSession,
		})
		if err != nil {
			return nil, err
		}
		return json.Marshal(orch.ThreadUnwatchResponse{Removed: ures.Removed})

	case orch.MethodThreadWatches:
		var req orch.ThreadWatchesRequest
		_ = json.Unmarshal(payload, &req)
		all := h.nodes.List()
		var (
			mu  sync.Mutex
			wg  sync.WaitGroup
			out orch.ThreadWatchesResponse
		)
		for _, n := range all {
			if n.State != hubv1.NodeState_NODE_STATE_ONLINE {
				continue
			}
			nodeID := strings.TrimPrefix(n.Name, "nodes/")
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				c, err := h.nodes.Client(id)
				if err != nil {
					return
				}
				res, err := nodev1connect.NewSessionServiceClient(c).ListWatches(ctx, &nodev1.ListWatchesRequest{
					NotifySession: req.CallerSession,
				})
				if err != nil {
					return
				}
				mu.Lock()
				for _, w := range res.Watches {
					if w.NotifyNodeId != "" && w.NotifyNodeId != fromNodeID {
						continue
					}
					out.Watches = append(out.Watches, orch.ConvertWatchRecord(id, w))
				}
				mu.Unlock()
			}(nodeID)
		}
		wg.Wait()
		return json.Marshal(out)

	case orch.MethodWatchDeliver:
		var req orch.WatchDeliverRequest
		if err := json.Unmarshal(payload, &req); err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "无效回调请求：%v", err)
		}
		c, err := h.bridgeNodeClient(req.TargetNode)
		if err != nil {
			return nil, err
		}
		var cbs []*nodev1.WatchCallback
		for _, cb := range req.Callbacks {
			cbs = append(cbs, &nodev1.WatchCallback{
				NodeId:  cb.NodeID,
				Session: cb.Session,
				Title:   cb.Title,
				Agent:   cb.Agent,
				Outcome: nodev1.WatchOutcome(cb.Outcome),
				Note:    cb.Note,
				Detail:  cb.Detail,
			})
		}
		res, err := nodev1connect.NewSessionServiceClient(c).DeliverWatchNotice(ctx, &nodev1.DeliverWatchNoticeRequest{
			Session:   req.TargetSession,
			Callbacks: cbs,
		})
		if err != nil {
			return nil, err
		}
		return json.Marshal(orch.WatchDeliverResponse{Busy: res.Busy})

	default:
		return nil, connect.Errorf(connect.CodeNotFound, "unknown bridge method %q", method)
	}
}
