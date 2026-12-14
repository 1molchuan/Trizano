package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/driver/proc"
	"github.com/1molchuan/trizano/server/node/driver/rpc"
)

// pooledIdleGrace keeps an idle shared app-server warm across brief gaps
// between sessions or subtasks while still reclaiming its ~250 MB memory once
// the pool goes quiet (aligned with ACP's pooledIdleGrace).
var pooledIdleGrace = 30 * time.Second

// maxPooledSessions caps the cumulative conversations a pooled host serves
// before retiring: thread/unsubscribe does not release memory and each thread
// that ran messages retains ~12-25 MB, so 16 bounds retained growth.
var maxPooledSessions = 16

// closeRPCTimeout bounds best-effort turn/interrupt and thread/unsubscribe
// calls during Close so a wedged app-server cannot stall session teardown.
const closeRPCTimeout = 5 * time.Second

type poolKey struct {
	pool     string
	readOnly bool
	env      string
}

func makePoolKey(spec driver.Spec) poolKey {
	env := slices.Clone(spec.Env)
	slices.Sort(env)
	return poolKey{
		pool:     spec.Pool,
		readOnly: spec.ReadOnly,
		env:      strings.Join(env, "\x00"),
	}
}

// host owns one `codex app-server` process, its JSON-RPC peer, and the
// conversations attached to it. An unshared host holds one conn and closes the
// process as soon as that conn detaches.
type host struct {
	d      *Driver
	key    poolKey
	shared bool
	p      process
	peer   *rpc.Peer

	initReady chan struct{}
	initErr   error
	started   bool

	mu        sync.Mutex
	conns     map[*conn]struct{}
	threads   map[string]*conn
	subagents map[string]*conn
	reqOwner  map[string]*conn
	idleTimer *time.Timer
	idleGen   uint64
	served    int
	retired   bool
	closing   bool
}

func newHost(p process, d *Driver, key poolKey, shared bool) *host {
	return &host{
		d:         d,
		key:       key,
		shared:    shared,
		p:         p,
		peer:      rpc.New(p, p.Exited(), ""),
		initReady: make(chan struct{}),
		conns:     make(map[*conn]struct{}),
		threads:   make(map[string]*conn),
		subagents: make(map[string]*conn),
		reqOwner:  make(map[string]*conn),
	}
}

func (d *Driver) startPooled(spec driver.Spec) (*conn, error) {
	key := makePoolKey(spec)
	d.mu.Lock()
	if h := d.hosts[key]; h != nil {
		h.mu.Lock()
		if !h.closing {
			if h.idleTimer != nil {
				h.idleTimer.Stop()
				h.idleTimer = nil
			}
			h.idleGen++
			c := h.openLocked(spec)
			h.served++
			if h.served >= maxPooledSessions {
				h.retired = true
				delete(d.hosts, key)
			}
			h.mu.Unlock()
			d.mu.Unlock()
			c.start()
			return c, nil
		}
		h.mu.Unlock()
		delete(d.hosts, key)
	}
	cwd := spec.Cwd
	if sock := envValue(spec.Env, "TRIZANO_SOCKET"); sock != "" {
		cwd = filepath.Dir(sock)
	}
	env := slices.Concat(spec.Env, []string{"-TRIZANO_SESSION", "-TRIZANO_SESSION_TOKEN"})
	p, err := proc.StartWithEnv(cwd, env, d.Bin, "app-server")
	if err != nil {
		d.mu.Unlock()
		return nil, err
	}
	h := newHost(p, d, key, true)
	if d.hosts == nil {
		d.hosts = make(map[poolKey]*host)
	}
	h.mu.Lock()
	c := h.openLocked(spec)
	h.served = 1
	if h.served >= maxPooledSessions {
		h.retired = true
	} else {
		d.hosts[key] = h
	}
	h.mu.Unlock()
	d.mu.Unlock()
	h.start()
	c.start()
	return c, nil
}

func (h *host) start() {
	h.started = true
	timeout := handshakeTimeout
	go h.run()
	go h.init(timeout)
}

func (h *host) init(timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := initialize(ctx, h.peer)
	h.initErr = err
	close(h.initReady)
	if err != nil {
		h.retire()
	}
}

func (h *host) retire() {
	if h.shared {
		h.d.mu.Lock()
		if h.d.hosts[h.key] == h {
			delete(h.d.hosts, h.key)
		}
	}
	h.mu.Lock()
	h.closing = true
	if h.idleTimer != nil {
		h.idleTimer.Stop()
		h.idleTimer = nil
	}
	h.mu.Unlock()
	if h.shared {
		h.d.mu.Unlock()
	}
	h.p.Close()
}

func (h *host) run() {
	readErr := h.p.ReadLines(h.handle)
	if readErr != nil {
		h.p.Close()
	}
	waitErr := h.p.Wait()
	exitErr := errors.Join(readErr, waitErr)
	for _, c := range h.finish() {
		c.hostExited(exitErr)
	}
}

func (h *host) finish() []*conn {
	if h.shared {
		h.d.mu.Lock()
		if h.d.hosts[h.key] == h {
			delete(h.d.hosts, h.key)
		}
	}
	h.mu.Lock()
	h.closing = true
	if h.idleTimer != nil {
		h.idleTimer.Stop()
		h.idleTimer = nil
	}
	conns := make([]*conn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	clear(h.conns)
	clear(h.threads)
	clear(h.subagents)
	clear(h.reqOwner)
	h.mu.Unlock()
	if h.shared {
		h.d.mu.Unlock()
	}
	return conns
}

func (h *host) openLocked(spec driver.Spec) *conn {
	c := newConnForHost(h, spec)
	h.conns[c] = struct{}{}
	return c
}

func (h *host) detach(c *conn) {
	h.mu.Lock()
	if _, ok := h.conns[c]; !ok {
		h.mu.Unlock()
		return
	}
	delete(h.conns, c)
	for id, owner := range h.threads {
		if owner == c {
			delete(h.threads, id)
		}
	}
	for id, owner := range h.subagents {
		if owner == c {
			delete(h.subagents, id)
		}
	}
	for id, owner := range h.reqOwner {
		if owner == c {
			delete(h.reqOwner, id)
		}
	}
	empty := len(h.conns) == 0 && !h.closing
	if empty && (!h.shared || h.retired) {
		h.closing = true
		h.mu.Unlock()
		h.p.Close()
		if h.started {
			<-h.initReady
		}
		return
	}
	if empty && h.shared {
		h.idleGen++
		gen := h.idleGen
		h.idleTimer = time.AfterFunc(pooledIdleGrace, func() { h.idleExpire(gen) })
	}
	h.mu.Unlock()
}

func (h *host) idleExpire(gen uint64) {
	h.d.mu.Lock()
	h.mu.Lock()
	if len(h.conns) > 0 || h.closing || h.idleGen != gen {
		h.mu.Unlock()
		h.d.mu.Unlock()
		return
	}
	h.closing = true
	h.idleTimer = nil
	if h.d.hosts[h.key] == h {
		delete(h.d.hosts, h.key)
	}
	h.mu.Unlock()
	h.d.mu.Unlock()
	h.p.Close()
}

func (h *host) registerThread(id string, c *conn) {
	if id == "" {
		return
	}
	h.mu.Lock()
	if _, ok := h.conns[c]; ok {
		h.threads[id] = c
	}
	h.mu.Unlock()
}

func (h *host) registerSubagents(c *conn, ids []string) {
	if len(ids) == 0 {
		return
	}
	h.mu.Lock()
	if _, ok := h.conns[c]; ok {
		for _, id := range ids {
			if id != "" {
				h.subagents[id] = c
			}
		}
	}
	h.mu.Unlock()
}

func (h *host) setRequestOwner(reqID json.RawMessage, c *conn) {
	h.mu.Lock()
	if _, ok := h.conns[c]; ok {
		h.reqOwner[rpc.Key(reqID)] = c
	}
	h.mu.Unlock()
}

func (h *host) clearRequest(reqID json.RawMessage) {
	h.mu.Lock()
	delete(h.reqOwner, rpc.Key(reqID))
	h.mu.Unlock()
}

func (h *host) takeRequestOwner(reqID json.RawMessage, threadID string) *conn {
	key := rpc.Key(reqID)
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.reqOwner[key]; c != nil {
		delete(h.reqOwner, key)
		return c
	}
	return h.routeLocked(threadID)
}

func (h *host) route(threadID string) *conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.routeLocked(threadID)
}

func (h *host) routeLocked(threadID string) *conn {
	if threadID != "" {
		if c := h.threads[threadID]; c != nil {
			return c
		}
		if c := h.subagents[threadID]; c != nil {
			return c
		}
	}
	if len(h.conns) == 1 {
		for c := range h.conns {
			return c
		}
	}
	return nil
}

func (h *host) allConns() []*conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*conn, 0, len(h.conns))
	for c := range h.conns {
		out = append(out, c)
	}
	return out
}

func (h *host) handle(line []byte) error { return h.peer.Dispatch(line, h) }

func isGlobalNotification(method string) bool {
	switch method {
	case "skills/changed", "account/rateLimits/updated", "warning", "configWarning", "deprecationNotice":
		return true
	}
	return false
}

func (h *host) Notification(method string, params json.RawMessage) error {
	if method == "serverRequest/resolved" {
		var n resolvedNotification
		if json.Unmarshal(params, &n) != nil {
			return nil
		}
		target := h.takeRequestOwner(n.RequestID, n.ThreadID)
		if target == nil {
			slog.Debug("codex dropping unmatched serverRequest/resolved", "requestId", rpc.Key(n.RequestID), "threadId", n.ThreadID)
			return nil
		}
		target.inbox.push(incoming{method: method, params: params})
		return nil
	}
	var ref threadRef
	json.Unmarshal(params, &ref)
	if ref.ThreadID == "" && isGlobalNotification(method) {
		for _, c := range h.allConns() {
			c.inbox.push(incoming{method: method, params: params})
		}
		return nil
	}
	target := h.route(ref.ThreadID)
	if target == nil {
		slog.Debug("codex dropping unmatched notification", "method", method, "threadId", ref.ThreadID)
		return nil
	}
	if method == "item/started" || method == "item/completed" {
		h.noteSubagents(target, params)
	}
	target.inbox.push(incoming{method: method, params: params})
	return nil
}

func (h *host) Request(id json.RawMessage, method string, params json.RawMessage) error {
	var ref threadRef
	json.Unmarshal(params, &ref)
	target := h.route(ref.ThreadID)
	if target == nil {
		slog.Debug("codex dropping unmatched server request", "method", method, "threadId", ref.ThreadID)
		return h.peer.ReplyError(id, rpc.MethodNotFound, "unknown thread")
	}
	h.setRequestOwner(id, target)
	target.inbox.push(incoming{id: id, method: method, params: params})
	return nil
}

// Register before queuing: the next notification may already be from the
// child, before the owner's inbox has processed the spawn.
func (h *host) noteSubagents(owner *conn, params json.RawMessage) {
	if !bytes.Contains(params, []byte(`"collabAgentToolCall"`)) && !bytes.Contains(params, []byte(`"subAgentActivity"`)) {
		return
	}
	var n itemNotification
	if json.Unmarshal(params, &n) != nil {
		return
	}
	switch n.Item.Type {
	case "collabAgentToolCall":
		h.registerSubagents(owner, n.Item.ReceiverThreadIDs)
	case "subAgentActivity":
		if n.Item.Kind == "started" {
			h.registerSubagents(owner, []string{n.Item.AgentThreadID})
		}
	}
}

type incoming struct {
	id     json.RawMessage
	method string
	params json.RawMessage
}

// inbox is an unbounded FIFO queue so one slow conversation never stalls the
// host's stdout reader or sibling conversations.
type inbox struct {
	mu     sync.Mutex
	cond   *sync.Cond
	items  []incoming
	closed bool
}

func newInbox() *inbox {
	q := &inbox{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *inbox) push(msg incoming) {
	q.mu.Lock()
	if !q.closed {
		q.items = append(q.items, msg)
		q.cond.Signal()
	}
	q.mu.Unlock()
}

func (q *inbox) pop() (incoming, bool) {
	q.mu.Lock()
	for len(q.items) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.items) == 0 {
		q.mu.Unlock()
		return incoming{}, false
	}
	msg := q.items[0]
	q.items[0] = incoming{}
	q.items = q.items[1:]
	if len(q.items) == 0 {
		q.items = nil
	}
	q.mu.Unlock()
	return msg, true
}

func (q *inbox) close() {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		q.cond.Broadcast()
	}
	q.mu.Unlock()
}

func envValue(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, prefix); ok {
			return v
		}
	}
	return ""
}
