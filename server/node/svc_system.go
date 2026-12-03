package node

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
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

// shutdownDelay lets the Shutdown or InstallBuild response reach the hub before the daemon exits.
const shutdownDelay = 200 * time.Millisecond

const maxInstallChunkBytes = 1 << 20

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
	first, err := stream.Receive()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, connect.NewError(connect.CodeInvalidArgument, "缺少 start 消息")
		}
		return nil, err
	}
	start := first.GetStart()
	if start == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "首条消息必须是 start")
	}
	if !buildDir.MatchString(start.Build) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "无效的构建 ID %q", start.Build)
	}
	if len(start.Sha256) != sha256.Size {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "sha256 长度必须是 %d 字节", sha256.Size)
	}
	if start.Size == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "size 必须大于 0")
	}

	dst := s.n.layout.BuildBin(start.Build)
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(dir, ".molchuan-node-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	keep := false
	defer func() {
		tmp.Close()
		if !keep {
			os.Remove(tmpName)
		}
	}()

	h := sha256.New()
	var written uint64
	for {
		msg, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		chunk, ok := msg.Kind.(*nodev1.InstallBuildRequest_Chunk)
		if !ok {
			return nil, connect.NewError(connect.CodeInvalidArgument, "后续消息必须是 chunk")
		}
		if len(chunk.Chunk) > maxInstallChunkBytes {
			return nil, connect.NewError(connect.CodeInvalidArgument, "分块大小超过 1 MiB")
		}
		written += uint64(len(chunk.Chunk))
		if written > start.Size {
			return nil, connect.NewError(connect.CodeInvalidArgument, "文件大小超过声明的 size")
		}
		if _, err := tmp.Write(chunk.Chunk); err != nil {
			return nil, err
		}
		h.Write(chunk.Chunk)
	}
	if err := tmp.Chmod(0o755); err != nil {
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if written != start.Size {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "文件大小不符: 收到 %d，期望 %d", written, start.Size)
	}
	if !bytes.Equal(h.Sum(nil), start.Sha256) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "文件 sha256 校验失败")
	}
	gotBuild, err := buildid.Of(tmpName)
	if err != nil {
		return nil, err
	}
	if gotBuild != start.Build {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "构建 ID 不符: 实际 %s，期望 %s", gotBuild, start.Build)
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return nil, err
	}
	keep = true

	s.n.mu.Lock()
	s.n.restart = dst
	s.n.mu.Unlock()
	s.n.sessions.Close()
	s.n.bridge.Shutdown()
	time.AfterFunc(shutdownDelay, s.n.stop)
	return &nodev1.InstallBuildResponse{}, nil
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
