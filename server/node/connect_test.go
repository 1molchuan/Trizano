package node

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
)

func TestValidateHubURL(t *testing.T) {
	okCases := []struct {
		raw      string
		insecure bool
		want     string
	}{
		{"https://hub.example.com", false, "https://hub.example.com"},
		{"https://hub.example.com/", false, "https://hub.example.com"},
		{"http://localhost:47900", false, "http://localhost:47900"},
		{"http://127.0.0.1:47900", false, "http://127.0.0.1:47900"},
		{"http://[::1]:47900", false, "http://[::1]:47900"},
		{"http://192.168.1.10:47900", true, "http://192.168.1.10:47900"},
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
	onStartConnect func(*hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error)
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
	pinnedKey, pinnedSPKI := newNodeKey(t)
	_ = pinnedKey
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
			ch := randomBytes(32)
			cid := "conn-1"
			msg := fmt.Sprintf("molchuan-connect-hub-v1\n%s\n%s\n%s", cid, b64(req.ClientNonce), b64(ch))
			sig, err := signMessage(wrongKey, msg)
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

func TestReverseConnectorRevokedStopsReconnecting(t *testing.T) {
	hubKey, hubSPKI := newNodeKey(t)
	nodeKey, _ := newNodeKey(t)

	t.Run("NOT_FOUND from StartNodeConnect", func(t *testing.T) {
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

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(fmt.Sprintf("HTTP %d from /nodes-connect", status), func(t *testing.T) {
			var calls atomic.Int32
			srv := newFakeHub(t, &fakeEnrollServer{
				onStartConnect: func(req *hubv1.StartNodeConnectRequest) (*hubv1.StartNodeConnectResponse, error) {
					calls.Add(1)
					ch := randomBytes(32)
					cid := "conn-revoked"
					msg := fmt.Sprintf("molchuan-connect-hub-v1\n%s\n%s\n%s", cid, b64(req.ClientNonce), b64(ch))
					sig, _ := signMessage(hubKey, msg)
					return &hubv1.StartNodeConnectResponse{
						ConnectId:    cid,
						Challenge:    ch,
						HubSignature: sig,
					}, nil
				},
			}, func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "revoked", status)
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
	}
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
