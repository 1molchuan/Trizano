package node

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/terminal"
)

// The Connect handlers of TerminalService. They only translate requests; the
// behavior lives in terminal.Manager.

type terminalService struct{ n *Node }

func (s terminalService) ListShells(ctx context.Context, _ *nodev1.ListShellsRequest) (*nodev1.ListShellsResponse, error) {
	return &nodev1.ListShellsResponse{Shells: s.n.terminals.ListShells()}, nil
}

func (s terminalService) ListTerminals(ctx context.Context, _ *nodev1.ListTerminalsRequest) (*nodev1.ListTerminalsResponse, error) {
	return &nodev1.ListTerminalsResponse{Terminals: s.n.terminals.List()}, nil
}

func (s terminalService) CreateTerminal(ctx context.Context, req *nodev1.CreateTerminalRequest) (*nodev1.CreateTerminalResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	spec := terminal.Spec{Workspace: req.Workspace, Dir: dir, Size: req.Size, Command: req.Command, Shell: req.Shell, Docked: req.Docked}
	if req.Agent != "" {
		if spec.Agent, spec.Argv, err = s.n.sessions.Interactive(req.Agent); err != nil {
			return nil, err
		}
	}
	if req.Directory != "" {
		if req.Script != "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "脚本终端不能指定起始目录")
		}
		rel, err := files.Resolve(dir, req.Directory)
		if err != nil {
			return nil, err
		}
		spec.Dir = filepath.Join(dir, filepath.FromSlash(rel))
		if info, err := os.Stat(spec.Dir); err != nil || !info.IsDir() {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "%s 不是工作区里的目录", req.Directory)
		}
	}
	if req.Script != "" {
		if spec.Script, err = s.n.workspaces.script(req.Workspace, req.Script); err != nil {
			return nil, err
		}
		if req.File != "" {
			rel, err := files.Resolve(dir, req.File)
			if err != nil {
				return nil, err
			}
			if rel == "" {
				return nil, connect.NewError(connect.CodeInvalidArgument, "文件路径不能为空")
			}
			spec.File = rel
		}
		if req.Line < 0 {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "行号不能为负数：%d", req.Line)
		}
		spec.Line = req.Line
	}
	t, err := s.n.terminals.Create(spec)
	if err != nil {
		return nil, err
	}
	return &nodev1.CreateTerminalResponse{Terminal: t}, nil
}

func (s terminalService) UpdateTerminal(ctx context.Context, req *nodev1.UpdateTerminalRequest) (*nodev1.UpdateTerminalResponse, error) {
	t, err := s.n.terminals.Rename(req.Name, req.Title)
	if err != nil {
		return nil, err
	}
	return &nodev1.UpdateTerminalResponse{Terminal: t}, nil
}

func (s terminalService) KillTerminal(ctx context.Context, req *nodev1.KillTerminalRequest) (*nodev1.KillTerminalResponse, error) {
	return &nodev1.KillTerminalResponse{}, s.n.terminals.Kill(req.Name)
}

// terminalFlowWindow caps unacked bytes in flight to a flow-controlled client:
// 1 MiB is roughly a few frames of xterm.js parsing (12 ms/slice), keeping WAN
// streams full without letting the browser's write queue stall the tab.
const terminalFlowWindow uint64 = 1 << 20

func (s terminalService) AttachTerminal(ctx context.Context, stream nodev1connect.TerminalServiceAttachTerminalServerStream) error {
	first, err := stream.Receive()
	if err != nil {
		return err
	}
	start := first.GetStart()
	if start == nil {
		return connect.NewError(connect.CodeInvalidArgument, "the first request must name the terminal")
	}
	t, err := s.n.terminals.Get(start.Name)
	if err != nil {
		return err
	}
	if start.Size != nil {
		t.Resize(start.Size)
	}
	flowControl := start.FlowControl
	snapshot, out, dropped, detach := t.Attach()
	defer func() { detach() }()
	if err := stream.Send(&nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Snapshot{Snapshot: snapshot}}); err != nil {
		return err
	}
	sent := uint64(len(snapshot))
	var acked atomic.Uint64
	ackWake := make(chan struct{}, 1)
	go func() {
		for {
			req, err := stream.Receive()
			if err != nil {
				return
			}
			switch kind := req.Kind.(type) {
			case *nodev1.AttachTerminalRequest_Input:
				t.Write(kind.Input)
			case *nodev1.AttachTerminalRequest_Resize:
				t.Resize(kind.Resize)
			case *nodev1.AttachTerminalRequest_Acked:
				if kind.Acked > acked.Load() {
					acked.Store(kind.Acked)
					select {
					case ackWake <- struct{}{}:
					default:
					}
				}
			}
		}
	}()
	resync := func() error {
		detach()
		var snap []byte
		snap, out, dropped, detach = t.Attach()
		if err := stream.Send(&nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Resync{Resync: snap}}); err != nil {
			return err
		}
		sent += uint64(len(snap))
		return nil
	}
	for {
		if flowControl {
			for sent >= acked.Load()+terminalFlowWindow {
				select {
				case <-ackWake:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			// Evicted while paused: skip the stale backlog for the screen as it is now.
			select {
			case <-dropped:
				if err := resync(); err != nil {
					return err
				}
				continue
			default:
			}
		}
		select {
		case chunk, ok := <-out:
			if !ok {
				exited, code := t.Exited()
				switch {
				case exited:
					return stream.Send(&nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Exited{Exited: &nodev1.TerminalExited{ExitCode: code}}})
				case flowControl:
					if err := resync(); err != nil {
						return err
					}
					continue
				}
				return connect.NewError(connect.CodeResourceExhausted, "the client fell behind the terminal's output")
			}
			if err := stream.Send(&nodev1.AttachTerminalResponse{Kind: &nodev1.AttachTerminalResponse_Output{Output: chunk}}); err != nil {
				return err
			}
			sent += uint64(len(chunk))
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
