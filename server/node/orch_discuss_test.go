package node

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestOrchForbidsMutationsForReadOnlyAndDiscussionParticipants(t *testing.T) {
	root := t.TempDir()
	wsDir := t.TempDir()
	log := newAgentLog()
	n := openNode(t, root, log)
	defer n.Close()

	ws, err := n.workspaces.create(wsDir, "ws")
	if err != nil {
		t.Fatal(err)
	}
	target, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: ws.Name,
		Agent:     "one",
		Title:     "target",
	})
	if err != nil {
		t.Fatal(err)
	}
	readOnlySess, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: ws.Name,
		Agent:     "one",
		Title:     "readonly-caller",
		ReadOnly:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Create a discussion room (idle) and a child session whose parent is that room
	// (even with ReadOnly=false, e.g., an editable review participant).
	room, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: ws.Name,
		Agent:     session.DiscussionAgentID,
		Title:     "room",
		Discussion: &nodev1.DiscussionConfig{
			Preset: "committee",
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "A", Agent: "one", Role: "member"},
				{Id: "p2", Name: "B", Agent: "one", Role: "member"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	participantSess, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: ws.Name,
		Agent:     "one",
		Title:     "discussion-child",
		ReadOnly:  false,
		Parent: &nodev1.SessionParent{
			NodeId:  n.sessions.LocalNodeID(),
			Session: room.Name,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	h := orchHandler{n: n}
	mutations := []struct {
		method string
		body   any
	}{
		{orch.MethodDelegateStart, orch.DelegateStartRequest{Agent: "one", Task: "do something"}},
		{orch.MethodDiscussStart, orch.DiscussStartRequest{Topic: "topic"}},
		{orch.MethodDiscussPost, orch.DiscussPostRequest{Session: room.Name, Text: "hi"}},
		{orch.MethodDiscussStop, orch.DiscussStopRequest{Session: room.Name}},
		{orch.MethodThreadSend, orch.ThreadSendRequest{Session: target.Name, Text: "hi"}},
		{orch.MethodThreadAnswer, orch.ThreadAnswerRequest{Session: target.Name, ItemID: "p1", Option: "allow"}},
		{orch.MethodThreadCancel, orch.ThreadCancelRequest{Session: target.Name}},
		{orch.MethodThreadWatch, orch.ThreadWatchRequest{Session: target.Name}},
	}
	readOnlyMethods := []struct {
		method string
		body   any
	}{
		{orch.MethodNodesList, struct{}{}},
		{orch.MethodThreadList, orch.ThreadListRequest{}},
		{orch.MethodThreadRead, orch.ThreadReadRequest{Session: target.Name}},
		{orch.MethodThreadWatches, struct{}{}},
		{orch.MethodThreadUnwatch, orch.ThreadUnwatchRequest{Session: target.Name}},
		{orch.MethodDiscussRead, orch.DiscussReadRequest{Session: room.Name}},
	}

	for _, caller := range []struct {
		name string
		sess string
	}{
		{"read_only_session", readOnlySess.Name},
		{"discussion_participant", participantSess.Name},
	} {
		t.Run(caller.name, func(t *testing.T) {
			for _, tc := range mutations {
				raw, _ := json.Marshal(tc.body)
				_, err := h.dispatch(t.Context(), session.CallerClaims{Session: caller.sess}, tc.method, bytes.NewReader(raw))
				if connect.CodeOf(err) != connect.CodePermissionDenied {
					t.Errorf("%s -> %v, want CodePermissionDenied", tc.method, err)
				}
			}
			for _, tc := range readOnlyMethods {
				raw, _ := json.Marshal(tc.body)
				if _, err := h.dispatch(t.Context(), session.CallerClaims{Session: caller.sess}, tc.method, bytes.NewReader(raw)); err != nil {
					t.Errorf("readonly method %s failed: %v", tc.method, err)
				}
			}
		})
	}

	// Verify HTTP entrypoint (shared by CLI and MCP) returns 403 permission_denied.
	tok := n.sessions.IssueToken(readOnlySess.Name, 0)
	mux := http.NewServeMux()
	mux.Handle("POST /internal/orch/{method}", h)
	raw, _ := json.Marshal(orch.DelegateStartRequest{Agent: "one", Task: "hi"})
	req := httptest.NewRequest(http.MethodPost, "/internal/orch/"+orch.MethodDelegateStart, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("HTTP status = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}
}
