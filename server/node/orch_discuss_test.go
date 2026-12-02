package node

import (
	"bytes"
	"encoding/json"
	"testing"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/orch"
	"github.com/1molchuan/1molchuan-code/server/node/session"
)

func TestDiscussStopRejectsNonDiscussionSession(t *testing.T) {
	root := t.TempDir()
	wsDir := t.TempDir()
	log := newAgentLog()
	n := openNode(t, root, log)
	defer n.Close()

	ws, err := n.workspaces.create(wsDir, "ws")
	if err != nil {
		t.Fatal(err)
	}
	normal, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: ws.Name,
		Agent:     "one",
		Title:     "regular",
	})
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(orch.DiscussStopRequest{Session: normal.Name})
	h := orchHandler{n: n}
	_, err = h.dispatch(t.Context(), session.CallerClaims{
		Session: normal.Name,
	}, orch.MethodDiscussStop, bytes.NewReader(body))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("discuss.stop on non-discussion session = %v, want CodeInvalidArgument", err)
	}
}
