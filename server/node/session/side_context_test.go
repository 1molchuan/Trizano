package session

import (
	"errors"
	"slices"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

func TestSideSessionFreezesRunningHost(t *testing.T) {
	ctx := t.Context()
	drv := &steerFakeDriver{id: "codex", nativeSteer: true}
	mgr, _ := openWave2Mgr(t, drv)
	mgr.SetKnowledge(&fakeKnowledge{notes: map[string]PinnedItem{
		"notes/a": {Name: "notes/a", Body: "Project rule"},
	}})
	main, err := mgr.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w", Agent: "codex", ReadOnly: true, Text: "original request",
		KnowledgePins: []string{"notes/a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	host, _ := mgr.Get(main.Name)
	stream := drv.conns[0]
	stream.events <- driver.Upsert{Item: &nodev1.Item{Id: "a", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "visible answer"}}}}
	waitUntil(t, func() bool {
		v, _ := host.GetView(ctx, 0, true)
		return len(v.Items) > 1
	})
	side, err := mgr.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: main.Workspace, SideSessionOf: main.Name, Text: "Which function?",
	})
	if err != nil {
		t.Fatal(err)
	}
	if side.SideSessionOf != main.Name || !side.ReadOnly || side.Agent != main.Agent || side.Parent != nil || side.ForkedFrom != "" ||
		!slices.Equal(main.KnowledgePins, side.KnowledgePins) || side.GetHandoff().GetCutoffTurn() != 1 {
		t.Fatalf("wrong side metadata: %v", side)
	}
	child, _ := mgr.Get(side.Name)
	chat := drv.conns[1]
	prompt := chat.sent[0]
	for _, want := range []string{"Project rule", "original request", "visible answer", "Which function?"} {
		if strings.Count(prompt, want) != 1 {
			t.Fatalf("expected %q once in %q", want, prompt)
		}
	}
	if strings.Contains(prompt, "read_more:") || !host.running.Load() || len(stream.sent) != 1 {
		t.Fatal("side prompt could follow the host or disturbed its active turn")
	}
	view, err := child.View(ctx, 0)
	if err != nil || len(view.Items) != 1 || view.Items[0].GetUser().GetText() != "Which function?" {
		t.Fatalf("side timeline includes host messages: %v, %v", view, err)
	}
	stream.events <- driver.Upsert{Item: &nodev1.Item{Id: "later", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "later answer"}}}}
	stream.events <- driver.TurnEnded{}
	chat.events <- driver.TurnEnded{}
	waitUntil(t, func() bool { return !host.running.Load() && !child.running.Load() })
	if err := child.Send(ctx, "follow-up", nil); err != nil || chat.sent[1] != "follow-up" {
		t.Fatalf("follow-up resent the snapshot: %q, %v", chat.sent, err)
	}
	chat.events <- driver.TurnEnded{}
	waitUntil(t, func() bool { return !child.running.Load() })
	if _, _, err := child.Rewind(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := child.Send(ctx, "edited", nil); err != nil {
		t.Fatal(err)
	}
	edited := drv.conns[2].sent[0]
	if !strings.Contains(edited, side.Handoff.Preview) || strings.Contains(edited, "later answer") {
		t.Fatalf("reset lost the original snapshot: %q", edited)
	}
}

func TestSideSnapshotSurvivesRestartAndSlashCommand(t *testing.T) {
	ctx := t.Context()
	st := openStore(t)
	m := claudeManager(t, st, &fakeDriver{catalog: testCatalog()})
	main, err := m.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w", Agent: "claude", Text: "Use port 7123", Model: "sonnet",
		Mode: "auto", Plan: true, Options: map[string]string{"effort": "low"},
	})
	if err != nil {
		t.Fatal(err)
	}
	host, _ := m.Get(main.Name)
	waitState(t, host, nodev1.SessionState_SESSION_STATE_IDLE)
	m.Close()
	m = claudeManager(t, st, &fakeDriver{catalog: testCatalog()})
	side, err := m.Create(ctx, &nodev1.CreateSessionRequest{
		Workspace: main.Workspace, SideSessionOf: main.Name, Text: "/help",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, _ := m.Get(side.Name)
	waitState(t, child, nodev1.SessionState_SESSION_STATE_IDLE)
	m.Close()
	d := &fakeDriver{catalog: testCatalog()}
	m = claudeManager(t, st, d)
	child, _ = m.Get(side.Name)
	got := child.snapshot()
	if got.SideSessionOf != main.Name || got.Model != main.Model || got.Mode != main.Mode || !got.Plan || got.Options["effort"] != "low" {
		t.Fatalf("lost host or settings after restart: %v", got)
	}
	if err := child.Send(ctx, "which port?", nil); err != nil {
		t.Fatal(err)
	}
	waitState(t, child, nodev1.SessionState_SESSION_STATE_IDLE)
	if sent := d.conn(0).sent[0].Text; !strings.Contains(sent, "7123") || !strings.Contains(sent, "which port?") {
		t.Fatalf("snapshot was consumed by slash command or lost after restart: %q", sent)
	}
}

func TestSideSessionOwnershipAndOptOut(t *testing.T) {
	ctx := t.Context()
	mgr, _ := openWave2Mgr(t, &steerFakeDriver{id: "codex"})
	host, err := mgr.Create(ctx, &nodev1.CreateSessionRequest{Agent: "codex", Workspace: "workspaces/w"})
	if err != nil {
		t.Fatal(err)
	}
	req := &nodev1.CreateSessionRequest{Workspace: host.Workspace, SideSessionOf: host.Name}
	empty, err := mgr.Create(ctx, req)
	if err != nil || empty.SideSessionOf != host.Name || empty.Handoff != nil {
		t.Fatalf("empty host: %v, %v", empty, err)
	}
	for _, bad := range []*nodev1.CreateSessionRequest{
		{Workspace: "workspaces/other", SideSessionOf: host.Name},
		{Workspace: host.Workspace, SideSessionOf: empty.Name},
		{Workspace: host.Workspace, SideSessionOf: host.Name, PendingContext: "foreign"},
		{Workspace: host.Workspace, SideSessionOf: "sessions/missing"},
	} {
		if _, err := mgr.Create(ctx, bad); err == nil {
			t.Fatalf("invalid side request accepted: %v", bad)
		}
	}
	parent, _ := mgr.Get(host.Name)
	if err := parent.Send(ctx, "host message", nil); err != nil {
		t.Fatal(err)
	}
	req.SkipSideContext = true
	solo, err := mgr.Create(ctx, req)
	if err != nil || solo.SideSessionOf != host.Name || solo.Handoff != nil {
		t.Fatalf("opt-out lost host or included transcript: %v, %v", solo, err)
	}
	if err := mgr.Delete(ctx, solo.Name, true); err == nil {
		t.Fatal("side session can remove the shared worktree")
	}
	if err := mgr.Delete(ctx, host.Name, false); err != nil {
		t.Fatal(err)
	}
	for _, s := range mgr.List() {
		if s.SideSessionOf != "" || s.ArchiveTime == nil {
			t.Fatalf("host deletion left an unreachable side session: %v", s)
		}
	}
}

func TestCreateAndForkKeepStaticContext(t *testing.T) {
	drv := &steerFakeDriver{id: "codex"}
	mgr, _ := openWave2Mgr(t, drv)
	mgr.SetKnowledge(&fakeKnowledge{notes: map[string]PinnedItem{
		"notes/a": {Name: "notes/a", Kind: "note", Title: "Project rules", Body: "Use the existing API"},
	}})
	created, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w", Agent: "codex",
		KnowledgePins:  []string{"notes/a", "notes/a"},
		PendingContext: "Initial task context",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(created.KnowledgePins, []string{"notes/a"}) {
		t.Fatalf("created pins = %v", created.KnowledgePins)
	}
	// A fork before the first turn must retain context still waiting to be sent.
	forked, err := mgr.Fork(t.Context(), &nodev1.ForkSessionRequest{Session: created.Name})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(forked.KnowledgePins, created.KnowledgePins) {
		t.Fatalf("forked pins = %v", forked.KnowledgePins)
	}
	stored, err := mgr.store.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range stored {
		if !slices.Equal(record.Session.KnowledgePins, []string{"notes/a"}) || record.PendingContext != "Initial task context" {
			t.Fatalf("stored context = %+v", record)
		}
	}
	branch, _ := mgr.Get(forked.Name)
	if err := branch.Send(t.Context(), "Side question", nil); err != nil {
		t.Fatal(err)
	}
	drv.mu.Lock()
	conn := drv.conns[0]
	drv.mu.Unlock()
	conn.mu.Lock()
	sent := conn.sent[0]
	conn.mu.Unlock()
	for _, want := range []string{"Use the existing API", "Initial task context", "Side question"} {
		if !strings.Contains(sent, want) {
			t.Errorf("first prompt %q missing %q", sent, want)
		}
	}
	// The source owns an independent pin set and retains its pending context.
	source, _ := mgr.Get(created.Name)
	if err := source.do(t.Context(), func() error {
		if source.pendingContext != "Initial task context" || !slices.Equal(source.data.KnowledgePins, []string{"notes/a"}) {
			t.Error("fork changed source context")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

type rejectingSideKnowledge struct{ fakeKnowledge }

func (*rejectingSideKnowledge) ValidatePins(string, []string) error {
	return errors.New("invalid workspace pin")
}

func TestCreateRejectsPinsBeforePublishingSession(t *testing.T) {
	drv := &steerFakeDriver{id: "codex"}
	mgr, _ := openWave2Mgr(t, drv)
	mgr.SetKnowledge(&rejectingSideKnowledge{})
	_, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w", Agent: "codex", Text: "Question",
		KnowledgePins: []string{"other-workspace/notes/a"},
	})
	if err == nil {
		t.Fatal("invalid pins accepted")
	}
	if len(mgr.List()) != 0 {
		t.Fatal("failed creation left a visible session")
	}
	stored, err := mgr.store.Sessions()
	if err != nil || len(stored) != 0 {
		t.Fatalf("failed creation left stored sessions %v, error %v", stored, err)
	}
}

func TestCreatePinsReachFirstPrompt(t *testing.T) {
	drv := &steerFakeDriver{id: "codex"}
	mgr, _ := openWave2Mgr(t, drv)
	mgr.SetKnowledge(&fakeKnowledge{notes: map[string]PinnedItem{
		"notes/a": {Name: "notes/a", Body: "Static project context"},
	}})
	_, err := mgr.Create(t.Context(), &nodev1.CreateSessionRequest{
		Workspace: "workspaces/w", Agent: "codex", Text: "Question",
		KnowledgePins: []string{"notes/a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	drv.mu.Lock()
	conn := drv.conns[0]
	drv.mu.Unlock()
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if !strings.Contains(conn.sent[0], "Static project context") {
		t.Fatalf("first prompt = %q", conn.sent[0])
	}
}
