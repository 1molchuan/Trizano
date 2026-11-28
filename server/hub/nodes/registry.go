package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httputil"
	"strings"
	"sync"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
)

// Registry holds the hub's nodes and proxies their APIs.
type Registry struct {
	publish func(*hubv1.Event)

	mu    sync.Mutex
	nodes map[string]*Node
	order []string
}

func NewRegistry(publish func(*hubv1.Event)) *Registry {
	return &Registry{publish: publish, nodes: make(map[string]*Node)}
}

// Add registers a node and keeps it connected until ctx ends.
func (r *Registry) Add(ctx context.Context, id, title string, d Dialer) {
	n := &Node{id: id, title: title, dialer: d, publish: r.publish, state: hubv1.NodeState_NODE_STATE_CONNECTING}
	n.proxy = newProxy(n)
	r.mu.Lock()
	r.nodes[id] = n
	r.order = append(r.order, id)
	r.mu.Unlock()
	go n.run(ctx)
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
// but for the path. Mount it at "/nodes/".
func (r *Registry) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	id, _, _ := strings.Cut(strings.TrimPrefix(req.URL.Path, proxyPrefix), "/")
	r.mu.Lock()
	n, ok := r.nodes[id]
	r.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "no node "+id)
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
