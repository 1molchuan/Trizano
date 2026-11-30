package node

import (
	"context"
	"testing"
	"time"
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
