package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// node is the API of the node on this machine, reached on its owner socket.
type node struct {
	files      nodev1connect.FileServiceClient
	review     nodev1connect.ReviewServiceClient
	workspaces nodev1connect.WorkspaceServiceClient
	events     nodev1connect.EventServiceClient
}

// dialNode speaks HTTP/2 without TLS (prior knowledge) on the unix socket,
// as the node serves it; each request dials anew once a connection broke.
func dialNode(socket string) node {
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	tr := &http.Transport{Protocols: p, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	c := connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: tr}, "http://node"))
	return node{
		files:      nodev1connect.NewFileServiceClient(c),
		review:     nodev1connect.NewReviewServiceClient(c),
		workspaces: nodev1connect.NewWorkspaceServiceClient(c),
		events:     nodev1connect.NewEventServiceClient(c),
	}
}

// watch follows the node's events, reconnecting as the node restarts, and
// refreshes the app once the stream starts and whenever the workspace's
// review changes.
func (a *app) watch(ctx context.Context) {
	for {
		log.Printf("节点事件流中断：%v", a.watchOnce(ctx))
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (a *app) watchOnce(ctx context.Context) error {
	s, err := a.node.events.Watch(ctx, &nodev1.WatchRequest{})
	if err != nil {
		return err
	}
	defer s.Close()
	for {
		res, err := s.Receive()
		if err != nil {
			return err
		}
		if res.Event.GetHello() != nil || res.Event.GetReview().GetWorkspace() == a.ws.Name {
			a.post(a.refresh)
		}
	}
}
