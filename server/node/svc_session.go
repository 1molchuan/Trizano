package node

import (
	"context"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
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
	return sess.View(ctx)
}

func (s sessionService) SendMessage(ctx context.Context, req *nodev1.SendMessageRequest) (*nodev1.SendMessageResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	return &nodev1.SendMessageResponse{}, sess.Send(ctx, req.Text, req.Attachments)
}

func (s sessionService) Interrupt(ctx context.Context, req *nodev1.InterruptRequest) (*nodev1.InterruptResponse, error) {
	sess, err := s.n.sessions.Get(req.Session)
	if err != nil {
		return nil, err
	}
	return &nodev1.InterruptResponse{}, sess.Interrupt(ctx)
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
