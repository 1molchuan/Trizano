package node

import (
	"context"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The Connect handlers of AgentService. They only translate requests; the
// behavior lives in session.Manager.

type agentService struct{ n *Node }

func (s agentService) ListAgents(ctx context.Context, req *nodev1.ListAgentsRequest) (*nodev1.ListAgentsResponse, error) {
	// Probing again picks up CLIs and env vars changed since the daemon started.
	if req.Refresh {
		adoptLoginEnv()
	}
	return &nodev1.ListAgentsResponse{Agents: s.n.sessions.RefreshAgents(ctx, req.Refresh)}, nil
}
