// Package desktop defines the interfaces that internal/standalone and
// internal/forward implement for the desktop shell (cmd/trizano).
package desktop

import (
	"context"

	"github.com/coder/websocket"

	"github.com/1molchuan/trizano/desktop-go/internal/store"
)

// Standalone manages the in-process local Hub and its companion trizano-h3
// helper (internal/standalone.New(dataDir, resourceDir)).
type Standalone interface {
	Status(cfg store.StandaloneConfig) store.StandaloneStatus
	// Start launches the in-process Hub on port (falling back to nearby ports
	// if busy) and returns the bound port. ctx bounds startup only; the Hub
	// keeps running until Stop is called. Calling Start with the already
	// running (port, listenAll) is a no-op returning that port.
	Start(ctx context.Context, port uint16, listenAll bool) (uint16, error)
	// Stop shuts down the in-process Hub and blocks until its listener and
	// data-dir lock are released.
	Stop()
	// StopNode stops the standalone local node daemon.
	StopNode(ctx context.Context) error
	// AutoApprove approves a pending 6-digit pairing code against the running
	// in-process Hub.
	AutoApprove(ctx context.Context, code string) error
	// RunningTurns returns the count of sessions currently running on the
	// standalone local node (0 when standalone is stopped or unreachable).
	RunningTurns(ctx context.Context) int
}

// ForwardEntry is an active preview port forward.
type ForwardEntry struct {
	Node string `json:"node"`
	Port uint16 `json:"port"`
}

// TunnelDialFunc opens a PreviewService.Dial WebSocket tunnel to the active
// hub for node.
type TunnelDialFunc func(ctx context.Context, node string) (*websocket.Conn, error)

// Forwards manages loopback TCP listeners forwarding 127.0.0.1:<port> through
// PreviewService.Dial WebSocket tunnels (internal/forward.New()).
type Forwards interface {
	// List returns active forwards (non-nil empty slice when none are active).
	List() []ForwardEntry
	Start(node string, port uint16, dial TunnelDialFunc) (ForwardEntry, error)
	Stop(port uint16)
	StopAll()
}
