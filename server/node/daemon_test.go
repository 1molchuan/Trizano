package node

import (
	"context"
	"net"
	"net/http"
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
