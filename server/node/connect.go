package node

import (
	"context"
	"crypto/ecdsa"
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
)

const (
	headerConnectID     = "X-Molchuan-Connect-Id"
	headerNodeSignature = "X-Molchuan-Node-Signature"

	defaultPingInterval = 30 * time.Second
	defaultPingTimeout  = 10 * time.Second
	defaultMinBackoff   = time.Second
	defaultMaxBackoff   = 30 * time.Second
	defaultStableAfter  = 60 * time.Second
)

// ConnectState is the lifecycle state of a reverse node's outbound connection.
type ConnectState string

const (
	ConnectStateDisconnected ConnectState = "DISCONNECTED"
	ConnectStateHandshaking  ConnectState = "HANDSHAKING"
	ConnectStateConnected    ConnectState = "CONNECTED"
	ConnectStateRevoked      ConnectState = "REVOKED"
)

// ReverseConnector maintains an outbound WebSocket carrying h2c to the hub
// specified in hub.json, verifying the pinned hub key on every handshake.
type ReverseConnector struct {
	Config       HubConfig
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

// Run connects to the hub and serves handler over h2c until ctx ends or the
// hub permanently revokes the node (401/403/NOT_FOUND).
func (c *ReverseConnector) Run(ctx context.Context, handler http.Handler) ConnectState {
	hubPub, err := parseP256PublicKey(c.Config.HubPublicKey)
	if err != nil {
		c.setState(ConnectStateRevoked, fmt.Errorf("hub.json 中的 Hub 公钥无效: %w", err))
		return ConnectStateRevoked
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
		connect.NewClient(connecthttp.NewTransport(httpClient, c.Config.Origin)),
	)
	wsURL := wsConnectURL(c.Config.Origin)
	h2 := &http2.Server{}

	backoff := minBackoff
	for ctx.Err() == nil {
		connectedAt, err := c.connectOnce(ctx, enrollClient, httpClient, wsURL, hubPub, h2, handler, pingInterval, pingTimeout)
		if errors.Is(err, errRevoked) {
			c.setState(ConnectStateRevoked, err)
			slog.Error(err.Error(), "node", c.Config.NodeID, "hub", c.Config.Origin)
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
		slog.Warn("reverse connection ended; reconnecting", "node", c.Config.NodeID, "hub", c.Config.Origin, "err", err, "retry_in", delay.Round(time.Millisecond))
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
	h2 *http2.Server,
	handler http.Handler,
	pingInterval, pingTimeout time.Duration,
) (connectedAt time.Time, err error) {
	c.setState(ConnectStateHandshaking, nil)

	clientNonce := randomBytes(32)
	startRes, err := enrollClient.StartNodeConnect(ctx, &hubv1.StartNodeConnectRequest{
		NodeId:      c.Config.NodeID,
		ClientNonce: clientNonce,
	})
	if err != nil {
		switch connect.CodeOf(err) {
		case connect.CodeNotFound, connect.CodePermissionDenied, connect.CodeUnauthenticated:
			return time.Time{}, fmt.Errorf("%w (%v)", errRevoked, err)
		default:
			return time.Time{}, err
		}
	}

	hubMsg := fmt.Sprintf("molchuan-connect-hub-v1\n%s\n%s\n%s", startRes.ConnectId, b64(clientNonce), b64(startRes.Challenge))
	if !verifySignature(hubPub, hubMsg, startRes.HubSignature) {
		return time.Time{}, errors.New("Hub 身份签名验证失败，拒绝连接（可能存在中间人攻击或 Hub 密钥已变更）")
	}

	nodeMsg := fmt.Sprintf("molchuan-connect-node-v1\n%s\n%s\n%s", c.Config.NodeID, startRes.ConnectId, b64(startRes.Challenge))
	nodeSig, err := signMessage(c.Key, nodeMsg)
	if err != nil {
		return time.Time{}, err
	}

	dialCtx, dialCancel := context.WithTimeout(ctx, 20*time.Second)
	ws, resp, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
		HTTPClient: httpClient,
		HTTPHeader: http.Header{
			headerConnectID:     {startRes.ConnectId},
			headerNodeSignature: {b64(nodeSig)},
		},
	})
	dialCancel()
	if err != nil {
		if resp != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
			return time.Time{}, fmt.Errorf("%w (HTTP %d)", errRevoked, resp.StatusCode)
		}
		return time.Time{}, err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(-1)

	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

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
					slog.Warn("reverse websocket ping failed", "node", c.Config.NodeID, "err", pErr)
					connCancel()
					_ = ws.CloseNow()
					return
				}
			}
		}
	}()

	connectedAt = time.Now()
	c.setState(ConnectStateConnected, nil)
	slog.Info("connected to hub", "node", c.Config.NodeID, "hub", c.Config.Origin)

	netConn := websocket.NetConn(connCtx, ws, websocket.MessageBinary)
	h2.ServeConn(netConn, &http2.ServeConnOpts{
		Context:    connCtx,
		Handler:    handler,
		BaseConfig: &http.Server{},
	})
	connCancel()
	_ = netConn.Close()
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
