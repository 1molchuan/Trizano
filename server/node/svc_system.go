package node

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// ownerKey marks request contexts arriving over the daemon's owner unix socket.
type ownerKey struct{}

func withOwner(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownerKey{}, true)
}

func isOwner(ctx context.Context) bool {
	ok, _ := ctx.Value(ownerKey{}).(bool)
	return ok
}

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
	if !isOwner(ctx) {
		return nil, connect.NewError(connect.CodePermissionDenied, "只能经本机 socket 关闭节点")
	}
	s.n.sessions.Close()
	s.n.bridge.Shutdown()
	time.AfterFunc(shutdownDelay, s.n.stop)
	return &nodev1.ShutdownResponse{}, nil
}

// InstallBuild installs the build an entry streams (decentralization-spec S17).
func (s systemService) InstallBuild(ctx context.Context, stream nodev1connect.SystemServiceInstallBuildServerStream) (*nodev1.InstallBuildResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "InstallBuild 尚未实现")
}

func (s systemService) OpenControlBridge(ctx context.Context, stream nodev1connect.SystemServiceOpenControlBridgeServerStream) error {
	return s.n.bridge.Serve(ctx, stream, func(hello *nodev1.BridgeHello) (func(), error) {
		if id := hello.GetNodeId(); id != "" {
			s.n.roster.hello(id)
		}
		if err := s.n.sessions.RenameNodes(ctx, hello.GetRenamed()); err != nil {
			return nil, err
		}
		if !isOwner(ctx) {
			return func() {}, nil
		}
		// A reverse connection to an entry already reaching the node over
		// the owner socket would be its second link (decentralization-spec
		// S9.2).
		return s.n.connectors.skip(hello.GetEntryKey()), nil
	})
}

func (s systemService) SyncRoster(ctx context.Context, req *nodev1.SyncRosterRequest) (*nodev1.SyncRosterResponse, error) {
	statements, err := s.n.roster.sync(isOwner(ctx), req)
	if err != nil {
		return nil, err
	}
	return &nodev1.SyncRosterResponse{Statements: statements}, nil
}
