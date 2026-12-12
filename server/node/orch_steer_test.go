package node

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/orch"
	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/session"
)

// steerDriver's turns run until the test ends, and its conns take steered
// text, as Claude's and Codex's do.
type steerDriver struct {
	holdDriver
	mu      sync.Mutex
	steered []string
}

func (d *steerDriver) Start(context.Context, driver.Spec) (driver.Conn, error) {
	return &steerConn{holdConn: holdConn{events: make(chan driver.Event)}, d: d}, nil
}

type steerConn struct {
	holdConn
	d *steerDriver
}

func (c *steerConn) Steer(in driver.Input) error {
	c.d.mu.Lock()
	defer c.d.mu.Unlock()
	c.d.steered = append(c.d.steered, in.Text)
	return nil
}

// A thread send to a session mid-turn waits after that turn, and with Steer
// goes into it.
func TestThreadSendSteersIntoTheRunningTurn(t *testing.T) {
	drv := &steerDriver{}
	n, err := open(t.Context(), Layout{Root: t.TempDir()}, func() {}, map[string]factory{
		"hold": func(string) driver.Driver { return drv },
	}, []string{"hold"})
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	waitProbed(t, n, "hold")
	ws, err := n.workspaces.create(t.TempDir(), "ws")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: ws.Name, Agent: "hold", Title: "parent"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: ws.Name, Agent: "hold", Text: "start", Parent: &nodev1.SessionParent{Session: parent.Name}})
	if err != nil {
		t.Fatal(err)
	}
	send := func(req orch.ThreadSendRequest) {
		t.Helper()
		body, _ := json.Marshal(req)
		if _, err := (orchHandler{n: n}).dispatch(t.Context(), session.CallerClaims{Session: parent.Name}, orch.MethodThreadSend, bytes.NewReader(body)); err != nil {
			t.Fatal(err)
		}
	}
	send(orch.ThreadSendRequest{Session: child.Name, Text: "after this turn"})
	send(orch.ThreadSendRequest{Session: child.Name, Text: "turn left", Steer: true})

	s, err := n.sessions.Get(child.Name)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if snap.LastPromptTime != nil {
		t.Fatalf("thread send counted as a human message at %v", snap.LastPromptTime)
	}
	queued := []string{}
	for _, q := range snap.GetQueuedMessages() {
		queued = append(queued, q.GetText())
	}
	drv.mu.Lock()
	steered := slices.Clone(drv.steered)
	drv.mu.Unlock()
	if !slices.Equal(queued, []string{"after this turn"}) || !slices.Equal(steered, []string{"turn left"}) {
		t.Fatalf("queued %q, steered %q", queued, steered)
	}
}
