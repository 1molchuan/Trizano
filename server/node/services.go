package node

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// The Connect handlers of the node API. They only translate requests; the
// behavior lives in workspaces and session.Manager.

type systemService struct{ n *Node }

func (s systemService) GetInfo(ctx context.Context, _ *nodev1.GetInfoRequest) (*nodev1.GetInfoResponse, error) {
	return &nodev1.GetInfoResponse{Info: s.n.info}, nil
}

// shutdownDelay lets the Shutdown response reach the hub before the daemon exits.
const shutdownDelay = 200 * time.Millisecond

func (s systemService) Shutdown(ctx context.Context, _ *nodev1.ShutdownRequest) (*nodev1.ShutdownResponse, error) {
	s.n.sessions.Close()
	time.AfterFunc(shutdownDelay, s.n.stop)
	return &nodev1.ShutdownResponse{}, nil
}

type agentService struct{ n *Node }

func (s agentService) ListAgents(ctx context.Context, _ *nodev1.ListAgentsRequest) (*nodev1.ListAgentsResponse, error) {
	return &nodev1.ListAgentsResponse{Agents: s.n.sessions.RefreshAgents(ctx)}, nil
}

type workspaceService struct{ n *Node }

func (s workspaceService) ListWorkspaces(ctx context.Context, _ *nodev1.ListWorkspacesRequest) (*nodev1.ListWorkspacesResponse, error) {
	return &nodev1.ListWorkspacesResponse{Workspaces: s.n.workspaces.list()}, nil
}

func (s workspaceService) CreateWorkspace(ctx context.Context, req *nodev1.CreateWorkspaceRequest) (*nodev1.CreateWorkspaceResponse, error) {
	ws, err := s.n.workspaces.create(req.Path, req.Title)
	if err != nil {
		return nil, err
	}
	return &nodev1.CreateWorkspaceResponse{Workspace: ws}, nil
}

func (s workspaceService) DeleteWorkspace(ctx context.Context, req *nodev1.DeleteWorkspaceRequest) (*nodev1.DeleteWorkspaceResponse, error) {
	if s.n.sessions.InWorkspace(req.Name) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "工作区里还有会话")
	}
	return &nodev1.DeleteWorkspaceResponse{}, s.n.workspaces.delete(req.Name)
}

func (s workspaceService) BrowseDirectory(ctx context.Context, req *nodev1.BrowseDirectoryRequest) (*nodev1.BrowseDirectoryResponse, error) {
	return browse(req.Path)
}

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
	return &nodev1.SendMessageResponse{}, sess.Send(ctx, req.Text)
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
	return &nodev1.AnswerPromptResponse{}, sess.Answer(ctx, req.Item, req.Option, req.Text)
}

func (s sessionService) UpdateSession(ctx context.Context, req *nodev1.UpdateSessionRequest) (*nodev1.UpdateSessionResponse, error) {
	sess, err := s.n.sessions.Get(req.Name)
	if err != nil {
		return nil, err
	}
	updated, err := sess.Update(ctx, req.Title, req.Model, req.Mode)
	if err != nil {
		return nil, err
	}
	return &nodev1.UpdateSessionResponse{Session: updated}, nil
}

func (s sessionService) DeleteSession(ctx context.Context, req *nodev1.DeleteSessionRequest) (*nodev1.DeleteSessionResponse, error) {
	return &nodev1.DeleteSessionResponse{}, s.n.sessions.Delete(ctx, req.Name)
}

type eventService struct{ n *Node }

func (s eventService) Watch(ctx context.Context, req *nodev1.WatchRequest, stream nodev1connect.EventServiceWatchServerStream) error {
	sub := s.n.events.Subscribe(req.Since)
	defer sub.Close()
	helloSeq := sub.Head
	if sub.Resumed {
		helloSeq = req.Since
	}
	hello := &nodev1.Event{Seq: helloSeq, Kind: &nodev1.Event_Hello{Hello: &nodev1.Hello{Resumed: sub.Resumed}}}
	if err := stream.Send(&nodev1.WatchResponse{Event: hello}); err != nil {
		return err
	}
	for _, ev := range sub.Backlog {
		if err := stream.Send(&nodev1.WatchResponse{Event: ev}); err != nil {
			return err
		}
	}
	for {
		select {
		case ev := <-sub.C():
			if err := stream.Send(&nodev1.WatchResponse{Event: ev}); err != nil {
				return err
			}
		case <-sub.Done():
			return connect.NewError(connect.CodeUnavailable, sub.Err().Error())
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
