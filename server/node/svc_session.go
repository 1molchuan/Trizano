package node

import (
	"context"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/orch"
	"github.com/1molchuan/trizano/server/node/session"
	"github.com/1molchuan/trizano/server/node/session/discussion"
)

// The Connect handlers of SessionService. They only translate requests; the
// behavior lives in session.Manager.

type sessionService struct{ n *Node }

func (s sessionService) ListSessions(ctx context.Context, _ *nodev1.ListSessionsRequest) (*nodev1.ListSessionsResponse, error) {
	return &nodev1.ListSessionsResponse{Sessions: s.n.sessions.List()}, nil
}

func (s sessionService) CreateSession(ctx context.Context, req *nodev1.CreateSessionRequest) (*nodev1.CreateSessionResponse, error) {
	sess, err := s.n.sessions.Create(ctx, req)
	if err != nil {
		return nil, err
	}
	return &nodev1.CreateSessionResponse{Session: sess}, nil
}

func (s sessionService) GetSessionView(ctx context.Context, req *nodev1.GetSessionViewRequest) (*nodev1.GetSessionViewResponse, error) {
	sess, err := s.n.sessions.Get(req.Name)
	if err != nil {
		return nil, err
	}
	return sess.GetView(ctx, int(req.LastTurns), req.BriefTools)
}

func (s sessionService) GetItemDetails(ctx context.Context, req *nodev1.GetItemDetailsRequest) (*nodev1.GetItemDetailsResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	items, err := sess.ItemDetails(ctx, req.ItemIds)
	if err != nil {
		return nil, err
	}
	return &nodev1.GetItemDetailsResponse{Items: items}, nil
}

func (s sessionService) SearchItems(ctx context.Context, req *nodev1.SearchItemsRequest) (*nodev1.SearchItemsResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	ids, err := sess.SearchItems(ctx, req.Query, req.Reasoning)
	if err != nil {
		return nil, err
	}
	return &nodev1.SearchItemsResponse{ItemIds: ids}, nil
}

func (s sessionService) SendMessage(ctx context.Context, req *nodev1.SendMessageRequest) (*nodev1.SendMessageResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	send := sess.SendWithMode
	call, _ := connect.CallInfoForServerContext(ctx)
	if call.RequestHeader().Get(orch.SendHeader) == "1" {
		send = sess.SendOrchestration
	}
	turnSeq, err := send(ctx, req.Text, req.Attachments, req.Mode)
	if err != nil {
		return nil, err
	}
	return &nodev1.SendMessageResponse{TurnSeq: turnSeq}, nil
}

func (s sessionService) Interrupt(ctx context.Context, req *nodev1.InterruptRequest) (*nodev1.InterruptResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	withdrawn, err := sess.Interrupt(ctx, req.WithdrawIfOnlyThinking)
	if err != nil {
		return nil, err
	}
	return &nodev1.InterruptResponse{WithdrawnMessage: withdrawn}, nil
}

func (s sessionService) AnswerPrompt(ctx context.Context, req *nodev1.AnswerPromptRequest) (*nodev1.AnswerPromptResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	return &nodev1.AnswerPromptResponse{}, sess.Answer(ctx, req.Item, req.Option, req.Text, req.Answers)
}

func (s sessionService) UpdateSession(ctx context.Context, req *nodev1.UpdateSessionRequest) (*nodev1.UpdateSessionResponse, error) {
	sess, err := s.n.sessions.Get(req.Name)
	if err != nil {
		return nil, err
	}
	updated, err := sess.Update(ctx, req)
	if err != nil {
		return nil, err
	}
	return &nodev1.UpdateSessionResponse{Session: updated}, nil
}

func (s sessionService) DeleteSession(ctx context.Context, req *nodev1.DeleteSessionRequest) (*nodev1.DeleteSessionResponse, error) {
	return &nodev1.DeleteSessionResponse{}, s.n.sessions.Delete(ctx, req.Name, req.RemoveWorktree)
}

func (s sessionService) BuildHandoffContext(ctx context.Context, req *nodev1.BuildHandoffContextRequest) (*nodev1.BuildHandoffContextResponse, error) {
	return s.n.sessions.BuildHandoffContext(ctx, req)
}

func (s sessionService) HandoffSession(ctx context.Context, req *nodev1.HandoffSessionRequest) (*nodev1.HandoffSessionResponse, error) {
	sess, err := s.n.sessions.Handoff(ctx, req)
	if err != nil {
		return nil, err
	}
	return &nodev1.HandoffSessionResponse{Session: sess}, nil
}

func (s sessionService) ReadSessionSummary(ctx context.Context, req *nodev1.ReadSessionSummaryRequest) (*nodev1.ReadSessionSummaryResponse, error) {
	return s.n.sessions.ReadSummary(ctx, req)
}

func (s sessionService) WatchSession(ctx context.Context, req *nodev1.WatchSessionRequest) (*nodev1.WatchSessionResponse, error) {
	return s.n.sessions.Watch(ctx, req)
}

func (s sessionService) UnwatchSession(_ context.Context, req *nodev1.UnwatchSessionRequest) (*nodev1.UnwatchSessionResponse, error) {
	return s.n.sessions.Unwatch(req)
}

func (s sessionService) ListWatches(ctx context.Context, req *nodev1.ListWatchesRequest) (*nodev1.ListWatchesResponse, error) {
	return &nodev1.ListWatchesResponse{Watches: s.n.sessions.ListWatches(req.NotifySession)}, nil
}

func (s sessionService) DeliverWatchNotice(ctx context.Context, req *nodev1.DeliverWatchNoticeRequest) (*nodev1.DeliverWatchNoticeResponse, error) {
	busy, err := s.n.sessions.DeliverWatchNotice(ctx, req.Session, req.Callbacks)
	if err != nil {
		return nil, err
	}
	return &nodev1.DeliverWatchNoticeResponse{Busy: busy}, nil
}

func (s sessionService) UpdateQueuedMessage(ctx context.Context, req *nodev1.UpdateQueuedMessageRequest) (*nodev1.UpdateQueuedMessageResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	updated, err := sess.UpdateQueued(ctx, req.Id, req.Text, req.Mode)
	if err != nil {
		return nil, err
	}
	return &nodev1.UpdateQueuedMessageResponse{Session: updated}, nil
}

func (s sessionService) DeleteQueuedMessage(ctx context.Context, req *nodev1.DeleteQueuedMessageRequest) (*nodev1.DeleteQueuedMessageResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	updated, err := sess.DeleteQueued(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &nodev1.DeleteQueuedMessageResponse{Session: updated}, nil
}

func (s sessionService) DiscoverNativeSessions(ctx context.Context, req *nodev1.DiscoverNativeSessionsRequest) (*nodev1.DiscoverNativeSessionsResponse, error) {
	list, err := s.n.sessions.DiscoverNative(ctx, req.Workspace)
	if err != nil {
		return nil, err
	}
	return &nodev1.DiscoverNativeSessionsResponse{Sessions: list}, nil
}

func (s sessionService) ImportNativeSession(ctx context.Context, req *nodev1.ImportNativeSessionRequest) (*nodev1.ImportNativeSessionResponse, error) {
	sess, count, err := s.n.sessions.ImportNative(ctx, req)
	if err != nil {
		return nil, err
	}
	return &nodev1.ImportNativeSessionResponse{Session: sess, ImportedItems: count}, nil
}

func (s sessionService) ForkSession(ctx context.Context, req *nodev1.ForkSessionRequest) (*nodev1.ForkSessionResponse, error) {
	sess, err := s.n.sessions.Fork(ctx, req)
	if err != nil {
		return nil, err
	}
	return &nodev1.ForkSessionResponse{Session: sess}, nil
}

func (s sessionService) RewindSession(ctx context.Context, req *nodev1.RewindSessionRequest) (*nodev1.RewindSessionResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	updated, dropped, err := sess.Rewind(ctx, req.ToTurn)
	if err != nil {
		return nil, err
	}
	return &nodev1.RewindSessionResponse{Session: updated, DroppedTurns: dropped}, nil
}

func (s sessionService) PreviewEdit(ctx context.Context, req *nodev1.PreviewEditRequest) (*nodev1.PreviewEditResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	return sess.PreviewEdit(ctx, req.Item)
}

func (s sessionService) EditMessage(ctx context.Context, req *nodev1.EditMessageRequest) (*nodev1.EditMessageResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	return sess.EditMessage(ctx, req)
}

func (s sessionService) ListSkills(ctx context.Context, req *nodev1.ListSkillsRequest) (*nodev1.ListSkillsResponse, error) {
	var wsDir string
	if req.Workspace != "" {
		dir, err := s.n.workspaces.Path(req.Workspace)
		if err != nil {
			return nil, err
		}
		wsDir = dir
	}
	return &nodev1.ListSkillsResponse{Skills: session.DiscoverSkills(s.n.info.HomeDir, wsDir)}, nil
}

func (s sessionService) ListDiscussionModes(ctx context.Context, req *nodev1.ListDiscussionModesRequest) (*nodev1.ListDiscussionModesResponse, error) {
	var wsDir string
	if req.Workspace != "" {
		dir, err := s.n.workspaces.Path(req.Workspace)
		if err != nil {
			return nil, err
		}
		wsDir = dir
	}
	return &nodev1.ListDiscussionModesResponse{Modes: discussion.LoadModes(s.n.layout.Root, wsDir)}, nil
}

func (s sessionService) PreviewDiscussion(_ context.Context, req *nodev1.PreviewDiscussionRequest) (*nodev1.PreviewDiscussionResponse, error) {
	graph, err := s.n.sessions.PreviewDiscussion(req)
	if err != nil {
		return nil, err
	}
	return &nodev1.PreviewDiscussionResponse{Graph: graph}, nil
}

func (s sessionService) CreateDiscussionMode(_ context.Context, req *nodev1.CreateDiscussionModeRequest) (*nodev1.CreateDiscussionModeResponse, error) {
	return s.n.sessions.CreateDiscussionMode(req)
}

func (s sessionService) DeleteDiscussionMode(_ context.Context, req *nodev1.DeleteDiscussionModeRequest) (*nodev1.DeleteDiscussionModeResponse, error) {
	paths, err := s.n.sessions.DeleteDiscussionMode(req)
	if err != nil {
		return nil, err
	}
	return &nodev1.DeleteDiscussionModeResponse{Paths: paths}, nil
}

func (s sessionService) RegenerateSessionTitle(ctx context.Context, req *nodev1.RegenerateSessionTitleRequest) (*nodev1.RegenerateSessionTitleResponse, error) {
	sess, err := s.n.sessions.Get(req.Name)
	if err != nil {
		return nil, err
	}
	updated, err := sess.RegenerateTitle(ctx)
	if err != nil {
		return nil, err
	}
	return &nodev1.RegenerateSessionTitleResponse{Session: updated}, nil
}
