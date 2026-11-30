package session

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/store"
)

type staticWS string

func (w staticWS) Path(string) (string, error) { return string(w), nil }

func openTestMgr(t *testing.T, dbPath string, d *fakeDriver) *Manager {
	t.Helper()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m, err := NewManager(context.Background(), st, func(*nodev1.Event) {}, staticWS(t.TempDir()), nil, map[string]driver.Driver{"fake": d}, []string{"fake"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	m.SetLocalNodeID("local")
	m.SetCLIEnv("/usr/bin/molchuan-node", "/tmp/node.sock")
	return m
}

func waitIdle(t *testing.T, m *Manager, name string) *nodev1.GetSessionViewResponse {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s, err := m.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		v, err := s.View(context.Background(), 0)
		if err != nil {
			t.Fatal(err)
		}
		if v.Session.State == nodev1.SessionState_SESSION_STATE_IDLE {
			return v
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("session %s did not become idle", name)
	return nil
}

func TestWatchCoalescesAndWakesParentWhenIdle(t *testing.T) {
	ctx := context.Background()
	d := &fakeDriver{catalog: testCatalog()}
	m := openTestMgr(t, filepath.Join(t.TempDir(), "state.db"), d)

	// Start parent in a long-running turn so it is busy when children finish.
	parent, err := m.Create(ctx, &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake", Text: "long"})
	if err != nil {
		t.Fatal(err)
	}
	child1, err := m.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w1", Agent: "fake", Title: "Audit auth",
		Parent: &nodev1.SessionParent{NodeId: "local", Session: parent.Name},
		Text:   "long",
	})
	if err != nil {
		t.Fatal(err)
	}
	child2, err := m.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w1", Agent: "fake", Title: "Audit db",
		Parent: &nodev1.SessionParent{NodeId: "local", Session: parent.Name},
		Text:   "long",
	})
	if err != nil {
		t.Fatal(err)
	}

	w1, err := m.Watch(ctx, &nodev1.WatchSessionRequest{Session: child1.Name, NotifyNodeId: "local", NotifySession: parent.Name})
	if err != nil || w1.State != nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_WATCHING {
		t.Fatalf("watch1 = %+v, err=%v", w1, err)
	}
	w2, err := m.Watch(ctx, &nodev1.WatchSessionRequest{Session: child2.Name, NotifyNodeId: "local", NotifySession: parent.Name})
	if err != nil || w2.State != nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_WATCHING {
		t.Fatalf("watch2 = %+v, err=%v", w2, err)
	}

	// Both children finish while parent is still busy.
	d.conn(1).emit(driver.TurnEnded{})
	d.conn(2).emit(driver.TurnEnded{})
	waitIdle(t, m, child1.Name)
	waitIdle(t, m, child2.Name)

	// Now finish parent's turn -> watch callbacks must coalesce into one wakeup turn.
	d.conn(0).emit(driver.TurnEnded{})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ps, _ := m.Get(parent.Name)
		view, _ := ps.View(ctx, 0)
		for _, it := range view.Items {
			if u := it.GetUser(); u != nil && len(u.WatchCallbacks) == 2 {
				if u.WatchCallbacks[0].Title != "Audit auth" || u.WatchCallbacks[1].Title != "Audit db" {
					t.Fatalf("unexpected callbacks: %+v", u.WatchCallbacks)
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("parent did not receive coalesced watch callbacks")
}

func TestWatchShortCircuitsTerminalAndNeedsInput(t *testing.T) {
	ctx := context.Background()
	d := &fakeDriver{catalog: testCatalog()}
	m := openTestMgr(t, filepath.Join(t.TempDir(), "state.db"), d)

	parent, _ := m.Create(ctx, &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake", Text: "hello"})
	waitIdle(t, m, parent.Name)

	doneChild, _ := m.Create(ctx, &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake", Text: "quick"})
	waitIdle(t, m, doneChild.Name)

	res, err := m.Watch(ctx, &nodev1.WatchSessionRequest{Session: doneChild.Name, NotifySession: parent.Name})
	if err != nil || res.State != nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_ALREADY_TERMINAL {
		t.Fatalf("already terminal watch = %+v, err=%v", res, err)
	}

	askChild, _ := m.Create(ctx, &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake", Text: "long"})
	d.conn(2).emit(driver.Upsert{Item: &nodev1.Item{
		Id: "q1",
		Body: &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
			Kind:  nodev1.PromptKind_PROMPT_KIND_QUESTION,
			State: nodev1.PromptState_PROMPT_STATE_PENDING,
			Title: "Pick one",
			Questions: []*nodev1.PromptQuestion{{
				Question: "Color?",
				Choices:  []*nodev1.PromptChoice{{Label: "Red"}},
			}},
		}},
	}})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		res, err = m.Watch(ctx, &nodev1.WatchSessionRequest{Session: askChild.Name, NotifySession: parent.Name})
		if err == nil && res.State == nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_ALREADY_NEEDS_INPUT {
			if len(res.PendingQuestions) != 1 || res.PendingQuestions[0].ItemId != "q1" {
				t.Fatalf("pending questions = %+v", res.PendingQuestions)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("expected ALREADY_NEEDS_INPUT, got %+v err=%v", res, err)
}

func TestHandoffLazyInjectionAndCleanTimeline(t *testing.T) {
	ctx := context.Background()
	d := &fakeDriver{catalog: testCatalog()}
	m := openTestMgr(t, filepath.Join(t.TempDir(), "state.db"), d)

	src, err := m.Create(ctx, &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake", Text: "build auth"})
	if err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m, src.Name)

	dst, err := m.Handoff(ctx, &nodev1.HandoffSessionRequest{
		SourceSession: src.Name,
		TargetAgent:   "fake",
		TargetModel:   "sonnet",
	})
	if err != nil {
		t.Fatalf("Handoff: %v", err)
	}
	if dst.Handoff == nil || dst.Handoff.SourceSession != src.Name || dst.Handoff.CutoffTurn != 1 {
		t.Fatalf("dst.Handoff = %+v", dst.Handoff)
	}

	ds, _ := m.Get(dst.Name)
	// Slash command must NOT consume the pending handoff context.
	if err := ds.Send(ctx, "/context", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m, dst.Name)
	d.mu.Lock()
	firstSent := d.conns[1].sent[0].Text
	d.mu.Unlock()
	if strings.Contains(firstSent, "<handoff_context>") {
		t.Fatalf("slash command consumed handoff context: %q", firstSent)
	}

	// First normal message receives <handoff_context> in driver.Input, while UI item stays clean.
	if err := ds.Send(ctx, "continue from here", nil); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, m, dst.Name)
	d.mu.Lock()
	secondSent := d.conns[1].sent[1].Text
	d.mu.Unlock()
	if !strings.Contains(secondSent, "<handoff_context>") || !strings.Contains(secondSent, "continue from here") {
		t.Fatalf("normal message missing handoff context: %q", secondSent)
	}
	view, _ := ds.View(ctx, 0)
	for _, it := range view.Items {
		if u := it.GetUser(); u != nil && strings.Contains(u.Text, "<handoff_context>") {
			t.Fatalf("UI user item leaked raw handoff context: %q", u.Text)
		}
	}
}

func TestWatchRearmsStaleNeedsInputWhenChildResumes(t *testing.T) {
	ctx := context.Background()
	d := &fakeDriver{catalog: testCatalog()}
	m := openTestMgr(t, filepath.Join(t.TempDir(), "state.db"), d)

	parent, err := m.Create(ctx, &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake", Text: "long"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := m.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w1", Agent: "fake", Title: "UI redesign",
		Parent: &nodev1.SessionParent{NodeId: "local", Session: parent.Name},
		Text:   "long",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Watch(ctx, &nodev1.WatchSessionRequest{Session: child.Name, NotifyNodeId: "local", NotifySession: parent.Name}); err != nil {
		t.Fatal(err)
	}

	// Child pauses on an approval prompt while parent is still busy -> watch enters pending_delivery (needs_input).
	d.conn(1).emit(driver.Upsert{Item: &nodev1.Item{
		Id: "perm-1",
		Body: &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
			Kind:  nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
			State: nodev1.PromptState_PROMPT_STATE_PENDING,
			Title: "Run npm test",
			Options: []*nodev1.PromptOption{
				{Id: "allow", Label: "仅允许本次", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
				{Id: "deny", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
			},
		}},
	}})
	cs, _ := m.Get(child.Name)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v, _ := cs.View(ctx, 0)
		if v.Session.Attention {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	// User approves child prompt manually while parent is still running.
	if err := cs.Answer(ctx, "perm-1", "allow", "", nil); err != nil {
		t.Fatal(err)
	}

	// Now parent becomes idle: watch MUST re-arm (not fire stale needs_input) because child resumed!
	d.conn(0).emit(driver.TurnEnded{})
	waitIdle(t, m, parent.Name)
	time.Sleep(80 * time.Millisecond)
	ps, _ := m.Get(parent.Name)
	pView, _ := ps.View(ctx, 0)
	for _, it := range pView.Items {
		if u := it.GetUser(); u != nil && len(u.WatchCallbacks) > 0 {
			t.Fatalf("parent received stale needs_input callback after child resumed: %+v", u.WatchCallbacks)
		}
	}

	// When child later completes, the re-armed watch fires with COMPLETED.
	d.conn(1).emit(driver.TurnEnded{})
	waitIdle(t, m, child.Name)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v, _ := ps.View(ctx, 0)
		for _, it := range v.Items {
			if u := it.GetUser(); u != nil && len(u.WatchCallbacks) == 1 {
				if u.WatchCallbacks[0].Outcome != nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED {
					t.Fatalf("unexpected callback outcome: %+v", u.WatchCallbacks[0])
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("re-armed watch never fired after child completed")
}

func TestSessionAnswerStalePromptCancelsAndReturnsFailedPrecondition(t *testing.T) {
	ctx := context.Background()
	d := &fakeDriver{catalog: testCatalog()}
	m := openTestMgr(t, filepath.Join(t.TempDir(), "state.db"), d)

	created, err := m.Create(ctx, &nodev1.CreateSessionRequest{Workspace: "workspaces/w1", Agent: "fake", Text: "long"})
	if err != nil {
		t.Fatal(err)
	}
	d.conn(0).emit(driver.Upsert{Item: &nodev1.Item{
		Id: "perm-stale",
		Body: &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
			Kind:  nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
			State: nodev1.PromptState_PROMPT_STATE_PENDING,
			Title: "Run command",
			Options: []*nodev1.PromptOption{
				{Id: "allow", Label: "仅允许本次", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			},
		}},
	}})
	s, _ := m.Get(created.Name)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v, _ := s.View(ctx, 0)
		if v.Session.Attention {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	d.mu.Lock()
	d.answerErr = fmt.Errorf("prompt perm-stale: %w", driver.ErrPromptNotPending)
	d.mu.Unlock()

	err = s.Answer(ctx, "perm-stale", "allow", "", nil)
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("Answer err = %v (code %v), want CodeFailedPrecondition", err, connect.CodeOf(err))
	}
	v, _ := s.View(ctx, 0)
	if v.Session.Attention {
		t.Fatal("Attention remained true after stale prompt Answer")
	}
	for _, it := range v.Items {
		if it.Id == "perm-stale" && it.GetPrompt().GetState() != nodev1.PromptState_PROMPT_STATE_CANCELED {
			t.Fatalf("stale prompt state = %v, want CANCELED", it.GetPrompt().GetState())
		}
	}
}
