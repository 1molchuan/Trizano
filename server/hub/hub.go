// Package hub is the central service on the always-on machine: it serves
// the web UI and the public API and drives every node.
package hub

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/hub/nodes"
	"github.com/1molchuan/1molchuan-code/server/hub/webui"
	"github.com/1molchuan/1molchuan-code/server/internal/eventlog"
)

const (
	eventLimit        = 20_000
	eventMaxAge       = 10 * time.Minute
	heartbeatInterval = 15 * time.Second
)

type Hub struct {
	events *eventlog.Log[*hubv1.Event]
	nodes  *nodes.Registry
}

func New() *Hub {
	h := &Hub{events: eventlog.New[*hubv1.Event](eventLimit, eventMaxAge)}
	h.nodes = nodes.NewRegistry(h.publish)
	return h
}

// AddNode registers a node and keeps it connected until ctx ends.
func (h *Hub) AddNode(ctx context.Context, id, title string, d nodes.Dialer) {
	h.nodes.Add(ctx, id, title, d)
}

func (h *Hub) publish(ev *hubv1.Event) {
	h.events.Append(func(seq uint64) *hubv1.Event {
		ev.Seq = seq
		return ev
	})
}

// Handler serves the hub API, every node's API under /nodes/{node}/ and
// the web UI.
func (h *Hub) Handler() http.Handler {
	server := connect.NewServer()
	hubv1connect.RegisterNodeServiceHandler(server, nodeService{h})
	hubv1connect.RegisterEventServiceHandler(server, eventService{h})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	mux.Handle("/nodes/", h.nodes)
	mux.Handle("/", webui.Handler())
	return mux
}

type nodeService struct{ h *Hub }

func (s nodeService) ListNodes(ctx context.Context, _ *hubv1.ListNodesRequest) (*hubv1.ListNodesResponse, error) {
	return &hubv1.ListNodesResponse{Nodes: s.h.nodes.List()}, nil
}

type eventService struct{ h *Hub }

func (s eventService) Watch(ctx context.Context, req *hubv1.WatchRequest, stream hubv1connect.EventServiceWatchServerStream) error {
	sub := s.h.events.Subscribe(req.Since)
	defer sub.Close()
	seq := sub.Head
	if sub.Resumed {
		seq = req.Since
	}
	send := func(ev *hubv1.Event) error {
		seq = ev.Seq
		return stream.Send(&hubv1.WatchResponse{Event: ev})
	}
	if err := send(&hubv1.Event{Seq: seq, Kind: &hubv1.Event_Hello{Hello: &hubv1.Hello{Resumed: sub.Resumed}}}); err != nil {
		return err
	}
	for _, ev := range sub.Backlog {
		if err := send(ev); err != nil {
			return err
		}
	}
	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	for {
		select {
		case ev := <-sub.C():
			if err := send(ev); err != nil {
				return err
			}
		case <-heartbeat.C:
			if err := send(&hubv1.Event{Seq: seq, Kind: &hubv1.Event_Heartbeat{Heartbeat: &hubv1.Heartbeat{}}}); err != nil {
				return err
			}
		case <-sub.Done():
			return connect.NewError(connect.CodeUnavailable, sub.Err().Error())
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
