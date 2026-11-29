package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httputil"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
)

// BridgeHandler handles a cross-node orchestration call sent by a node over
// its OpenControlBridge stream.
type BridgeHandler func(ctx context.Context, fromNodeID, method string, payload []byte) ([]byte, error)

// Registry holds the hub's nodes and proxies their APIs.
type Registry struct {
	publish func(*hubv1.Event)
	// originPatterns are the hosts, besides the request's own, that browsers
	// may open terminal WebSockets from.
	originPatterns []string

	mu     sync.Mutex
	bridge BridgeHandler
	nodes  map[string]*Node
	order  []string
}

func NewRegistry(publish func(*hubv1.Event), originPatterns []string) *Registry {
	return &Registry{publish: publish, originPatterns: originPatterns, nodes: make(map[string]*Node)}
}

// SetBridgeHandler installs the callback that handles cross-node control calls
// initiated by connected nodes.
func (r *Registry) SetBridgeHandler(fn BridgeHandler) {
	r.mu.Lock()
	r.bridge = fn
	r.mu.Unlock()
}

func (r *Registry) bridgeHandler() BridgeHandler {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bridge
}

// Client returns a Connect client talking to node id over its active h2c link.
func (r *Registry) Client(id string) (*connect.Client, error) {
	r.mu.Lock()
	n, ok := r.nodes[id]
	r.mu.Unlock()
	if !ok {
		return nil, connect.Errorf(connect.CodeNotFound, "找不到节点 %q", id)
	}
	if !n.online() {
		return nil, connect.Errorf(connect.CodeUnavailable, "%s 不在线", n.title)
	}
	return connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: n}, "http://node")), nil
}

// Add registers a node and keeps it connected until ctx ends or the node is removed.
func (r *Registry) Add(ctx context.Context, id, title string, d Dialer) *hubv1.Node {
	ctx, cancel := context.WithCancel(ctx)
	n := &Node{
		id:       id,
		title:    title,
		dialer:   d,
		publish:  r.publish,
		onBridge: r.bridgeHandler,
		cancel:   cancel,
		done:     make(chan struct{}),
		state:    hubv1.NodeState_NODE_STATE_CONNECTING,
	}
	n.proxy = newProxy(n)
	r.mu.Lock()
	r.nodes[id] = n
	r.order = append(r.order, id)
	r.mu.Unlock()
	go n.run(ctx)
	return n.proto()
}

// Has tells whether a node has the id.
func (r *Registry) Has(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.nodes[id]
	return ok
}

// Remove disconnects a node and forgets it.
func (r *Registry) Remove(id string) error {
	r.mu.Lock()
	n, ok := r.nodes[id]
	if ok {
		delete(r.nodes, id)
		r.order = slices.DeleteFunc(r.order, func(o string) bool { return o == id })
	}
	r.mu.Unlock()
	if !ok {
		return connect.Errorf(connect.CodeNotFound, "nodes/%s not found", id)
	}
	n.stop()
	r.publish(&hubv1.Event{Kind: &hubv1.Event_NodeRemoved{NodeRemoved: &hubv1.NodeRemoved{Name: n.Name()}}})
	return nil
}

// Close disconnects every node.
func (r *Registry) Close() {
	r.mu.Lock()
	all := make([]*Node, 0, len(r.nodes))
	for _, n := range r.nodes {
		all = append(all, n)
	}
	r.mu.Unlock()
	var wg sync.WaitGroup
	for _, n := range all {
		wg.Go(n.stop)
	}
	wg.Wait()
}

func (r *Registry) List() []*hubv1.Node {
	r.mu.Lock()
	nodes := make([]*Node, 0, len(r.order))
	for _, id := range r.order {
		nodes = append(nodes, r.nodes[id])
	}
	r.mu.Unlock()
	out := make([]*hubv1.Node, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.proto())
	}
	return out
}

const proxyPrefix = "/nodes/"

// ServeHTTP proxies /nodes/{node}/{procedure} to that node's API, unchanged
// but for the path, and bridges terminal WebSockets. Mount it at "/nodes/".
func (r *Registry) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	id, procedure, _ := strings.Cut(strings.TrimPrefix(req.URL.Path, proxyPrefix), "/")
	r.mu.Lock()
	n, ok := r.nodes[id]
	r.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "no node "+id)
		return
	}
	if strings.HasPrefix(procedure, "internal/") {
		writeError(w, http.StatusForbidden, "permission_denied", "forbidden")
		return
	}
	if "/"+procedure == attachProcedure && strings.EqualFold(req.Header.Get("Upgrade"), "websocket") {
		n.attachTerminal(w, req, r.originPatterns)
		return
	}
	n.proxy.ServeHTTP(w, req)
}

func newProxy(n *Node) *httputil.ReverseProxy {
	prefix := proxyPrefix + n.id
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = "node"
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, prefix)
			pr.Out.URL.RawPath = ""
			pr.Out.Host = "node"
		},
		Transport:     n,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if errors.Is(err, ErrOffline) {
				writeError(w, http.StatusServiceUnavailable, "unavailable", n.title+" 不在线")
				return
			}
			writeError(w, http.StatusBadGateway, "unavailable", err.Error())
		},
	}
}

// writeError answers in the Connect protocol's error format.
func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"code": code, "message": message})
}
