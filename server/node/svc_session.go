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
	return &nodev1.DeleteSessionResponse{}, s.n.sessions.Delete(ctx, req.Name)
}
