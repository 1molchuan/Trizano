package hub_test

import (
	"net/http"
	"strings"
	"testing"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
)

func TestOrchestrationThroughHub(t *testing.T) {
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/local"))

	// External hub proxy must block /nodes/{id}/internal/* with 403.
	req, _ := http.NewRequestWithContext(th.ctx, http.MethodPost, th.url+"/nodes/local/internal/orch/nodes.list", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+th.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("external access to /internal/orch got status %d, want 403", resp.StatusCode)
	}

	// Start a parent session that delegates a watched child session via the real injected CLI.
	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/local"))
	parentName := createSession(t, th, "local", "molchuan-cli: delegate start --agent claude --task-name ChildAudit --watch --task sub_work")
	waitFor(t, th.events, "parent initial turn ended", turnEnded(parentName))
	initialView, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: parentName})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range initialView.Items {
		if txt := it.GetText(); txt != nil && strings.HasPrefix(txt.Text, "cli-err:") {
			t.Fatalf("fakeclaude CLI call failed: %s", txt.Text)
		}
	}

	// Child finishes sub_work and watch resumes parent with WatchCallbacks.
	waitFor(t, th.events, "parent resumed with watch callback", func(ev *hubv1.Event) bool {
		items := ev.GetNodeEvent().GetEvent().GetItems()
		if items.GetSession() != parentName {
			return false
		}
		for _, it := range items.GetUpsert() {
			if u := it.GetUser(); u != nil && len(u.WatchCallbacks) > 0 {
				return u.WatchCallbacks[0].Title == "ChildAudit"
			}
		}
		return false
	})
	waitFor(t, th.events, "parent idle after watch callback", sessionIdle(parentName))

	// Verify child session has parent linkage.
	list, err := sessions.ListSessions(th.ctx, &nodev1.ListSessionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var child *nodev1.Session
	for _, s := range list.Sessions {
		if s.GetParent().GetSession() == parentName {
			child = s
		}
	}
	if child == nil || child.Title != "ChildAudit" || child.Parent.NodeId != "local" {
		t.Fatalf("expected child session linked to %s, got %+v", parentName, list.Sessions)
	}

	// Verify node->hub OpenControlBridge works via `molchuan-node nodes`.
	if _, err := sessions.SendMessage(th.ctx, &nodev1.SendMessageRequest{
		Session: parentName,
		Text:    "molchuan-cli: nodes",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "nodes command completed", turnEnded(parentName))
	nodesView, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: parentName})
	if err != nil {
		t.Fatal(err)
	}
	var sawLocalNodeJSON bool
	for _, it := range nodesView.Items {
		if txt := it.GetText(); txt != nil && strings.Contains(txt.Text, `"localNodeId": "local"`) && strings.Contains(txt.Text, `"id": "local"`) {
			sawLocalNodeJSON = true
		}
	}
	if !sawLocalNodeJSON {
		t.Fatalf("expected OpenControlBridge `nodes` output containing local node, got %+v", nodesView.Items)
	}

	// Verify max_hops = 1 fail-closed enforcement: a remote-delegated child
	// (HopCount=1) cannot delegate across nodes again.
	hopChildRes, err := sessions.CreateSession(th.ctx, &nodev1.CreateSessionRequest{
		Workspace: child.Workspace,
		Agent:     "claude",
		Title:     "RemoteChild",
		Parent: &nodev1.SessionParent{
			NodeId:   "other-box",
			Session:  "sessions/p0",
			HopCount: 1,
		},
		Text: "molchuan-cli: delegate start --node other-box --agent claude --task grand_child",
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "hop child turn ended", turnEnded(hopChildRes.Session.Name))
	hopView, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: hopChildRes.Session.Name})
	if err != nil {
		t.Fatal(err)
	}
	var sawHopDenied bool
	for _, it := range hopView.Items {
		if txt := it.GetText(); txt != nil && strings.HasPrefix(txt.Text, "cli-err:") && strings.Contains(txt.Text, "跨节点委派最多允许 1 跳") {
			sawHopDenied = true
		}
	}
	if !sawHopDenied {
		t.Fatalf("expected remote child cross-node delegation to be rejected by max_hops=1, items=%+v", hopView.Items)
	}

	// Test deterministic zero-LLM HandoffSession via Hub OrchestrationService.
	orchAPI := hubv1connect.NewOrchestrationServiceClient(th.client(""))
	handed, err := orchAPI.HandoffSession(th.ctx, &hubv1.HandoffSessionRequest{
		SourceNode:    "local",
		SourceSession: parentName,
		TargetNode:    "local",
		TargetAgent:   "claude",
	})
	if err != nil {
		t.Fatalf("HandoffSession: %v", err)
	}
	if handed.TargetNode != "local" || handed.Session.GetHandoff().GetSourceSession() != parentName {
		t.Fatalf("handed = %+v", handed)
	}
	if !strings.Contains(handed.Session.Handoff.Preview, "<handoff_context>") {
		t.Fatalf("missing handoff preview: %q", handed.Session.Handoff.Preview)
	}
	// Sending a message to the handed-off session injects <handoff_context> to the agent while keeping UI clean.
	if _, err := sessions.SendMessage(th.ctx, &nodev1.SendMessageRequest{Session: handed.Session.Name, Text: "follow up"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "handed-off turn ended", turnEnded(handed.Session.Name))
	view, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: handed.Session.Name})
	if err != nil {
		t.Fatal(err)
	}
	var sawEchoWithContext bool
	for _, it := range view.Items {
		if u := it.GetUser(); u != nil && strings.Contains(u.Text, "<handoff_context>") {
			t.Fatalf("UI user message leaked raw handoff context: %q", u.Text)
		}
		if txt := it.GetText(); txt != nil && strings.Contains(txt.Text, "<handoff_context>") && strings.Contains(txt.Text, "follow up") {
			sawEchoWithContext = true
		}
	}
	if !sawEchoWithContext {
		t.Fatalf("agent did not receive <handoff_context> on first message, items=%+v", view.Items)
	}
}

// TestHandoffLongSession hands off a session whose timeline is longer than
// the 4 MiB a client reads in one message: the hub asks the node for no more
// of the session than it needs.
func TestHandoffLongSession(t *testing.T) {
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/local"))
	// Four turns of 700 KiB, which the agent echoes: 5.6 MiB in all.
	long := strings.Repeat("a long answer. ", 700<<10/15)
	name := createSession(t, th, "local", long)
	waitFor(t, th.events, "first turn", turnEnded(name))
	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/local"))
	for range 3 {
		if _, err := sessions.SendMessage(th.ctx, &nodev1.SendMessageRequest{Session: name, Text: long}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, th.events, "another turn", turnEnded(name))
	}

	handed, err := hubv1connect.NewOrchestrationServiceClient(th.client("")).HandoffSession(th.ctx, &hubv1.HandoffSessionRequest{
		SourceNode:    "local",
		SourceSession: name,
		TargetAgent:   "claude",
	})
	if err != nil {
		t.Fatalf("HandoffSession: %v", err)
	}
	if handed.Session.GetHandoff().GetSourceSession() != name {
		t.Errorf("handed off %v", handed.Session)
	}
}
