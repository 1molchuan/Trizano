package node

import (
	"context"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"golang.org/x/net/http2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// Stop has a running daemon exit and returns at once when none runs.
func TestStop(t *testing.T) {
	// No login shell, agents or home of the user's.
	t.Setenv("SHELL", "/bin/false")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	layout := Layout{Root: t.TempDir()}
	if err := Stop(t.Context(), layout); err != nil {
		t.Fatalf("stop without a daemon: %v", err)
	}

	served := make(chan error, 1)
	go func() { served <- Serve(context.Background(), layout) }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if conn, err := dial(layout); err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the daemon did not start")
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := Stop(ctx, layout); err != nil {
		t.Fatal(err)
	}
	if running, err := daemonRunning(layout); err != nil || running {
		t.Errorf("running %v, %v", running, err)
	}
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the daemon still serves")
	}
}

func TestShutdownRequiresOwnerChannel(t *testing.T) {
	t.Setenv("SHELL", "/bin/false")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	// Non-owner h2c path (same ServeConnOpts as ReverseConnector) must deny Shutdown.
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	n, err := Open(ctx, Layout{Root: t.TempDir()}, stop)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		clientConn.Close()
		serverConn.Close()
	})
	h2 := &http2.Server{}
	go h2.ServeConn(serverConn, &http2.ServeConnOpts{
		Context:    ctx,
		Handler:    n.Handler(),
		BaseConfig: &http.Server{},
	})

	cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(clientConn)
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	sys := nodev1connect.NewSystemServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: cc}, "http://node")))

	if _, err := sys.Shutdown(t.Context(), &nodev1.ShutdownRequest{}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("Shutdown over non-owner h2c: err = %v, want PermissionDenied", err)
	}
	if ctx.Err() != nil {
		t.Fatal("node context cancelled after rejected Shutdown")
	}

	// Owner unix socket path must accept Shutdown.
	layout := Layout{Root: t.TempDir()}
	served := make(chan error, 1)
	go func() { served <- Serve(context.Background(), layout) }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if conn, err := dial(layout); err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the daemon did not start")
		}
	}
	if err := Stop(t.Context(), layout); err != nil {
		t.Fatalf("Stop via owner socket: %v", err)
	}
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("daemon did not exit after owner Shutdown")
	}
}

func TestOrchSocketIsolationAndCLICopy(t *testing.T) {
	t.Setenv("SHELL", "/bin/false")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	// 1. In-process Node handlers: OrchHandler serves /internal/orch/* only;
	// main Handler (shared with reverse connections) does NOT serve /internal/orch/*.
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	n, err := Open(ctx, Layout{Root: t.TempDir()}, stop)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	h2Do := func(h http.Handler, req *http.Request) *http.Response {
		t.Helper()
		cConn, sConn := net.Pipe()
		t.Cleanup(func() {
			cConn.Close()
			sConn.Close()
		})
		go (&http2.Server{}).ServeConn(sConn, &http2.ServeConnOpts{
			Context:    ctx,
			Handler:    h,
			BaseConfig: &http.Server{},
		})
		cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(cConn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cc.Close() })
		resp, err := (&http.Client{Transport: cc}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}

	tok := n.sessions.IssueToken("sessions/test-orch", 0)

	// Valid token on OrchHandler -> 200.
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://node/internal/orch/nodes.list", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+tok)
	if resp := h2Do(n.OrchHandler(), req); resp.StatusCode != http.StatusOK {
		t.Fatalf("OrchHandler /internal/orch/nodes.list: status = %d, want 200", resp.StatusCode)
	}

	// SystemService/GetInfo on OrchHandler -> 404.
	req, _ = http.NewRequestWithContext(t.Context(), http.MethodPost, "http://node"+nodev1connect.SystemServiceGetInfoProcedure, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if resp := h2Do(n.OrchHandler(), req); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("OrchHandler GetInfo: status = %d, want 404", resp.StatusCode)
	}

	// /internal/orch/nodes.list on main Handler (reverse connection path) -> 404.
	req, _ = http.NewRequestWithContext(t.Context(), http.MethodPost, "http://node/internal/orch/nodes.list", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+tok)
	if resp := h2Do(n.Handler(), req); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("main Handler /internal/orch/nodes.list: status = %d, want 404", resp.StatusCode)
	}

	// 2. Full daemon Serve: creates orch/molchuan-node copy and serves orch/s.sock.
	layout := Layout{Root: t.TempDir()}
	serveCtx, serveCancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- Serve(serveCtx, layout) }()
	t.Cleanup(func() {
		serveCancel()
		<-served
	})

	var orchConn *net.UnixConn
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: layout.OrchSocket(), Net: "unix"})
		if err == nil {
			orchConn = c
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("orch socket %s did not appear: %v", layout.OrchSocket(), err)
		}
	}
	defer orchConn.Close()

	info, err := os.Stat(layout.OrchCLI())
	if err != nil {
		t.Fatalf("OrchCLI missing: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("OrchCLI perm = %o, want 0700", info.Mode().Perm())
	}

	orchCC, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(orchConn)
	if err != nil {
		t.Fatal(err)
	}
	defer orchCC.Close()
	orchHTTP := &http.Client{Transport: orchCC}

	// Calling SystemService/GetInfo over orch/s.sock must return 404.
	req, _ = http.NewRequestWithContext(t.Context(), http.MethodPost, "http://node"+nodev1connect.SystemServiceGetInfoProcedure, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := orchHTTP.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("orch/s.sock GetInfo: status = %d, want 404", resp.StatusCode)
	}

	// Calling /internal/orch/nodes.list over orch/s.sock reaches orchHandler (401 without token, not 404).
	req, _ = http.NewRequestWithContext(t.Context(), http.MethodPost, "http://node/internal/orch/nodes.list", strings.NewReader("{}"))
	resp, err = orchHTTP.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("orch/s.sock /internal/orch/nodes.list without token: status = %d, want 401", resp.StatusCode)
	}

	// Calling /internal/orch/nodes.list over run/node.sock returns 404.
	ownerConn, err := dial(layout)
	if err != nil {
		t.Fatal(err)
	}
	defer ownerConn.Close()
	ownerCC, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(ownerConn)
	if err != nil {
		t.Fatal(err)
	}
	defer ownerCC.Close()
	req, _ = http.NewRequestWithContext(t.Context(), http.MethodPost, "http://node/internal/orch/nodes.list", strings.NewReader("{}"))
	resp, err = (&http.Client{Transport: ownerCC}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("run/node.sock /internal/orch/nodes.list: status = %d, want 404", resp.StatusCode)
	}
}
