package node

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// The Connect handlers of SystemService. They only translate requests.

type systemService struct{ n *Node }

func (s systemService) GetInfo(ctx context.Context, _ *nodev1.GetInfoRequest) (*nodev1.GetInfoResponse, error) {
	info := proto.Clone(s.n.info).(*nodev1.NodeInfo)
	if h, err := s.n.health.Snapshot(ctx); err == nil {
		info.Health = h
	}
	return &nodev1.GetInfoResponse{Info: info}, nil
}

func (s systemService) GetHealth(ctx context.Context, _ *nodev1.GetHealthRequest) (*nodev1.GetHealthResponse, error) {
	h, err := s.n.health.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return &nodev1.GetHealthResponse{Health: h}, nil
}

func (s systemService) WatchHealth(ctx context.Context, req *nodev1.WatchHealthRequest, stream nodev1connect.SystemServiceWatchHealthServerStream) error {
	ch, unsub, err := s.n.health.Subscribe(ctx, req.Detail)
	if err != nil {
		return err
	}
	defer unsub()
	for {
		select {
		case msg, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(msg); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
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
