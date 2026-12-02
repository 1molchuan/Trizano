package hub

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/hub/auth"
	"github.com/1molchuan/1molchuan-code/server/hub/nodes"
	"github.com/1molchuan/1molchuan-code/server/hub/store"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
)

const (
	// HeaderConnectID and HeaderNodeSignature authenticate GET /nodes-connect
	// before the HTTP connection is upgraded to WebSocket.
	HeaderConnectID     = "X-Molchuan-Connect-Id"
	HeaderNodeSignature = "X-Molchuan-Node-Signature"

	enrollmentTTL          = 3 * time.Minute
	awaitEnrollmentTimeout = 25 * time.Second
	connectChallengeTTL    = 30 * time.Second

	maxPendingEnrollments = 5
	enrollRateWindow      = 10 * time.Minute
	maxPerIPEnrollStarts  = 10
	maxGlobalEnrollStarts = 20

	connectRateWindow      = time.Minute
	maxPerIPConnectStarts  = 60
)

type pendingEnrollment struct {
	id          string
	code        string
	title       string
	remoteAddr  string
	expires     time.Time
	publicKey   *ecdsa.PublicKey
	spki        []byte
	fingerprint string
	challenge   []byte
	metadata    *hubv1.NodeIdentityMetadata

	proven  bool
	state   hubv1.NodeEnrollmentState
	nodeID  string
	decided chan struct{}
}

func (e *pendingEnrollment) proto() *hubv1.NodeEnrollment {
	return &hubv1.NodeEnrollment{
		Enrollment:     e.id,
		Title:          e.title,
		Code:           e.code,
		RemoteAddr:     e.remoteAddr,
		Proven:         e.proven,
		ExpireTime:     timestamppb.New(e.expires),
		Metadata:       e.metadata,
		KeyFingerprint: e.fingerprint,
	}
}

type connectChallenge struct {
	nodeID    string
	publicKey *ecdsa.PublicKey
	challenge []byte
	expires   time.Time
}

type enrollmentManager struct {
	h *Hub

	mu           sync.Mutex
	enrollments  map[string]*pendingEnrollment
	challenges   map[string]*connectChallenge
	globalStarts []time.Time
	ipStarts     map[string][]time.Time
	connectByIP  map[string][]time.Time
}

func newEnrollmentManager(h *Hub) *enrollmentManager {
	return &enrollmentManager{
		h:           h,
		enrollments: make(map[string]*pendingEnrollment),
		challenges:  make(map[string]*connectChallenge),
		ipStarts:    make(map[string][]time.Time),
		connectByIP: make(map[string][]time.Time),
	}
}

type nodeEnrollmentService struct{ m *enrollmentManager }

var _ hubv1connect.NodeEnrollmentServiceHandler = nodeEnrollmentService{}

func (s nodeEnrollmentService) StartNodeEnrollment(ctx context.Context, req *hubv1.StartNodeEnrollmentRequest) (*hubv1.StartNodeEnrollmentResponse, error) {
	if strings.TrimSpace(req.JoinKey) != "" {
		return nil, connect.NewError(connect.CodeUnimplemented, "当前版本暂不支持预授权密钥，请使用交互式注册")
	}
	if len(req.ClientNonce) < 16 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "client_nonce 长度不能少于 16 字节")
	}
	pub, err := auth.ParseP256PublicKey(req.PublicKey)
	if err != nil {
		return nil, err
	}
	meta := sanitizeMetadata(req.Metadata)
	if s.m.h.localInstanceHash != "" && meta.InstanceHash != "" && meta.InstanceHash == s.m.h.localInstanceHash {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "不能将 hub 本机节点再次注册到同一个 hub（本机已通过 local 节点接入）")
	}

	remoteAddr := auth.ClientAddr(ctx)
	now := time.Now()

	s.m.mu.Lock()
	s.m.pruneLocked(now)
	if err := s.m.checkEnrollRateLocked(now, remoteAddr); err != nil {
		s.m.mu.Unlock()
		return nil, err
	}
	hello, err := s.m.h.auth.Hello(req.ClientNonce)
	if err != nil {
		s.m.mu.Unlock()
		return nil, err
	}
	s.m.recordEnrollStartLocked(now, remoteAddr)

	title := cmp.Or(strings.TrimSpace(strings.ToValidUTF8(req.Title, "\uFFFD")), meta.Hostname, "node")
	e := &pendingEnrollment{
		id:          ids.New(),
		code:        sixDigits(),
		title:       title,
		remoteAddr:  remoteAddr,
		expires:     now.Add(enrollmentTTL),
		publicKey:   pub,
		spki:        slices.Clone(req.PublicKey),
		fingerprint: auth.KeyFingerprint(req.PublicKey),
		challenge:   randomBytes(32),
		metadata:    meta,
		state:       hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_PENDING,
		decided:     make(chan struct{}),
	}
	s.m.enrollments[e.id] = e
	s.m.publishEnrollmentsLocked()
	s.m.mu.Unlock()

	return &hubv1.StartNodeEnrollmentResponse{
		Enrollment:   e.id,
		Code:         e.code,
		ExpireTime:   timestamppb.New(e.expires),
		Challenge:    e.challenge,
		HubPublicKey: hello.PublicKey,
		HubTimestamp: hello.Timestamp,
		HubSignature: hello.Signature,
	}, nil
}

func (s nodeEnrollmentService) FinishNodeEnrollment(ctx context.Context, req *hubv1.FinishNodeEnrollmentRequest) (*hubv1.FinishNodeEnrollmentResponse, error) {
	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	s.m.pruneLocked(time.Now())
	e, ok := s.m.enrollments[req.Enrollment]
	if !ok || e.state != hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_PENDING {
		return nil, connect.NewError(connect.CodeNotFound, "注册请求已过期，请重新开始")
	}
	msg := fmt.Sprintf("molchuan-node-enroll-v1\n%s\n%s", e.id, b64(e.challenge))
	if !auth.VerifySignature(e.publicKey, msg, req.Signature) {
		return nil, connect.NewError(connect.CodePermissionDenied, "节点签名验证失败")
	}

	// Idempotent re-enrollment: if this exact node key is already registered as
	// an active reverse node, return its existing node_id immediately.
	existing, err := s.m.h.store.NodeByPublicKey(e.spki)
	if err == nil && existing.Kind == store.NodeKindReverse {
		e.proven = true
		e.state = hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED
		e.nodeID = existing.ID
		close(e.decided)
		delete(s.m.enrollments, e.id)
		s.m.publishEnrollmentsLocked()
		return &hubv1.FinishNodeEnrollmentResponse{
			State:  hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED,
			NodeId: existing.ID,
		}, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	e.proven = true
	slog.Info("a node waits for approval", "title", e.title, "host", e.metadata.Hostname,
		"os", e.metadata.Os, "arch", e.metadata.Arch, "from", e.remoteAddr,
		"code", e.code, "approve", "molchuan approve "+e.code)
	s.m.publishEnrollmentsLocked()
	return &hubv1.FinishNodeEnrollmentResponse{
		State: hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_PENDING,
	}, nil
}

func (s nodeEnrollmentService) AwaitNodeEnrollment(ctx context.Context, req *hubv1.AwaitNodeEnrollmentRequest) (*hubv1.AwaitNodeEnrollmentResponse, error) {
	s.m.mu.Lock()
	s.m.pruneLocked(time.Now())
	e, ok := s.m.enrollments[req.Enrollment]
	var expires time.Time
	if ok {
		expires = e.expires
	}
	s.m.mu.Unlock()
	if !ok {
		return &hubv1.AwaitNodeEnrollmentResponse{State: hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_EXPIRED}, nil
	}
	wait := min(awaitEnrollmentTimeout, time.Until(expires))
	if wait > 0 {
		timer := time.NewTimer(wait)
		select {
		case <-e.decided:
		case <-timer.C:
		case <-ctx.Done():
		}
		timer.Stop()
	}

	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	s.m.pruneLocked(time.Now())
	if s.m.enrollments[req.Enrollment] != e {
		return &hubv1.AwaitNodeEnrollmentResponse{State: hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_EXPIRED}, nil
	}
	res := &hubv1.AwaitNodeEnrollmentResponse{State: e.state, NodeId: e.nodeID}
	switch e.state {
	case hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED,
		hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_DENIED:
		delete(s.m.enrollments, req.Enrollment)
	}
	return res, nil
}

func (s nodeEnrollmentService) StartNodeConnect(ctx context.Context, req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
	if req.NodeId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "缺少 node_id")
	}
	if len(req.ClientNonce) < 16 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "client_nonce 长度不能少于 16 字节")
	}
	remoteAddr := auth.ClientAddr(ctx)
	now := time.Now()
	s.m.mu.Lock()
	s.m.pruneLocked(now)
	if err := s.m.checkConnectRateLocked(now, remoteAddr); err != nil {
		s.m.mu.Unlock()
		return nil, err
	}
	s.m.mu.Unlock()

	n, err := s.m.h.store.Node(req.NodeId)
	if errors.Is(err, sql.ErrNoRows) || n.Kind != store.NodeKindReverse || len(n.PublicKey) == 0 {
		return nil, connect.NewError(connect.CodeNotFound, "节点不存在或已被吊销")
	}
	if err != nil {
		return nil, err
	}
	pub, err := auth.ParseP256PublicKey(n.PublicKey)
	if err != nil {
		return nil, err
	}

	connectID := ids.New()
	challenge := randomBytes(32)
	hubMsg := fmt.Sprintf("molchuan-connect-hub-v1\n%s\n%s\n%s", connectID, b64(req.ClientNonce), b64(challenge))
	hubSig, err := s.m.h.auth.Sign(hubMsg)
	if err != nil {
		return nil, err
	}

	s.m.mu.Lock()
	s.m.challenges[connectID] = &connectChallenge{
		nodeID:    n.ID,
		publicKey: pub,
		challenge: challenge,
		expires:   now.Add(connectChallengeTTL),
	}
	s.m.mu.Unlock()

	return &hubv1.StartNodeConnectResponse{
		ConnectId:    connectID,
		Challenge:    challenge,
		HubSignature: hubSig,
	}, nil
}

// List returns pending enrollments waiting for the owner's decision.
func (m *enrollmentManager) List() []*hubv1.NodeEnrollment {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked(time.Now())
	var out []*hubv1.NodeEnrollment
	for _, e := range m.pendingLocked() {
		out = append(out, e.proto())
	}
	return out
}

// Decide approves or denies a pending enrollment by enrollment id or 6-digit code.
func (m *enrollmentManager) Decide(ref string, approve bool) (*hubv1.Node, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.pruneLocked(now)
	var e *pendingEnrollment
	for _, candidate := range m.pendingLocked() {
		if candidate.id == ref || candidate.code == ref {
			e = candidate
			break
		}
	}
	if e == nil {
		return nil, connect.NewError(connect.CodeNotFound, "没有这个节点注册请求，可能已经过期")
	}
	if !approve {
		e.state = hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_DENIED
		close(e.decided)
		m.publishEnrollmentsLocked()
		return nil, nil
	}
	if !e.proven {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "这台节点还没有完成验证，不能批准")
	}

	var protoNode *hubv1.Node
	existing, err := m.h.store.NodeByPublicKey(e.spki)
	if err == nil && existing.Kind == store.NodeKindReverse {
		e.nodeID = existing.ID
		for _, candidate := range m.h.nodes.List() {
			if candidate.Name == "nodes/"+existing.ID {
				protoNode = candidate
				break
			}
		}
	} else {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		nameSeed := cmp.Or(e.metadata.Hostname, e.title)
		n := store.Node{
			ID:             m.h.freeID(nameSeed, ""),
			Title:          e.title,
			Kind:           store.NodeKindReverse,
			PublicKey:      e.spki,
			KeyFingerprint: e.fingerprint,
		}
		if err := m.h.store.AddNode(n); err != nil {
			return nil, err
		}
		protoNode = m.h.addReverseNode(n)
		e.nodeID = n.ID
	}

	e.state = hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED
	e.expires = now.Add(enrollmentTTL)
	close(e.decided)
	m.publishEnrollmentsLocked()
	return protoNode, nil
}

// ClearNodeChallenges deletes any unused connect challenges for nodeID.
func (m *enrollmentManager) ClearNodeChallenges(nodeID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, ch := range m.challenges {
		if ch.nodeID == nodeID {
			delete(m.challenges, id)
		}
	}
}

// HandleNodeConnect verifies the one-time connect challenge and node signature
// BEFORE upgrading to WebSocket, then hands the resulting net.Conn to the
// node's ReverseDialer and blocks until the connection closes.
func (m *enrollmentManager) HandleNodeConnect(w http.ResponseWriter, r *http.Request) {
	connectID := r.Header.Get(HeaderConnectID)
	sigB64 := r.Header.Get(HeaderNodeSignature)
	if connectID == "" || sigB64 == "" {
		http.Error(w, "missing node connect credentials", http.StatusUnauthorized)
		return
	}
	ch, ok := m.consumeChallenge(connectID)
	if !ok {
		http.Error(w, "invalid or expired connect challenge", http.StatusUnauthorized)
		return
	}
	// Ensure the node was not removed between StartNodeConnect and WS upgrade.
	n, err := m.h.store.Node(ch.nodeID)
	if err != nil || n.Kind != store.NodeKindReverse {
		http.Error(w, "node revoked", http.StatusForbidden)
		return
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		http.Error(w, "malformed node signature", http.StatusForbidden)
		return
	}
	msg := fmt.Sprintf("molchuan-connect-node-v1\n%s\n%s\n%s", ch.nodeID, connectID, b64(ch.challenge))
	if !auth.VerifySignature(ch.publicKey, msg, sig) {
		http.Error(w, "invalid node signature", http.StatusForbidden)
		return
	}

	// Auth is P-256 signature headers (no cookies), and non-browser Go clients
	// do not send browser Origins.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	ws.SetReadLimit(-1)

	connCtx, connCancel := context.WithCancel(r.Context())
	rawConn := websocket.NetConn(connCtx, ws, websocket.MessageBinary)
	linkConn := newWSLinkConn(rawConn, ws, connCancel)

	if err := m.h.nodes.AcceptReverse(ch.nodeID, linkConn); err != nil {
		linkConn.Close()
		return
	}

	select {
	case <-linkConn.done:
	case <-r.Context().Done():
		linkConn.Close()
	}
}

func (m *enrollmentManager) consumeChallenge(connectID string) (*connectChallenge, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.pruneLocked(now)
	ch, ok := m.challenges[connectID]
	if !ok {
		return nil, false
	}
	// Consume atomically before returning so replay is impossible.
	delete(m.challenges, connectID)
	if now.After(ch.expires) {
		return nil, false
	}
	return ch, true
}

func (m *enrollmentManager) pendingLocked() []*pendingEnrollment {
	var out []*pendingEnrollment
	for _, e := range m.enrollments {
		if e.state == hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_PENDING {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(x, y *pendingEnrollment) int { return x.expires.Compare(y.expires) })
	return out
}

func (m *enrollmentManager) pruneLocked(now time.Time) {
	changed := false
	for id, e := range m.enrollments {
		if now.After(e.expires) {
			if e.state == hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_PENDING {
				e.state = hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_EXPIRED
				close(e.decided)
				changed = true
			}
			delete(m.enrollments, id)
		}
	}
	for id, ch := range m.challenges {
		if now.After(ch.expires) {
			delete(m.challenges, id)
		}
	}
	m.globalStarts = slices.DeleteFunc(m.globalStarts, func(t time.Time) bool { return now.Sub(t) > enrollRateWindow })
	for ip, times := range m.ipStarts {
		times = slices.DeleteFunc(times, func(t time.Time) bool { return now.Sub(t) > enrollRateWindow })
		if len(times) == 0 {
			delete(m.ipStarts, ip)
		} else {
			m.ipStarts[ip] = times
		}
	}
	for ip, times := range m.connectByIP {
		times = slices.DeleteFunc(times, func(t time.Time) bool { return now.Sub(t) > connectRateWindow })
		if len(times) == 0 {
			delete(m.connectByIP, ip)
		} else {
			m.connectByIP[ip] = times
		}
	}
	if changed {
		m.publishEnrollmentsLocked()
	}
}

func (m *enrollmentManager) checkEnrollRateLocked(now time.Time, ip string) error {
	if len(m.pendingLocked()) >= maxPendingEnrollments ||
		len(m.globalStarts) >= maxGlobalEnrollStarts ||
		len(m.ipStarts[ip]) >= maxPerIPEnrollStarts {
		return connect.NewError(connect.CodeResourceExhausted, "节点注册请求太多，请稍后再试")
	}
	return nil
}

func (m *enrollmentManager) recordEnrollStartLocked(now time.Time, ip string) {
	m.globalStarts = append(m.globalStarts, now)
	m.ipStarts[ip] = append(m.ipStarts[ip], now)
}

func (m *enrollmentManager) checkConnectRateLocked(now time.Time, ip string) error {
	if len(m.connectByIP[ip]) >= maxPerIPConnectStarts {
		return connect.NewError(connect.CodeResourceExhausted, "节点连接握手过于频繁，请稍后再试")
	}
	m.connectByIP[ip] = append(m.connectByIP[ip], now)
	return nil
}

func (m *enrollmentManager) publishEnrollmentsLocked() {
	var list []*hubv1.NodeEnrollment
	for _, e := range m.pendingLocked() {
		list = append(list, e.proto())
	}
	m.h.publish(&hubv1.Event{
		Kind: &hubv1.Event_NodeEnrollments{
			NodeEnrollments: &hubv1.NodeEnrollmentsChanged{Enrollments: list},
		},
	})
}

func sanitizeMetadata(in *hubv1.NodeIdentityMetadata) *hubv1.NodeIdentityMetadata {
	if in == nil {
		return &hubv1.NodeIdentityMetadata{}
	}
	clean := func(s string) string { return strings.TrimSpace(strings.ToValidUTF8(s, "\uFFFD")) }
	return &hubv1.NodeIdentityMetadata{
		Hostname:     clean(in.Hostname),
		Os:           clean(in.Os),
		Arch:         clean(in.Arch),
		User:         clean(in.User),
		Version:      clean(in.Version),
		InstanceHash: clean(in.InstanceHash),
	}
}

// wsLinkConn binds a websocket.NetConn's lifecycle to its context and signals
// HandleNodeConnect when the connection closes so the HTTP handler returns.
type wsLinkConn struct {
	net.Conn
	ws     *websocket.Conn
	cancel context.CancelFunc
	once   sync.Once
	done   chan struct{}
}

func newWSLinkConn(c net.Conn, ws *websocket.Conn, cancel context.CancelFunc) *wsLinkConn {
	return &wsLinkConn{Conn: c, ws: ws, cancel: cancel, done: make(chan struct{})}
}

func (c *wsLinkConn) Close() error {
	var err error
	c.once.Do(func() {
		c.cancel()
		err = c.Conn.Close()
		_ = c.ws.CloseNow()
		close(c.done)
	})
	return err
}

func (h *Hub) addReverseNode(n store.Node) *hubv1.Node {
	return h.nodes.AddWithMeta(h.ctx, n.ID, n.Title, h.reverseDialer(), nodes.NodeMeta{
		KeyFingerprint: n.KeyFingerprint,
		LastSeen:       n.LastSeen,
		OnSeen: func(t time.Time) {
			if err := h.store.UpdateNodeLastSeen(n.ID, t); err != nil {
				slog.Warn("record node last_seen", "node", n.ID, "err", err)
			}
		},
	})
}

func (h *Hub) reverseDialer() *nodes.ReverseDialer {
	return nodes.NewReverseDialer(h.expectedNodeBuild)
}

func computeInstanceHash(hostname, root string) string {
	if root == "" {
		return ""
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	sum := sha256.Sum256([]byte(hostname + "\n" + filepath.ToSlash(filepath.Clean(abs))))
	return hex.EncodeToString(sum[:])
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func sixDigits() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	return fmt.Sprintf("%06d", n.Int64())
}
