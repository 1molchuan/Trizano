// Package node is the per-machine daemon: it runs agent sessions and serves
// the molchuan.node.v1 API to the hub.
package node

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
	"github.com/1molchuan/1molchuan-code/server/internal/eventlog"
	"github.com/1molchuan/1molchuan-code/server/internal/version"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/driver/acp"
	"github.com/1molchuan/1molchuan-code/server/node/driver/claude"
	"github.com/1molchuan/1molchuan-code/server/node/driver/codex"
	"github.com/1molchuan/1molchuan-code/server/node/session"
	"github.com/1molchuan/1molchuan-code/server/node/store"
	"github.com/1molchuan/1molchuan-code/server/node/terminal"
)

const (
	eventLimit  = 10_000
	eventMaxAge = 10 * time.Minute
)

type Node struct {
	stop       func()
	info       *nodev1.NodeInfo
	store      *store.Store
	events     *eventlog.Log[*nodev1.Event]
	workspaces *workspaces
	sessions   *session.Manager
	terminals  *terminal.Manager
}

// Open loads the node's state from the layout. stop ends the daemon; the
// Shutdown RPC calls it.
func Open(ctx context.Context, layout Layout, stop func()) (*Node, error) {
	info, err := nodeInfo()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(layout.DB())
	if err != nil {
		return nil, err
	}
	n := &Node{
		stop:   stop,
		info:   info,
		store:  st,
		events: eventlog.New[*nodev1.Event](eventLimit, eventMaxAge),
	}
	n.terminals = terminal.NewManager(n.publish)
	if n.workspaces, err = loadWorkspaces(st, n.publish); err != nil {
		st.Close()
		return nil, err
	}
	drivers := map[string]driver.Driver{
		"claude": claude.New(),
		"codex":  codex.New(),
	}
	order := []string{"claude", "codex"}
	for _, a := range acp.Agents {
		drivers[a.ID] = acp.New(a, layout.Probe())
		order = append(order, a.ID)
	}
	if n.sessions, err = session.NewManager(ctx, st, n.publish, n.workspaces, drivers, order); err != nil {
		st.Close()
		return nil, err
	}
	return n, nil
}

func (n *Node) publish(ev *nodev1.Event) {
	n.events.Append(func(seq uint64) *nodev1.Event {
		ev.Seq = seq
		return ev
	})
}

// Handler serves the node API.
func (n *Node) Handler() http.Handler {
	server := connect.NewServer()
	nodev1connect.RegisterSystemServiceHandler(server, systemService{n})
	nodev1connect.RegisterAgentServiceHandler(server, agentService{n})
	nodev1connect.RegisterWorkspaceServiceHandler(server, workspaceService{n})
	nodev1connect.RegisterSessionServiceHandler(server, sessionService{n})
	nodev1connect.RegisterTerminalServiceHandler(server, terminalService{n})
	nodev1connect.RegisterEventServiceHandler(server, eventService{n})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	return mux
}

// Close stops every agent process and terminal and closes the store.
func (n *Node) Close() error {
	n.terminals.Close()
	n.sessions.Close()
	return n.store.Close()
}

func nodeInfo() (*nodev1.NodeInfo, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	build, err := buildid.Of(exe)
	if err != nil {
		return nil, err
	}
	hostname, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	return &nodev1.NodeInfo{
		Version:   version.Version,
		Hostname:  hostname,
		Os:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		HomeDir:   home,
		StartTime: timestamppb.Now(),
		Build:     build,
	}, nil
}
