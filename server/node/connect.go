package node

import (
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"
	"golang.org/x/net/http2"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
)

const (
	defaultPingInterval   = 30 * time.Second
	defaultPingTimeout    = 10 * time.Second
	defaultMinBackoff     = time.Second
	defaultMaxBackoff     = 30 * time.Second
	defaultStableAfter    = 60 * time.Second
	innerTLSHandshakeWait = 15 * time.Second
)

// ConnectState is the lifecycle state of a reverse node's outbound connection.
type ConnectState string

const (
	ConnectStateDisconnected ConnectState = "DISCONNECTED"
	ConnectStateHandshaking  ConnectState = "HANDSHAKING"
	ConnectStateConnected    ConnectState = "CONNECTED"
	ConnectStateRevoked      ConnectState = "REVOKED"
)

// ReverseConnector maintains an outbound WebSocket carrying an inner pinned-key
// TLS 1.3 mutual tunnel and h2c to one entry.
type ReverseConnector struct {
	// Origin is where the entry is reached.
	Origin string
	// EntryKey is the entry's identity key, SPKI DER, which the handshake
	// pins.
	EntryKey []byte
	// NodeID is the id the node connects under.
	NodeID       string
	Key          *ecdsa.PrivateKey
	HTTPClient   *http.Client
	PingInterval time.Duration
	PingTimeout  time.Duration
	MinBackoff   time.Duration
	MaxBackoff   time.Duration
	StableAfter  time.Duration
	OnState      func(ConnectState, error)
}

var errRevoked = errors.New("节点已被 Hub 移除或吊销，停止重连；如需重新接入请重新运行 molchuan-node join")

// Run connects to the hub and serves handler over inner mTLS + h2c until ctx
// ends or the hub explicitly confirms the node is revoked.
func (c *ReverseConnector) Run(ctx context.Context, handler http.Handler) ConnectState {
	hubPub, err := nodeauth.ParseP256PublicKey(c.EntryKey)
	if err != nil {
		c.setState(ConnectStateRevoked, fmt.Errorf("入口公钥无效: %w", err))
		return ConnectStateRevoked
	}
	nodeCert, err := nodeauth.SelfSignedCert(c.Key, "molchuan-node")
	if err != nil {
		c.setState(ConnectStateDisconnected, fmt.Errorf("生成节点 TLS 证书失败: %w", err))
		return ConnectStateDisconnected
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	pingInterval := c.PingInterval
	if pingInterval <= 0 {
		pingInterval = defaultPingInterval
	}
	pingTimeout := c.PingTimeout
	if pingTimeout <= 0 {
		pingTimeout = defaultPingTimeout
	}
	minBackoff := c.MinBackoff
	if minBackoff <= 0 {
		minBackoff = defaultMinBackoff
	}
	maxBackoff := c.MaxBackoff
	if maxBackoff <= 0 {
		maxBackoff = defaultMaxBackoff
	}
	stableAfter := c.StableAfter
	if stableAfter <= 0 {
		stableAfter = defaultStableAfter
	}

	enrollClient := hubv1connect.NewNodeEnrollmentServiceClient(
		connect.NewClient(connecthttp.NewTransport(httpClient, c.Origin)),
	)
	wsURL := wsConnectURL(c.Origin)
	h2 := &http2.Server{}

	backoff := minBackoff
	for ctx.Err() == nil {
		connectedAt, err := c.connectOnce(ctx, enrollClient, httpClient, wsURL, hubPub, nodeCert, h2, handler, pingInterval, pingTimeout)
		if errors.Is(err, errRevoked) {
			c.setState(ConnectStateRevoked, err)
			slog.Error(err.Error(), "node", c.NodeID, "hub", c.Origin)
			return ConnectStateRevoked
		}
		if ctx.Err() != nil {
			c.setState(ConnectStateDisconnected, nil)
			return ConnectStateDisconnected
		}
		c.setState(ConnectStateDisconnected, err)
		if !connectedAt.IsZero() && time.Since(connectedAt) >= stableAfter {
			backoff = minBackoff
		}
		delay := jitter(backoff)
		slog.Warn("reverse connection ended; reconnecting", "node", c.NodeID, "hub", c.Origin, "err", err, "retry_in", delay.Round(time.Millisecond))
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return ConnectStateDisconnected
		}
		backoff = min(backoff*2, maxBackoff)
	}
	return ConnectStateDisconnected
}

func (c *ReverseConnector) connectOnce(
	ctx context.Context,
	enrollClient hubv1connect.NodeEnrollmentServiceClient,
	httpClient *http.Client,
	wsURL string,
	hubPub *ecdsa.PublicKey,
	nodeCert tls.Certificate,
	h2 *http2.Server,
	handler http.Handler,
	pingInterval, pingTimeout time.Duration,
) (connectedAt time.Time, err error) {
	c.setState(ConnectStateHandshaking, nil)

	clientNonce := nodeauth.RandomBytes(32)
	startRes, err := enrollClient.StartNodeConnect(ctx, &hubv1.StartNodeConnectRequest{
		NodeId:      c.NodeID,
		ClientNonce: clientNonce,
	})
	if err != nil {
		// Only CodeNotFound from StartNodeConnect is an explicit hub-confirmed
		// revocation. Proxy/WAF 403s (PermissionDenied), 5xx, and network errors
		// are transient and retried with backoff.
		if connect.CodeOf(err) == connect.CodeNotFound {
			return time.Time{}, fmt.Errorf("%w (%v)", errRevoked, err)
		}
		return time.Time{}, err
	}

	if !nodeauth.Verify(hubPub, nodeauth.ConnectHubMessage(startRes.ConnectId, clientNonce, startRes.Challenge), startRes.HubSignature) {
		return time.Time{}, errors.New("Hub 身份签名验证失败，拒绝连接（可能存在中间人攻击或 Hub 密钥已变更）")
	}

	nodeMsg := nodeauth.ConnectNodeMessage(c.NodeID, startRes.ConnectId, startRes.Challenge, c.EntryKey)
	nodeSig, err := nodeauth.Sign(c.Key, nodeMsg)
	if err != nil {
		return time.Time{}, err
	}

	dialCtx, dialCancel := context.WithTimeout(ctx, 20*time.Second)
	ws, resp, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
		HTTPClient: httpClient,
		HTTPHeader: http.Header{
			nodeauth.HeaderConnectID:     {startRes.ConnectId},
			nodeauth.HeaderNodeSignature: {nodeauth.B64(nodeSig)},
		},
	})
	dialCancel()
	if err != nil {
		// Enter REVOKED strictly when the hub confirms revocation via
		// X-Molchuan-Revoked: 1. Expired challenges (409), proxy/WAF 403s, and
		// 5xx errors stay retryable.
		if resp != nil && resp.StatusCode == http.StatusForbidden && resp.Header.Get(nodeauth.HeaderRevoked) == "1" {
			return time.Time{}, fmt.Errorf("%w (HTTP %d)", errRevoked, resp.StatusCode)
		}
		return time.Time{}, err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(-1)

	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	// Bind the pinned hub and node keys cryptographically to the WebSocket byte
	// stream via TLS 1.3 mutual authentication before serving any HTTP/2 frames.
	rawConn := websocket.NetConn(connCtx, ws, websocket.MessageBinary)
	tlsConn := tls.Client(rawConn, nodeauth.ClientTLSConfig(nodeCert, c.EntryKey))
	hsCtx, hsCancel := context.WithTimeout(connCtx, innerTLSHandshakeWait)
	hsErr := tlsConn.HandshakeContext(hsCtx)
	hsCancel()
	if hsErr != nil {
		_ = tlsConn.Close()
		return time.Time{}, fmt.Errorf("反向通道双向 TLS 校验失败（可能存在中间人拦截）: %w", hsErr)
	}

	pingDone := make(chan struct{})
	go func() {
		defer close(pingDone)
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-connCtx.Done():
				return
			case <-ticker.C:
				pCtx, pCancel := context.WithTimeout(connCtx, pingTimeout)
				pErr := ws.Ping(pCtx)
				pCancel()
				if pErr != nil {
					slog.Warn("reverse websocket ping failed", "node", c.NodeID, "err", pErr)
					connCancel()
					_ = ws.CloseNow()
					return
				}
			}
		}
	}()

	connectedAt = time.Now()
	c.setState(ConnectStateConnected, nil)
	slog.Info("connected to hub", "node", c.NodeID, "hub", c.Origin)

	h2.ServeConn(tlsConn, &http2.ServeConnOpts{
		Context:    connCtx,
		Handler:    handler,
		BaseConfig: &http.Server{},
	})
	connCancel()
	_ = tlsConn.Close()
	_ = ws.CloseNow()
	<-pingDone
	return connectedAt, errors.New("connection closed")
}

func (c *ReverseConnector) setState(st ConnectState, err error) {
	if c.OnState != nil {
		c.OnState(st, err)
	}
}

func wsConnectURL(origin string) string {
	switch {
	case strings.HasPrefix(origin, "https://"):
		return "wss://" + strings.TrimPrefix(origin, "https://") + "/nodes-connect"
	case strings.HasPrefix(origin, "http://"):
		return "ws://" + strings.TrimPrefix(origin, "http://") + "/nodes-connect"
	default:
		return origin + "/nodes-connect"
	}
}

// jitter applies ±25% random jitter to d.
func jitter(d time.Duration) time.Duration {
	factor := 0.75 + rand.Float64()*0.5
	return time.Duration(float64(d) * factor)
}
