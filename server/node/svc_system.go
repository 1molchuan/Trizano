package node

import (
	"context"
	"time"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// The Connect handlers of SystemService. They only translate requests.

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

func (s systemService) OpenControlBridge(ctx context.Context, stream nodev1connect.SystemServiceOpenControlBridgeServerStream) error {
	return s.n.bridge.Serve(ctx, stream, s.n.sessions.SetLocalNodeID)
}
