package fixture

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// shellsOf are the shells a node offers: the Mac mini two, so that a view
// lets the user choose, the others one.
func shellsOf(n *state.Node) []*nodev1.Shell {
	if n.ID == "mac-mini" {
		return []*nodev1.Shell{{Id: "zsh", Title: "zsh", IsDefault: true}, {Id: "bash", Title: "bash"}}
	}
	return []*nodev1.Shell{{Id: "bash", Title: "bash", IsDefault: true}}
}

// terminals is the TerminalService of a node of the fixture's, which
// changes the model as the node's events would. What runs in a terminal is
// Shells'.
type terminals struct {
	nodev1connect.TerminalServiceClient
	a *actions
	n *state.Node
}

func (t terminals) ListShells(context.Context, *nodev1.ListShellsRequest) (*nodev1.ListShellsResponse, error) {
	return &nodev1.ListShellsResponse{Shells: shellsOf(t.n)}, nil
}

func (t terminals) CreateTerminal(_ context.Context, req *nodev1.CreateTerminalRequest) (*nodev1.CreateTerminalResponse, error) {
	shells := shellsOf(t.n)
	sh := shells[slices.IndexFunc(shells, func(s *nodev1.Shell) bool { return s.Id == req.Shell || req.Shell == "" && s.IsDefault })]
	t.a.next++
	made := &nodev1.Terminal{
		Name: fmt.Sprintf("terminals/n%d", t.a.next), Workspace: req.Workspace, Agent: req.Agent, Title: cmp.Or(req.Agent, sh.Title), Shell: sh.Id,
		State: nodev1.TerminalState_TERMINAL_STATE_RUNNING, CreateTime: timestamppb.New(time.Now()), Script: req.Script, Docked: req.Docked,
	}
	t.n.Terminals.Set(append(slices.Clip(t.n.Terminals.Peek()), state.NewNamed(made)))
	if t.a.started == nil {
		t.a.started = map[string]string{}
	}
	t.a.started[made.Name] = req.Directory
	if req.Command != "" {
		t.a.shells().Type(made.Name, req.Command+"\r")
	}
	return &nodev1.CreateTerminalResponse{Terminal: made}, nil
}

func (t terminals) UpdateTerminal(_ context.Context, req *nodev1.UpdateTerminalRequest) (*nodev1.UpdateTerminalResponse, error) {
	for _, tm := range t.n.Terminals.Peek() {
		if tm.Name == req.Name {
			info := proto.Clone(tm.Info.Peek()).(*nodev1.Terminal)
			info.Title = req.Title
			tm.Info.Set(info)
			return &nodev1.UpdateTerminalResponse{Terminal: info}, nil
		}
	}
	return nil, connect.Errorf(connect.CodeNotFound, "没有终端 %s", req.Name)
}

// KillTerminal ends the shell, which tells the screens attached, and the
// terminal goes.
func (t terminals) KillTerminal(_ context.Context, req *nodev1.KillTerminalRequest) (*nodev1.KillTerminalResponse, error) {
	t.a.shells().Exit(req.Name, 0)
	t.n.Terminals.Set(slices.DeleteFunc(slices.Clone(t.n.Terminals.Peek()), func(tm *state.Terminal) bool { return tm.Name == req.Name }))
	return &nodev1.KillTerminalResponse{}, nil
}

// StartedIn is the directory, relative to its workspace, a terminal was asked
// to start in: "" for the workspace's own.
func StartedIn(act state.Actions, terminal string) string { return act.(*actions).started[terminal] }
