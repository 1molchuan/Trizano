package node

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
)

func TestValidateHubURL(t *testing.T) {
	okCases := []struct {
		raw      string
		insecure bool
		want     string
	}{
		{"https://hub.example.com", false, "https://hub.example.com"},
		{"https://hub.example.com/", false, "https://hub.example.com"},
		{"HTTPS://Hub.Example.COM:443/", false, "https://hub.example.com"},
		{"http://localhost:47900", false, "http://localhost:47900"},
		{"http://127.0.0.1:47900", false, "http://127.0.0.1:47900"},
		{"http://[::1]:47900", false, "http://[::1]:47900"},
		{"http://192.168.1.10:47900", true, "http://192.168.1.10:47900"},
		{"http://192.168.1.10:80", true, "http://192.168.1.10"},
	}
	for _, tc := range okCases {
		got, err := ValidateHubURL(tc.raw, tc.insecure)
		if err != nil || got != tc.want {
			t.Errorf("ValidateHubURL(%q, %v) = (%q, %v), want (%q, nil)", tc.raw, tc.insecure, got, err, tc.want)
		}
	}

	badCases := []struct {
		raw      string
		insecure bool
	}{
		{"http://192.168.1.10:47900", false},
		{"http://hub.example.com", false},
		{"ws://hub.example.com", false},
		{"https://hub.example.com/extra", false},
		{"https://hub.example.com?foo=bar", false},
		{"https://hub.example.com#frag", false},
	}
	for _, tc := range badCases {
		if got, err := ValidateHubURL(tc.raw, tc.insecure); err == nil {
			t.Errorf("ValidateHubURL(%q, %v) = %q, want error", tc.raw, tc.insecure, got)
		}
	}
}

type fakeEnrollServer struct {
	hubv1connect.UnimplementedNodeEnrollmentServiceHandler
	onStartEnroll  func(*hubv1.StartNodeEnrollmentRequest) (*hubv1.StartNodeEnrollmentResponse, error)
	onStartConnect func(*hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error)
}

func (f *fakeEnrollServer) StartNodeEnrollment(_ context.Context, req *hubv1.StartNodeEnrollmentRequest) (*hubv1.StartNodeEnrollmentResponse, error) {
	if f.onStartEnroll != nil {
		return f.onStartEnroll(req)
	}
	return nil, connect.NewError(connect.CodeUnimplemented, "unimplemented")
}

func (f *fakeEnrollServer) StartNodeConnect(_ context.Context, req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
	return f.onStartConnect(req)
}

func newFakeHub(t *testing.T, svc *fakeEnrollServer, wsHandler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := connect.NewServer()
	hubv1connect.RegisterNodeEnrollmentServiceHandler(server, svc)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	mux.HandleFunc("GET /nodes-connect", wsHandler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newNodeKey(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return key, spki
}

func TestReverseConnectorRejectsBadHubSignature(t *testing.T) {
	_, pinnedSPKI := newNodeKey(t)
	wrongKey, _ := newNodeKey(t)
	nodeKey, _ := newNodeKey(t)

	var wsHits atomic.Int32
	var startHits atomic.Int32
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	srv := newFakeHub(t, &fakeEnrollServer{
		onStartConnect: func(req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
			if startHits.Add(1) >= 2 {
				cancel()
			}
			ch := nodeauth.RandomBytes(32)
			cid := "conn-1"
			sig, err := nodeauth.Sign(wrongKey, nodeauth.ConnectHubMessage(cid, req.ClientNonce, ch))
			if err != nil {
				return nil, err
			}
			return &hubv1.StartNodeConnectResponse{
				ConnectId:    cid,
				Challenge:    ch,
				HubSignature: sig,
			}, nil
		},
	}, func(w http.ResponseWriter, r *http.Request) {
		wsHits.Add(1)
		http.Error(w, "should not be reached", http.StatusInternalServerError)
	})

	var mu sync.Mutex
	var lastErr error
	c := &ReverseConnector{
		Config:     HubConfig{Origin: srv.URL, HubPublicKey: pinnedSPKI, NodeID: "n1"},
		Key:        nodeKey,
		HTTPClient: srv.Client(),
		MinBackoff: 10 * time.Millisecond,
		MaxBackoff: 20 * time.Millisecond,
		OnState: func(st ConnectState, err error) {
			if err != nil {
				mu.Lock()
				lastErr = err
				mu.Unlock()
			}
		},
	}
	c.Run(ctx, http.NotFoundHandler())
	if wsHits.Load() != 0 {
		t.Fatalf("WS endpoint was dialed %d times despite invalid hub signature", wsHits.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if lastErr == nil {
		t.Fatal("expected hub signature verification error")
	}
}

func TestReverseConnectorRevokedVsTransientErrors(t *testing.T) {
	hubKey, hubSPKI := newNodeKey(t)
	nodeKey, _ := newNodeKey(t)

	signConnect := func(req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
		ch := nodeauth.RandomBytes(32)
		cid := "conn-1"
		sig, _ := nodeauth.Sign(hubKey, nodeauth.ConnectHubMessage(cid, req.ClientNonce, ch))
		return &hubv1.StartNodeConnectResponse{
			ConnectId:    cid,
			Challenge:    ch,
			HubSignature: sig,
		}, nil
	}

	// Explicit revocations MUST enter REVOKED immediately.
	t.Run("NOT_FOUND from StartNodeConnect revokes", func(t *testing.T) {
		var calls atomic.Int32
		srv := newFakeHub(t, &fakeEnrollServer{
			onStartConnect: func(*hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
				calls.Add(1)
				return nil, connect.NewError(connect.CodeNotFound, "revoked")
			},
		}, http.NotFound)

		c := &ReverseConnector{
			Config:     HubConfig{Origin: srv.URL, HubPublicKey: hubSPKI, NodeID: "n1"},
			Key:        nodeKey,
			HTTPClient: srv.Client(),
			MinBackoff: 10 * time.Millisecond,
		}
		if st := c.Run(t.Context(), http.NotFoundHandler()); st != ConnectStateRevoked {
			t.Fatalf("final state = %v, want REVOKED", st)
		}
		if calls.Load() != 1 {
			t.Fatalf("expected 1 attempt before REVOKED, got %d", calls.Load())
		}
	})

	t.Run("HTTP 403 with X-Molchuan-Revoked: 1 revokes", func(t *testing.T) {
		var calls atomic.Int32
		srv := newFakeHub(t, &fakeEnrollServer{
			onStartConnect: func(req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
				calls.Add(1)
				return signConnect(req)
			},
		}, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(nodeauth.HeaderRevoked, "1")
			http.Error(w, "revoked", http.StatusForbidden)
		})

		c := &ReverseConnector{
			Config:     HubConfig{Origin: srv.URL, HubPublicKey: hubSPKI, NodeID: "n1"},
			Key:        nodeKey,
			HTTPClient: srv.Client(),
			MinBackoff: 10 * time.Millisecond,
		}
		if st := c.Run(t.Context(), http.NotFoundHandler()); st != ConnectStateRevoked {
			t.Fatalf("final state = %v, want REVOKED", st)
		}
		if calls.Load() != 1 {
			t.Fatalf("expected 1 attempt before REVOKED, got %d", calls.Load())
		}
	})

	// Issue #2: Transient / proxy errors MUST retry instead of entering REVOKED!
	transientStatuses := []struct {
		name   string
		status int
	}{
		{"WAF 403 without revoked header", http.StatusForbidden},
		{"Proxy 401 without revoked header", http.StatusUnauthorized},
		{"Expired challenge 409 Conflict", http.StatusConflict},
		{"Transient 500", http.StatusInternalServerError},
	}
	for _, tc := range transientStatuses {
		t.Run(tc.name+" retries instead of revoking", func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var calls atomic.Int32
			srv := newFakeHub(t, &fakeEnrollServer{
				onStartConnect: func(req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
					if calls.Add(1) >= 2 {
						cancel()
					}
					return signConnect(req)
				},
			}, func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "transient", tc.status)
			})

			c := &ReverseConnector{
				Config:     HubConfig{Origin: srv.URL, HubPublicKey: hubSPKI, NodeID: "n1"},
				Key:        nodeKey,
				HTTPClient: srv.Client(),
				MinBackoff: 10 * time.Millisecond,
				MaxBackoff: 15 * time.Millisecond,
			}
			st := c.Run(ctx, http.NotFoundHandler())
			if st == ConnectStateRevoked {
				t.Fatalf("%s entered REVOKED instead of retrying!", tc.name)
			}
			if calls.Load() < 2 {
				t.Fatalf("expected at least 2 retry attempts, got %d", calls.Load())
			}
		})
	}
}

// TestReverseConnectorRejectsMITMInnerTLS verifies Issue #4 from the node side:
// even if a MITM forwards a legitimately signed StartNodeConnect response and
// upgrades the WebSocket, the node refuses any peer that cannot complete inner
// TLS 1.3 with the pinned hub private key, and never serves handler traffic.
func TestReverseConnectorRejectsMITMInnerTLS(t *testing.T) {
	realHubKey, realHubSPKI := newNodeKey(t)
	mitmKey, _ := newNodeKey(t)
	mitmCert, err := nodeauth.SelfSignedCert(mitmKey, "mitm-hub")
	if err != nil {
		t.Fatal(err)
	}
	nodeKey, nodeSPKI := newNodeKey(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var attempts atomic.Int32
	var handlerHits atomic.Int32

	srv := newFakeHub(t, &fakeEnrollServer{
		onStartConnect: func(req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
			if attempts.Add(1) >= 2 {
				cancel()
			}
			// MITM replays a valid StartNodeConnect response from the real hub.
			ch := nodeauth.RandomBytes(32)
			cid := "mitm-conn"
			sig, _ := nodeauth.Sign(realHubKey, nodeauth.ConnectHubMessage(cid, req.ClientNonce, ch))
			return &hubv1.StartNodeConnectResponse{
				ConnectId:    cid,
				Challenge:    ch,
				HubSignature: sig,
			}, nil
		},
	}, func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		// MITM tries to terminate inner TLS with its own key (does not possess realHubKey).
		raw := websocket.NetConn(r.Context(), ws, websocket.MessageBinary)
		tlsMITM := tls.Server(raw, nodeauth.ServerTLSConfig(mitmCert, nodeSPKI))
		_ = tlsMITM.HandshakeContext(r.Context())
		_ = tlsMITM.Close()
	})

	c := &ReverseConnector{
		Config:     HubConfig{Origin: srv.URL, HubPublicKey: realHubSPKI, NodeID: "n1"},
		Key:        nodeKey,
		HTTPClient: srv.Client(),
		MinBackoff: 10 * time.Millisecond,
		MaxBackoff: 20 * time.Millisecond,
	}
	c.Run(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerHits.Add(1)
	}))
	if handlerHits.Load() != 0 {
		t.Fatalf("node handler served %d requests over MITM inner TLS!", handlerHits.Load())
	}
}

// TestJoinPinningCorruptConfigAndServeReadOnlyKey covers Issues #8 and #9.
func TestJoinPinningCorruptConfigAndServeReadOnlyKey(t *testing.T) {
	// Issue #9: ServeWithOptions(Connect: true) with hub.json present but missing
	// node_key.pem MUST fail without silently generating a new key file.
	t.Run("serve --connect never silently generates node_key.pem", func(t *testing.T) {
		layout := Layout{Root: t.TempDir()}
		_, hubSPKI := newNodeKey(t)
		if err := SaveHubConfig(layout.HubConfig(), HubConfig{
			Origin:       "https://hub.example",
			HubPublicKey: hubSPKI,
			NodeID:       "box-1",
		}); err != nil {
			t.Fatal(err)
		}
		err := ServeWithOptions(t.Context(), layout, ServeOptions{Connect: true})
		if err == nil {
			t.Fatal("ServeWithOptions(Connect: true) succeeded without node_key.pem")
		}
		if _, statErr := os.Stat(layout.Key()); !os.IsNotExist(statErr) {
			t.Fatalf("ServeWithOptions unexpectedly created %s (stat err=%v)", layout.Key(), statErr)
		}
	})

	// Issue #9: Join fails loudly on corrupt hub.json instead of silently overwriting it.
	t.Run("Join fails on corrupt hub.json", func(t *testing.T) {
		layout := Layout{Root: t.TempDir()}
		if err := os.WriteFile(layout.HubConfig(), []byte("{corrupt json"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Join(t.Context(), layout, JoinOptions{HubURL: "http://127.0.0.1:47900"})
		if err == nil {
			t.Fatal("Join silently ignored corrupt hub.json")
		}
	})

	// Issue #8: Join refuses switching to a different hub key even at a new origin URL.
	t.Run("Join refuses hub key change even on different origin", func(t *testing.T) {
		layout := Layout{Root: t.TempDir()}
		_, hubASPKI := newNodeKey(t)
		hubBKey, hubBSPKI := newNodeKey(t)
		if err := SaveHubConfig(layout.HubConfig(), HubConfig{
			Origin:       "https://hub-a.example",
			HubPublicKey: hubASPKI,
			NodeID:       "box-a",
		}); err != nil {
			t.Fatal(err)
		}

		srvB := newFakeHub(t, &fakeEnrollServer{
			onStartEnroll: func(req *hubv1.StartNodeEnrollmentRequest) (*hubv1.StartNodeEnrollmentResponse, error) {
				ts := time.Now().Unix()
				sig, _ := nodeauth.Sign(hubBKey, nodeauth.HelloMessage(req.ClientNonce, ts))
				return &hubv1.StartNodeEnrollmentResponse{
					Enrollment:   "enr-b",
					Code:         "123456",
					Challenge:    nodeauth.RandomBytes(32),
					HubPublicKey: hubBSPKI,
					HubTimestamp: ts,
					HubSignature: sig,
				}, nil
			},
		}, http.NotFound)

		_, err := Join(t.Context(), layout, JoinOptions{
			HubURL:     srvB.URL,
			HTTPClient: srvB.Client(),
		})
		if err == nil {
			t.Fatal("Join allowed switching to a different Hub key without clearing hub.json")
		}
	})
}

func TestJitterRangeAndHubConfigPersistence(t *testing.T) {
	base := time.Second
	for range 100 {
		j := jitter(base)
		if j < 750*time.Millisecond || j > 1250*time.Millisecond {
			t.Fatalf("jitter(%v) = %v out of ±25%% bounds", base, j)
		}
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "hub.json")
	want := HubConfig{Origin: "https://hub.example", HubPublicKey: []byte("spki"), NodeID: "home-pc"}
	if err := SaveHubConfig(path, want); err != nil {
		t.Fatalf("SaveHubConfig: %v", err)
	}
	got, err := LoadHubConfig(path)
	if err != nil {
		t.Fatalf("LoadHubConfig: %v", err)
	}
	if got.Origin != want.Origin || got.NodeID != want.NodeID || string(got.HubPublicKey) != string(want.HubPublicKey) {
		t.Fatalf("round-trip mismatch: %+v != %+v", got, want)
	}
}

func TestServeAutoStartsReverseConnector(t *testing.T) {
	t.Setenv("SHELL", "/bin/false")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	_, hubSPKI := newNodeKey(t)
	connected := make(chan string, 1)
	srv := newFakeHub(t, &fakeEnrollServer{
		onStartConnect: func(req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
			select {
			case connected <- req.NodeId:
			default:
			}
			return nil, connect.NewError(connect.CodeUnavailable, "testing")
		},
	}, http.NotFound)

	layout := Layout{Root: t.TempDir()}
	if _, _, err := nodeauth.LoadOrCreateKey(layout.Key()); err != nil {
		t.Fatal(err)
	}
	if err := SaveHubConfig(layout.HubConfig(), HubConfig{
		Origin:       srv.URL,
		HubPublicKey: hubSPKI,
		NodeID:       "auto-box",
	}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, layout) }()

	select {
	case got := <-connected:
		if got != "auto-box" {
			t.Errorf("StartNodeConnect node_id = %q, want auto-box", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not automatically start reverse connector when hub.json exists")
	}

	cancel()
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("Serve returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("Serve did not exit after cancel")
	}

	// Deprecated Connect: true without hub.json is a no-op and serves normally.
	noHubLayout := Layout{Root: t.TempDir()}
	ctx2, cancel2 := context.WithCancel(t.Context())
	served2 := make(chan error, 1)
	go func() { served2 <- ServeWithOptions(ctx2, noHubLayout, ServeOptions{Connect: true}) }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if conn, err := dial(noHubLayout); err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ServeWithOptions(Connect: true) without hub.json did not start")
		}
	}
	cancel2()
	if err := <-served2; err != nil {
		t.Errorf("ServeWithOptions(Connect: true) without hub.json returned %v", err)
	}
}
