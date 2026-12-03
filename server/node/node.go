// Package node is the per-machine daemon: it runs agent sessions and serves
// the molchuan.node.v1 API to the hub.
package node

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
	"github.com/1molchuan/1molchuan-code/server/internal/eventlog"
	"github.com/1molchuan/1molchuan-code/server/internal/orch"
	"github.com/1molchuan/1molchuan-code/server/internal/version"
	"github.com/1molchuan/1molchuan-code/server/node/files"
	"github.com/1molchuan/1molchuan-code/server/node/session"
	"github.com/1molchuan/1molchuan-code/server/node/store"
	"github.com/1molchuan/1molchuan-code/server/node/terminal"
)

const (
	eventMaxBytes = 16 << 20
	eventMaxAge   = time.Hour
	// unsentAttachmentAge is how long an upload may wait for its message to
	// be sent before the node, when it starts, removes it.
	unsentAttachmentAge = 24 * time.Hour
)

type Node struct {
	stop func()
	key  *ecdsa.PrivateKey
	// hub is what hub.json holds, nil without it.
	hub *HubConfig
	// connectors is the context reverse connectors run in. It ends once the
	// roster removes this node (decentralization-spec S8.6).
	connectors  context.Context
	roster      *nodeRoster
	info        *nodev1.NodeInfo
	store       *store.Store
	events      *eventlog.Log[*nodev1.Event]
	workspaces  *workspaces
	attachments *files.Attachments
	sessions    *session.Manager
	terminals   *terminal.Manager
	bridge      *controlBridge
	health      *healthSampler
	factories   map[string]factory
	settings    nodeSettings
}

// Open loads the node's state from the layout. stop ends the daemon; the
// Shutdown RPC calls it.
func Open(ctx context.Context, layout Layout, stop func()) (*Node, error) {
	fs, order := factories(layout)
	return open(ctx, layout, stop, fs, order)
}

// open is Open with the agents' driver factories, in the order agents are
// presented.
func open(ctx context.Context, layout Layout, stop func(), fs map[string]factory, order []string) (*Node, error) {
	info, err := nodeInfo()
	if err != nil {
		return nil, err
	}
	key, spki, err := LoadOrCreateNodeKey(layout.Key())
	if err != nil {
		return nil, fmt.Errorf("读取节点密钥失败: %w", err)
	}
	info.PublicKey = spki
	var hub *HubConfig
	var pin []byte
	if cfg, err := LoadHubConfig(layout.HubConfig()); err == nil {
		hub, pin = &cfg, cfg.HubPublicKey
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取 Hub 配置失败: %w", err)
	}
	st, err := store.Open(layout.DB())
	if err != nil {
		return nil, err
	}
	n := &Node{
		stop:        stop,
		key:         key,
		hub:         hub,
		info:        info,
		store:       st,
		events:      eventlog.New(eventMaxBytes, eventMaxAge, func(ev *nodev1.Event) int { return proto.Size(ev) }),
		attachments: files.NewAttachments(layout.Attachments()),
		bridge:      newControlBridge(),
		factories:   fs,
	}
	n.terminals = terminal.NewManager(n.publish)
	n.terminals.EnablePersistence(st, filepath.Join(filepath.Dir(layout.Socket()), "tmux.sock"))
	if n.workspaces, err = loadWorkspaces(st, n.publish); err != nil {
		st.Close()
		return nil, err
	}
	if n.settings.current, err = st.NodeSettings(); err != nil {
		st.Close()
		return nil, err
	}
	// The manager reads which agents are off from the store itself.
	if n.sessions, err = session.NewManager(ctx, st, n.publish, n.workspaces, n.attachments, drivers(fs, n.settings.current), order); err != nil {
		st.Close()
		return nil, err
	}
	// What was uploaded for a message that was never sent is nobody's.
	kept, err := st.Attachments()
	if err == nil {
		err = n.attachments.Sweep(kept, time.Now().Add(-unsentAttachmentAge))
	}
	if err != nil {
		n.sessions.Close()
		st.Close()
		return nil, err
	}
	var stopConnectors func()
	n.connectors, stopConnectors = context.WithCancel(ctx)
	if n.roster, err = openRoster(st, n.publish, n.sessions, spki, pin, stopConnectors); err != nil {
		n.sessions.Close()
		st.Close()
		return nil, err
	}
	n.sessions.SetCLIEnv(layout.OrchCLI(), layout.OrchSocket())
	n.sessions.SetRemoteWatchDeliverer(func(ctx context.Context, targetNodeID, targetSession string, callbacks []*nodev1.WatchCallback) (bool, error) {
		req := orch.WatchDeliverRequest{TargetNode: targetNodeID, TargetSession: targetSession}
		for _, cb := range callbacks {
			req.Callbacks = append(req.Callbacks, orch.WatchCallback{
				NodeID:  cb.NodeId,
				Session: cb.Session,
				Title:   cb.Title,
				Agent:   cb.Agent,
				Outcome: int32(cb.Outcome),
				Note:    cb.Note,
				Detail:  cb.Detail,
			})
		}
		var res orch.WatchDeliverResponse
		if err := n.bridge.Call(ctx, orch.MethodWatchDeliver, req, &res); err != nil {
			return true, err
		}
		return res.Busy, nil
	})
	n.health = newHealthSampler(info.HomeDir)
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
	nodev1connect.RegisterSystemServiceHandler(server, systemService{n: n})
	nodev1connect.RegisterAgentServiceHandler(server, agentService{n})
	nodev1connect.RegisterWorkspaceServiceHandler(server, workspaceService{n: n})
	nodev1connect.RegisterSessionServiceHandler(server, sessionService{n: n})
	nodev1connect.RegisterTerminalServiceHandler(server, terminalService{n: n})
	nodev1connect.RegisterEventServiceHandler(server, eventService{n})
	nodev1connect.RegisterFileServiceHandler(server, fileService{n: n})
	nodev1connect.RegisterGitServiceHandler(server, gitService{n: n})
	nodev1connect.RegisterUsageServiceHandler(server, usageService{n: n})
	mux := http.NewServeMux()
	// Most messages, like events and terminal output, are a few bytes, which
	// gzip would only delay.
	connecthttp.Mount(mux, server, connecthttp.WithCompressMinBytes(1<<10))
	mux.Handle("GET /raw", rawHandler{n})
	mux.Handle("POST /raw", uploadRawHandler{n})
	mux.Handle("GET /media", mediaHandler{})
	mux.Handle("POST /attachments", n.attachments.UploadHandler())
	mux.Handle("GET /attachments/{id}", n.attachments.ServeHandler())
	return mux
}

// OrchHandler serves only the agent orchestration endpoints on <root>/orch/s.sock.
func (n *Node) OrchHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /internal/orch/{method}", orchHandler{n})
	return mux
}

// Close stops every agent process and terminal and closes the store.
func (n *Node) Close() error {
	n.health.Close()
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
	u, err := user.Current()
	if err != nil {
		return nil, err
	}
	hostname, _ := os.Hostname()
	home, _ := os.UserHomeDir()
	static := readStaticInfo()
	return &nodev1.NodeInfo{
		Version:   version.Version,
		Hostname:  hostname,
		Os:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		HomeDir:   filepath.ToSlash(home),
		StartTime: timestamppb.Now(),
		Build:     build,
		User:      u.Username,
		Kernel:    static.Kernel,
		OsName:    static.OSName,
		CpuModel:  static.CPUModel,
		CpuCores:  static.CPUCores,
	}, nil
}
