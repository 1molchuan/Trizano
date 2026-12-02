package hub_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
)

// TestCommitteeDiscussionThroughHub runs a full committee discussion through a
// real hub and node daemon using fakeclaude, fakecodex, and fakeacp (opencode),
// covering blind answers, cross-examination, and chair synthesis.
func TestCommitteeDiscussionThroughHub(t *testing.T) {
	bin := t.TempDir()
	build(t, filepath.Join(bin, "molchuan-node"+exe), "../cmd/molchuan-node")
	build(t, filepath.Join(bin, "claude"+exe), "./testdata/fakeclaude")
	build(t, filepath.Join(bin, "codex"+exe), "./testdata/fakecodex")
	build(t, filepath.Join(bin, "opencode"+exe), "./testdata/fakeacp")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/local"))

	workspaces := nodev1connect.NewWorkspaceServiceClient(th.client("/nodes/local"))
	wsRes, err := workspaces.CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{
		Path:  t.TempDir(),
		Title: "discussion-ws",
	})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/local"))
	created, err := sessions.CreateSession(th.ctx, &nodev1.CreateSessionRequest{
		Workspace: wsRes.Workspace.Name,
		Agent:     "discussion",
		Title:     "三方圆桌会诊",
		Text:      "请评估是否把实时事件流改为单连接多路复用。",
		Discussion: &nodev1.DiscussionConfig{
			Preset:    "committee",
			MaxRounds: 2, // 1 blind + 1 cross-examine + chair synthesis
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "Claude 架构师", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "Codex 工程师", Agent: "codex", Role: "member"},
				{Id: "p3", Name: "OpenCode 审阅者", Agent: "opencode", Role: "member"},
			},
			ChairParticipantId: "p1",
		},
	})
	if err != nil {
		t.Fatalf("CreateSession(discussion): %v", err)
	}
	roomName := created.Session.Name

	waitFor(t, th.events, "committee discussion turn ended", turnEnded(roomName))
	waitFor(t, th.events, "committee discussion idle", sessionIdle(roomName))

	view, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: roomName})
	if err != nil {
		t.Fatalf("GetSessionView: %v", err)
	}
	if view.Session.State != nodev1.SessionState_SESSION_STATE_IDLE {
		t.Fatalf("room state = %v (err=%q), want IDLE", view.Session.State, view.Session.Error)
	}

	var blindCount, crossCount, synthCount, progressCount int
	var synthParticipant string
	blindAgents := make(map[string]bool)
	crossAgents := make(map[string]bool)

	for _, it := range view.Items {
		if e := it.GetDiscussion(); e != nil {
			switch e.Kind {
			case nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_BLIND:
				blindCount++
				blindAgents[e.Agent] = true
			case nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_CROSS_EXAMINE:
				crossCount++
				crossAgents[e.Agent] = true
			case nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS:
				synthCount++
				synthParticipant = e.ParticipantId
			}
		}
		if it.GetDiscussionProgress() != nil {
			progressCount++
		}
	}

	if blindCount != 3 || !blindAgents["claude"] || !blindAgents["codex"] || !blindAgents["opencode"] {
		t.Fatalf("blind entries = %d (%v), want 3 covering claude/codex/opencode", blindCount, blindAgents)
	}
	if crossCount != 3 || !crossAgents["claude"] || !crossAgents["codex"] || !crossAgents["opencode"] {
		t.Fatalf("cross-examine entries = %d (%v), want 3 covering claude/codex/opencode", crossCount, crossAgents)
	}
	if synthCount != 1 || synthParticipant != "p1" {
		t.Fatalf("synthesis count=%d participant=%q, want 1 from p1", synthCount, synthParticipant)
	}
	if progressCount < 3 {
		t.Fatalf("progress cards = %d, want at least 3 (blind, cross, synthesis)", progressCount)
	}

	// Verify all 3 participant child sessions are bound and linked to the room.
	for _, p := range view.Session.GetDiscussion().GetParticipants() {
		if p.Session == "" {
			t.Errorf("participant %s has empty bound session", p.Id)
		}
	}
	list, err := sessions.ListSessions(th.ctx, &nodev1.ListSessionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	childCount := 0
	for _, s := range list.Sessions {
		if s.GetParent().GetSession() == roomName {
			childCount++
		}
	}
	if childCount != 3 {
		t.Fatalf("bound child sessions = %d, want 3", childCount)
	}

	// Verify discussion room did NOT double-count into usage_records.
	usage := nodev1connect.NewUsageServiceClient(th.client("/nodes/local"))
	uRes, err := usage.QueryUsage(th.ctx, &nodev1.QueryUsageRequest{})
	if err != nil {
		t.Fatalf("QueryUsage: %v", err)
	}
	for _, rec := range uRes.Records {
		if rec.Agent == "discussion" {
			t.Fatalf("unexpected usage_record for discussion session: %+v", rec)
		}
	}
}

// TestDiscussionApprovalBubblingThroughHub verifies that a participant's tool
// approval prompt bubbles into the discussion room as a proxy Prompt and
// answering it on the discussion room unblocks the discussion to completion.
func TestDiscussionApprovalBubblingThroughHub(t *testing.T) {
	bin := t.TempDir()
	build(t, filepath.Join(bin, "molchuan-node"+exe), "../cmd/molchuan-node")
	build(t, filepath.Join(bin, "claude"+exe), "./testdata/fakeclaude")
	build(t, filepath.Join(bin, "codex"+exe), "./testdata/fakecodex")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/local"))

	workspaces := nodev1connect.NewWorkspaceServiceClient(th.client("/nodes/local"))
	wsRes, err := workspaces.CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{
		Path:  t.TempDir(),
		Title: "approval-ws",
	})
	if err != nil {
		t.Fatal(err)
	}

	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/local"))
	created, err := sessions.CreateSession(th.ctx, &nodev1.CreateSessionRequest{
		Workspace: wsRes.Workspace.Name,
		Agent:     "discussion",
		Title:     "审批冒泡测试",
		// "run" triggers fakeclaude's Bash approval prompt.
		Text: "please run a quick check",
		Discussion: &nodev1.DiscussionConfig{
			Preset:    "committee",
			MaxRounds: 1,
			Participants: []*nodev1.DiscussionParticipant{
				{Id: "p1", Name: "Claude", Agent: "claude", Role: "member"},
				{Id: "p2", Name: "Codex", Agent: "codex", Role: "member"},
			},
			ChairParticipantId: "p2",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	roomName := created.Session.Name

	var proxyID string
	waitFor(t, th.events, "proxy prompt bubbled to discussion room", func(ev *hubv1.Event) bool {
		items := ev.GetNodeEvent().GetEvent().GetItems()
		if items.GetSession() != roomName {
			return false
		}
		for _, it := range items.GetUpsert() {
			p := it.GetPrompt()
			if p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING && strings.HasPrefix(p.Title, "[Claude]") {
				proxyID = it.Id
				return true
			}
		}
		return false
	})

	if _, err := sessions.AnswerPrompt(th.ctx, &nodev1.AnswerPromptRequest{
		Session: roomName,
		Item:    proxyID,
		Option:  "allow",
	}); err != nil {
		t.Fatalf("AnswerPrompt on discussion room: %v", err)
	}

	waitFor(t, th.events, "discussion idle after approval", sessionIdle(roomName))
	view, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: roomName})
	if err != nil {
		t.Fatal(err)
	}
	if view.Session.Attention {
		t.Fatal("discussion room still has Attention=true after answering proxy prompt")
	}
	var sawSynth bool
	for _, it := range view.Items {
		if e := it.GetDiscussion(); e != nil && e.Kind == nodev1.DiscussionEntryKind_DISCUSSION_ENTRY_KIND_SYNTHESIS {
			sawSynth = true
		}
	}
	if !sawSynth {
		t.Fatal("expected chair synthesis after approval unblocked Claude")
	}
}

// TestDiscussCLIViaParentWatchThroughHub verifies an agent using the injected
// CLI (`discuss start --watch` and `discuss read`) receives a watch callback
// once the discussion room finishes synthesis.
func TestDiscussCLIViaParentWatchThroughHub(t *testing.T) {
	bin := t.TempDir()
	build(t, filepath.Join(bin, "molchuan-node"+exe), "../cmd/molchuan-node")
	build(t, filepath.Join(bin, "claude"+exe), "./testdata/fakeclaude")
	build(t, filepath.Join(bin, "codex"+exe), "./testdata/fakecodex")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/local"))

	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/local"))
	parentName := createSession(t, th, "local",
		"molchuan-cli: discuss start --preset committee --title CLIDisc --max-rounds 1 --participant claude --participant codex --watch --topic 对比两种缓存方案")
	waitFor(t, th.events, "parent initial turn ended", turnEnded(parentName))

	var roomSession string
	waitFor(t, th.events, "parent resumed with discussion watch callback", func(ev *hubv1.Event) bool {
		items := ev.GetNodeEvent().GetEvent().GetItems()
		if items.GetSession() != parentName {
			return false
		}
		for _, it := range items.GetUpsert() {
			if u := it.GetUser(); u != nil && len(u.WatchCallbacks) > 0 && u.WatchCallbacks[0].Title == "CLIDisc" {
				roomSession = u.WatchCallbacks[0].Session
				return u.WatchCallbacks[0].Outcome == nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED
			}
		}
		return false
	})
	waitFor(t, th.events, "parent idle after watch callback", sessionIdle(parentName))

	if _, err := sessions.SendMessage(th.ctx, &nodev1.SendMessageRequest{
		Session: parentName,
		Text:    "molchuan-cli: discuss read " + roomSession,
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "parent discuss read turn ended", turnEnded(parentName))
	view, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: parentName})
	if err != nil {
		t.Fatal(err)
	}
	var sawSynthesisJSON bool
	for _, it := range view.Items {
		if txt := it.GetText(); txt != nil && strings.Contains(txt.Text, `"preset": "committee"`) && strings.Contains(txt.Text, `"synthesis":`) {
			sawSynthesisJSON = true
		}
	}
	if !sawSynthesisJSON {
		t.Fatalf("expected discuss read JSON with synthesis, items=%+v", view.Items)
	}
}
