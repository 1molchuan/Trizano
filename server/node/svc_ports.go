package node

import (
	"context"
	"os"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/node/ports"
)

type portService struct{ n *Node }

func (s portService) WatchPorts(ctx context.Context, _ *nodev1.WatchPortsRequest, stream nodev1connect.PortServiceWatchPortsServerStream) error {
	ch, unsub := s.n.ports.Subscribe()
	defer unsub()
	for {
		select {
		case list := <-ch:
			if err := stream.Send(&nodev1.WatchPortsResponse{Ports: list}); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s portService) KillPort(_ context.Context, req *nodev1.KillPortRequest) (*nodev1.KillPortResponse, error) {
	if int(req.Pid) == os.Getpid() {
		return nil, connect.NewError(connect.CodePermissionDenied, "不能停止节点守护进程")
	}
	return &nodev1.KillPortResponse{}, ports.Kill(req.Pid)
}
