// Package nodes connects the hub to its nodes and keeps those connections up.
package nodes

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"golang.org/x/net/http2"
	"google.golang.org/protobuf/proto"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

const (
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
	// A connection that stayed up this long resets the backoff.
	stableAfter = time.Minute
)

// ErrOffline is returned for requests to a node the hub is not connected to.
var ErrOffline = errors.New("node is offline")

// Node is the hub's side of one node: a supervised connection, the API
// requests are proxied over and the node's event stream.
type Node struct {
	id      string
	title   string
	dialer  Dialer
	publish func(*hubv1.Event)
	proxy   *httputil.ReverseProxy

	mu      sync.Mutex
	state   hubv1.NodeState
	err     string
	info    *nodev1.NodeInfo
	cc      *http2.ClientConn
	lastSeq uint64
}

func (n *Node) Name() string { return "nodes/" + n.id }

func (n *Node) proto() *hubv1.Node {
	n.mu.Lock()
	defer n.mu.Unlock()
	return &hubv1.Node{
		Name:      n.Name(),
		Title:     n.title,
		Transport: n.dialer.Transport(),
		State:     n.state,
		Error:     n.err,
		Info:      proto.Clone(n.info).(*nodev1.NodeInfo),
	}
}

func (n *Node) set(state hubv1.NodeState, err string, info *nodev1.NodeInfo, cc *http2.ClientConn) {
	n.mu.Lock()
	n.state, n.err, n.info, n.cc = state, err, info, cc
	n.mu.Unlock()
	n.publish(&hubv1.Event{Kind: &hubv1.Event_Node{Node: &hubv1.NodeChanged{Node: n.proto()}}})
}

// run keeps the node connected until ctx ends.
func (n *Node) run(ctx context.Context) {
	backoff := minBackoff
	for ctx.Err() == nil {
		n.set(hubv1.NodeState_NODE_STATE_CONNECTING, "", nil, nil)
		start := time.Now()
		err := n.connect(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("node disconnected", "node", n.id, "err", err)
		n.set(hubv1.NodeState_NODE_STATE_OFFLINE, err.Error(), nil, nil)
		if time.Since(start) > stableAfter {
			backoff = minBackoff
		}
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// connect dials the node and relays its events until the connection fails.
func (n *Node) connect(ctx context.Context) error {
	conn, err := n.dialer.Dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(conn)
	if err != nil {
		return err
	}
	defer cc.Close()
	client := connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: cc}, "http://node"))

	res, err := nodev1connect.NewSystemServiceClient(client).GetInfo(ctx, &nodev1.GetInfoRequest{})
	if err != nil {
		return err
	}
	n.mu.Lock()
	since := n.lastSeq
	n.mu.Unlock()
	stream, err := nodev1connect.NewEventServiceClient(client).Watch(ctx, &nodev1.WatchRequest{Since: since})
	if err != nil {
		return err
	}
	defer stream.Close()
	n.set(hubv1.NodeState_NODE_STATE_ONLINE, "", res.Info, cc)
	for {
		msg, err := stream.Receive()
		if err != nil {
			return err
		}
		n.mu.Lock()
		n.lastSeq = msg.Event.Seq
		n.mu.Unlock()
		n.publish(&hubv1.Event{Kind: &hubv1.Event_NodeEvent{NodeEvent: &hubv1.NodeEvent{Node: n.Name(), Event: msg.Event}}})
	}
}

// RoundTrip sends a proxied API request over the node's connection.
func (n *Node) RoundTrip(req *http.Request) (*http.Response, error) {
	n.mu.Lock()
	cc := n.cc
	n.mu.Unlock()
	if cc == nil {
		return nil, ErrOffline
	}
	return cc.RoundTrip(req)
}
