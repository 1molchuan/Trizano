package acp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/1molchuan/trizano/server/node/driver/proc"
	"github.com/1molchuan/trizano/server/node/driver/rpc"
)

// pooledIdleGrace keeps an idle shared ACP process warm across brief gaps
// between turns or subtasks (agy cold start is ~1-2s, while closed sessions
// do not release ~300 MB RSS so idle hosts must still exit promptly).
var pooledIdleGrace = 30 * time.Second

// maxPooledSessions caps the cumulative sessions a pooled host serves before
// retiring (closed agy sessions retain ~10-20 MB each, so 16 bounds retained
// memory to ~300 MB).
var maxPooledSessions = 16

type poolKey struct {
	agentID    string
	launchMode string
	readOnly   bool
	pool       string
	env        string
}

type incoming struct {
	id      json.RawMessage // non-nil for Request, nil for Notification
	method  string
	params  json.RawMessage
	fn      func()
	barrier chan struct{}
}

// host owns one running ACP agent process, its single stdout reader, its
// once-per-process initialize handshake, and the sessions sharing it.
// An unpooled session uses the same host with pooled=false.
type host struct {
	driver *Driver
	key    poolKey
	pooled bool

	p    *proc.Process
	peer *rpc.Peer

	initReady chan struct{}
	initRes   initializeResult
	initErr   error

	// newSem serializes session/new so immediate session/update notifications
	// emitted right after the response can be routed to opening before bindSession.
	newSem chan struct{}

	mu        sync.Mutex
	conns     map[*conn]struct{}
	bySession map[string]*conn
	reqOwner  map[string]*conn // rpc.Key(id) -> owning session
	opening   *conn
	idleTimer *time.Timer
	served    int
	retired   bool
	dead      bool
}

func (d *Driver) acquireHost(key poolKey, pooled bool, cwd string, env, args []string, c *conn) (*host, error) {
	if pooled {
		d.poolMu.Lock()
		defer d.poolMu.Unlock()
		if h := d.hosts[key]; h != nil {
			h.mu.Lock()
			if !h.dead {
				if h.idleTimer != nil {
					h.idleTimer.Stop()
					h.idleTimer = nil
				}
				c.host = h
				c.peer = h.peer
				h.conns[c] = struct{}{}
				h.served++
				if h.served >= maxPooledSessions {
					h.retired = true
					delete(d.hosts, key)
				}
				h.mu.Unlock()
				return h, nil
			}
			h.mu.Unlock()
			delete(d.hosts, key)
		}
	}

	p, err := proc.StartWithEnv(cwd, env, d.agent.Command, args...)
	if err != nil {
		return nil, err
	}
	h := &host{
		driver:    d,
		key:       key,
		pooled:    pooled,
		p:         p,
		peer:      rpc.New(p, p.Exited(), "2.0"),
		initReady: make(chan struct{}),
		newSem:    make(chan struct{}, 1),
		conns:     map[*conn]struct{}{c: {}},
		bySession: make(map[string]*conn),
		reqOwner:  make(map[string]*conn),
		served:    1,
	}
	c.host = h
	c.peer = h.peer
	if pooled {
		if h.served >= maxPooledSessions {
			h.retired = true
		} else {
			d.hosts[key] = h
		}
	}
	go h.run()
	go h.init()
	return h, nil
}

func (h *host) init() {
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	init, err := initialize(ctx, h.peer, clientCapabilities{
		Elicitation: &elicitationCapabilities{Form: &struct{}{}},
		Session: &sessionClientCapabilities{
			ConfigOptions: &configOptionsCapabilities{Boolean: &struct{}{}},
			Notices:       &struct{}{},
		},
	})
	h.initRes, h.initErr = init, err
	close(h.initReady)
	if err != nil {
		h.retire()
	}
}

func (h *host) waitInit(ctx context.Context) (initializeResult, error) {
	select {
	case <-h.initReady:
		return h.initRes, h.initErr
	case <-ctx.Done():
		return initializeResult{}, ctx.Err()
	}
}

func (h *host) beginNew(ctx context.Context, c *conn) error {
	select {
	case h.newSem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	h.mu.Lock()
	h.opening = c
	h.mu.Unlock()
	return nil
}

func (h *host) endNew(c *conn) {
	h.mu.Lock()
	if h.opening == c {
		h.opening = nil
	}
	h.mu.Unlock()
	<-h.newSem
}

func (h *host) bindSession(sid string, c *conn) {
	h.mu.Lock()
	if _, ok := h.conns[c]; ok {
		h.bySession[sid] = c
	}
	h.mu.Unlock()
}

func (h *host) unbindSession(sid string, c *conn) {
	h.mu.Lock()
	if h.bySession[sid] == c {
		delete(h.bySession, sid)
	}
	h.mu.Unlock()
}

func (h *host) forgetRequest(id json.RawMessage) {
	key := rpc.Key(id)
	h.mu.Lock()
	delete(h.reqOwner, key)
	h.mu.Unlock()
}

func (h *host) detach(c *conn) {
	h.mu.Lock()
	if _, ok := h.conns[c]; !ok {
		h.mu.Unlock()
		return
	}
	delete(h.conns, c)
	for sid, owner := range h.bySession {
		if owner == c {
			delete(h.bySession, sid)
		}
	}
	if h.opening == c {
		h.opening = nil
	}
	for reqKey, owner := range h.reqOwner {
		if owner == c {
			delete(h.reqOwner, reqKey)
		}
	}
	var closeProc bool
	if len(h.conns) == 0 && !h.dead {
		if !h.pooled || h.retired {
			h.dead = true
			closeProc = true
		} else if h.idleTimer == nil {
			h.idleTimer = time.AfterFunc(pooledIdleGrace, h.idleExpired)
		}
	}
	h.mu.Unlock()
	if closeProc {
		h.p.Close()
	}
}

func (h *host) idleExpired() {
	d := h.driver
	d.poolMu.Lock()
	h.mu.Lock()
	if h.dead || len(h.conns) > 0 {
		h.mu.Unlock()
		d.poolMu.Unlock()
		return
	}
	h.dead = true
	h.idleTimer = nil
	if d.hosts[h.key] == h {
		delete(d.hosts, h.key)
	}
	h.mu.Unlock()
	d.poolMu.Unlock()
	h.p.Close()
}

func (h *host) retire() {
	if h.pooled {
		h.driver.poolMu.Lock()
	}
	h.mu.Lock()
	alreadyDead := h.dead
	h.dead = true
	if h.idleTimer != nil {
		h.idleTimer.Stop()
		h.idleTimer = nil
	}
	if h.pooled && h.driver.hosts[h.key] == h {
		delete(h.driver.hosts, h.key)
	}
	h.mu.Unlock()
	if h.pooled {
		h.driver.poolMu.Unlock()
	}
	if !alreadyDead {
		h.p.Close()
	}
}

func (h *host) run() {
	readErr := h.p.ReadLines(func(line []byte) error { return h.peer.Dispatch(line, h) })
	if readErr != nil {
		h.p.Close()
	}
	waitErr := h.p.Wait()
	exitErr := errors.Join(readErr, waitErr)

	if h.pooled {
		h.driver.poolMu.Lock()
	}
	h.mu.Lock()
	h.dead = true
	if h.idleTimer != nil {
		h.idleTimer.Stop()
		h.idleTimer = nil
	}
	if h.pooled && h.driver.hosts[h.key] == h {
		delete(h.driver.hosts, h.key)
	}
	conns := make([]*conn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	clear(h.conns)
	clear(h.bySession)
	clear(h.reqOwner)
	h.opening = nil
	h.mu.Unlock()
	if h.pooled {
		h.driver.poolMu.Unlock()
	}

	for _, c := range conns {
		c.hostExited(exitErr)
	}
}

func (h *host) Request(id json.RawMessage, method string, params json.RawMessage) error {
	switch method {
	case "session/request_permission", "elicitation/create", "session/elicitation", "_session/elicitation", "_x.ai/exit_plan_mode":
	default:
		return h.peer.ReplyError(id, rpc.MethodNotFound, "Trizano does not handle "+method)
	}
	sid := extractSessionID(params)
	target := h.routeSession(sid, nil)
	if target == nil {
		slog.Debug("acp dropping request for unknown session", "method", method, "sessionId", sid)
		return h.peer.ReplyError(id, -32602, "unknown session")
	}
	h.mu.Lock()
	_, alive := h.conns[target]
	if alive {
		h.reqOwner[rpc.Key(id)] = target
	}
	h.mu.Unlock()
	if !alive {
		return h.peer.ReplyError(id, -32602, "unknown session")
	}
	target.enqueue(incoming{id: id, method: method, params: params})
	return nil
}

func (h *host) Notification(method string, params json.RawMessage) error {
	if method == "$/cancel_request" {
		var n cancelRequestNotification
		if json.Unmarshal(params, &n) == nil && len(n.RequestID) > 0 {
			key := rpc.Key(n.RequestID)
			h.mu.Lock()
			target := h.reqOwner[key]
			delete(h.reqOwner, key)
			if target == nil && len(h.conns) == 1 {
				for c := range h.conns {
					target = c
				}
			}
			h.mu.Unlock()
			if target != nil {
				target.enqueue(incoming{method: method, params: params})
			} else {
				slog.Debug("acp dropping $/cancel_request for unknown request", "requestId", key)
			}
		}
		return nil
	}
	if method != "session/update" && method != "_x.ai/session_notification" {
		return nil
	}
	var n sessionNotification
	if err := json.Unmarshal(params, &n); err != nil {
		slog.Debug("acp ignoring malformed notification", "method", method, "err", err)
		return nil
	}
	target := h.routeSession(n.SessionID, n.Update)
	if target == nil {
		slog.Debug("acp dropping notification for unknown session", "method", method, "sessionId", n.SessionID)
		return nil
	}
	target.enqueue(incoming{method: method, params: params})
	return nil
}

func (h *host) routeSession(sid string, rawUpdate json.RawMessage) *conn {
	h.mu.Lock()
	if sid != "" {
		if c, ok := h.bySession[sid]; ok {
			h.mu.Unlock()
			return c
		}
	}
	conns := make([]*conn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	opening := h.opening
	h.mu.Unlock()

	if sid != "" {
		if c := matchChildSession(conns, sid, rawUpdate); c != nil {
			return c
		}
		if opening != nil {
			return opening
		}
	}
	if len(conns) == 1 {
		return conns[0]
	}
	return nil
}

func matchChildSession(conns []*conn, sid string, rawUpdate json.RawMessage) *conn {
	for _, c := range conns {
		c.mu.Lock()
		_, ok := c.childSessionTool[sid]
		c.mu.Unlock()
		if ok {
			return c
		}
	}
	var ptid string
	var hasChildMeta bool
	if len(rawUpdate) > 0 {
		var env struct {
			Meta map[string]any `json:"_meta"`
		}
		if json.Unmarshal(rawUpdate, &env) == nil && env.Meta != nil {
			ptid = stringField(env.Meta, "parentToolCallId", "codebuddy.ai/parentToolCallId", "opencode/parent-tool-call-id")
			_, hasChildMeta = env.Meta["opencode/child-session"]
		}
	}
	if ptid != "" {
		for _, c := range conns {
			c.mu.Lock()
			_, hasParent := c.subagentParentTools[ptid]
			match := hasParent || c.activeTaskToolID == ptid
			c.mu.Unlock()
			if match {
				return c
			}
		}
	}
	var candidate *conn
	for _, c := range conns {
		c.mu.Lock()
		ok := (c.supportsChildSessions || hasChildMeta) && c.activeTaskToolID != ""
		c.mu.Unlock()
		if ok {
			if candidate != nil {
				return nil
			}
			candidate = c
		}
	}
	return candidate
}

func extractSessionID(params json.RawMessage) string {
	var s struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(params, &s) == nil {
		return s.SessionID
	}
	return ""
}
